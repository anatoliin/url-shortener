package handler

import (
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/anatoliin/url-shortener/internal/service"
)

type URLPostHandler struct {
	urlService  *service.URLService
	redirectURL *url.URL
}

func NewURLPostHandler(service *service.URLService, redirectAddress *url.URL) *URLPostHandler {
	return &URLPostHandler{service, redirectAddress}
}

func (h *URLPostHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize+1))
	if err != nil || len(body) > maxBodySize {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	rawURL := string(body)

	result, err := shortenURL(r.Context(), h.urlService, h.redirectURL, rawURL)
	if err != nil {
		if errors.Is(err, ErrInvalidURL) {
			http.Error(w, "", http.StatusBadRequest)
		} else if errors.Is(err, service.ErrURLAlreadyExists) {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(result))
		} else {
			http.Error(w, "", http.StatusInternalServerError)
		}
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte(result))
}
