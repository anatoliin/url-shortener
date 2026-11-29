package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func NewDBConnection(dbDSN string) (*pgx.Conn, error) {
	return pgx.Connect(context.Background(), dbDSN)
}
