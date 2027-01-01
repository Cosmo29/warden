// Command gateway is the Warden API gateway (public HTTP :8080, admin :8081).
package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Cosmo29/warden/internal/config"
	"github.com/Cosmo29/warden/internal/server"
)

const (
	defaultGatewayConfigPath   = "config/gateway.yaml"
	defaultProvidersConfigPath = "config/providers.yaml"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	// Load treats missing files as empty, so flag an absent default file: a
	// typo would otherwise silently start the gateway with zero providers.
	for _, path := range []string{defaultGatewayConfigPath, defaultProvidersConfigPath} {
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			logger.Warn("config file not found, using defaults and WARDEN_* env", "path", path)
		}
	}

	cfg, err := config.Load(config.Options{
		GatewayPath:   defaultGatewayConfigPath,
		ProvidersPath: defaultProvidersConfigPath,
	})
	if err != nil {
		logger.Error("invalid configuration", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := server.Run(ctx, cfg.Gateway.Listen, logger); err != nil {
		logger.Error("gateway failed", "err", err)
		stop()
		os.Exit(1)
	}
}
