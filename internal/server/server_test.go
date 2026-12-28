package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHealthz_GET_ReturnsOK(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)

	NewHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Body.String(); got != "ok" {
		t.Fatalf("body = %q, want %q", got, "ok")
	}
	if got, want := rec.Header().Get("Content-Type"), "text/plain; charset=utf-8"; got != want {
		t.Fatalf("Content-Type = %q, want %q", got, want)
	}
}

func TestHealthz_NonGET_MethodNotAllowed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		method string
	}{
		{name: "POST", method: http.MethodPost},
		{name: "PUT", method: http.MethodPut},
		{name: "DELETE", method: http.MethodDelete},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, "/healthz", nil)

			NewHandler().ServeHTTP(rec, req)

			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
			}
			if strings.TrimSpace(rec.Body.String()) == "ok" {
				t.Fatalf("body = %q, want not ok", rec.Body.String())
			}
		})
	}
}

func TestServe_ContextCancelled_ShutsDownCleanly(t *testing.T) {
	t.Parallel()

	ln := newFakeListener()
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- serve(ctx, ln, logger)
	}()

	// Wait until Serve has started accepting, then simulate a signal.
	select {
	case <-ln.acceptStarted:
	case <-time.After(time.Second):
		t.Fatal("server did not start accepting")
	}
	cancel()

	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("serve() = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("server did not shut down within 1s")
	}

	logged := logs.String()
	for _, want := range []string{"shutting down", "stopped"} {
		if !strings.Contains(logged, want) {
			t.Errorf("logs missing %q:\n%s", want, logged)
		}
	}
	if !ln.isClosed() {
		t.Error("listener was not closed")
	}
}

func TestServe_ListenerError_ReturnsError(t *testing.T) {
	t.Parallel()

	boom := errors.New("accept boom")
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	err := serve(context.Background(), &errorListener{err: boom}, logger)
	if !errors.Is(err, boom) {
		t.Fatalf("serve() = %v, want error wrapping %v", err, boom)
	}
}

// fakeListener blocks in Accept until Close is called. It lets tests exercise
// the serve lifecycle without opening a real socket.
type fakeListener struct {
	acceptStarted chan struct{}
	closed        chan struct{}
	closeOnce     sync.Once
}

func newFakeListener() *fakeListener {
	return &fakeListener{
		acceptStarted: make(chan struct{}, 1),
		closed:        make(chan struct{}),
	}
}

func (l *fakeListener) Accept() (net.Conn, error) {
	select {
	case l.acceptStarted <- struct{}{}:
	default:
	}
	<-l.closed
	return nil, net.ErrClosed
}

func (l *fakeListener) Close() error {
	l.closeOnce.Do(func() { close(l.closed) })
	return nil
}

func (l *fakeListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}
}

func (l *fakeListener) isClosed() bool {
	select {
	case <-l.closed:
		return true
	default:
		return false
	}
}

type errorListener struct {
	err error
}

func (l *errorListener) Accept() (net.Conn, error) { return nil, l.err }
func (l *errorListener) Close() error              { return nil }
func (l *errorListener) Addr() net.Addr            { return &net.TCPAddr{} }
