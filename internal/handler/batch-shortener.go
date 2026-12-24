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

type URLShortenBatchHandler struct {
	urlService  *service.URLService
	redirectURL *url.URL
	logger      zerolog.Logger
}

type ShortenBatchRequestItem struct {
	CorrelationID string `json:"correlation_id"`
	OriginalURL   string `json:"original_url"`
}

type ShortenBatchResponseItem struct {
	CorrelationID string `json:"correlation_id"`
	ShortURL      string `json:"short_url"`
}

func NewURLShortenBatchHandler(service *service.URLService, redirectAddress *url.URL, logger zerolog.Logger) *URLShortenBatchHandler {
	return &URLShortenBatchHandler{service, redirectAddress, logger}
}

func (h *URLShortenBatchHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize+1))
	if err != nil || len(body) > maxBodySize {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	var req []ShortenBatchRequestItem
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "", http.StatusBadRequest)
		return
	}

	userID, _ := auth.UserID(r.Context())
	result, err := shortenURLs(r.Context(), userID, h.urlService, h.redirectURL, req)
	if err != nil {
		if errors.Is(err, ErrInvalidURL) {
			http.Error(w, "", http.StatusBadRequest)
		} else if errors.Is(err, service.ErrURLAlreadyExists) {
			http.Error(w, "", http.StatusConflict)
		} else {
			h.logger.Error().Err(err).Msg("error in batch shortening URL")
			http.Error(w, "", http.StatusInternalServerError)
		}
		return
	}

	resp, err := json.Marshal(result)
	if err != nil {
		h.logger.Error().Err(err).Msg("error encoding batch shorten response")
		http.Error(w, "", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write(resp)
}

func shortenURLs(context context.Context, userID string, urlService *service.URLService, redirectURL *url.URL, requestItems []ShortenBatchRequestItem) ([]ShortenBatchResponseItem, error) {
	for _, requestItem := range requestItems {
		parsed, err := url.ParseRequestURI(requestItem.OriginalURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return nil, ErrInvalidURL
		}
	}

	originalURLs := make([]string, len(requestItems))
	for i, item := range requestItems {
		originalURLs[i] = item.OriginalURL
	}

	shortURLs, err := urlService.GetShortURLs(context, userID, originalURLs)
	if err != nil {
		return nil, err
	}

	responseItems := make([]ShortenBatchResponseItem, len(requestItems))
	for i, item := range requestItems {
		responseItems[i] = ShortenBatchResponseItem{
			CorrelationID: item.CorrelationID,
			ShortURL:      redirectURL.JoinPath(shortURLs[i]).String(),
		}
	}
	return responseItems, nil
}
