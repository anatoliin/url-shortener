package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

type mockDBConnection struct {
	row          pgx.Row
	rowErr       error
	execErr      error
	closeErr     error
	batchCalls   int
	batchSize    int
	batchResults *mockBatchResults
}

func (m *mockDBConnection) QueryRow(context.Context, string, ...any) pgx.Row {
	return m.row
}

func (m *mockDBConnection) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, m.execErr
}

func (m *mockDBConnection) SendBatch(_ context.Context, batch *pgx.Batch) pgx.BatchResults {
	m.batchCalls++
	m.batchSize = len(batch.QueuedQueries)
	m.batchResults = &mockBatchResults{execErr: m.execErr, closeErr: m.closeErr}
	return m.batchResults
}

func (m *mockDBConnection) Ping(context.Context) error {
	return nil
}

type mockBatchResults struct {
	execErr   error
	closeErr  error
	execCalls int
	closed    bool
}

func (m *mockBatchResults) Exec() (pgconn.CommandTag, error) {
	m.execCalls++
	return pgconn.CommandTag{}, m.execErr
}

func (m *mockBatchResults) Query() (pgx.Rows, error) {
	panic("unexpected Query call")
}

func (m *mockBatchResults) QueryRow() pgx.Row {
	panic("unexpected QueryRow call")
}

func (m *mockBatchResults) Close() error {
	m.closed = true
	return m.closeErr
}

func (m *mockBatchResults) Tx() pgx.Tx {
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

func TestURLDbRepository_FindShortURLByOriginalURL(t *testing.T) {
	repo := NewURLDbRepository(&mockDBConnection{
		row: mockRow{value: "short-code"},
	})

	got, err := repo.FindShortURLByOriginalURL(context.Background(), "https://example.com")

	require.NoError(t, err)
	require.Equal(t, "short-code", got)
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
			name: "duplicate original URL",
			execErr: &pgconn.PgError{
				Code:           "23505",
				ConstraintName: "urls_url_unique",
			},
			wantErr: model.ErrURLAlreadyExists,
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

func TestURLDbRepository_SaveBatch(t *testing.T) {
	urls := []model.URL{
		{ShortURL: "first", OriginalURL: "https://example.com/first"},
		{ShortURL: "second", OriginalURL: "https://example.com/second"},
	}

	t.Run("sends all rows in one batch", func(t *testing.T) {
		conn := &mockDBConnection{}
		repo := NewURLDbRepository(conn)

		err := repo.SaveBatch(context.Background(), urls)

		require.NoError(t, err)
		require.Equal(t, 1, conn.batchCalls)
		require.Equal(t, len(urls), conn.batchSize)
		require.Equal(t, len(urls), conn.batchResults.execCalls)
		require.True(t, conn.batchResults.closed)
	})

	t.Run("returns batch execution failure", func(t *testing.T) {
		execErr := &pgconn.PgError{Code: "23505"}
		conn := &mockDBConnection{execErr: execErr}
		repo := NewURLDbRepository(conn)

		err := repo.SaveBatch(context.Background(), urls)

		require.ErrorIs(t, err, ErrCollision)
		require.Equal(t, 1, conn.batchCalls)
		require.Equal(t, 1, conn.batchResults.execCalls)
		require.True(t, conn.batchResults.closed)
	})

	t.Run("returns batch close failure", func(t *testing.T) {
		closeErr := errors.New("batch close failed")
		conn := &mockDBConnection{closeErr: closeErr}
		repo := NewURLDbRepository(conn)

		err := repo.SaveBatch(context.Background(), urls)

		require.ErrorIs(t, err, closeErr)
		require.True(t, conn.batchResults.closed)
	})
}
