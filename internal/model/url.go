package model

import (
	"context"
	"errors"
)

var (
	ErrCollision        = errors.New("code collision")
	ErrURLAlreadyExists = errors.New("url already exists")
)

type URL struct {
	ID          string `json:"uuid"`
	UserID      string `json:"user_id"`
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

type URLRepository interface {
	FindByID(ctx context.Context, id string) (string, error)
	FindShortURLByOriginalURL(ctx context.Context, originalURL string) (string, error)
	FindByUserID(ctx context.Context, userID string) ([]URL, error)
	Save(ctx context.Context, userID, id, url string) error
	SaveBatch(ctx context.Context, urls []URL) error
	Ping(ctx context.Context) error
}
