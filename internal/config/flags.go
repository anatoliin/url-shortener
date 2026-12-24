package config

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/rs/zerolog"
)

const defaultBaseURL = "http://localhost:8080"

type baseURL url.URL

func (b *baseURL) String() string {
	return (*url.URL)(b).String()
}

func (b *baseURL) Set(flagValue string) error {
	u, err := url.Parse(flagValue)
	if err != nil {
		return err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid base URL: %q", flagValue)
	}
	*b = baseURL(*u)
	return nil
}

func (b *baseURL) UnmarshalText(text []byte) error {
	return b.Set(string(text))
}

func (b *baseURL) URL() *url.URL {
	return (*url.URL)(b)
}

type Options struct {
	RunAddress             string        `env:"SERVER_ADDRESS"`
	FileStoragePath        string        `env:"FILE_STORAGE_PATH"`
	RedirectPrefix         baseURL       `env:"BASE_URL"`
	DatabaseDSN            string        `env:"DATABASE_DSN"`
	JWTSecret              string        `env:"JWT_SECRET"`
	DeleteBatchSize        int           `env:"DELETE_BATCH_SIZE" envDefault:"1000"`
	DeleteBatchInterval    time.Duration `env:"DELETE_BATCH_INTERVAL" envDefault:"100ms"`
	DeleteBatchTimeout     time.Duration `env:"DELETE_BATCH_TIMEOUT" envDefault:"10s"`
	DeleteRequestQueueSize int           `env:"DELETE_REQUEST_QUEUE_SIZE" envDefault:"128"`
	DeleteRetryInitialWait time.Duration `env:"DELETE_RETRY_INITIAL_WAIT" envDefault:"100ms"`
	DeleteRetryMaxWait     time.Duration `env:"DELETE_RETRY_MAX_WAIT" envDefault:"5s"`
}

func InitOptions(logger zerolog.Logger) Options {
	options := new(Options)
	flag.StringVar(&options.RunAddress, "a", ":8080", "address and port to run server")
	flag.StringVar(&options.FileStoragePath, "f", "", "file storage path")
	flag.StringVar(&options.DatabaseDSN, "d", "", "database to connect to")

	if err := options.RedirectPrefix.Set(defaultBaseURL); err != nil {
		logger.Fatal().Err(err).Msg("failed to set redirect prefix")
	}

	flag.Var(&options.RedirectPrefix, "b", "base address for short URLs")
	if err := flag.CommandLine.Parse(os.Args[1:]); err != nil {
		logger.Fatal().Err(err).Msg("failed to parse flags")
	}

	if err := env.Parse(options); err != nil {
		logger.Fatal().Err(err).Msg("failed to parse environment variables")
	}
	if err := options.Validate(); err != nil {
		logger.Fatal().Err(err).Msg("invalid configuration")
	}

	return *options
}

func (options Options) Validate() error {
	if options.DeleteBatchSize <= 0 {
		return fmt.Errorf("DELETE_BATCH_SIZE must be greater than zero")
	}
	if options.DeleteBatchInterval <= 0 {
		return fmt.Errorf("DELETE_BATCH_INTERVAL must be greater than zero")
	}
	if options.DeleteBatchTimeout <= 0 {
		return fmt.Errorf("DELETE_BATCH_TIMEOUT must be greater than zero")
	}
	if options.DeleteRequestQueueSize <= 0 {
		return fmt.Errorf("DELETE_REQUEST_QUEUE_SIZE must be greater than zero")
	}
	if options.DeleteRetryInitialWait <= 0 {
		return fmt.Errorf("DELETE_RETRY_INITIAL_WAIT must be greater than zero")
	}
	if options.DeleteRetryMaxWait < options.DeleteRetryInitialWait {
		return fmt.Errorf("DELETE_RETRY_MAX_WAIT must be greater than or equal to DELETE_RETRY_INITIAL_WAIT")
	}
	return nil
}
