package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/thatguy/telegram-digest-bot/internal/collector"
	"github.com/thatguy/telegram-digest-bot/internal/config"
	"github.com/thatguy/telegram-digest-bot/internal/db"
)

func main() {
	cfg, err := config.LoadCollector()
	if err != nil {
		slog.Error("failed to load config", "err", err)
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("failed to connect to database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	migrationsPath := "/migrations"
	if _, err := os.Stat(migrationsPath); err != nil {
		migrationsPath = "migrations"
	}
	if err := db.RunMigrations(cfg.DatabaseURL, migrationsPath); err != nil {
		slog.Error("failed to run migrations", "err", err)
		os.Exit(1)
	}

	c := collector.New(pool, cfg.TelegramAPIID, cfg.TelegramAPIHash, cfg.TelegramSession)
	if err := c.Run(ctx); err != nil {
		slog.Error("collector stopped", "err", err)
		os.Exit(1)
	}
}
