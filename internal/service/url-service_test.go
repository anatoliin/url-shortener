package service

import (
	"context"
	"errors"
	"testing"

	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/anatoliin/url-shortener/internal/repository"
	"github.com/stretchr/testify/require"
)

type batchRetryRepository struct {
	model.URLRepository
	errors []error
	calls  int
}

func (r *batchRetryRepository) SaveBatch(ctx context.Context, urls []model.URL) ([]string, error) {
	r.calls++
	if r.calls <= len(r.errors) && r.errors[r.calls-1] != nil {
		return nil, r.errors[r.calls-1]
	}
	return r.URLRepository.SaveBatch(ctx, urls)
}

func TestURLService_GetShortURLs(t *testing.T) {
	service := NewURLService(repository.NewURLMemoryRepository(make(map[string]string)))
	originalURLs := []string{
		"https://example.com/one",
		"https://example.com/two",
	}

	shortURLs, err := service.GetShortURLs(context.Background(), "user-123", originalURLs)

	require.NoError(t, err)
	require.Len(t, shortURLs, len(originalURLs))
	for i, shortURL := range shortURLs {
		require.NotEmpty(t, shortURL)
		gotOriginalURL, err := service.GetOriginalURL(context.Background(), shortURL)
		require.NoError(t, err)
		require.Equal(t, originalURLs[i], gotOriginalURL)
	}
}

func TestURLService_GetShortURLsRetriesCollisions(t *testing.T) {
	repo := &batchRetryRepository{
		URLRepository: repository.NewURLMemoryRepository(make(map[string]string)),
		errors:        []error{model.ErrCollision},
	}
	service := NewURLService(repo)

	shortURLs, err := service.GetShortURLs(context.Background(), "user-123", []string{
		"https://example.com/one",
		"https://example.com/two",
	})

	require.NoError(t, err)
	require.Equal(t, 2, repo.calls)
	require.Len(t, shortURLs, 2)
	for _, shortURL := range shortURLs {
		_, err := service.GetOriginalURL(context.Background(), shortURL)
		require.NoError(t, err)
	}
}

func TestURLService_GetShortURLsStopsAfterMaxAttempts(t *testing.T) {
	repo := &batchRetryRepository{
		URLRepository: repository.NewURLMemoryRepository(make(map[string]string)),
		errors:        make([]error, maxShortURLAttempts),
	}
	for i := range repo.errors {
		repo.errors[i] = model.ErrCollision
	}
	service := NewURLService(repo)

	shortURLs, err := service.GetShortURLs(context.Background(), "user-123", []string{"https://example.com"})

	require.ErrorIs(t, err, ErrInternal)
	require.Empty(t, shortURLs)
	require.Equal(t, maxShortURLAttempts, repo.calls)
}

func TestURLService_GetShortURLsDoesNotRetryOtherErrors(t *testing.T) {
	saveErr := errors.New("storage unavailable")
	repo := &batchRetryRepository{
		URLRepository: repository.NewURLMemoryRepository(make(map[string]string)),
		errors:        []error{saveErr},
	}
	service := NewURLService(repo)

	shortURLs, err := service.GetShortURLs(context.Background(), "user-123", []string{"https://example.com"})

	require.ErrorIs(t, err, saveErr)
	require.Empty(t, shortURLs)
	require.Equal(t, 1, repo.calls)
}

func TestURLService_GetShortURLsEmpty(t *testing.T) {
	service := NewURLService(repository.NewURLMemoryRepository(make(map[string]string)))

	shortURLs, err := service.GetShortURLs(context.Background(), "user-123", nil)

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

	shortURL, err := urlService.GetShortURL(context.Background(), "", originalURL)

	require.ErrorIs(t, err, ErrURLAlreadyExists)
	require.Equal(t, existingID, shortURL)
}

func TestURLService_GetShortURLRestoresDeletedURL(t *testing.T) {
	const (
		userID      = "user-123"
		originalURL = "https://example.com/previously-deleted"
		existingID  = "existing"
	)
	repo := repository.NewURLMemoryRepository(make(map[string]string))
	_, err := repo.Save(context.Background(), userID, existingID, originalURL)
	require.NoError(t, err)
	require.NoError(t, repo.DeleteUserURLs(context.Background(), []model.URLDeletion{
		{UserID: userID, ShortURL: existingID},
	}))
	urlService := NewURLService(repo)

	shortURL, err := urlService.GetShortURL(context.Background(), userID, originalURL)

	require.NoError(t, err)
	require.Equal(t, existingID, shortURL)
	gotURL, err := repo.FindByID(context.Background(), existingID)
	require.NoError(t, err)
	require.Equal(t, originalURL, gotURL)
	urls, err := repo.FindByUserID(context.Background(), userID)
	require.NoError(t, err)
	require.Equal(t, []model.URL{
		{UserID: userID, ShortURL: existingID, OriginalURL: originalURL},
	}, urls)
}
