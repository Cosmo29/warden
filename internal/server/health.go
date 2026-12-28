package server

import (
	"io"
	"net/http"
)

// NewHandler builds the gateway HTTP handler.
func NewHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealthz)
	return mux
}

// handleHealthz reports that the process is alive. It performs no dependency
// checks; readiness (Redis, config, providers) belongs on /readyz.
func handleHealthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	// The status line is already sent, so a write error here cannot be
	// reported to the client; net/http handles a dropped connection.
	_, _ = io.WriteString(w, "ok")
}
