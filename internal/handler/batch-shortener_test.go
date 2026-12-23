package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/anatoliin/url-shortener/internal/repository"
	"github.com/anatoliin/url-shortener/internal/service"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

func TestURLShortenBatchHandler_ServeHTTP(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{
			name:       "invalid JSON",
			body:       `[`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid URL",
			body:       `[{"correlation_id":"1","original_url":"ftp://example.com"}]`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "URL without host",
			body:       `[{"correlation_id":"1","original_url":"https:///path"}]`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "oversized body",
			body:       `[` + strings.Repeat(" ", maxBodySize) + `]`,
			wantStatus: http.StatusBadRequest,
		},
	}

	redirectURL, err := url.Parse("https://short.example/base")
	require.NoError(t, err)

	t.Run("shortens batch and preserves correlation IDs", func(t *testing.T) {
		repo := repository.NewURLMemoryRepository(make(map[string]string))
		handler := NewURLShortenBatchHandler(service.NewURLService(repo), redirectURL, zerolog.Nop())
		requestBody := `[
			{"correlation_id":"first","original_url":"https://example.com/one"},
			{"correlation_id":"second","original_url":"http://example.org/two"}
		]`
		request := httptest.NewRequest(http.MethodPost, "/api/shorten/batch", strings.NewReader(requestBody))
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, request)

		require.Equal(t, http.StatusCreated, response.Code)
		require.Equal(t, "application/json", response.Header().Get("Content-Type"))
		var items []ShortenBatchResponseItem
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &items))
		require.Len(t, items, 2)
		require.Equal(t, "first", items[0].CorrelationID)
		require.Equal(t, "second", items[1].CorrelationID)
		require.True(t, strings.HasPrefix(items[0].ShortURL, redirectURL.String()+"/"))
		require.True(t, strings.HasPrefix(items[1].ShortURL, redirectURL.String()+"/"))

		for i, originalURL := range []string{"https://example.com/one", "http://example.org/two"} {
			shortURL, err := url.Parse(items[i].ShortURL)
			require.NoError(t, err)
			got, err := repo.FindByID(context.Background(), strings.TrimPrefix(shortURL.Path, "/base/"))
			require.NoError(t, err)
			require.Equal(t, originalURL, got)
		}
	})

	t.Run("empty batch returns empty JSON array", func(t *testing.T) {
		handler := NewURLShortenBatchHandler(service.NewURLService(repository.NewURLMemoryRepository(make(map[string]string))), redirectURL, zerolog.Nop())
		request := httptest.NewRequest(http.MethodPost, "/api/shorten/batch", strings.NewReader(`[]`))
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, request)

		require.Equal(t, http.StatusCreated, response.Code)
		require.JSONEq(t, `[]`, response.Body.String())
	})

	t.Run("returns conflict when URL already exists", func(t *testing.T) {
		const originalURL = "https://example.com/already-shortened"
		repo := repository.NewURLMemoryRepository(make(map[string]string))
		_, err := repo.Save(context.Background(), "", "existing", originalURL)
		require.NoError(t, err)
		handler := NewURLShortenBatchHandler(service.NewURLService(repo), redirectURL, zerolog.Nop())
		request := httptest.NewRequest(
			http.MethodPost,
			"/api/shorten/batch",
			strings.NewReader(`[{"correlation_id":"1","original_url":"`+originalURL+`"}]`),
		)
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, request)

		require.Equal(t, http.StatusConflict, response.Code)
	})

	t.Run("returns the existing short URL when restoring a deleted URL", func(t *testing.T) {
		const (
			userID      = "user-123"
			originalURL = "https://example.com/deleted"
			oldShortURL = "old-short"
		)
		repo := repository.NewURLMemoryRepository(make(map[string]string))
		_, err := repo.Save(context.Background(), userID, oldShortURL, originalURL)
		require.NoError(t, err)
		require.NoError(t, repo.DeleteUserURLs(context.Background(), []model.URLDeletion{
			{UserID: userID, ShortURL: oldShortURL},
		}))
		handler := NewURLShortenBatchHandler(service.NewURLService(repo), redirectURL, zerolog.Nop())
		request := httptest.NewRequest(
			http.MethodPost,
			"/api/shorten/batch",
			strings.NewReader(`[{"correlation_id":"1","original_url":"`+originalURL+`"}]`),
		)
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, request)

		require.Equal(t, http.StatusCreated, response.Code)
		var items []ShortenBatchResponseItem
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &items))
		require.Equal(t, redirectURL.JoinPath(oldShortURL).String(), items[0].ShortURL)
	})

	t.Run("returns conflict for a repeated URL in the same batch", func(t *testing.T) {
		const originalURL = "https://example.com/repeated"
		repo := repository.NewURLMemoryRepository(make(map[string]string))
		handler := NewURLShortenBatchHandler(service.NewURLService(repo), redirectURL, zerolog.Nop())
		request := httptest.NewRequest(
			http.MethodPost,
			"/api/shorten/batch",
			strings.NewReader(`[
				{"correlation_id":"first","original_url":"`+originalURL+`"},
				{"correlation_id":"second","original_url":"`+originalURL+`"}
			]`),
		)
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, request)

		require.Equal(t, http.StatusConflict, response.Code)
		_, err := repo.FindShortURLByOriginalURL(context.Background(), originalURL)
		require.ErrorIs(t, err, repository.ErrNotFound)
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewURLShortenBatchHandler(service.NewURLService(repository.NewURLMemoryRepository(make(map[string]string))), redirectURL, zerolog.Nop())
			request := httptest.NewRequest(http.MethodPost, "/api/shorten/batch", strings.NewReader(tt.body))
			response := httptest.NewRecorder()

			handler.ServeHTTP(response, request)

			require.Equal(t, tt.wantStatus, response.Code)
		})
	}

	t.Run("returns internal server error when batch save fails", func(t *testing.T) {
		handler := NewURLShortenBatchHandler(service.NewURLService(failingBatchRepository{err: errors.New("database unavailable")}), redirectURL, zerolog.Nop())
		request := httptest.NewRequest(
			http.MethodPost,
			"/api/shorten/batch",
			strings.NewReader(`[{"correlation_id":"1","original_url":"https://example.com"}]`),
		)
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, request)

		require.Equal(t, http.StatusInternalServerError, response.Code)
	})
}

type failingBatchRepository struct {
	err error
}

func (r failingBatchRepository) FindByID(context.Context, string) (string, error) {
	return "", r.err
}

func (r failingBatchRepository) FindShortURLByOriginalURL(context.Context, string) (string, error) {
	return "", r.err
}

func (r failingBatchRepository) FindByUserID(context.Context, string) ([]model.URL, error) {
	return nil, r.err
}

func (r failingBatchRepository) DeleteUserURLs(context.Context, []model.URLDeletion) error {
	return r.err
}

func (r failingBatchRepository) Save(context.Context, string, string, string) (string, error) {
	return "", r.err
}

func (r failingBatchRepository) SaveBatch(context.Context, []model.URL) ([]string, error) {
	return nil, r.err
}

func (r failingBatchRepository) Ping(context.Context) error {
	return r.err
}
