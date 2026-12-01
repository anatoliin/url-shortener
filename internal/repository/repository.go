package repository

import (
	"github.com/anatoliin/url-shortener/internal/model"
)

func NewRepository(path string, conn dbConnection) (model.URLRepository, error) {
	if conn != nil {
		return NewURLDbRepository(conn), nil
	}
	if path != "" {
		return NewURLFileRepository(path)
	}
	return NewURLMemoryRepository(make(map[string]string)), nil
}
