package repository

import (
	"context"
	"errors"

	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type URLDbRepository struct {
	connection dbConnection
}

const (
	selectURLStatement      = "SELECT url FROM urls WHERE id = $1"
	selectShortURLStatement = "SELECT id FROM urls WHERE url = $1"
	insertURLStatementName  = "insert_url"
	insertURLStatement      = "INSERT INTO urls (id, url) VALUES ($1, $2)"
)

type dbConnection interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Begin(ctx context.Context) (pgx.Tx, error)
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
	err := h.connection.QueryRow(ctx, selectURLStatement, id).Scan(&url)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	} else if err != nil {
		return "", err
	}
	return url, nil
}

func (h *URLDbRepository) FindShortURLByOriginalURL(ctx context.Context, originalURL string) (string, error) {
	var shortURL string
	err := h.connection.QueryRow(ctx, selectShortURLStatement, originalURL).Scan(&shortURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return shortURL, nil
}

func (h *URLDbRepository) Save(ctx context.Context, id, url string) error {
	_, err := h.connection.Exec(ctx, insertURLStatement, id, url)
	return mapSaveError(err)
}

func mapSaveError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if pgErr.ConstraintName == "urls_url_unique" {
			return model.ErrURLAlreadyExists
		}
		return ErrCollision
	}
	return err
}

func (h *URLDbRepository) SaveBatch(ctx context.Context, urls []model.URL) error {
	if len(urls) == 0 {
		return nil
	}

	tx, err := h.connection.Begin(ctx)
	if err != nil {
		return err
	}

	if _, err := tx.Prepare(ctx, insertURLStatementName, insertURLStatement); err != nil {
		rollbackErr := tx.Rollback(ctx)
		return errors.Join(err, rollbackErr)
	}

	for _, item := range urls {
		_, err := tx.Exec(ctx, insertURLStatementName, item.ShortURL, item.OriginalURL)
		if err != nil {
			rollbackErr := tx.Rollback(ctx)
			return errors.Join(mapSaveError(err), rollbackErr)
		}
	}

	return tx.Commit(ctx)
}
