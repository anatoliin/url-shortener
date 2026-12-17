package handler

import (
	"context"
	"testing"
	"time"

	"github.com/anatoliin/url-shortener/internal/model"
	"github.com/anatoliin/url-shortener/internal/service"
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

func TestDeleteUserURLsFanInCombinesRequests(t *testing.T) {
	repo := &captureDeleteRepository{batches: make(chan []model.URLDeletion, 1)}
	handler := NewDeleteUserURLsHandler(service.NewURLService(repo), zerolog.Nop())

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
