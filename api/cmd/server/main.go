// Command server is the Life Manager HTTP API.
//
//	server [serve]   run the HTTP server (default)
//	server migrate   apply database migrations and exit
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/accounts"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/categories"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/config"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/db"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/logging"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/server"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

const (
	shutdownTimeout        = 10 * time.Second
	sessionCleanupInterval = time.Hour
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cmd); err != nil {
		slog.Error("command failed", "cmd", cmd, "err", err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, cmd string) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := logging.New(os.Stderr, cfg.IsProd(), cfg.LogLevel)
	slog.SetDefault(logger)

	switch cmd {
	case "serve":
		return serve(ctx, cfg, logger)
	case "migrate":
		if err := db.Migrate(ctx, cfg.DB); err != nil {
			return err
		}
		logger.Info("migrations up to date")
		return nil
	default:
		return fmt.Errorf("unknown command %q (want serve or migrate)", cmd)
	}
}

func serve(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	// Locally the DB is always migrated. In prod, deploys run `migrate`
	// explicitly before starting the new server.
	if !cfg.IsProd() {
		if err := db.Migrate(ctx, cfg.DB); err != nil {
			return err
		}
	}

	pool, err := db.Connect(ctx, cfg.DB)
	if err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer pool.Close()

	queries := store.New(pool)
	authSvc := auth.NewService(queries)
	clk := clock.NewSystem(cfg.Location)
	// Both stop when ctx is cancelled on shutdown.
	go authSvc.RunSessionCleanup(ctx, sessionCleanupInterval)
	go budget.RunJobs(ctx, budget.Deps{Pool: pool, Queries: queries, Clock: clk})

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: server.NewRouter(server.Deps{
			Pool:       pool,
			Queries:    queries,
			Config:     cfg,
			Logger:     logger,
			Auth:       authSvc,
			Accounts:   accounts.NewService(queries),
			Categories: categories.NewService(queries),
			Clock:      clk,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env, "timezone", cfg.Location.String())
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("serving: %w", err)
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutting down: %w", err)
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serving: %w", err)
	}
	logger.Info("stopped")
	return nil
}
