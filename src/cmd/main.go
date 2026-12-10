package main

import (
	"context"
	"database/sql"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	_ "modernc.org/sqlite"

	"github.com/craiga/devpal/src/config"
	"github.com/craiga/devpal/src/monitor"
	"github.com/craiga/devpal/src/pipelines"
	"github.com/craiga/devpal/src/planning"
	"github.com/craiga/devpal/src/projects"
	"github.com/craiga/devpal/src/settings"
	"github.com/craiga/devpal/src/toolcheck"
	"github.com/craiga/devpal/src/web"
)

var (
	Version   = "DEV"
	CommitSHA = "UNKNOWN"
)

func main() {
	cfg, err := config.Load("./config")
	if err != nil {
		log.Fatal("configuration error: ", err)
	}

	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		level = slog.LevelInfo
	}
	levelVar := new(slog.LevelVar)
	levelVar.Set(level)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: levelVar}))
	if cfg.SecretError != "" {
		logger.Warn("stored secret unusable; re-enter it in Settings", "err", cfg.SecretError)
	}
	logger.Info("starting", "version", Version, "commit", CommitSHA)

	if err := os.MkdirAll(filepath.Dir(cfg.SQLitePath), 0o755); err != nil {
		log.Fatal("data dir: ", err)
	}
	db, err := sql.Open("sqlite", cfg.SQLitePath)
	if err != nil {
		log.Fatal("open db: ", err)
	}
	defer db.Close()

	store, err := projects.NewSQLiteStore(db)
	if err != nil {
		log.Fatal("projects store: ", err)
	}

	runs, err := pipelines.NewSQLiteStore(db)
	if err != nil {
		log.Fatal("pipelines store: ", err)
	}

	plan, err := planning.NewSQLiteStore(db)
	if err != nil {
		log.Fatal("planning store: ", err)
	}

	scan, err := projects.ScanWorkDirs(store, cfg.WorkDirs, 0)
	if err != nil {
		log.Fatal("scan work dirs: ", err)
	}
	logger.Info("work dir scan", "added", len(scan.Added), "existing", len(scan.Skipped), "errors", len(scan.Errors))
	for _, e := range scan.Errors {
		logger.Warn("work dir scan problem", "err", e)
	}

	mgr := settings.New("./config", cfg, levelVar, store, logger)
	server := web.New(cfg, logger, store, mgr, runs, plan, Version)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	for _, r := range toolcheck.NewChecker().CheckAll(ctx, toolcheck.Git) {
		if r.Healthy {
			logger.Info("tool available", "tool", r.Name, "version", r.Version, "path", r.Path)
		} else {
			logger.Warn("tool unhealthy", "tool", r.Name, "version", r.Version, "err", r.Error)
		}
	}

	mon := monitor.New(store, logger, 5*time.Second)
	mon.OnCommit(func(_ context.Context, e monitor.Event) {
		logger.Info("commit detected", "project", e.Project.Name, "branch", e.Branch, "new", e.NewSHA)
	})
	go mon.Run(ctx)

	go func() {
		if err := server.Start(); err != nil {
			logger.Error("server stopped", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down")
	_ = server.Shutdown()
}
