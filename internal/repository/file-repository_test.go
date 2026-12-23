package repository

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/stretchr/testify/require"
)

func TestNewURLFileRepository(t *testing.T) {
	tests := []struct {
		name        string
		fileContent string
		id          string
		wantURL     string
		wantErr     error
	}{
		{
			name:        "loads URL",
			fileContent: `[{"uuid":"1","short_url":"abc123","original_url":"https://example.com"}]`,
			id:          "abc123",
			wantURL:     "https://example.com",
		},
		{
			name:    "empty file",
			id:      "missing",
			wantErr: ErrNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "urls.json")
			if tt.fileContent != "" {
				require.NoError(t, os.WriteFile(filename, []byte(tt.fileContent), 0600))
			}

			repo, err := NewURLFileRepository(filename)
			require.NoError(t, err)

			got, err := repo.FindByID(context.Background(), tt.id)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantURL, got)
		})
	}
}

func TestURLFileRepository_CloseWritesCurrentData(t *testing.T) {
	tests := []struct {
		name         string
		initialData  string
		id           string
		originalURL  string
		wantURLs     map[string]string
		wantRecordID []string
	}{
		{
			name:        "writes new URL to empty file",
			id:          "new",
			originalURL: "https://new.example",
			wantURLs:    map[string]string{"new": "https://new.example"},
			wantRecordID: []string{
				"1",
			},
		},
		{
			name:        "preserves and appends URL",
			initialData: `[{"uuid":"1","short_url":"old","original_url":"https://old.example"}]`,
			id:          "new",
			originalURL: "https://new.example",
			wantURLs: map[string]string{
				"old": "https://old.example",
				"new": "https://new.example",
			},
			wantRecordID: []string{"1", "2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "urls.json")
			if tt.initialData != "" {
				require.NoError(t, os.WriteFile(filename, []byte(tt.initialData), 0600))
			}

			repo, err := NewURLFileRepository(filename)
			require.NoError(t, err)
			_, err = repo.Save(context.Background(), "user-123", tt.id, tt.originalURL)
			require.NoError(t, err)

			data, err := os.ReadFile(filename)
			require.NoError(t, err)
			var records []struct {
				ID          string `json:"uuid"`
				UserID      string `json:"user_id"`
				ShortURL    string `json:"short_url"`
				OriginalURL string `json:"original_url"`
			}
			require.NoError(t, json.Unmarshal(data, &records))
			require.Len(t, records, len(tt.wantRecordID))
			recordIDs := make([]string, len(records))
			for i, record := range records {
				recordIDs[i] = record.ID
				if record.ShortURL == tt.id {
					require.Equal(t, "user-123", record.UserID)
				}
			}
			require.ElementsMatch(t, tt.wantRecordID, recordIDs)

			reopened, err := NewURLFileRepository(filename)
			require.NoError(t, err)
			for id, wantURL := range tt.wantURLs {
				got, err := reopened.FindByID(context.Background(), id)
				require.NoError(t, err)
				require.Equal(t, wantURL, got)
			}
			require.Equal(t, "user-123", reopened.userIDs[tt.id])
		})
	}
}

func TestURLFileRepository_SaveBatchPersistenceFailureRollsBackIndex(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "urls.json")
	repo, err := NewURLFileRepository(filename)
	require.NoError(t, err)
	repo.filename = t.TempDir()

	_, err = repo.SaveBatch(context.Background(), []model.URL{
		{ShortURL: "short", OriginalURL: "https://example.com"},
	})

	require.Error(t, err)
	_, err = repo.FindShortURLByOriginalURL(context.Background(), "https://example.com")
	require.ErrorIs(t, err, ErrNotFound)
	_, err = repo.FindByID(context.Background(), "short")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestURLFileRepository_DeleteUserURLsPersistsAcrossRestart(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "urls.json")
	repo, err := NewURLFileRepository(filename)
	require.NoError(t, err)

	_, err = repo.Save(context.Background(), "user-1", "deleted", "https://example.com/deleted")
	require.NoError(t, err)
	_, err = repo.Save(context.Background(), "user-1", "active", "https://example.com/active")
	require.NoError(t, err)
	_, err = repo.Save(context.Background(), "user-2", "foreign", "https://example.com/foreign")
	require.NoError(t, err)
	require.NoError(t, repo.DeleteUserURLs(context.Background(), []model.URLDeletion{
		{UserID: "user-1", ShortURL: "deleted"},
		{UserID: "user-1", ShortURL: "foreign"},
	}))

	reopened, err := NewURLFileRepository(filename)
	require.NoError(t, err)
	_, err = reopened.FindByID(context.Background(), "deleted")
	require.ErrorIs(t, err, model.ErrURLDeleted)
	got, err := reopened.FindByID(context.Background(), "foreign")
	require.NoError(t, err)
	require.Equal(t, "https://example.com/foreign", got)

	urls, err := reopened.FindByUserID(context.Background(), "user-1")
	require.NoError(t, err)
	require.Equal(t, []model.URL{
		{UserID: "user-1", ShortURL: "active", OriginalURL: "https://example.com/active"},
	}, urls)
	_, err = reopened.FindShortURLByOriginalURL(context.Background(), "https://example.com/deleted")
	require.ErrorIs(t, err, ErrNotFound)
}
