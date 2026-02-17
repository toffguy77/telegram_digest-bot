package bot

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/go-telegram/bot"

	"github.com/thatguy/telegram-digest-bot/internal/db"
	"github.com/thatguy/telegram-digest-bot/internal/summarizer"
)

func (b *Bot) GenerateAndSendDigest(ctx context.Context, tgbot *bot.Bot) error {
	chatMessages, since, err := db.GetMessagesSinceLastDigest(ctx, b.pool)
	if err != nil {
		return fmt.Errorf("get messages: %w", err)
	}

	if len(chatMessages) == 0 {
		tgbot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: b.ownerID,
			Text:   "Nothing new since last digest.",
		})
		return nil
	}

	// Convert db types to summarizer types
	sumMessages := make([]summarizer.ChatMessages, len(chatMessages))
	var allMessageIDs []int64
	for i, cm := range chatMessages {
		msgs := make([]summarizer.Message, len(cm.Messages))
		for j, m := range cm.Messages {
			msgs[j] = summarizer.Message{
				SenderName: m.SenderName,
				Text:       m.Text,
			}
			allMessageIDs = append(allMessageIDs, m.ID)
		}
		sumMessages[i] = summarizer.ChatMessages{
			ChatTitle: cm.ChatTitle,
			Messages:  msgs,
		}
	}

	totalMessages := len(allMessageIDs)
	slog.Info("generating digest", "chats", len(chatMessages), "messages", totalMessages)

	summary, err := b.sum.Summarize(ctx, sumMessages)
	if err != nil {
		return fmt.Errorf("summarize: %w", err)
	}

	chunks := splitMessage(summary, 4096)
	for _, chunk := range chunks {
		_, err := tgbot.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: b.ownerID,
			Text:   chunk,
		})
		if err != nil {
			return fmt.Errorf("send message: %w", err)
		}
	}

	now := time.Now()
	if err := db.CreateDigest(ctx, b.pool, since, now, summary, allMessageIDs); err != nil {
		return fmt.Errorf("create digest: %w", err)
	}

	slog.Info("digest sent", "messages", totalMessages, "chunks", len(chunks))
	return nil
}

func splitMessage(text string, maxLen int) []string {
	if len(text) <= maxLen {
		return []string{text}
	}

	var chunks []string
	for len(text) > 0 {
		if len(text) <= maxLen {
			chunks = append(chunks, text)
			break
		}

		// Try to split on paragraph boundary
		cut := maxLen
		if idx := strings.LastIndex(text[:maxLen], "\n\n"); idx > 0 {
			cut = idx + 2
		}

		chunks = append(chunks, strings.TrimSpace(text[:cut]))
		text = strings.TrimSpace(text[cut:])
	}

	return chunks
}
