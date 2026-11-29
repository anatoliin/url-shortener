package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

type mockDBConnection struct {
	row     pgx.Row
	rowErr  error
	execErr error
}

func (m *mockDBConnection) QueryRow(context.Context, string, ...any) pgx.Row {
	return m.row
}

func (m *mockDBConnection) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, m.execErr
}

func (m *mockDBConnection) Ping(context.Context) error {
	return nil
}

type mockRow struct {
	value string
	err   error
}

func (r mockRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) == 1 {
		if url, ok := dest[0].(*string); ok {
			*url = r.value
		}
	}
	return nil
}

func TestURLDbRepository_FindByID(t *testing.T) {
	tests := []struct {
		name    string
		row     pgx.Row
		wantURL string
		wantErr error
	}{
		{
			name:    "finds URL",
			row:     mockRow{value: "https://example.com"},
			wantURL: "https://example.com",
		},
		{
			name:    "missing URL",
			row:     mockRow{err: pgx.ErrNoRows},
			wantErr: ErrNotFound,
		},
		{
			name:    "database error",
			row:     mockRow{err: errors.New("database unavailable")},
			wantErr: errors.New("database unavailable"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := NewURLDbRepository(&mockDBConnection{row: tt.row})

			got, err := repo.FindByID(context.Background(), "abc123")

			if tt.wantErr != nil {
				require.EqualError(t, err, tt.wantErr.Error())
				require.Empty(t, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantURL, got)
		})
	}
}

func TestURLDbRepository_Save(t *testing.T) {
	tests := []struct {
		name    string
		execErr error
		wantErr error
	}{
		{
			name: "saves URL",
		},
		{
			name: "duplicate ID",
			execErr: &pgconn.PgError{
				Code: "23505",
			},
			wantErr: ErrCollision,
		},
		{
			name:    "database error",
			execErr: errors.New("database unavailable"),
			wantErr: errors.New("database unavailable"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := NewURLDbRepository(&mockDBConnection{execErr: tt.execErr})

			err := repo.Save(context.Background(), "abc123", "https://example.com")

			if tt.wantErr != nil {
				require.EqualError(t, err, tt.wantErr.Error())
				return
			}
			require.NoError(t, err)
		})
	}
}
