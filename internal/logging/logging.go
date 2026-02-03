package logging

import (
	"errors"
	"log/slog"
	"os"
	"strings"
)

type Config struct {
	Level     string // debug|info|warn|error
	Format    string // text|json
	AddSource bool
	Service   string
}

func New(cfg Config) (*slog.Logger, error) {
	level, err := parseLevel(cfg.Level)
	if err != nil {
		return nil, err
	}

	var handler slog.Handler
	opts := &slog.HandlerOptions{
		Level:     level,
		AddSource: cfg.AddSource,
	}

	switch strings.ToLower(strings.TrimSpace(cfg.Format)) {
	case "", "text":
		handler = slog.NewTextHandler(os.Stdout, opts)
	case "json":
		handler = slog.NewJSONHandler(os.Stdout, opts)
	default:
		return nil, errors.New("invalid LOG_FORMAT (expected text|json)")
	}

	logger := slog.New(handler)
	if s := strings.TrimSpace(cfg.Service); s != "" {
		logger = logger.With("service", s)
	}
	return logger, nil
}

func parseLevel(v string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, errors.New("invalid LOG_LEVEL (expected debug|info|warn|error)")
	}
}

