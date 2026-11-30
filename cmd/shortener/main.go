package main

import (
	"context"
	"net/http"
	"os"

	"github.com/anatoliin/url-shortener/internal/config"
	"github.com/anatoliin/url-shortener/internal/config/db"
	"github.com/anatoliin/url-shortener/internal/repository"
	"github.com/anatoliin/url-shortener/internal/router"
	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog"
)

func main() {
	logger := zerolog.New(os.Stderr).With().Timestamp().Logger()
	options := config.InitOptions(logger)

	var conn *pgx.Conn
	if options.DatabaseDSN != "" {
		var err error
		conn, err = db.NewDBConnection(options.DatabaseDSN)
		if err != nil {
			logger.Fatal().Err(err).Msg("failed to connect to database")
		}
		defer conn.Close(context.Background())
		if err := db.Migrate(options.DatabaseDSN); err != nil {
			logger.Fatal().Err(err).Msg("failed to apply database migrations")
		}
	}

	repo, err := repository.NewRepository(options.FileStoragePath, conn)
	if err != nil {
		logger.Fatal().Err(err).Msg("unable to create repository")
	}

	r, err := router.NewRouter(options.RedirectPrefix.URL(), repo, logger)
	if err != nil {
		logger.Fatal().Err(err).Msg("unable to create router")
	}

	err = http.ListenAndServe(options.RunAddress, r)
	if err != nil {
		logger.Fatal().Err(err).Msg("unable to start server")
	}
}
