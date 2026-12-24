package repository

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strconv"

	"github.com/anatoliin/url-shortener/internal/model"
)

type URLFileRepository struct {
	*URLMemoryRepository
	filename string
}

type urlFileItem struct {
	ID          string `json:"uuid,omitempty"`
	UserID      string `json:"user_id"`
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
	IsDeleted   bool   `json:"is_deleted,omitempty"`
}

func NewURLFileRepository(filename string) (*URLFileRepository, error) {
	file, err := os.OpenFile(filename, os.O_RDONLY|os.O_CREATE, 0666)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}

	var dataItems []urlFileItem
	if len(data) > 0 {
		if err := json.Unmarshal(data, &dataItems); err != nil {
			return nil, err
		}
	}

	storage := make(map[string]string, len(dataItems))
	for _, item := range dataItems {
		storage[item.ShortURL] = item.OriginalURL
	}

	memoryRepository := NewURLMemoryRepository(storage)
	for _, item := range dataItems {
		memoryRepository.userIDs[item.ShortURL] = item.UserID
		memoryRepository.deleted[item.ShortURL] = item.IsDeleted
	}

	return &URLFileRepository{
		URLMemoryRepository: memoryRepository,
		filename:            filename,
	}, nil
}

func (h *URLFileRepository) Save(_ context.Context, userID, id, url string) (string, error) {
	h.URLMemoryRepository.mu.Lock()
	defer h.URLMemoryRepository.mu.Unlock()

	existingID, existed := h.URLMemoryRepository.originalToShort[url]
	wasDeleted := existed && h.URLMemoryRepository.deleted[existingID]
	previousUserID := h.URLMemoryRepository.userIDs[existingID]
	shortURL, err := h.URLMemoryRepository.saveLocked(userID, id, url)
	if err != nil {
		return "", err
	}

	if err := h.writeStorageLocked(); err != nil {
		if wasDeleted {
			h.URLMemoryRepository.deleted[existingID] = true
			h.URLMemoryRepository.userIDs[existingID] = previousUserID
		} else {
			h.URLMemoryRepository.deleteLocked(id, url)
		}
		return "", err
	}
	return shortURL, nil
}

func (h *URLFileRepository) SaveBatch(_ context.Context, urls []model.URL) ([]string, error) {
	h.URLMemoryRepository.mu.Lock()
	defer h.URLMemoryRepository.mu.Unlock()

	type previousURLState struct {
		shortURL string
		userID   string
		deleted  bool
		exists   bool
	}
	previous := make(map[string]previousURLState, len(urls))
	for _, item := range urls {
		shortURL, exists := h.URLMemoryRepository.originalToShort[item.OriginalURL]
		previous[item.OriginalURL] = previousURLState{
			shortURL: shortURL,
			userID:   h.URLMemoryRepository.userIDs[shortURL],
			deleted:  h.URLMemoryRepository.deleted[shortURL],
			exists:   exists,
		}
	}

	shortURLs, err := h.URLMemoryRepository.saveBatchLocked(urls)
	if err != nil {
		return nil, err
	}
	if err := h.writeStorageLocked(); err != nil {
		for _, item := range urls {
			state := previous[item.OriginalURL]
			if state.exists {
				h.URLMemoryRepository.deleted[state.shortURL] = state.deleted
				h.URLMemoryRepository.userIDs[state.shortURL] = state.userID
			} else {
				h.URLMemoryRepository.deleteLocked(item.ShortURL, item.OriginalURL)
			}
		}
		return nil, err
	}
	return shortURLs, nil
}

func (h *URLFileRepository) DeleteUserURLs(_ context.Context, urls []model.URLDeletion) error {
	h.URLMemoryRepository.mu.Lock()
	defer h.URLMemoryRepository.mu.Unlock()

	previousDeleted := make(map[string]bool)
	for _, item := range urls {
		if h.URLMemoryRepository.userIDs[item.ShortURL] == item.UserID {
			previousDeleted[item.ShortURL] = h.URLMemoryRepository.deleted[item.ShortURL]
		}
	}
	if len(previousDeleted) == 0 {
		return nil
	}

	h.URLMemoryRepository.deleteUserURLsLocked(urls)
	if err := h.writeStorageLocked(); err != nil {
		for shortURL, wasDeleted := range previousDeleted {
			h.URLMemoryRepository.deleted[shortURL] = wasDeleted
		}
		return err
	}
	return nil
}

func (h *URLFileRepository) writeStorageLocked() error {
	dataItems := make([]urlFileItem, 0, len(h.URLMemoryRepository.storage))
	i := 1
	for shortURL, originalURL := range h.URLMemoryRepository.storage {
		dataItems = append(dataItems, urlFileItem{
			ID:          strconv.Itoa(i),
			UserID:      h.URLMemoryRepository.userIDs[shortURL],
			ShortURL:    shortURL,
			OriginalURL: originalURL,
			IsDeleted:   h.URLMemoryRepository.deleted[shortURL],
		})
		i++
	}

	data, err := json.Marshal(dataItems)
	if err != nil {
		return err
	}
	return os.WriteFile(h.filename, data, 0600)
}
