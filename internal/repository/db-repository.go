package repository

import (
	"context"
	"errors"

	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type URLDbRepository struct {
	connection dbConnection
}

const (
	selectURLStatement      = "SELECT url FROM urls WHERE short_url = $1"
	selectShortURLStatement = "SELECT short_url FROM urls WHERE url = $1"
	selectUserURLsStatement = "SELECT short_url, url FROM urls WHERE user_id = $1"
	insertURLStatement      = "INSERT INTO urls (user_id, short_url, url) VALUES ($1, $2, $3)"
)

type dbConnection interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	SendBatch(ctx context.Context, batch *pgx.Batch) pgx.BatchResults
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

func (h *URLDbRepository) FindByUserID(ctx context.Context, userID string) ([]model.URL, error) {
	rows, err := h.connection.Query(ctx, selectUserURLsStatement, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	urls := make([]model.URL, 0)
	for rows.Next() {
		var item model.URL
		item.UserID = userID
		if err := rows.Scan(&item.ShortURL, &item.OriginalURL); err != nil {
			return nil, err
		}
		urls = append(urls, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return urls, nil
}

func (h *URLDbRepository) Save(ctx context.Context, userID, id, url string) error {
	_, err := h.connection.Exec(ctx, insertURLStatement, userID, id, url)
	return mapSaveError(err)
}

func mapSaveError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
		if pgErr.ConstraintName == "urls_url_unique" {
			return model.ErrURLAlreadyExists
		}
		return model.ErrCollision
	}
	return err
}

func (h *URLDbRepository) SaveBatch(ctx context.Context, urls []model.URL) error {
	if len(urls) == 0 {
		return nil
	}

	var batch pgx.Batch
	for _, item := range urls {
		batch.Queue(insertURLStatement, item.UserID, item.ShortURL, item.OriginalURL)
	}

	results := h.connection.SendBatch(ctx, &batch)
	for range urls {
		if _, err := results.Exec(); err != nil {
			closeErr := results.Close()
			return errors.Join(mapSaveError(err), closeErr)
		}
	}
	if err := results.Close(); err != nil {
		return mapSaveError(err)
	}

	return nil
}
