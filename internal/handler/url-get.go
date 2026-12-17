package handler

import (
	"errors"
	"net/http"

	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/anatoliin/url-shortener/internal/service"
	"github.com/go-chi/chi/v5"
)

type URLGetHandler struct {
	urlService *service.URLService
}

func NewURLGetHandler(service *service.URLService) *URLGetHandler {
	return &URLGetHandler{service}
}

func (h *URLGetHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	originalURL, err := h.urlService.GetOriginalURL(r.Context(), id)
	if err != nil {
		if errors.Is(err, model.ErrURLDeleted) {
			http.Error(w, "", http.StatusGone)
			return
		}
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	w.Header().Set("Location", originalURL)
	w.WriteHeader(http.StatusTemporaryRedirect)
}
