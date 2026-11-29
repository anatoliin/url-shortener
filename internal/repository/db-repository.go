package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type URLDbRepository struct {
	connection dbConnection
}

type dbConnection interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Ping(ctx context.Context) error
}

func (h *URLDbRepository) Ping(ctx context.Context) error {
	return h.connection.Ping(ctx)
}

func NewURLDbRepository(connection dbConnection) *URLDbRepository {
	return &URLDbRepository{connection: connection}
}

func (h *URLDbRepository) FindByID(ctx context.Context, id string) (string, error) {
	var url string
	err := h.connection.QueryRow(ctx, "SELECT url FROM urls WHERE id = $1", id).Scan(&url)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	} else if err != nil {
		return "", err
	}
	return url, nil
}

func (h *URLDbRepository) Save(ctx context.Context, id, url string) error {
	_, err := h.connection.Exec(ctx, "INSERT INTO urls (id, url) VALUES ($1, $2)", id, url)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrCollision
	}
	return err
}
