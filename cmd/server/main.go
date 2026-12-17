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

	"project_tracker/internal/config"
	"project_tracker/internal/database"
	"project_tracker/internal/httpapi"
	"project_tracker/internal/repository"
	"project_tracker/migrations"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	startup, stop := context.WithTimeout(ctx, 10*time.Second)
	pool, err := database.Open(startup, cfg.DatabaseURL)
	if err != nil {
		stop()
		return fmt.Errorf("database connection failed (check DATABASE_URL and PostgreSQL availability)")
	}
	defer pool.Close()
	err = migrations.Check(startup, pool)
	stop()
	if err != nil {
		return err
	}
	if err = repository.New(pool, cfg.Location).Bootstrap(ctx, os.Getenv("BOOTSTRAP_SUPERADMIN_PASSWORD")); err != nil {
		return err
	}
	server := &http.Server{
		Addr: cfg.HTTPAddr, Handler: httpapi.New(repository.New(pool, cfg.Location), logger),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	errorsCh := make(chan error, 1)
	go func() { errorsCh <- server.ListenAndServe() }()
	logger.Info("local CRUD API starting", "address", cfg.HTTPAddr, "timezone", cfg.Location.String(), "authentication", "session cookies")
	select {
	case err := <-errorsCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
		return nil
	}
}
