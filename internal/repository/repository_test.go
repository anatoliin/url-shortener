package repository

import (
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestNewRepository(t *testing.T) {
	tests := []struct {
		name        string
		path        func(t *testing.T) string
		connection  *pgxpool.Pool
		wantType    any
		wantErr     bool
		wantNilRepo bool
	}{
		{
			name:       "database repository",
			connection: &pgxpool.Pool{},
			wantType:   &URLDbRepository{},
		},
		{
			name: "file repository",
			path: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "urls.json")
			},
			wantType: &URLFileRepository{},
		},
		{
			name:     "memory repository",
			wantType: &URLMemoryRepository{},
		},
		{
			name: "file repository error",
			path: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "missing", "urls.json")
			},
			wantErr:     true,
			wantNilRepo: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := ""
			if tt.path != nil {
				path = tt.path(t)
			}

			repo, err := NewRepository(path, tt.connection)

			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			if tt.wantNilRepo {
				require.Nil(t, repo)
				return
			}
			require.IsType(t, tt.wantType, repo)
		})
	}
}
