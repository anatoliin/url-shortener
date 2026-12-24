package service

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"

	"github.com/anatoliin/url-shortener/internal/model"
)

type URLService struct {
	repo model.URLRepository
}

const maxShortURLAttempts = 3

var ErrURLAlreadyExists = model.ErrURLAlreadyExists

func NewURLService(repo model.URLRepository) *URLService {
	return &URLService{repo}
}

func (s *URLService) GetShortURL(ctx context.Context, userID, originalURL string) (string, error) {
	for range maxShortURLAttempts {
		shortURLs, err := GenerateUniqueStrings(8, 1)
		if err != nil {
			return "", err
		}
		short := shortURLs[0]
		savedShortURL, err := s.repo.Save(ctx, userID, short, originalURL)
		if err == nil {
			return savedShortURL, nil
		}
		if errors.Is(err, model.ErrURLAlreadyExists) {
			existingShortURL, lookupErr := s.repo.FindShortURLByOriginalURL(ctx, originalURL)
			if lookupErr != nil {
				return "", lookupErr
			}
			return existingShortURL, model.ErrURLAlreadyExists
		}
		if !errors.Is(err, model.ErrCollision) {
			return "", err
		}
	}
	return "", ErrInternal
}

func (s *URLService) GetOriginalURL(context context.Context, shortURL string) (string, error) {
	return s.repo.FindByID(context, shortURL)
}

func (s *URLService) GetUserURLs(ctx context.Context, userID string) ([]model.URL, error) {
	return s.repo.FindByUserID(ctx, userID)
}

func (s *URLService) DeleteUserURLs(ctx context.Context, urls []model.URLDeletion) error {
	return s.repo.DeleteUserURLs(ctx, urls)
}

func (s *URLService) GetShortURLs(ctx context.Context, userID string, originalURLs []string) ([]string, error) {
	for range maxShortURLAttempts {
		uniqueShortURLs, err := GenerateUniqueStrings(8, len(originalURLs))
		if err != nil {
			return nil, err
		}

		urls := make([]model.URL, len(originalURLs))
		for i, originalURL := range originalURLs {
			urls[i] = model.URL{
				UserID:      userID,
				ShortURL:    uniqueShortURLs[i],
				OriginalURL: originalURL,
			}
		}

		savedShortURLs, err := s.repo.SaveBatch(ctx, urls)
		if err == nil {
			return savedShortURLs, nil
		}
		if !errors.Is(err, model.ErrCollision) {
			return nil, err
		}
	}
	return nil, ErrInternal
}

// алгоритм генерации от ИИ
const codeAlphabet = "23456789abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ"

func GenerateUniqueStrings(length, count int) ([]string, error) {
	if length <= 0 {
		return nil, errors.New("length must be > 0")
	}
	if count < 0 {
		return nil, errors.New("count must not be negative")
	}
	if count == 0 {
		return []string{}, nil
	}

	alphabetLen := big.NewInt(int64(len(codeAlphabet)))
	combinations := new(big.Int).Exp(alphabetLen, big.NewInt(int64(length)), nil)
	if combinations.Cmp(big.NewInt(int64(count))) < 0 {
		return nil, errors.New("count exceeds the number of unique strings")
	}

	limit := new(big.Int).Mul(alphabetLen, big.NewInt(256/int64(len(codeAlphabet))))
	strings := make([]string, 0, count)
	uniqueStrings := make(map[string]struct{}, count)
	for len(strings) < count {
		buf := make([]byte, length)
		out := make([]byte, 0, length)
		for len(out) < length {
			if _, err := rand.Read(buf); err != nil {
				return nil, err
			}
			for _, b := range buf {
				if len(out) >= length {
					break
				}
				bi := big.NewInt(int64(b))
				if bi.Cmp(limit) < 0 {
					idx := new(big.Int).Mod(bi, alphabetLen).Int64()
					out = append(out, codeAlphabet[idx])
				}
			}
		}
		generated := string(out)
		if _, exists := uniqueStrings[generated]; exists {
			continue
		}
		uniqueStrings[generated] = struct{}{}
		strings = append(strings, generated)
	}
	return strings, nil
}
