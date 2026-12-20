package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

type mockDBConnection struct {
	row          pgx.Row
	rowErr       error
	execErr      error
	execSQL      string
	execArgs     []any
	rows         pgx.Rows
	queryErr     error
	querySQL     string
	queryArgs    []any
	closeErr     error
	batchCalls   int
	batchSize    int
	batch        *pgx.Batch
	batchResults *mockBatchResults
}

func (m *mockDBConnection) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	m.querySQL = sql
	m.queryArgs = args
	return m.row
}

func (m *mockDBConnection) Query(_ context.Context, sql string, args ...any) (pgx.Rows, error) {
	m.querySQL = sql
	m.queryArgs = args
	return m.rows, m.queryErr
}

func (m *mockDBConnection) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	m.execSQL = sql
	m.execArgs = args
	return pgconn.CommandTag{}, m.execErr
}

func (m *mockDBConnection) SendBatch(_ context.Context, batch *pgx.Batch) pgx.BatchResults {
	m.batchCalls++
	m.batchSize = len(batch.QueuedQueries)
	m.batch = batch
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
	value   string
	deleted bool
	err     error
}

type mockDBRows struct {
	pgx.Rows
	values [][]string
	index  int
	err    error
	closed bool
}

func (r *mockDBRows) Next() bool {
	if r.index >= len(r.values) {
		return false
	}
	r.index++
	return true
}

func (r *mockDBRows) Scan(dest ...any) error {
	values := r.values[r.index-1]
	if len(dest) != len(values) {
		return errors.New("unexpected scan arguments")
	}
	for i, value := range values {
		target, ok := dest[i].(*string)
		if !ok {
			return errors.New("unexpected scan target")
		}
		*target = value
	}
	return nil
}

func (r *mockDBRows) Err() error {
	return r.err
}

func (r *mockDBRows) Close() {
	r.closed = true
}

func (r mockRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) == 1 {
		if url, ok := dest[0].(*string); ok {
			*url = r.value
		}
	} else if len(dest) == 2 {
		if url, ok := dest[0].(*string); ok {
			*url = r.value
		}
		if deleted, ok := dest[1].(*bool); ok {
			*deleted = r.deleted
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
			name:    "deleted URL",
			row:     mockRow{value: "https://example.com", deleted: true},
			wantErr: model.ErrURLDeleted,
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
			conn := &mockDBConnection{row: tt.row}
			repo := NewURLDbRepository(conn)

			got, err := repo.FindByID(context.Background(), "abc123")

			require.Equal(t, selectURLStatement, conn.querySQL)
			require.Equal(t, []any{"abc123"}, conn.queryArgs)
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
	conn := &mockDBConnection{
		row: mockRow{value: "short-code"},
	}
	repo := NewURLDbRepository(conn)

	got, err := repo.FindShortURLByOriginalURL(context.Background(), "https://example.com")

	require.NoError(t, err)
	require.Equal(t, "short-code", got)
	require.Equal(t, selectShortURLStatement, conn.querySQL)
	require.Equal(t, []any{"https://example.com"}, conn.queryArgs)
}

func TestURLDbRepository_FindByUserID(t *testing.T) {
	rows := &mockDBRows{values: [][]string{
		{"first", "https://example.com/first"},
		{"second", "https://example.com/second"},
	}}
	conn := &mockDBConnection{rows: rows}
	repo := NewURLDbRepository(conn)

	urls, err := repo.FindByUserID(context.Background(), "user-123")

	require.NoError(t, err)
	require.Equal(t, selectUserURLsStatement, conn.querySQL)
	require.Equal(t, []any{"user-123"}, conn.queryArgs)
	require.Equal(t, []model.URL{
		{UserID: "user-123", ShortURL: "first", OriginalURL: "https://example.com/first"},
		{UserID: "user-123", ShortURL: "second", OriginalURL: "https://example.com/second"},
	}, urls)
	require.True(t, rows.closed)
}

func TestURLDbRepository_FindByUserIDReturnsQueryError(t *testing.T) {
	queryErr := errors.New("database unavailable")
	repo := NewURLDbRepository(&mockDBConnection{queryErr: queryErr})

	urls, err := repo.FindByUserID(context.Background(), "user-123")

	require.ErrorIs(t, err, queryErr)
	require.Nil(t, urls)
}

func TestURLDbRepository_DeleteUserURLs(t *testing.T) {
	urls := []model.URLDeletion{
		{UserID: "user-123", ShortURL: "first"},
		{UserID: "user-456", ShortURL: "second"},
		{UserID: "user-123", ShortURL: "third"},
	}

	t.Run("queues one statement per user in one batch", func(t *testing.T) {
		conn := &mockDBConnection{}
		repo := NewURLDbRepository(conn)

		err := repo.DeleteUserURLs(context.Background(), urls)

		require.NoError(t, err)
		require.Equal(t, 1, conn.batchCalls)
		require.Equal(t, 2, conn.batchSize)
		require.Equal(t, 2, conn.batchResults.execCalls)
		require.True(t, conn.batchResults.closed)
		require.Equal(t, deleteUserURLStatement, conn.batch.QueuedQueries[0].SQL)
		require.Equal(t, []any{"user-123", []string{"first", "third"}}, conn.batch.QueuedQueries[0].Arguments)
		require.Equal(t, deleteUserURLStatement, conn.batch.QueuedQueries[1].SQL)
		require.Equal(t, []any{"user-456", []string{"second"}}, conn.batch.QueuedQueries[1].Arguments)
	})

	t.Run("returns batch execution failure", func(t *testing.T) {
		execErr := errors.New("delete failed")
		conn := &mockDBConnection{execErr: execErr}
		repo := NewURLDbRepository(conn)

		err := repo.DeleteUserURLs(context.Background(), urls)

		require.ErrorIs(t, err, execErr)
		require.Equal(t, 1, conn.batchResults.execCalls)
		require.True(t, conn.batchResults.closed)
	})

	t.Run("does not send an empty batch", func(t *testing.T) {
		conn := &mockDBConnection{}
		repo := NewURLDbRepository(conn)

		err := repo.DeleteUserURLs(context.Background(), nil)

		require.NoError(t, err)
		require.Zero(t, conn.batchCalls)
	})
}

func TestURLDbRepository_Save(t *testing.T) {
	tests := []struct {
		name    string
		row     mockRow
		wantErr error
	}{
		{
			name: "saves URL",
			row:  mockRow{value: "abc123"},
		},
		{
			name: "duplicate short URL",
			row: mockRow{err: &pgconn.PgError{
				Code:           pgerrcode.UniqueViolation,
				ConstraintName: "urls_short_url_unique",
			}},
			wantErr: model.ErrCollision,
		},
		{
			name:    "duplicate active original URL",
			row:     mockRow{err: pgx.ErrNoRows},
			wantErr: model.ErrURLAlreadyExists,
		},
		{
			name: "duplicate original URL constraint violation",
			row: mockRow{err: &pgconn.PgError{
				Code:           pgerrcode.UniqueViolation,
				ConstraintName: "urls_url_unique",
			}},
			wantErr: model.ErrURLAlreadyExists,
		},
		{
			name:    "database error",
			row:     mockRow{err: errors.New("database unavailable")},
			wantErr: errors.New("database unavailable"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &mockDBConnection{row: tt.row}
			repo := NewURLDbRepository(conn)

			shortURL, err := repo.Save(context.Background(), "user-123", "abc123", "https://example.com")

			if tt.wantErr != nil {
				require.EqualError(t, err, tt.wantErr.Error())
				require.Empty(t, shortURL)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "abc123", shortURL)
			require.Equal(t, insertURLStatement, conn.querySQL)
			require.Equal(t, []any{"user-123", "abc123", "https://example.com"}, conn.queryArgs)
		})
	}
}

func TestURLDbRepository_SaveBatch(t *testing.T) {
	urls := []model.URL{
		{UserID: "user-123", ShortURL: "first", OriginalURL: "https://example.com/first"},
		{UserID: "user-456", ShortURL: "second", OriginalURL: "https://example.com/second"},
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
		for i, query := range conn.batch.QueuedQueries {
			require.Equal(t, insertURLStatement, query.SQL)
			require.Equal(t, []any{urls[i].UserID, urls[i].ShortURL, urls[i].OriginalURL}, query.Arguments)
		}
	})

	t.Run("returns batch execution failure", func(t *testing.T) {
		execErr := &pgconn.PgError{Code: pgerrcode.UniqueViolation}
		conn := &mockDBConnection{execErr: execErr}
		repo := NewURLDbRepository(conn)

		err := repo.SaveBatch(context.Background(), urls)

		require.ErrorIs(t, err, model.ErrCollision)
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
