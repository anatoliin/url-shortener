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

type Router struct {
	handler           http.Handler
	deleteURLsHandler *handler.DeleteUserURLsHandler
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.handler.ServeHTTP(w, req)
}

func (r *Router) Stop(ctx context.Context) error {
	return r.deleteURLsHandler.Stop(ctx)
}

func NewRouter(ctx context.Context, redirectURL *url.URL, repo model.URLRepository, logger zerolog.Logger, jwtSecret []byte, deleteConfig handler.DeleteUserURLsConfig) (*Router, error) {
	urlService := service.NewURLService(repo)
	jwtMiddleware, err := auth.NewJWTMiddleware(jwtSecret)
	if err != nil {
		return nil, err
	}
	deleteURLsHandler := handler.NewDeleteUserURLsHandler(ctx, urlService, logger, deleteConfig)
	r := chi.NewRouter()
	r.Use(LoggingMiddleware(logger), GzipMiddleware, jwtMiddleware.Handler)
	r.Method(http.MethodPost, "/", handler.NewURLPostHandler(urlService, redirectURL, logger))
	r.Method(http.MethodPost, "/api/shorten", handler.NewURLShortenHandler(urlService, redirectURL, logger))
	r.Method(http.MethodPost, "/api/shorten/batch", handler.NewURLShortenBatchHandler(urlService, redirectURL, logger))
	r.Method(http.MethodGet, "/api/user/urls", handler.NewUserURLsHandler(urlService, redirectURL, logger))
	r.Method(http.MethodDelete, "/api/user/urls", deleteURLsHandler)
	r.Method(http.MethodGet, "/{id}", handler.NewURLGetHandler(urlService))
	r.Method(http.MethodGet, "/ping", handler.NewPingHandler(repo, logger))
	return &Router{handler: r, deleteURLsHandler: deleteURLsHandler}, nil
}
