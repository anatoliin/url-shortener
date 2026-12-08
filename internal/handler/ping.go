package handler

import (
	"context"
	"net/http"

	"github.com/rs/zerolog"
)

type pinger interface {
	Ping(context.Context) error
}

type PingHandler struct {
	connection pinger
	logger     zerolog.Logger
}

func NewPingHandler(connection pinger, logger zerolog.Logger) *PingHandler {
	return &PingHandler{connection: connection, logger: logger}
}

func (h *PingHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := h.connection.Ping(r.Context()); err != nil {
		h.logger.Error().Err(err).Msg("database ping failed")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}
