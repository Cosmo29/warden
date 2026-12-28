// Command gateway is the Warden API gateway (public HTTP :8080, admin :8081).
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Cosmo29/warden/internal/server"
)

const defaultAddr = ":8080"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := server.Run(ctx, defaultAddr, logger); err != nil {
		logger.Error("gateway failed", "err", err)
		stop()
		os.Exit(1)
	}
}
