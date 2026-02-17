package bot

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thatguy/telegram-digest-bot/internal/db"
	"github.com/thatguy/telegram-digest-bot/internal/summarizer"
)

type Bot struct {
	pool      *pgxpool.Pool
	token     string
	ownerID   int64
	sum       *summarizer.Summarizer
	schedHrs  string
	timezone  string
	tgbot     *bot.Bot
}

func New(pool *pgxpool.Pool, token string, ownerID int64, sum *summarizer.Summarizer, scheduleHours, timezone string) *Bot {
	return &Bot{
		pool:     pool,
		token:    token,
		ownerID:  ownerID,
		sum:      sum,
		schedHrs: scheduleHours,
		timezone: timezone,
	}
}

func (b *Bot) Run(ctx context.Context) error {
	opts := []bot.Option{
		bot.WithDefaultHandler(func(ctx context.Context, tgbot *bot.Bot, update *models.Update) {}),
	}

	tgbot, err := bot.New(b.token, opts...)
	if err != nil {
		return fmt.Errorf("create bot: %w", err)
	}
	b.tgbot = tgbot

	tgbot.RegisterHandler(bot.HandlerTypeMessageText, "/add", bot.MatchTypePrefix, b.handleAdd)
	tgbot.RegisterHandler(bot.HandlerTypeMessageText, "/remove", bot.MatchTypePrefix, b.handleRemove)
	tgbot.RegisterHandler(bot.HandlerTypeMessageText, "/list", bot.MatchTypePrefix, b.handleList)
	tgbot.RegisterHandler(bot.HandlerTypeMessageText, "/digest", bot.MatchTypePrefix, b.handleDigest)
	tgbot.RegisterHandler(bot.HandlerTypeMessageText, "/status", bot.MatchTypePrefix, b.handleStatus)

	if err := b.startScheduler(ctx); err != nil {
		return fmt.Errorf("start scheduler: %w", err)
	}

	slog.Info("bot starting")
	tgbot.Start(ctx)
	return nil
}

func (b *Bot) isOwner(update *models.Update) bool {
	if update.Message == nil {
		return false
	}
	return update.Message.Chat.ID == b.ownerID
}

func (b *Bot) handleAdd(ctx context.Context, tgbot *bot.Bot, update *models.Update) {
	if !b.isOwner(update) {
		return
	}

	args := strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/add"))
	parts := strings.SplitN(args, " ", 2)
	if len(parts) < 2 {
		tgbot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   "Usage: /add <chat_id> <title>",
		})
		return
	}

	chatID, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	if err != nil {
		tgbot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   fmt.Sprintf("Invalid chat ID: %s", parts[0]),
		})
		return
	}

	title := strings.TrimSpace(parts[1])
	if err := db.AddChat(ctx, b.pool, chatID, title, "group"); err != nil {
		slog.Error("failed to add chat", "error", err)
		tgbot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   fmt.Sprintf("Error adding chat: %v", err),
		})
		return
	}

	slog.Info("chat added", "chat_id", chatID, "title", title)
	tgbot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   fmt.Sprintf("Added chat %d (%s)", chatID, title),
	})
}

func (b *Bot) handleRemove(ctx context.Context, tgbot *bot.Bot, update *models.Update) {
	if !b.isOwner(update) {
		return
	}

	args := strings.TrimSpace(strings.TrimPrefix(update.Message.Text, "/remove"))
	chatID, err := strconv.ParseInt(args, 10, 64)
	if err != nil {
		tgbot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   "Usage: /remove <chat_id>",
		})
		return
	}

	if err := db.RemoveChat(ctx, b.pool, chatID); err != nil {
		slog.Error("failed to remove chat", "error", err)
		tgbot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   fmt.Sprintf("Error removing chat: %v", err),
		})
		return
	}

	slog.Info("chat removed", "chat_id", chatID)
	tgbot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   fmt.Sprintf("Removed chat %d", chatID),
	})
}

func (b *Bot) handleList(ctx context.Context, tgbot *bot.Bot, update *models.Update) {
	if !b.isOwner(update) {
		return
	}

	chats, err := db.GetChats(ctx, b.pool)
	if err != nil {
		slog.Error("failed to list chats", "error", err)
		tgbot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   fmt.Sprintf("Error listing chats: %v", err),
		})
		return
	}

	if len(chats) == 0 {
		tgbot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   "No chats tracked.",
		})
		return
	}

	var sb strings.Builder
	sb.WriteString("Tracked chats:\n")
	for _, c := range chats {
		fmt.Fprintf(&sb, "- %s (%d) [%s]\n", c.Title, c.ID, c.ChatType)
	}

	tgbot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   sb.String(),
	})
}

func (b *Bot) handleDigest(ctx context.Context, tgbot *bot.Bot, update *models.Update) {
	if !b.isOwner(update) {
		return
	}

	if err := b.GenerateAndSendDigest(ctx, tgbot); err != nil {
		slog.Error("failed to generate digest", "error", err)
		tgbot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   fmt.Sprintf("Error generating digest: %v", err),
		})
	}
}

func (b *Bot) handleStatus(ctx context.Context, tgbot *bot.Bot, update *models.Update) {
	if !b.isOwner(update) {
		return
	}

	chats, err := db.GetChats(ctx, b.pool)
	if err != nil {
		slog.Error("failed to get chats for status", "error", err)
		tgbot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: update.Message.Chat.ID,
			Text:   fmt.Sprintf("Error: %v", err),
		})
		return
	}

	msgCount, err := db.GetMessageCountSinceLastDigest(ctx, b.pool)
	if err != nil {
		slog.Error("failed to get message count", "error", err)
	}

	lastDigest, err := db.GetLastDigestTime(ctx, b.pool)
	lastDigestStr := "never"
	if err == nil {
		lastDigestStr = lastDigest.Format("2006-01-02 15:04 MST")
	}

	text := fmt.Sprintf("Tracked chats: %d\nMessages since last digest: %d\nLast digest: %s",
		len(chats), msgCount, lastDigestStr)

	tgbot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: update.Message.Chat.ID,
		Text:   text,
	})
}
