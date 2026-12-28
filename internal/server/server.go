package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

const (
	readHeaderTimeout = 5 * time.Second
	idleTimeout       = 120 * time.Second
	// shutdownTimeout bounds how long in-flight requests may drain after
	// SIGINT/SIGTERM before the server is closed forcefully.
	shutdownTimeout = 25 * time.Second
)

// Run listens on addr and serves HTTP requests until ctx is cancelled, then
// shuts down gracefully, draining in-flight requests for up to 25 s. It returns
// nil after a clean shutdown and an error if listening or serving fails.
func Run(ctx context.Context, addr string, logger *slog.Logger) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", addr, err)
	}
	return serve(ctx, ln, logger)
}

// serve is the testable core of Run: it serves on an already-bound listener.
func serve(ctx context.Context, ln net.Listener, logger *slog.Logger) error {
	srv := &http.Server{
		Handler:           NewHandler(),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
		// No WriteTimeout: streaming responses use per-request deadlines.
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()
	logger.Info("gateway listening", "addr", ln.Addr().String())

	select {
	case err := <-errCh:
		return fmt.Errorf("serve http: %w", err)
	case <-ctx.Done():
	}

	logger.Info("shutting down", "timeout", shutdownTimeout.String())

	// The parent ctx is already cancelled, so derive from WithoutCancel to
	// give in-flight requests their full drain window.
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("drain timed out, closing connections", "err", err)
		if closeErr := srv.Close(); closeErr != nil {
			logger.Error("close server", "err", closeErr)
		}
		if serveErr := <-errCh; serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			logger.Warn("serve stopped with error during forced close", "err", serveErr)
		}
		return fmt.Errorf("shutdown: %w", err)
	}

	// Serve returns once Shutdown closes the listener; wait so the goroutine
	// does not leak.
	if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve http: %w", err)
	}

	logger.Info("stopped")
	return nil
}
