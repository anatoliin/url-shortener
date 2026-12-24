package config

import (
	"flag"
	"os"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBaseURL_Set(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    string
		wantErr bool
	}{
		{
			name:  "https with path",
			value: "https://example.com/short",
			want:  "https://example.com/short",
		},
		{
			name:  "http",
			value: "http://localhost:8080",
			want:  "http://localhost:8080",
		},
		{
			name:    "empty",
			value:   "",
			wantErr: true,
		},
		{
			name:    "no scheme",
			value:   "localhost:8080",
			wantErr: true,
		},
		{
			name:    "ftp scheme",
			value:   "ftp://example.com",
			wantErr: true,
		},
		{
			name:    "scheme only",
			value:   "http://",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b baseURL
			err := b.Set(tt.value)
			if tt.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, b.String())
			assert.Equal(t, tt.want, b.URL().String())
		})
	}
}

func TestBaseURL_DefaultConstant(t *testing.T) {
	var b baseURL
	require.NoError(t, b.Set(defaultBaseURL))
	assert.Equal(t, defaultBaseURL, b.String())
}

func TestInitOptions(t *testing.T) {
	tests := []struct {
		name                string
		args                []string
		serverAddr          string
		fileStoragePath     string
		baseURL             string
		databaseDSN         string
		wantAddress         string
		wantFileStoragePath string
		wantBaseURL         string
		wantDatabaseDSN     string
	}{
		{
			name:                "defaults",
			wantAddress:         ":8080",
			wantFileStoragePath: "",
			wantBaseURL:         defaultBaseURL,
			wantDatabaseDSN:     "",
		},
		{
			name:                "command line flags",
			args:                []string{"-a", ":9090", "-f", "urls.json", "-b", "https://example.com/short", "-d", "postgres://flag-db"},
			wantAddress:         ":9090",
			wantFileStoragePath: "urls.json",
			wantBaseURL:         "https://example.com/short",
			wantDatabaseDSN:     "postgres://flag-db",
		},
		{
			name:                "environment variables",
			serverAddr:          ":7070",
			fileStoragePath:     "env-urls.json",
			baseURL:             "https://env.example.com",
			databaseDSN:         "postgres://env-db",
			wantAddress:         ":7070",
			wantFileStoragePath: "env-urls.json",
			wantBaseURL:         "https://env.example.com",
			wantDatabaseDSN:     "postgres://env-db",
		},
		{
			name:                "server address environment variable only",
			serverAddr:          ":7070",
			wantAddress:         ":7070",
			wantFileStoragePath: "",
			wantBaseURL:         defaultBaseURL,
			wantDatabaseDSN:     "",
		},
		{
			name:                "base URL environment variable only",
			baseURL:             "https://env.example.com",
			wantAddress:         ":8080",
			wantFileStoragePath: "",
			wantBaseURL:         "https://env.example.com",
			wantDatabaseDSN:     "",
		},
		{
			name:                "file storage path environment variable only",
			fileStoragePath:     "env-only.json",
			wantAddress:         ":8080",
			wantFileStoragePath: "env-only.json",
			wantBaseURL:         defaultBaseURL,
			wantDatabaseDSN:     "",
		},
		{
			name:                "database DSN environment variable only",
			databaseDSN:         "postgres://env-only-db",
			wantAddress:         ":8080",
			wantFileStoragePath: "",
			wantBaseURL:         defaultBaseURL,
			wantDatabaseDSN:     "postgres://env-only-db",
		},
		{
			name:                "environment variables override flags",
			args:                []string{"-a", ":9090", "-f", "flag-urls.json", "-b", "https://flag.example.com", "-d", "postgres://flag-db"},
			serverAddr:          ":7070",
			fileStoragePath:     "env-urls.json",
			baseURL:             "https://env.example.com",
			databaseDSN:         "postgres://env-db",
			wantAddress:         ":7070",
			wantFileStoragePath: "env-urls.json",
			wantBaseURL:         "https://env.example.com",
			wantDatabaseDSN:     "postgres://env-db",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oldCommandLine, oldArgs := flag.CommandLine, os.Args
			flag.CommandLine = flag.NewFlagSet("test", flag.ContinueOnError)
			os.Args = append([]string{"test"}, tt.args...)
			t.Cleanup(func() {
				flag.CommandLine = oldCommandLine
				os.Args = oldArgs
			})

			t.Setenv("SERVER_ADDRESS", tt.serverAddr)
			t.Setenv("FILE_STORAGE_PATH", tt.fileStoragePath)
			t.Setenv("BASE_URL", tt.baseURL)
			t.Setenv("DATABASE_DSN", tt.databaseDSN)
			t.Setenv("DELETE_BATCH_SIZE", "")
			t.Setenv("DELETE_BATCH_INTERVAL", "")
			t.Setenv("DELETE_BATCH_TIMEOUT", "")
			t.Setenv("DELETE_REQUEST_QUEUE_SIZE", "")
			t.Setenv("DELETE_RETRY_INITIAL_WAIT", "")
			t.Setenv("DELETE_RETRY_MAX_WAIT", "")

			got := InitOptions(zerolog.Nop())
			assert.Equal(t, tt.wantAddress, got.RunAddress)
			assert.Equal(t, tt.wantFileStoragePath, got.FileStoragePath)
			assert.Equal(t, tt.wantBaseURL, got.RedirectPrefix.String())
			assert.Equal(t, tt.wantDatabaseDSN, got.DatabaseDSN)
			assert.Equal(t, 1000, got.DeleteBatchSize)
			assert.Equal(t, 100*time.Millisecond, got.DeleteBatchInterval)
			assert.Equal(t, 10*time.Second, got.DeleteBatchTimeout)
			assert.Equal(t, 128, got.DeleteRequestQueueSize)
			assert.Equal(t, 100*time.Millisecond, got.DeleteRetryInitialWait)
			assert.Equal(t, 5*time.Second, got.DeleteRetryMaxWait)
		})
	}
}

func TestInitOptionsDeleteUserURLsConfigurationFromEnvironment(t *testing.T) {
	oldCommandLine, oldArgs := flag.CommandLine, os.Args
	flag.CommandLine = flag.NewFlagSet("test", flag.ContinueOnError)
	os.Args = []string{"test"}
	t.Cleanup(func() {
		flag.CommandLine = oldCommandLine
		os.Args = oldArgs
	})

	t.Setenv("SERVER_ADDRESS", "")
	t.Setenv("FILE_STORAGE_PATH", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("DELETE_BATCH_SIZE", "25")
	t.Setenv("DELETE_BATCH_INTERVAL", "250ms")
	t.Setenv("DELETE_BATCH_TIMEOUT", "15s")
	t.Setenv("DELETE_REQUEST_QUEUE_SIZE", "32")
	t.Setenv("DELETE_RETRY_INITIAL_WAIT", "50ms")
	t.Setenv("DELETE_RETRY_MAX_WAIT", "2s")

	got := InitOptions(zerolog.Nop())

	require.Equal(t, 25, got.DeleteBatchSize)
	require.Equal(t, 250*time.Millisecond, got.DeleteBatchInterval)
	require.Equal(t, 15*time.Second, got.DeleteBatchTimeout)
	require.Equal(t, 32, got.DeleteRequestQueueSize)
	require.Equal(t, 50*time.Millisecond, got.DeleteRetryInitialWait)
	require.Equal(t, 2*time.Second, got.DeleteRetryMaxWait)
}

func TestOptionsValidateDeleteUserURLsConfiguration(t *testing.T) {
	options := Options{
		DeleteBatchSize:        1,
		DeleteBatchInterval:    time.Millisecond,
		DeleteBatchTimeout:     time.Second,
		DeleteRequestQueueSize: 1,
		DeleteRetryInitialWait: time.Millisecond,
		DeleteRetryMaxWait:     time.Second,
	}
	require.NoError(t, options.Validate())

	tests := []struct {
		name   string
		change func(*Options)
	}{
		{name: "batch size", change: func(o *Options) { o.DeleteBatchSize = 0 }},
		{name: "batch interval", change: func(o *Options) { o.DeleteBatchInterval = 0 }},
		{name: "batch timeout", change: func(o *Options) { o.DeleteBatchTimeout = 0 }},
		{name: "queue size", change: func(o *Options) { o.DeleteRequestQueueSize = 0 }},
		{name: "retry initial wait", change: func(o *Options) { o.DeleteRetryInitialWait = 0 }},
		{name: "retry maximum wait", change: func(o *Options) { o.DeleteRetryMaxWait = time.Microsecond }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			invalid := options
			tt.change(&invalid)
			require.Error(t, invalid.Validate())
		})
	}
}
