package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"inspoflow/internal/auth"
	"inspoflow/internal/config"
	"inspoflow/internal/db"
	"inspoflow/internal/httpapi"
	"inspoflow/internal/repo/postgres"
	"inspoflow/internal/service"
	"inspoflow/internal/worker"
)

func NewServer(ctx context.Context, cfg config.Config) (*http.Server, func(), error) {
	slog.Info(
		"server init",
		"http_addr", cfg.HTTPAddr,
		"auto_migrate", cfg.AutoMigrate,
		"ai_service_url", cfg.AIService.URL,
		"aigc_base_url", cfg.AIGC.BaseURL,
		"alipay_reconcile_enabled", cfg.Alipay.ReconcileEnabled,
	)

	pool, closePool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, err
	}

	if cfg.AutoMigrate {
		start := time.Now()
		if err := db.ApplySchema(ctx, pool); err != nil {
			closePool()
			return nil, nil, err
		}
		slog.Info("db schema applied", "took_ms", time.Since(start).Milliseconds())
	}

	jwtSigner, err := auth.NewJWTSigner(cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTTTL)
	if err != nil {
		closePool()
		return nil, nil, err
	}

	repos := postgres.New(pool)
	services := service.New(repos, jwtSigner, cfg)

	// Initialize projectSvc explicitly for the worker
	projectSvc := service.NewProjectService(
		repos.Projects,
		repos.Settings,
		repos.Episodes,
		repos.Shots,
		services.AI, // Assuming services.AI provides the AI client
	)

	// Start Cron Worker
	cron := worker.NewCronWorker(projectSvc, cfg.PublicURL)
	cron.Start()

	handler := httpapi.NewRouter(services, jwtSigner)

	go services.Payments.RunAlipayReconcileLoop(ctx)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	cleanup := func() {
		cron.Stop() // Stop the cron worker
		_ = srv.Close()
		closePool()
	}

	if srv.Addr == "" {
		cleanup()
		return nil, nil, errors.New("HTTP_ADDR is empty")
	}

	return srv, cleanup, nil
}
