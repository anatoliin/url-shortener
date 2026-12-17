package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/anatoliin/url-shortener/internal/auth"
	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/anatoliin/url-shortener/internal/service"
	"github.com/rs/zerolog"
)

const (
	deleteBatchSize        = 1000
	deleteBatchInterval    = 100 * time.Millisecond
	deleteRequestQueueSize = 128
)

type deleteUserURLsJob struct {
	urls []model.URLDeletion
}

type DeleteUserURLsHandler struct {
	urlService *service.URLService
	logger     zerolog.Logger
	jobs       chan deleteUserURLsJob
	results    chan error
}

func NewDeleteUserURLsHandler(urlService *service.URLService, logger zerolog.Logger) *DeleteUserURLsHandler {
	h := &DeleteUserURLsHandler{
		urlService: urlService,
		logger:     logger,
		jobs:       make(chan deleteUserURLsJob, deleteRequestQueueSize),
		results:    make(chan error, 1),
	}
	go h.deleteBatchWorker()
	go h.collectDeleteResults()
	return h
}

func (h *DeleteUserURLsHandler) deleteBatchWorker() {
	timer := time.NewTimer(deleteBatchInterval)
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()

	var timerC <-chan time.Time
	batch := make([]model.URLDeletion, 0, deleteBatchSize)
	for {
		select {
		case job := <-h.jobs:
			if len(batch) == 0 {
				timer.Reset(deleteBatchInterval)
				timerC = timer.C
			}
			batch = append(batch, job.urls...)
			for len(batch) >= deleteBatchSize {
				h.submitDeleteBatch(batch[:deleteBatchSize])
				batch = batch[deleteBatchSize:]
			}
			if len(batch) == 0 {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timerC = nil
			}
		case <-timerC:
			if len(batch) > 0 {
				h.submitDeleteBatch(batch)
				batch = make([]model.URLDeletion, 0, deleteBatchSize)
			}
			timerC = nil
		}
	}
}

func (h *DeleteUserURLsHandler) submitDeleteBatch(batch []model.URLDeletion) {
	h.results <- h.urlService.DeleteUserURLs(context.Background(), batch)
}

func (h *DeleteUserURLsHandler) collectDeleteResults() {
	for err := range h.results {
		if err != nil {
			h.logger.Error().Err(err).Msg("error deleting user URLs")
		}
	}
}

func (h *DeleteUserURLsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.UserID(r.Context())
	if !ok || userID == "" || auth.HasInvalidUserIDCookie(r.Context()) {
		http.Error(w, "", http.StatusUnauthorized)
		return
	}

	var shortURLs []string
	if err := json.NewDecoder(r.Body).Decode(&shortURLs); err != nil || shortURLs == nil {
		http.Error(w, "", http.StatusBadRequest)
		return
	}
	var trailing any
	if err := json.NewDecoder(r.Body).Decode(&trailing); !errors.Is(err, io.EOF) {
		http.Error(w, "", http.StatusBadRequest)
		return
	}

	urls := make([]model.URLDeletion, len(shortURLs))
	for i, shortURL := range shortURLs {
		urls[i] = model.URLDeletion{UserID: userID, ShortURL: shortURL}
	}

	select {
	case h.jobs <- deleteUserURLsJob{urls: urls}:
		w.WriteHeader(http.StatusAccepted)
	default:
		http.Error(w, "", http.StatusServiceUnavailable)
	}
}
