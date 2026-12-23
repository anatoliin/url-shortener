package main

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/anatoliin/url-shortener/internal/config"
	"github.com/anatoliin/url-shortener/internal/config/db"
	"github.com/anatoliin/url-shortener/internal/handler"
	"github.com/anatoliin/url-shortener/internal/repository"
	"github.com/anatoliin/url-shortener/internal/router"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog"
)

func main() {
	logger := zerolog.New(os.Stderr).With().Timestamp().Logger()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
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

	deleteConfig := handler.DeleteUserURLsConfig{
		BatchSize:        options.DeleteBatchSize,
		BatchInterval:    options.DeleteBatchInterval,
		BatchTimeout:     options.DeleteBatchTimeout,
		QueueSize:        options.DeleteRequestQueueSize,
		RetryInitialWait: options.DeleteRetryInitialWait,
		RetryMaxWait:     options.DeleteRetryMaxWait,
	}
	r, err := router.NewRouter(ctx, options.RedirectPrefix.URL(), repo, logger, jwtSecret, deleteConfig)
	if err != nil {
		logger.Fatal().Err(err).Msg("unable to create router")
	}

	server := &http.Server{Addr: options.RunAddress, Handler: r}
	shutdownDone := make(chan struct{})
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error().Err(err).Msg("unable to shut down server")
		}
		close(shutdownDone)
	}()

	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Fatal().Err(err).Msg("unable to start server")
	}
	if ctx.Err() != nil {
		<-shutdownDone
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := r.Stop(shutdownCtx); err != nil {
			logger.Error().Err(err).Msg("unable to stop delete URL worker")
		}
	}
}
