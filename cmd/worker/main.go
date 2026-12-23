package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/config"
	"github.com/Rajat25022005/Intelligent-Mail-Assistant/internal/wiring"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	proc, cleanup, err := wiring.BuildProcessor(ctx, cfg, logger)
	if err != nil {
		logger.Error("failed to initialize worker dependencies", "error", err)
		os.Exit(1)
	}
	defer cleanup()

	interval := time.Duration(cfg.PollIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 2 * time.Minute
	}

	runSync := func() {
		outcomes, err := proc.SyncOnce(ctx, cfg.NexusTenantID, 25)
		if err != nil {
			logger.Error("sync cycle failed", "error", err)
			return
		}
		logger.Info("sync cycle complete", "processed", len(outcomes))
		for _, o := range outcomes {
			logger.Info("email outcome",
				"msg_id", o.ExternalMessageID,
				"intent", o.Intent,
				"action", o.Action,
				"reason", o.Reason,
				"injection_flagged", o.InjectionFlagged,
			)
		}
	}

	logger.Info("nexus-mail worker started", "interval", interval.String(), "action_mode", cfg.ActionMode)
	runSync()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			logger.Info("shutting down nexus-mail worker")
			return
		case <-ticker.C:
			runSync()
		}
	}
}
