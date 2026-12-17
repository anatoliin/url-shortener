package main

import (
	"crypto/rand"
	"net/http"
	"os"

	"github.com/anatoliin/url-shortener/internal/config"
	"github.com/anatoliin/url-shortener/internal/config/db"
	"github.com/anatoliin/url-shortener/internal/repository"
	"github.com/anatoliin/url-shortener/internal/router"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
)

func main() {
	logger := zerolog.New(os.Stderr).With().Timestamp().Logger()
	options := config.InitOptions(logger)

	var conn *pgxpool.Pool
	if options.DatabaseDSN != "" {
		var err error
		conn, err = db.NewDBConnection(options.DatabaseDSN)
		if err != nil {
			logger.Fatal().Msg("failed to initialize database")
		}
		defer conn.Close()
	}

	repo, err := repository.NewRepository(options.FileStoragePath, conn)
	if err != nil {
		logger.Fatal().Err(err).Msg("unable to create repository")
	}

	jwtSecret := []byte(options.JWTSecret)
	if len(jwtSecret) == 0 {
		jwtSecret = make([]byte, 32)
		if _, err := rand.Read(jwtSecret); err != nil {
			logger.Fatal().Err(err).Msg("unable to generate JWT secret")
		}
	}

	r, err := router.NewRouter(options.RedirectPrefix.URL(), repo, logger, jwtSecret)
	if err != nil {
		logger.Fatal().Err(err).Msg("unable to create router")
	}

	err = http.ListenAndServe(options.RunAddress, r)
	if err != nil {
		logger.Fatal().Err(err).Msg("unable to start server")
	}
}
