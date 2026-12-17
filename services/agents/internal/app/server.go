package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"agents/internal/claude"
	"agents/internal/local"
)

// Listen binds PORT when set, otherwise the configured port.
func Listen(configuredPort int) (net.Listener, error) {
	port := configuredPort
	if raw := os.Getenv("PORT"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid PORT %q: %w", raw, err)
		}
		port = parsed
	}
	return net.Listen("tcp", fmt.Sprintf(":%d", port))
}

// DrainMargin is how much longer than the longest run a shutdown waits.
const DrainMargin = 15 * time.Second

// DrainTimeout outlasts the deadline of a Claude or local run, so a rollout
// lets running runs finish. The container's stop grace period must exceed it.
func DrainTimeout() time.Duration {
	return max(claude.ConfigFromEnv().Deadline, local.ConfigFromEnv().Deadline) + DrainMargin
}

// Serve runs handler until ctx is cancelled, then drains in-flight requests
// for DrainTimeout so a rollout's SIGTERM does not drop responses.
func Serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	slog.Info("server running", "addr", listener.Addr().String())
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	slog.Info("shutdown signal received — draining connections")
	shutdown, cancel := context.WithTimeout(context.Background(), DrainTimeout())
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		return err
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

var logHandlerWrappers []func(slog.Handler) slog.Handler

// WrapLogHandler decorates the handler of every logger Logger builds, so
// cmd/server, cmd/worker and cmd/migrate share it. Call it from an init func.
func WrapLogHandler(wrap func(slog.Handler) slog.Handler) {
	logHandlerWrappers = append(logHandlerWrappers, wrap)
}

// Logger builds the JSON (or pretty text) slog logger for level.
func Logger(level string, pretty bool) *slog.Logger {
	var parsed slog.Level
	if err := parsed.UnmarshalText([]byte(strings.ToUpper(level))); err != nil {
		parsed = slog.LevelInfo
	}
	options := &slog.HandlerOptions{Level: parsed}
	var handler slog.Handler = slog.NewJSONHandler(os.Stdout, options)
	if pretty {
		handler = slog.NewTextHandler(os.Stdout, options)
	}
	for _, wrap := range logHandlerWrappers {
		handler = wrap(handler)
	}
	return slog.New(handler)
}
