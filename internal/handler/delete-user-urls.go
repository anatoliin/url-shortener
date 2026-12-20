package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/anatoliin/url-shortener/internal/auth"
	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/anatoliin/url-shortener/internal/service"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog"
)

type DeleteUserURLsConfig struct {
	BatchSize        int
	BatchInterval    time.Duration
	BatchTimeout     time.Duration
	QueueSize        int
	RetryInitialWait time.Duration
	RetryMaxWait     time.Duration
}

type deleteUserURLsJob struct {
	urls []model.URLDeletion
}

type DeleteUserURLsHandler struct {
	lifecycleCtx context.Context
	config       DeleteUserURLsConfig
	urlService   *service.URLService
	logger       zerolog.Logger
	jobs         chan deleteUserURLsJob
	results      chan error
	workerDone   chan struct{}
}

func NewDeleteUserURLsHandler(lifecycleCtx context.Context, urlService *service.URLService, logger zerolog.Logger, config DeleteUserURLsConfig) *DeleteUserURLsHandler {
	return newDeleteUserURLsHandler(lifecycleCtx, urlService, logger, config)
}

func newDeleteUserURLsHandler(lifecycleCtx context.Context, urlService *service.URLService, logger zerolog.Logger, config DeleteUserURLsConfig) *DeleteUserURLsHandler {
	h := &DeleteUserURLsHandler{
		lifecycleCtx: lifecycleCtx,
		config:       config,
		urlService:   urlService,
		logger:       logger,
		jobs:         make(chan deleteUserURLsJob, config.QueueSize),
		results:      make(chan error, 1),
		workerDone:   make(chan struct{}),
	}
	go func() {
		defer close(h.workerDone)
		h.deleteBatchWorker()
	}()
	go h.collectDeleteResults()
	return h
}

func (h *DeleteUserURLsHandler) deleteBatchWorker() {
	defer close(h.results)
	timer := time.NewTimer(h.config.BatchInterval)
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()

	var timerC <-chan time.Time
	batch := make([]model.URLDeletion, 0, h.config.BatchSize)
	for {
		if h.lifecycleCtx.Err() != nil {
			return
		}
		select {
		case <-h.lifecycleCtx.Done():
			return
		case job := <-h.jobs:
			if len(batch) == 0 {
				timer.Reset(h.config.BatchInterval)
				timerC = timer.C
			}
			batch = append(batch, job.urls...)
			for len(batch) >= h.config.BatchSize {
				h.submitDeleteBatch(batch[:h.config.BatchSize])
				batch = batch[h.config.BatchSize:]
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
				batch = make([]model.URLDeletion, 0, h.config.BatchSize)
			}
			timerC = nil
		}
	}
}

func (h *DeleteUserURLsHandler) submitDeleteBatch(batch []model.URLDeletion) {
	backoff := h.config.RetryInitialWait
	ctx, cancel := context.WithTimeout(h.lifecycleCtx, h.config.BatchTimeout)
	defer cancel()
	for {
		err := h.urlService.DeleteUserURLs(ctx, batch)
		if err == nil || !isRetryableDeleteError(err) {
			h.results <- err
			return
		}
		if ctx.Err() != nil {
			h.results <- ctx.Err()
			return
		}

		h.logger.Warn().Err(err).Dur("backoff", backoff).Msg("temporary error deleting user URLs; retrying")
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			h.results <- ctx.Err()
			return
		case <-timer.C:
		}
		backoff *= 2
		if backoff > h.config.RetryMaxWait {
			backoff = h.config.RetryMaxWait
		}
	}
}

func isRetryableDeleteError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || pgconn.SafeToRetry(err) {
		return true
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) &&
		(pgerrcode.IsConnectionException(pgErr.Code) || pgerrcode.IsTransactionRollback(pgErr.Code) ||
			pgErr.Code == pgerrcode.LockNotAvailable || pgErr.Code == pgerrcode.AdminShutdown ||
			pgErr.Code == pgerrcode.CrashShutdown || pgErr.Code == pgerrcode.CannotConnectNow) {
		return true
	}

	var netErr net.Error
	return errors.As(err, &netErr) && (netErr.Timeout() || netErr.Temporary())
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

	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize+1))
	if err != nil || len(body) > maxBodySize {
		http.Error(w, "", http.StatusBadRequest)
		return
	}

	var shortURLs []string
	if err := json.Unmarshal(body, &shortURLs); err != nil || shortURLs == nil {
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
