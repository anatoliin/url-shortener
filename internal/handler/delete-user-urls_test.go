package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anatoliin/url-shortener/internal/auth"
	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/anatoliin/url-shortener/internal/service"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
)

type captureDeleteRepository struct {
	model.URLRepository
	batches chan []model.URLDeletion
}

func (r *captureDeleteRepository) DeleteUserURLs(_ context.Context, urls []model.URLDeletion) error {
	batch := append([]model.URLDeletion(nil), urls...)
	r.batches <- batch
	return nil
}

func testDeleteUserURLsConfig() DeleteUserURLsConfig {
	return DeleteUserURLsConfig{
		BatchSize:        10,
		BatchInterval:    10 * time.Millisecond,
		BatchTimeout:     time.Second,
		QueueSize:        4,
		RetryInitialWait: time.Millisecond,
		RetryMaxWait:     2 * time.Millisecond,
	}
}

func TestDeleteUserURLsFanInCombinesRequests(t *testing.T) {
	repo := &captureDeleteRepository{batches: make(chan []model.URLDeletion, 1)}
	handler := NewDeleteUserURLsHandler(context.Background(), service.NewURLService(repo), zerolog.Nop(), testDeleteUserURLsConfig())

	handler.jobs <- deleteUserURLsJob{urls: []model.URLDeletion{
		{UserID: "user-1", ShortURL: "short-1"},
	}}
	handler.jobs <- deleteUserURLsJob{urls: []model.URLDeletion{
		{UserID: "user-2", ShortURL: "short-2"},
	}}

	select {
	case batch := <-repo.batches:
		require.Equal(t, []model.URLDeletion{
			{UserID: "user-1", ShortURL: "short-1"},
			{UserID: "user-2", ShortURL: "short-2"},
		}, batch)
	case <-time.After(2 * time.Second):
		t.Fatal("delete requests were not combined into a batch")
	}
}

func TestDeleteUserURLsFlushesPartialBatchAfterInterval(t *testing.T) {
	repo := &captureDeleteRepository{batches: make(chan []model.URLDeletion, 1)}
	handler := NewDeleteUserURLsHandler(context.Background(), service.NewURLService(repo), zerolog.Nop(), testDeleteUserURLsConfig())
	want := []model.URLDeletion{{UserID: "user-1", ShortURL: "short-1"}}
	handler.jobs <- deleteUserURLsJob{urls: want}

	select {
	case batch := <-repo.batches:
		require.Equal(t, want, batch)
	case <-time.After(2 * time.Second):
		t.Fatal("partial delete batch was not flushed")
	}
}

func TestDeleteUserURLsFlushesBatchAtSizeLimit(t *testing.T) {
	repo := &captureDeleteRepository{batches: make(chan []model.URLDeletion, 2)}
	cfg := testDeleteUserURLsConfig()
	cfg.BatchSize = 2
	handler := NewDeleteUserURLsHandler(context.Background(), service.NewURLService(repo), zerolog.Nop(), cfg)
	urls := make([]model.URLDeletion, cfg.BatchSize+1)
	for i := range urls {
		urls[i] = model.URLDeletion{UserID: "user-1", ShortURL: "short"}
	}
	handler.jobs <- deleteUserURLsJob{urls: urls}

	select {
	case batch := <-repo.batches:
		require.Len(t, batch, cfg.BatchSize)
	case <-time.After(2 * time.Second):
		t.Fatal("full delete batch was not flushed")
	}
	select {
	case batch := <-repo.batches:
		require.Len(t, batch, 1)
	case <-time.After(2 * time.Second):
		t.Fatal("remaining delete batch was not flushed")
	}
}

type queueBlockingDeleteRepository struct {
	model.URLRepository
	started chan struct{}
	release chan struct{}
}

func (r *queueBlockingDeleteRepository) DeleteUserURLs(context.Context, []model.URLDeletion) error {
	select {
	case <-r.started:
	default:
		close(r.started)
	}
	<-r.release
	return nil
}

func TestDeleteUserURLsReturnsServiceUnavailableWhenQueueIsFull(t *testing.T) {
	repo := &queueBlockingDeleteRepository{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	cfg := testDeleteUserURLsConfig()
	cfg.QueueSize = 2
	handler := NewDeleteUserURLsHandler(context.Background(), service.NewURLService(repo), zerolog.Nop(), cfg)
	handler.jobs <- deleteUserURLsJob{urls: []model.URLDeletion{
		{UserID: "user-1", ShortURL: "initial"},
	}}
	select {
	case <-repo.started:
	case <-time.After(2 * time.Second):
		t.Fatal("delete worker did not block on repository")
	}
	defer close(repo.release)

	for i := 0; i < cap(handler.jobs); i++ {
		handler.jobs <- deleteUserURLsJob{urls: []model.URLDeletion{
			{UserID: "user-1", ShortURL: "queued"},
		}}
	}

	middleware, err := auth.NewJWTMiddleware([]byte("0123456789abcdef0123456789abcdef"))
	require.NoError(t, err)
	request := httptest.NewRequest(http.MethodDelete, "/api/user/urls", strings.NewReader("[]"))
	response := httptest.NewRecorder()
	middleware.Handler(handler).ServeHTTP(response, request)

	require.Equal(t, http.StatusServiceUnavailable, response.Code)
}

type retryDeleteRepository struct {
	model.URLRepository
	attempts chan []model.URLDeletion
	failures []error
}

type temporaryDeleteNetworkError struct{}

func (temporaryDeleteNetworkError) Error() string   { return "temporary network error" }
func (temporaryDeleteNetworkError) Timeout() bool   { return true }
func (temporaryDeleteNetworkError) Temporary() bool { return true }

func (r *retryDeleteRepository) DeleteUserURLs(_ context.Context, urls []model.URLDeletion) error {
	r.attempts <- append([]model.URLDeletion(nil), urls...)
	if len(r.failures) == 0 {
		return nil
	}
	err := r.failures[0]
	r.failures = r.failures[1:]
	return err
}

func TestDeleteUserURLsRetriesTransientFailure(t *testing.T) {
	want := []model.URLDeletion{{UserID: "user-1", ShortURL: "short-1"}}
	repo := &retryDeleteRepository{
		attempts: make(chan []model.URLDeletion, 3),
		failures: []error{
			&pgconn.PgError{Code: pgerrcode.SerializationFailure},
			temporaryDeleteNetworkError{},
		},
	}
	handler := NewDeleteUserURLsHandler(context.Background(), service.NewURLService(repo), zerolog.Nop(), testDeleteUserURLsConfig())
	handler.jobs <- deleteUserURLsJob{urls: want}

	for i := 0; i < 3; i++ {
		select {
		case batch := <-repo.attempts:
			require.Equal(t, want, batch)
		case <-time.After(2 * time.Second):
			t.Fatalf("delete attempt %d did not run", i+1)
		}
	}
}

func TestDeleteUserURLsDoesNotRetryPermanentFailure(t *testing.T) {
	repo := &retryDeleteRepository{
		attempts: make(chan []model.URLDeletion, 2),
		failures: []error{errors.New("invalid delete request")},
	}
	cfg := testDeleteUserURLsConfig()
	handler := NewDeleteUserURLsHandler(context.Background(), service.NewURLService(repo), zerolog.Nop(), cfg)
	handler.jobs <- deleteUserURLsJob{urls: []model.URLDeletion{
		{UserID: "user-1", ShortURL: "short-1"},
	}}

	select {
	case <-repo.attempts:
	case <-time.After(2 * time.Second):
		t.Fatal("delete attempt did not run")
	}
	select {
	case <-repo.attempts:
		t.Fatal("permanent failure was retried")
	case <-time.After(2 * cfg.RetryInitialWait):
	}
}

type contextDeleteRepository struct {
	model.URLRepository
	calls     chan []model.URLDeletion
	started   chan struct{}
	cancelled chan error
}

func (r *contextDeleteRepository) DeleteUserURLs(ctx context.Context, urls []model.URLDeletion) error {
	r.calls <- append([]model.URLDeletion(nil), urls...)
	if urls[0].ShortURL == "hang" {
		close(r.started)
		<-ctx.Done()
		if r.cancelled != nil {
			r.cancelled <- ctx.Err()
		}
		return ctx.Err()
	}
	return nil
}

func TestDeleteUserURLsBatchTimeoutAllowsQueueToContinue(t *testing.T) {
	lifecycleCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repo := &contextDeleteRepository{
		calls:     make(chan []model.URLDeletion, 2),
		started:   make(chan struct{}),
		cancelled: make(chan error, 1),
	}
	cfg := testDeleteUserURLsConfig()
	cfg.BatchTimeout = 20 * time.Millisecond
	handler := newDeleteUserURLsHandler(lifecycleCtx, service.NewURLService(repo), zerolog.Nop(), cfg)
	handler.jobs <- deleteUserURLsJob{urls: []model.URLDeletion{
		{UserID: "user-1", ShortURL: "hang"},
	}}

	select {
	case <-repo.started:
	case <-time.After(2 * time.Second):
		t.Fatal("first batch did not start")
	}
	handler.jobs <- deleteUserURLsJob{urls: []model.URLDeletion{
		{UserID: "user-1", ShortURL: "next"},
	}}

	select {
	case <-repo.calls:
	case <-time.After(2 * time.Second):
		t.Fatal("timed-out batch did not finish")
	}
	select {
	case batch := <-repo.calls:
		require.Equal(t, []model.URLDeletion{{UserID: "user-1", ShortURL: "next"}}, batch)
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not continue to the next batch")
	}

	cancel()
	select {
	case <-handler.workerDone:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after lifecycle cancellation")
	}
}

func TestDeleteUserURLsBatchUsesLifecycleContext(t *testing.T) {
	lifecycleCtx, cancel := context.WithCancel(context.Background())
	repo := &contextDeleteRepository{
		calls:     make(chan []model.URLDeletion, 1),
		started:   make(chan struct{}),
		cancelled: make(chan error, 1),
	}
	cfg := testDeleteUserURLsConfig()
	cfg.BatchTimeout = time.Minute
	handler := newDeleteUserURLsHandler(lifecycleCtx, service.NewURLService(repo), zerolog.Nop(), cfg)
	handler.jobs <- deleteUserURLsJob{urls: []model.URLDeletion{
		{UserID: "user-1", ShortURL: "hang"},
	}}

	select {
	case <-repo.started:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("batch did not start")
	}
	cancel()

	select {
	case <-handler.workerDone:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after lifecycle cancellation")
	}
	select {
	case err := <-repo.cancelled:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("batch did not receive lifecycle cancellation")
	}
}
