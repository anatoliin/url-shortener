package repository

import (
	"context"
	"sync"

	"github.com/anatoliin/url-shortener/internal/model"
)

type URLMemoryRepository struct {
	mu              sync.RWMutex
	storage         map[string]string
	userIDs         map[string]string
	deleted         map[string]bool
	originalToShort map[string]string
}

func NewURLMemoryRepository(storage map[string]string) *URLMemoryRepository {
	originalToShort := make(map[string]string, len(storage))
	for shortURL, originalURL := range storage {
		originalToShort[originalURL] = shortURL
	}
	return &URLMemoryRepository{
		storage:         storage,
		userIDs:         make(map[string]string, len(storage)),
		deleted:         make(map[string]bool),
		originalToShort: originalToShort,
	}
}

func (h *URLMemoryRepository) Ping(_ context.Context) error {
	return nil
}

func (h *URLMemoryRepository) FindByID(ctx context.Context, id string) (string, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if val, ok := h.storage[id]; ok {
		if h.deleted[id] {
			return "", model.ErrURLDeleted
		}
		return val, nil
	}
	return "", ErrNotFound
}

func (h *URLMemoryRepository) FindShortURLByOriginalURL(_ context.Context, originalURL string) (string, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if shortURL, ok := h.originalToShort[originalURL]; ok && !h.deleted[shortURL] {
		return shortURL, nil
	}
	return "", ErrNotFound
}

func (h *URLMemoryRepository) FindByUserID(_ context.Context, userID string) ([]model.URL, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	urls := make([]model.URL, 0)
	for shortURL, originalURL := range h.storage {
		if h.userIDs[shortURL] == userID && !h.deleted[shortURL] {
			urls = append(urls, model.URL{
				UserID:      userID,
				ShortURL:    shortURL,
				OriginalURL: originalURL,
			})
		}
	}
	return urls, nil
}

func (h *URLMemoryRepository) DeleteUserURLs(_ context.Context, urls []model.URLDeletion) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.deleteUserURLsLocked(urls)
	return nil
}

func (h *URLMemoryRepository) deleteUserURLsLocked(urls []model.URLDeletion) {
	for _, item := range urls {
		if h.userIDs[item.ShortURL] == item.UserID {
			h.deleted[item.ShortURL] = true
		}
	}
}

func (h *URLMemoryRepository) Save(_ context.Context, userID, id, url string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.saveLocked(userID, id, url)
}

func (h *URLMemoryRepository) saveLocked(userID, id, url string) (string, error) {
	if _, exists := h.storage[id]; exists {
		return "", model.ErrCollision
	}
	if shortURL, exists := h.originalToShort[url]; exists {
		if !h.deleted[shortURL] {
			return "", model.ErrURLAlreadyExists
		}
		h.deleted[shortURL] = false
		h.userIDs[shortURL] = userID
		return shortURL, nil
	}
	h.storage[id] = url
	h.userIDs[id] = userID
	h.originalToShort[url] = id
	return id, nil
}

func (h *URLMemoryRepository) SaveBatch(_ context.Context, urls []model.URL) ([]string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.saveBatchLocked(urls)
}

func (h *URLMemoryRepository) saveBatchLocked(urls []model.URL) ([]string, error) {
	if len(urls) == 0 {
		return []string{}, nil
	}

	shortURLs := make([]string, len(urls))
	batchShortURLs := make(map[string]struct{}, len(urls))
	batchOriginalURLs := make(map[string]struct{}, len(urls))
	for i, item := range urls {
		if _, exists := batchShortURLs[item.ShortURL]; exists {
			return nil, model.ErrCollision
		}
		batchShortURLs[item.ShortURL] = struct{}{}
		if _, exists := batchOriginalURLs[item.OriginalURL]; exists {
			return nil, model.ErrURLAlreadyExists
		}
		batchOriginalURLs[item.OriginalURL] = struct{}{}

		existingShortURL, exists := h.originalToShort[item.OriginalURL]
		if exists && !h.deleted[existingShortURL] {
			return nil, model.ErrURLAlreadyExists
		}
		if !exists {
			existingShortURL = item.ShortURL
		}
		if storedURL, exists := h.storage[item.ShortURL]; exists &&
			(item.ShortURL != existingShortURL || storedURL != item.OriginalURL) {
			return nil, model.ErrCollision
		}
		shortURLs[i] = existingShortURL
	}

	for i, item := range urls {
		shortURL := shortURLs[i]
		if _, exists := h.storage[shortURL]; exists {
			h.deleted[shortURL] = false
			h.userIDs[shortURL] = item.UserID
			continue
		}
		h.storage[shortURL] = item.OriginalURL
		h.userIDs[shortURL] = item.UserID
		h.originalToShort[item.OriginalURL] = shortURL
	}
	return shortURLs, nil
}

func (h *URLMemoryRepository) deleteLocked(shortURL, originalURL string) {
	delete(h.storage, shortURL)
	delete(h.userIDs, shortURL)
	if h.originalToShort[originalURL] == shortURL {
		delete(h.originalToShort, originalURL)
	}
}
