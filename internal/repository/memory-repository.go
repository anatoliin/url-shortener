package repository

import (
	"context"
	"sync"

	"github.com/anatoliin/url-shortener/internal/model"
)

type URLMemoryRepository struct {
	mu      sync.RWMutex
	storage map[string]string
}

func NewURLMemoryRepository(storage map[string]string) *URLMemoryRepository {
	return &URLMemoryRepository{storage: storage}
}

func (h *URLMemoryRepository) Ping(_ context.Context) error {
	return nil
}

func (h *URLMemoryRepository) FindByID(ctx context.Context, id string) (string, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	if val, ok := h.storage[id]; ok {
		return val, nil
	}
	return "", ErrNotFound
}

func (h *URLMemoryRepository) Save(_ context.Context, id, url string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.saveLocked(id, url)
}

func (h *URLMemoryRepository) saveLocked(id, url string) error {
	if _, exists := h.storage[id]; exists {
		return ErrCollision
	}
	h.storage[id] = url
	return nil
}

func (h *URLMemoryRepository) SaveBatch(_ context.Context, urls []model.URL) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.saveBatchLocked(urls)
}

func (h *URLMemoryRepository) saveBatchLocked(urls []model.URL) error {
	batchIDs := make(map[string]struct{}, len(urls))
	for _, item := range urls {
		if _, exists := h.storage[item.ShortURL]; exists {
			return ErrCollision
		}
		if _, exists := batchIDs[item.ShortURL]; exists {
			return ErrCollision
		}
		batchIDs[item.ShortURL] = struct{}{}
	}

	for _, item := range urls {
		h.storage[item.ShortURL] = item.OriginalURL
	}
	return nil
}
