package repository

import (
	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/jackc/pgx/v5/pgxpool"
)

func NewRepository(path string, conn *pgxpool.Pool) (model.URLRepository, error) {
	if conn != nil {
		return NewURLDbRepository(conn), nil
	}
	if path != "" {
		return NewURLFileRepository(path)
	}
	return NewURLMemoryRepository(make(map[string]string)), nil
}
