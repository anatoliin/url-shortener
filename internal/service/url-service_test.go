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

func TestGenerateString(t *testing.T) {
	t.Run("generates requested unique strings", func(t *testing.T) {
		const (
			length = 8
			count  = 100
		)

		generated, err := GenerateUniqueStrings(length, count)

		require.NoError(t, err)
		require.Len(t, generated, count)
		unique := make(map[string]struct{}, count)
		for _, value := range generated {
			require.Len(t, value, length)
			unique[value] = struct{}{}
		}
		require.Len(t, unique, count)
	})

	t.Run("rejects count larger than unique strings", func(t *testing.T) {
		_, err := GenerateUniqueStrings(1, len(codeAlphabet)+1)

		require.Error(t, err)
	})

	t.Run("generates no strings for zero count", func(t *testing.T) {
		generated, err := GenerateUniqueStrings(8, 0)

		require.NoError(t, err)
		require.Empty(t, generated)
	})
}

func TestURLService_GetShortURLReturnsExistingCodeOnConflict(t *testing.T) {
	const (
		originalURL = "https://example.com/already-shortened"
		existingID  = "existing"
	)
	repo := repository.NewURLMemoryRepository(map[string]string{existingID: originalURL})
	urlService := NewURLService(repo)

	shortURL, err := urlService.GetShortURL(context.Background(), originalURL)

	require.ErrorIs(t, err, ErrURLAlreadyExists)
	require.Equal(t, existingID, shortURL)
}
