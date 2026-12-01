package repository

import (
	"errors"

	"github.com/anatoliin/url-shortener/internal/model"
)

var (
	ErrNotFound  = errors.New("url not found")
	ErrCollision = model.ErrCollision
)
