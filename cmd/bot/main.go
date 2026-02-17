package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	botpkg "github.com/thatguy/telegram-digest-bot/internal/bot"
	"github.com/thatguy/telegram-digest-bot/internal/config"
	"github.com/thatguy/telegram-digest-bot/internal/db"
	"github.com/thatguy/telegram-digest-bot/internal/summarizer"
)

func main() {
	cfg, err := config.LoadBot()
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

	sum := summarizer.New(cfg.AnthropicAPIKey, cfg.ClaudeModel)
	b := botpkg.New(pool, cfg.TelegramBotToken, cfg.TelegramOwnerID, sum, cfg.ScheduleHours, cfg.Timezone)

	if err := b.Run(ctx); err != nil {
		slog.Error("bot stopped", "err", err)
		os.Exit(1)
	}
}
