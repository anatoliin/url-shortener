package router

import (
	"context"
	"net/http"
	"net/url"

	"github.com/anatoliin/url-shortener/internal/auth"
	"github.com/anatoliin/url-shortener/internal/handler"
	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/anatoliin/url-shortener/internal/service"
	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
)

func NewRouter(ctx context.Context, redirectURL *url.URL, repo model.URLRepository, logger zerolog.Logger, jwtSecret []byte, deleteConfig handler.DeleteUserURLsConfig) (http.Handler, error) {
	urlService := service.NewURLService(repo)
	jwtMiddleware, err := auth.NewJWTMiddleware(jwtSecret)
	if err != nil {
		return nil, err
	}
	r := chi.NewRouter()
	r.Use(LoggingMiddleware(logger), GzipMiddleware, jwtMiddleware.Handler)
	r.Method(http.MethodPost, "/", handler.NewURLPostHandler(urlService, redirectURL, logger))
	r.Method(http.MethodPost, "/api/shorten", handler.NewURLShortenHandler(urlService, redirectURL, logger))
	r.Method(http.MethodPost, "/api/shorten/batch", handler.NewURLShortenBatchHandler(urlService, redirectURL, logger))
	r.Method(http.MethodGet, "/api/user/urls", handler.NewUserURLsHandler(urlService, redirectURL, logger))
	r.Method(http.MethodDelete, "/api/user/urls", handler.NewDeleteUserURLsHandler(ctx, urlService, logger, deleteConfig))
	r.Method(http.MethodGet, "/{id}", handler.NewURLGetHandler(urlService))
	r.Method(http.MethodGet, "/ping", handler.NewPingHandler(repo, logger))
	return r, nil
}
