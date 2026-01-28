package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"inspoflow/internal/auth"
	"inspoflow/internal/config"
	"inspoflow/internal/db"
	"inspoflow/internal/httpapi"
	"inspoflow/internal/repo/postgres"
	"inspoflow/internal/service"
)

func NewServer(ctx context.Context) (*http.Server, func(), error) {
	cfg := config.FromEnv()

	pool, closePool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, err
	}

	if cfg.AutoMigrate {
		if err := db.ApplySchema(ctx, pool); err != nil {
			closePool()
			return nil, nil, err
		}
	}

	jwtSigner, err := auth.NewJWTSigner(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTTTL)
	if err != nil {
		closePool()
		return nil, nil, err
	}

	repos := postgres.New(pool)
	services := service.New(repos, jwtSigner, cfg)

	handler := httpapi.NewRouter(services, jwtSigner)

	go services.Payments.RunAlipayReconcileLoop(ctx)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	cleanup := func() {
		_ = srv.Close()
		closePool()
	}

	if srv.Addr == "" {
		cleanup()
		return nil, nil, errors.New("HTTP_ADDR is empty")
	}

	return srv, cleanup, nil
}
