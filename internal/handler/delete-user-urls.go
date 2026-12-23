package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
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
	resultsDone  chan struct{}
	workCtx      context.Context
	cancelWork   context.CancelFunc
	stopMu       sync.Mutex
	stopping     bool
	stopCh       chan struct{}
}

func NewDeleteUserURLsHandler(lifecycleCtx context.Context, urlService *service.URLService, logger zerolog.Logger, config DeleteUserURLsConfig) *DeleteUserURLsHandler {
	return newDeleteUserURLsHandler(lifecycleCtx, urlService, logger, config)
}

func newDeleteUserURLsHandler(lifecycleCtx context.Context, urlService *service.URLService, logger zerolog.Logger, config DeleteUserURLsConfig) *DeleteUserURLsHandler {
	workCtx, cancelWork := context.WithCancel(context.Background())
	h := &DeleteUserURLsHandler{
		lifecycleCtx: lifecycleCtx,
		config:       config,
		urlService:   urlService,
		logger:       logger,
		jobs:         make(chan deleteUserURLsJob, config.QueueSize),
		results:      make(chan error, 1),
		workerDone:   make(chan struct{}),
		resultsDone:  make(chan struct{}),
		workCtx:      workCtx,
		cancelWork:   cancelWork,
		stopCh:       make(chan struct{}),
	}
	go func() {
		defer close(h.workerDone)
		defer h.cancelWork()
		h.deleteBatchWorker()
	}()
	go func() {
		defer close(h.resultsDone)
		h.collectDeleteResults()
	}()
	go func() {
		select {
		case <-lifecycleCtx.Done():
			h.beginStop()
		case <-h.workerDone:
		}
	}()
	return h
}

func (h *DeleteUserURLsHandler) beginStop() {
	h.stopMu.Lock()
	defer h.stopMu.Unlock()
	if !h.stopping {
		h.stopping = true
		close(h.stopCh)
	}
}

func (h *DeleteUserURLsHandler) Stop(ctx context.Context) error {
	h.beginStop()
	stopCancel := context.AfterFunc(ctx, h.cancelWork)
	defer stopCancel()

	select {
	case <-h.workerDone:
	case <-ctx.Done():
		h.cancelWork()
		return ctx.Err()
	}
	select {
	case <-h.resultsDone:
		return nil
	case <-ctx.Done():
		h.cancelWork()
		return ctx.Err()
	}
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
		select {
		case <-h.stopCh:
			h.flushQueuedDeleteJobs(batch)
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

func (h *DeleteUserURLsHandler) flushQueuedDeleteJobs(batch []model.URLDeletion) {
	for {
		select {
		case job := <-h.jobs:
			batch = append(batch, job.urls...)
			for len(batch) >= h.config.BatchSize {
				h.submitDeleteBatch(batch[:h.config.BatchSize])
				batch = batch[h.config.BatchSize:]
			}
		default:
			if len(batch) > 0 {
				h.submitDeleteBatch(batch)
			}
			return
		}
	}
}

func (h *DeleteUserURLsHandler) submitDeleteBatch(batch []model.URLDeletion) {
	backoff := h.config.RetryInitialWait
	ctx, cancel := context.WithTimeout(h.workCtx, h.config.BatchTimeout)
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
	return errors.As(err, &netErr) && netErr.Timeout()
}

func (h *DeleteUserURLsHandler) collectDeleteResults() {
	for err := range h.results {
		if err != nil {
			h.logger.Error().Err(err).Msg("error deleting user URLs")
		}
	}
}

func (h *DeleteUserURLsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID, err := auth.UserID(r.Context())
	if errors.Is(err, auth.ErrNoUserID) {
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

	h.stopMu.Lock()
	defer h.stopMu.Unlock()
	if h.stopping || h.lifecycleCtx.Err() != nil {
		if !h.stopping {
			h.stopping = true
			close(h.stopCh)
		}
		http.Error(w, "", http.StatusServiceUnavailable)
		return
	}
	select {
	case h.jobs <- deleteUserURLsJob{urls: urls}:
		w.WriteHeader(http.StatusAccepted)
	default:
		http.Error(w, "", http.StatusServiceUnavailable)
	}
}
