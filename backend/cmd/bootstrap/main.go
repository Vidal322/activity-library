package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/joho/godotenv"

	"github.com/Vidal322/activity-library/internal/bootstrap"
	"github.com/Vidal322/activity-library/internal/config"
	"github.com/Vidal322/activity-library/internal/store"
)

const (
	dbStartupTimeout = 10 * time.Second
	migrationTimeout = 20 * time.Second
	bootstrapTimeout = 30 * time.Second
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))

	if err := run(); err != nil {
		slog.Error("Fatal error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read .env: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), dbStartupTimeout)
	defer cancel()

	pool, err := store.InitPool(ctx, store.PoolConfig{
		DSN:      cfg.DB.DSN,
		MaxConns: cfg.DB.MaxConns,
		MinConns: cfg.DB.MinConns,
	})
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer pool.Close()

	migrateCtx, cancel := context.WithTimeout(context.Background(), migrationTimeout)
	defer cancel()

	if err := store.Migrate(migrateCtx, pool); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	runCtx, cancel := context.WithTimeout(context.Background(), bootstrapTimeout)
	defer cancel()

	user, created, err := bootstrap.Run(runCtx, pool, config.LoadBootstrapAdmin)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}

	if created {
		slog.Info("Bootstrap admin created", "user_id", user.ID, "email", user.Email)
	} else {
		slog.Info("Accounts already exist; bootstrap skipped")
	}

	return nil
}
