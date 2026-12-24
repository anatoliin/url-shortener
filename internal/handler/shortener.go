package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/anatoliin/url-shortener/internal/auth"
	"github.com/anatoliin/url-shortener/internal/service"
	"github.com/rs/zerolog"
)

type URLShortenHandler struct {
	urlService  *service.URLService
	redirectURL *url.URL
	logger      zerolog.Logger
}

type ShortenRequest struct {
	URL string `json:"url"`
}

type ShortenResponse struct {
	Result string `json:"result"`
}

func NewURLShortenHandler(service *service.URLService, redirectAddress *url.URL, logger zerolog.Logger) *URLShortenHandler {
	return &URLShortenHandler{service, redirectAddress, logger}
}

const maxBodySize = 2048

func shortenURL(context context.Context, userID string, urlService *service.URLService, redirectURL *url.URL, rawURL string) (string, error) {
	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", ErrInvalidURL
	}

	shortURL, err := urlService.GetShortURL(context, userID, rawURL)
	if err != nil {
		if errors.Is(err, service.ErrURLAlreadyExists) && shortURL != "" {
			return redirectURL.JoinPath(shortURL).String(), err
		}
		return "", err
	}

	return redirectURL.JoinPath(shortURL).String(), nil
}

func (h *URLShortenHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize+1))
	if err != nil || len(body) > maxBodySize {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	var req ShortenRequest
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "", http.StatusBadRequest)
		return
	}

	userID, _ := auth.UserID(r.Context())
	result, err := shortenURL(r.Context(), userID, h.urlService, h.redirectURL, req.URL)
	if err != nil {
		if errors.Is(err, ErrInvalidURL) {
			http.Error(w, "", http.StatusBadRequest)
		} else if errors.Is(err, service.ErrURLAlreadyExists) {
			resp, marshalErr := json.Marshal(ShortenResponse{Result: result})
			if marshalErr != nil {
				h.logger.Error().Err(marshalErr).Msg("error encoding conflict response")
				http.Error(w, "", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write(resp)
		} else {
			h.logger.Error().Err(err).Msg("error shortening URL")
			http.Error(w, "", http.StatusInternalServerError)
		}
		return
	}

	respObject := ShortenResponse{
		Result: result,
	}

	resp, err := json.Marshal(respObject)
	if err != nil {
		h.logger.Error().Err(err).Msg("error encoding shorten response")
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write(resp)
}
