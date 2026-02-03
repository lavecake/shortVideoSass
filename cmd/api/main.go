package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"inspoflow/internal/app"
	"inspoflow/internal/config"
	"inspoflow/internal/logging"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.FromEnv()
	logger, err := logging.New(logging.Config{
		Level:     cfg.Log.Level,
		Format:    cfg.Log.Format,
		AddSource: cfg.Log.AddSource,
		Service:   cfg.Log.Service,
	})
	if err != nil {
		// Fallback to default logger if LOG_LEVEL/LOG_FORMAT is invalid.
		slog.Error("init logger failed", "err", err)
	} else {
		slog.SetDefault(logger)
	}

	slog.Info("starting")

	server, cleanup, err := app.NewServer(ctx, cfg)
	if err != nil {
		slog.Error("init server failed", "err", err)
		os.Exit(1)
	}
	defer cleanup()

	go func() {
		<-ctx.Done()
		slog.Info("shutdown requested", "err", ctx.Err())
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			slog.Error("shutdown failed", "err", err)
		}
	}()

	slog.Info("listening", "addr", server.Addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("listen failed", "err", err)
		os.Exit(1)
	}
}
