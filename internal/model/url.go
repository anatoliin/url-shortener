package model

import (
	"context"
	"errors"
)

var (
	ErrCollision        = errors.New("code collision")
	ErrURLAlreadyExists = errors.New("url already exists")
	ErrURLDeleted       = errors.New("url deleted")
)

type URL struct {
	ID          string `json:"uuid"`
	UserID      string `json:"user_id"`
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

type URLDeletion struct {
	UserID   string
	ShortURL string
}

type URLRepository interface {
	FindByID(ctx context.Context, id string) (string, error)
	FindShortURLByOriginalURL(ctx context.Context, originalURL string) (string, error)
	FindByUserID(ctx context.Context, userID string) ([]URL, error)
	DeleteUserURLs(ctx context.Context, urls []URLDeletion) error
	Save(ctx context.Context, userID, id, url string) (string, error)
	SaveBatch(ctx context.Context, urls []URL) ([]string, error)
	Ping(ctx context.Context) error
}
