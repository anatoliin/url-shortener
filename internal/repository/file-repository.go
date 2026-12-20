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

	var dataItems []model.URL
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

func (h *URLFileRepository) SaveBatch(_ context.Context, urls []model.URL) error {
	h.URLMemoryRepository.mu.Lock()
	defer h.URLMemoryRepository.mu.Unlock()

	if err := h.URLMemoryRepository.saveBatchLocked(urls); err != nil {
		return err
	}
	if err := h.writeStorageLocked(); err != nil {
		for _, item := range urls {
			h.URLMemoryRepository.deleteLocked(item.ShortURL, item.OriginalURL)
		}
		return err
	}
	return nil
}

func (h *URLFileRepository) writeStorageLocked() error {
	dataItems := make([]model.URL, 0, len(h.URLMemoryRepository.storage))
	i := 1
	for shortURL, originalURL := range h.URLMemoryRepository.storage {
		dataItems = append(dataItems, model.URL{
			ID:          strconv.Itoa(i),
			UserID:      h.URLMemoryRepository.userIDs[shortURL],
			ShortURL:    shortURL,
			OriginalURL: originalURL,
		})
		i++
	}

	data, err := json.Marshal(dataItems)
	if err != nil {
		return err
	}
	return os.WriteFile(h.filename, data, 0600)
}
