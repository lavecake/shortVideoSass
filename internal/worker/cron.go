package worker

import (
	"context"
	"log/slog"
	"time"

	"inspoflow/internal/service"
)

type CronWorker struct {
	svc             *service.ProjectService
	callbackBaseURL string
	stopCh          chan struct{}
}

func NewCronWorker(svc *service.ProjectService, callbackBaseURL string) *CronWorker {
	return &CronWorker{
		svc:             svc,
		callbackBaseURL: callbackBaseURL,
		stopCh:          make(chan struct{}),
	}
}

func (w *CronWorker) Start() {
	go w.loop()
}

func (w *CronWorker) Stop() {
	close(w.stopCh)
}

func (w *CronWorker) loop() {
	slog.Info("cron worker started")
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	// Run once immediately? Maybe.
	w.process()

	for {
		select {
		case <-w.stopCh:
			slog.Info("cron worker stopped")
			return
		case <-ticker.C:
			w.process()
		}
	}
}

func (w *CronWorker) process() {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	if err := w.svc.ProcessPendingParseJobs(ctx, w.callbackBaseURL); err != nil {
		slog.Error("cron worker process pending jobs failed", "err", err)
	}
}
