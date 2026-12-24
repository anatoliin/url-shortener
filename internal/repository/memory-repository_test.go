package repository

import (
	"context"
	"testing"

	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/stretchr/testify/require"
)

func TestURLMemoryRepository(t *testing.T) {
	tests := []struct {
		name        string
		initialData map[string]string
		id          string
		url         string
		save        bool
		wantURL     string
		wantSaveErr error
		wantFindErr error
	}{
		{
			name:        "save and find URL",
			initialData: map[string]string{},
			id:          "abc123",
			url:         "https://example.com",
			save:        true,
			wantURL:     "https://example.com",
		},
		{
			name:        "find existing URL",
			initialData: map[string]string{"abc123": "https://example.com"},
			id:          "abc123",
			wantURL:     "https://example.com",
		},
		{
			name:        "missing URL",
			initialData: map[string]string{},
			id:          "missing",
			wantFindErr: ErrNotFound,
		},
		{
			name:        "duplicate ID",
			initialData: map[string]string{"abc123": "https://example.com"},
			id:          "abc123",
			url:         "https://other.example",
			save:        true,
			wantURL:     "https://example.com",
			wantSaveErr: model.ErrCollision,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := NewURLMemoryRepository(tt.initialData)

			if tt.save {
				_, err := repo.Save(context.Background(), "", tt.id, tt.url)
				if tt.wantSaveErr != nil {
					require.ErrorIs(t, err, tt.wantSaveErr)
				} else {
					require.NoError(t, err)
				}
			}

			got, err := repo.FindByID(context.Background(), tt.id)
			if tt.wantFindErr != nil {
				require.ErrorIs(t, err, tt.wantFindErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantURL, got)
		})
	}
}

func TestURLMemoryRepository_SaveBatch(t *testing.T) {
	tests := []struct {
		name          string
		initialData   map[string]string
		urls          []model.URL
		wantErr       error
		wantShortURLs []string
		wantStorage   map[string]string
	}{
		{
			name: "saves batch",
			urls: []model.URL{
				{ShortURL: "first", OriginalURL: "https://example.com/first"},
				{ShortURL: "second", OriginalURL: "https://example.com/second"},
			},
			wantShortURLs: []string{"first", "second"},
			wantStorage: map[string]string{
				"first":  "https://example.com/first",
				"second": "https://example.com/second",
			},
		},
		{
			name:        "rejects original URL already in storage",
			initialData: map[string]string{"existing": "https://example.com/existing"},
			urls: []model.URL{
				{ShortURL: "new", OriginalURL: "https://example.com/existing"},
			},
			wantErr:     model.ErrURLAlreadyExists,
			wantStorage: map[string]string{"existing": "https://example.com/existing"},
		},
		{
			name: "rejects duplicate original URLs in batch atomically",
			urls: []model.URL{
				{ShortURL: "first", OriginalURL: "https://example.com/same"},
				{ShortURL: "second", OriginalURL: "https://example.com/same"},
			},
			wantErr:     model.ErrURLAlreadyExists,
			wantStorage: map[string]string{},
		},
		{
			name:        "rejects short URL already in storage",
			initialData: map[string]string{"existing": "https://example.com/existing"},
			urls: []model.URL{
				{ShortURL: "existing", OriginalURL: "https://example.com/new"},
			},
			wantErr:     model.ErrCollision,
			wantStorage: map[string]string{"existing": "https://example.com/existing"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storage := make(map[string]string, len(tt.initialData))
			for key, value := range tt.initialData {
				storage[key] = value
			}
			repo := NewURLMemoryRepository(storage)

			shortURLs, err := repo.SaveBatch(context.Background(), tt.urls)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Nil(t, shortURLs)
			} else {
				require.NoError(t, err)
				require.Equal(t, tt.wantShortURLs, shortURLs)
			}
			require.Equal(t, tt.wantStorage, storage)
			if tt.wantErr == nil {
				for _, item := range tt.urls {
					shortURL, err := repo.FindShortURLByOriginalURL(context.Background(), item.OriginalURL)
					require.NoError(t, err)
					require.Equal(t, item.ShortURL, shortURL)
				}
			}
		})
	}
}

func TestURLMemoryRepository_SaveBatchRestoresDeletedURLWithExistingShortURL(t *testing.T) {
	const (
		userID      = "user-123"
		originalURL = "https://example.com/deleted"
		oldShortURL = "old-short"
	)
	repo := NewURLMemoryRepository(make(map[string]string))
	_, err := repo.Save(context.Background(), userID, oldShortURL, originalURL)
	require.NoError(t, err)
	require.NoError(t, repo.DeleteUserURLs(context.Background(), []model.URLDeletion{
		{UserID: userID, ShortURL: oldShortURL},
	}))

	shortURLs, err := repo.SaveBatch(context.Background(), []model.URL{
		{UserID: userID, ShortURL: "new-short", OriginalURL: originalURL},
	})

	require.NoError(t, err)
	require.Equal(t, []string{oldShortURL}, shortURLs)
	gotURL, err := repo.FindByID(context.Background(), oldShortURL)
	require.NoError(t, err)
	require.Equal(t, originalURL, gotURL)
	_, err = repo.FindByID(context.Background(), "new-short")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestURLMemoryRepository_FindShortURLByOriginalURL(t *testing.T) {
	repo := NewURLMemoryRepository(map[string]string{"existing": "https://example.com"})

	shortURL, err := repo.FindShortURLByOriginalURL(context.Background(), "https://example.com")

	require.NoError(t, err)
	require.Equal(t, "existing", shortURL)

	_, err = repo.Save(context.Background(), "", "new", "https://new.example")
	require.NoError(t, err)
	shortURL, err = repo.FindShortURLByOriginalURL(context.Background(), "https://new.example")
	require.NoError(t, err)
	require.Equal(t, "new", shortURL)
}

func TestURLMemoryRepository_StoresUserID(t *testing.T) {
	repo := NewURLMemoryRepository(make(map[string]string))

	_, err := repo.Save(context.Background(), "user-123", "single", "https://single.example")
	require.NoError(t, err)
	_, err = repo.SaveBatch(context.Background(), []model.URL{
		{UserID: "user-456", ShortURL: "batch", OriginalURL: "https://batch.example"},
	})
	require.NoError(t, err)

	require.Equal(t, "user-123", repo.userIDs["single"])
	require.Equal(t, "user-456", repo.userIDs["batch"])
}

func TestURLMemoryRepository_FindByUserID(t *testing.T) {
	repo := NewURLMemoryRepository(make(map[string]string))
	_, err := repo.Save(context.Background(), "user-123", "first", "https://first.example")
	require.NoError(t, err)
	_, err = repo.Save(context.Background(), "user-456", "other", "https://other.example")
	require.NoError(t, err)
	_, err = repo.SaveBatch(context.Background(), []model.URL{
		{UserID: "user-123", ShortURL: "second", OriginalURL: "https://second.example"},
	})
	require.NoError(t, err)

	urls, err := repo.FindByUserID(context.Background(), "user-123")

	require.NoError(t, err)
	require.ElementsMatch(t, []model.URL{
		{UserID: "user-123", ShortURL: "first", OriginalURL: "https://first.example"},
		{UserID: "user-123", ShortURL: "second", OriginalURL: "https://second.example"},
	}, urls)
}

func TestURLMemoryRepository_DeleteUserURLsHidesDeletedURLs(t *testing.T) {
	repo := NewURLMemoryRepository(make(map[string]string))
	_, err := repo.Save(context.Background(), "user-1", "deleted", "https://example.com/deleted")
	require.NoError(t, err)
	_, err = repo.Save(context.Background(), "user-1", "active", "https://example.com/active")
	require.NoError(t, err)
	_, err = repo.Save(context.Background(), "user-2", "foreign", "https://example.com/foreign")
	require.NoError(t, err)

	err = repo.DeleteUserURLs(context.Background(), []model.URLDeletion{
		{UserID: "user-1", ShortURL: "deleted"},
		{UserID: "user-1", ShortURL: "foreign"},
	})
	require.NoError(t, err)

	_, err = repo.FindByID(context.Background(), "deleted")
	require.ErrorIs(t, err, model.ErrURLDeleted)
	got, err := repo.FindByID(context.Background(), "foreign")
	require.NoError(t, err)
	require.Equal(t, "https://example.com/foreign", got)

	urls, err := repo.FindByUserID(context.Background(), "user-1")
	require.NoError(t, err)
	require.Equal(t, []model.URL{
		{UserID: "user-1", ShortURL: "active", OriginalURL: "https://example.com/active"},
	}, urls)
	_, err = repo.FindShortURLByOriginalURL(context.Background(), "https://example.com/deleted")
	require.ErrorIs(t, err, ErrNotFound)
	shortURL, err := repo.FindShortURLByOriginalURL(context.Background(), "https://example.com/active")
	require.NoError(t, err)
	require.Equal(t, "active", shortURL)
}
