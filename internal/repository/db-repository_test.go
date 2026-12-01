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
	row        pgx.Row
	rowErr     error
	execErr    error
	tx         pgx.Tx
	beginErr   error
	beginCalls int
}

func (m *mockDBConnection) QueryRow(context.Context, string, ...any) pgx.Row {
	return m.row
}

func (m *mockDBConnection) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, m.execErr
}

func (m *mockDBConnection) Begin(context.Context) (pgx.Tx, error) {
	m.beginCalls++
	if m.beginErr != nil {
		return nil, m.beginErr
	}
	return m.tx, nil
}

func (m *mockDBConnection) Ping(context.Context) error {
	return nil
}

type mockDBTransaction struct {
	pgx.Tx
	prepareErr   error
	execErr      error
	commitErr    error
	rollbackErr  error
	prepareCalls int
	execCalls    int
	preparedName string
	preparedSQL  string
	execSQL      []string
	committed    bool
	rolledBack   bool
}

func (m *mockDBTransaction) Prepare(_ context.Context, name, sql string) (*pgconn.StatementDescription, error) {
	m.prepareCalls++
	m.preparedName = name
	m.preparedSQL = sql
	if m.prepareErr != nil {
		return nil, m.prepareErr
	}
	return &pgconn.StatementDescription{Name: name, SQL: sql}, nil
}

func (m *mockDBTransaction) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	m.execCalls++
	m.execSQL = append(m.execSQL, sql)
	return pgconn.CommandTag{}, m.execErr
}

func (m *mockDBTransaction) Commit(context.Context) error {
	m.committed = true
	return m.commitErr
}

func (m *mockDBTransaction) Rollback(context.Context) error {
	m.rolledBack = true
	return m.rollbackErr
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

	t.Run("commits all rows in one transaction", func(t *testing.T) {
		tx := &mockDBTransaction{}
		conn := &mockDBConnection{tx: tx}
		repo := NewURLDbRepository(conn)

		err := repo.SaveBatch(context.Background(), urls)

		require.NoError(t, err)
		require.Equal(t, 1, conn.beginCalls)
		require.Equal(t, 1, tx.prepareCalls)
		require.Equal(t, insertURLStatementName, tx.preparedName)
		require.Equal(t, insertURLStatement, tx.preparedSQL)
		require.Equal(t, len(urls), tx.execCalls)
		require.Equal(t, []string{insertURLStatementName, insertURLStatementName}, tx.execSQL)
		require.True(t, tx.committed)
		require.False(t, tx.rolledBack)
	})

	t.Run("rolls back after prepare failure", func(t *testing.T) {
		prepareErr := errors.New("prepare failed")
		tx := &mockDBTransaction{prepareErr: prepareErr}
		repo := NewURLDbRepository(&mockDBConnection{tx: tx})

		err := repo.SaveBatch(context.Background(), urls)

		require.ErrorIs(t, err, prepareErr)
		require.Equal(t, 1, tx.prepareCalls)
		require.Zero(t, tx.execCalls)
		require.False(t, tx.committed)
		require.True(t, tx.rolledBack)
	})

	t.Run("rolls back after insert failure", func(t *testing.T) {
		tx := &mockDBTransaction{
			execErr: &pgconn.PgError{Code: "23505"},
		}
		conn := &mockDBConnection{tx: tx}
		repo := NewURLDbRepository(conn)

		err := repo.SaveBatch(context.Background(), urls)

		require.ErrorIs(t, err, ErrCollision)
		require.Equal(t, 1, tx.execCalls)
		require.False(t, tx.committed)
		require.True(t, tx.rolledBack)
	})

	t.Run("returns begin error", func(t *testing.T) {
		beginErr := errors.New("begin failed")
		repo := NewURLDbRepository(&mockDBConnection{beginErr: beginErr})

		err := repo.SaveBatch(context.Background(), urls)

		require.ErrorIs(t, err, beginErr)
	})

	t.Run("rolls back after commit failure", func(t *testing.T) {
		commitErr := errors.New("commit failed")
		tx := &mockDBTransaction{commitErr: commitErr}
		repo := NewURLDbRepository(&mockDBConnection{tx: tx})

		err := repo.SaveBatch(context.Background(), urls)

		require.ErrorIs(t, err, commitErr)
		require.True(t, tx.committed)
		require.False(t, tx.rolledBack)
	})
}
