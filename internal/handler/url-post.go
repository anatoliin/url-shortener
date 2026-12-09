package handler

import (
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/anatoliin/url-shortener/internal/auth"
	"github.com/anatoliin/url-shortener/internal/service"
	"github.com/rs/zerolog"
)

type URLPostHandler struct {
	urlService  *service.URLService
	redirectURL *url.URL
	logger      zerolog.Logger
}

func NewURLPostHandler(service *service.URLService, redirectAddress *url.URL, logger zerolog.Logger) *URLPostHandler {
	return &URLPostHandler{service, redirectAddress, logger}
}

func (h *URLPostHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize+1))
	if err != nil || len(body) > maxBodySize {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	rawURL := string(body)

	userID, _ := auth.UserID(r.Context())
	result, err := shortenURL(r.Context(), userID, h.urlService, h.redirectURL, rawURL)
	if err != nil {
		if errors.Is(err, ErrInvalidURL) {
			http.Error(w, "", http.StatusBadRequest)
		} else if errors.Is(err, service.ErrURLAlreadyExists) {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(result))
		} else {
			h.logger.Error().Err(err).Msg("error shortening URL")
			http.Error(w, "", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(result))
}
