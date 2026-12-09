package handler

import (
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/anatoliin/url-shortener/internal/auth"
	"github.com/anatoliin/url-shortener/internal/service"
	"github.com/rs/zerolog"
)

type UserURLsHandler struct {
	urlService  *service.URLService
	redirectURL *url.URL
	logger      zerolog.Logger
}

type UserURLResponse struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

func NewUserURLsHandler(urlService *service.URLService, redirectURL *url.URL, logger zerolog.Logger) *UserURLsHandler {
	return &UserURLsHandler{
		urlService:  urlService,
		redirectURL: redirectURL,
		logger:      logger,
	}
}

func (h *UserURLsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserID(r.Context())
	if !ok || userID == "" || auth.HasInvalidUserIDCookie(r.Context()) {
		http.Error(w, "", http.StatusUnauthorized)
		return
	}

	urls, err := h.urlService.GetUserURLs(r.Context(), userID)
	if err != nil {
		h.logger.Error().Err(err).Msg("error getting user URLs")
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	if len(urls) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	response := make([]UserURLResponse, len(urls))
	for i, item := range urls {
		response[i] = UserURLResponse{
			ShortURL:    h.redirectURL.JoinPath(item.ShortURL).String(),
			OriginalURL: item.OriginalURL,
		}
	}

	data, err := json.Marshal(response)
	if err != nil {
		h.logger.Error().Err(err).Msg("error encoding user URLs response")
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
