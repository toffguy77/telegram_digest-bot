package collector

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/tg"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thatguy/telegram-digest-bot/internal/db"
)

type Collector struct {
	pool       *pgxpool.Pool
	apiID      int
	apiHash    string
	sessionDir string

	allowMu   sync.RWMutex
	allowlist map[int64]bool
}

func New(pool *pgxpool.Pool, apiID int, apiHash string, sessionDir string) *Collector {
	return &Collector{
		pool:       pool,
		apiID:      apiID,
		apiHash:    apiHash,
		sessionDir: sessionDir,
		allowlist:  make(map[int64]bool),
	}
}

func (c *Collector) Run(ctx context.Context) error {
	// Load initial allowlist.
	if err := c.refreshAllowlist(ctx); err != nil {
		return err
	}

	// Start background allowlist refresh.
	go c.refreshLoop(ctx)

	dispatcher := tg.NewUpdateDispatcher()
	updatesManager := updates.New(updates.Config{
		Handler: dispatcher,
	})

	dispatcher.OnNewMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateNewMessage) error {
		msg, ok := u.Message.(*tg.Message)
		if !ok || msg.Out {
			return nil
		}
		return c.handleMessage(ctx, e, msg)
	})

	dispatcher.OnNewChannelMessage(func(ctx context.Context, e tg.Entities, u *tg.UpdateNewChannelMessage) error {
		msg, ok := u.Message.(*tg.Message)
		if !ok || msg.Out {
			return nil
		}
		return c.handleMessage(ctx, e, msg)
	})

	sessionPath := filepath.Join(c.sessionDir, "collector.session.json")
	client := telegram.NewClient(c.apiID, c.apiHash, telegram.Options{
		SessionStorage: &telegram.FileSessionStorage{Path: sessionPath},
		UpdateHandler:  updatesManager,
	})

	slog.Info("starting collector")
	return client.Run(ctx, func(ctx context.Context) error {
		flow := auth.NewFlow(
			auth.Env("TELEGRAM_AUTH_", auth.CodeAuthenticatorFunc(
				func(ctx context.Context, _ *tg.AuthSentCode) (string, error) {
					return "", fmt.Errorf("auth code required: set TELEGRAM_AUTH_CODE env var and restart")
				},
			)),
			auth.SendCodeOptions{},
		)
		if err := client.Auth().IfNecessary(ctx, flow); err != nil {
			return err
		}

		self, err := client.Self(ctx)
		if err != nil {
			return err
		}
		slog.Info("authenticated", "user_id", self.ID, "username", self.Username)

		return updatesManager.Run(ctx, client.API(), self.ID, updates.AuthOptions{
			IsBot: false,
		})
	})
}

func (c *Collector) handleMessage(ctx context.Context, e tg.Entities, msg *tg.Message) error {
	chatID := extractChatID(msg.PeerID)
	if chatID == 0 {
		return nil
	}

	c.allowMu.RLock()
	allowed := c.allowlist[chatID]
	c.allowMu.RUnlock()
	if !allowed {
		return nil
	}

	text := msg.Message
	if text == "" {
		return nil
	}

	senderName := extractSenderName(e, msg)
	sentAt := time.Unix(int64(msg.Date), 0)

	if err := db.InsertMessage(ctx, c.pool, chatID, int64(msg.ID), senderName, text, sentAt); err != nil {
		slog.Error("failed to insert message", "chat_id", chatID, "msg_id", msg.ID, "err", err)
		return nil
	}

	slog.Debug("saved message", "chat_id", chatID, "msg_id", msg.ID, "sender", senderName)
	return nil
}

func extractChatID(peer tg.PeerClass) int64 {
	switch p := peer.(type) {
	case *tg.PeerUser:
		return p.UserID
	case *tg.PeerChat:
		return p.ChatID
	case *tg.PeerChannel:
		return p.ChannelID
	default:
		return 0
	}
}

func extractSenderName(e tg.Entities, msg *tg.Message) string {
	if msg.FromID != nil {
		switch from := msg.FromID.(type) {
		case *tg.PeerUser:
			if u, ok := e.Users[from.UserID]; ok {
				name := u.FirstName
				if u.LastName != "" {
					name += " " + u.LastName
				}
				return name
			}
		case *tg.PeerChannel:
			if ch, ok := e.Channels[from.ChannelID]; ok {
				return ch.Title
			}
		case *tg.PeerChat:
			if ch, ok := e.Chats[from.ChatID]; ok {
				return ch.Title
			}
		}
	}
	return "Unknown"
}

func (c *Collector) refreshAllowlist(ctx context.Context) error {
	ids, err := db.GetChatIDs(ctx, c.pool)
	if err != nil {
		return err
	}
	c.allowMu.Lock()
	c.allowlist = ids
	c.allowMu.Unlock()
	slog.Info("refreshed allowlist", "count", len(ids))
	return nil
}

func (c *Collector) refreshLoop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.refreshAllowlist(ctx); err != nil {
				slog.Error("failed to refresh allowlist", "err", err)
			}
		}
	}
}
