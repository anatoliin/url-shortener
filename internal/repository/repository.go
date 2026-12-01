package repository

import (
	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/jackc/pgx/v5"
)

func NewRepository(path string, conn *pgx.Conn) (model.URLRepository, error) {
	if conn != nil {
		return NewURLDbRepository(conn), nil
	}
	if path != "" {
		return NewURLFileRepository(path)
	}
	return NewURLMemoryRepository(make(map[string]string)), nil
}
