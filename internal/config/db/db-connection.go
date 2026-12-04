package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func NewDBConnection(dbDSN string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(context.Background(), dbDSN)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		return nil, err
	}
	if err := Migrate(dbDSN); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}
