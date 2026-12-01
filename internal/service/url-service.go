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

var ErrURLAlreadyExists = model.ErrURLAlreadyExists

func NewURLService(repo model.URLRepository) *URLService {
	return &URLService{repo}
}

func (s *URLService) GetShortURL(ctx context.Context, originalURL string) (string, error) {
	for range 10 {
		short, err := GenerateString(8)
		if err != nil {
			return "", err
		}
		err = s.repo.Save(ctx, short, originalURL)
		if err == nil {
			return short, nil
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

func (s *URLService) GetShortURLs(ctx context.Context, originalURLs []string) ([]string, error) {
	shortURLs := make([]string, len(originalURLs))
	urls := make([]model.URL, len(originalURLs))
	for i, originalURL := range originalURLs {
		shortURL, err := GenerateString(8)
		if err != nil {
			return nil, err
		}
		shortURLs[i] = shortURL
		urls[i] = model.URL{
			ShortURL:    shortURL,
			OriginalURL: originalURL,
		}
	}

	if err := s.repo.SaveBatch(ctx, urls); err != nil {
		return nil, err
	}
	return shortURLs, nil
}

// алгоритм генерации от ИИ
const codeAlphabet = "23456789abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ"

func GenerateString(length int) (string, error) {
	if length <= 0 {
		return "", errors.New("length must be > 0")
	}

	alphabetLen := big.NewInt(int64(len(codeAlphabet)))
	limit := new(big.Int).Mul(alphabetLen, big.NewInt(256/int64(len(codeAlphabet))))

	buf := make([]byte, length)
	out := make([]byte, 0, length)

	for len(out) < length {
		if _, err := rand.Read(buf); err != nil {
			return "", err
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
	return string(out), nil
}
