package service

import (
	"context"
	"testing"

	"github.com/anatoliin/url-shortener/internal/repository"
	"github.com/stretchr/testify/require"
)

func TestURLService_GetShortURLs(t *testing.T) {
	service := NewURLService(repository.NewURLMemoryRepository(make(map[string]string)))
	originalURLs := []string{
		"https://example.com/one",
		"https://example.com/two",
	}

	shortURLs, err := service.GetShortURLs(context.Background(), originalURLs)

	require.NoError(t, err)
	require.Len(t, shortURLs, len(originalURLs))
	for i, shortURL := range shortURLs {
		require.NotEmpty(t, shortURL)
		gotOriginalURL, err := service.GetOriginalURL(context.Background(), shortURL)
		require.NoError(t, err)
		require.Equal(t, originalURLs[i], gotOriginalURL)
	}
}

func TestURLService_GetShortURLsEmpty(t *testing.T) {
	service := NewURLService(repository.NewURLMemoryRepository(make(map[string]string)))

	shortURLs, err := service.GetShortURLs(context.Background(), nil)

	require.NoError(t, err)
	require.Empty(t, shortURLs)
}
