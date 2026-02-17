package db

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Chat struct {
	ID       int64
	Title    string
	ChatType string
	AddedAt  time.Time
}

type Message struct {
	ID         int64
	ChatID     int64
	TelegramID int64
	SenderName string
	Text       string
	SentAt     time.Time
}

type ChatMessages struct {
	ChatTitle string
	Messages  []Message
}

func InsertMessage(ctx context.Context, pool *pgxpool.Pool, chatID, telegramID int64, senderName, text string, sentAt time.Time) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO messages (chat_id, telegram_id, sender_name, text, sent_at)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (chat_id, telegram_id) DO NOTHING`,
		chatID, telegramID, senderName, text, sentAt,
	)
	return err
}

func GetChats(ctx context.Context, pool *pgxpool.Pool) ([]Chat, error) {
	rows, err := pool.Query(ctx, `SELECT id, title, chat_type, added_at FROM chats ORDER BY added_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var chats []Chat
	for rows.Next() {
		var c Chat
		if err := rows.Scan(&c.ID, &c.Title, &c.ChatType, &c.AddedAt); err != nil {
			return nil, err
		}
		chats = append(chats, c)
	}
	return chats, rows.Err()
}

func GetChatIDs(ctx context.Context, pool *pgxpool.Pool) (map[int64]bool, error) {
	rows, err := pool.Query(ctx, `SELECT id FROM chats`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := make(map[int64]bool)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}

func AddChat(ctx context.Context, pool *pgxpool.Pool, id int64, title, chatType string) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO chats (id, title, chat_type) VALUES ($1, $2, $3)
		 ON CONFLICT (id) DO UPDATE SET title = EXCLUDED.title`,
		id, title, chatType,
	)
	return err
}

func RemoveChat(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	_, err := pool.Exec(ctx, `DELETE FROM chats WHERE id = $1`, id)
	return err
}

func GetMessagesSinceLastDigest(ctx context.Context, pool *pgxpool.Pool) ([]ChatMessages, time.Time, error) {
	// Find the last digest's period_end, or default to 24h ago
	var since time.Time
	err := pool.QueryRow(ctx, `SELECT period_end FROM digests ORDER BY created_at DESC LIMIT 1`).Scan(&since)
	if err != nil {
		since = time.Now().Add(-24 * time.Hour)
	}

	rows, err := pool.Query(ctx,
		`SELECT m.id, m.chat_id, m.telegram_id, m.sender_name, m.text, m.sent_at, c.title
		 FROM messages m
		 JOIN chats c ON c.id = m.chat_id
		 WHERE m.sent_at > $1
		 ORDER BY c.title, m.sent_at`, since)
	if err != nil {
		return nil, since, err
	}
	defer rows.Close()

	chatMap := make(map[string]*ChatMessages)
	var order []string
	for rows.Next() {
		var m Message
		var chatTitle string
		if err := rows.Scan(&m.ID, &m.ChatID, &m.TelegramID, &m.SenderName, &m.Text, &m.SentAt, &chatTitle); err != nil {
			return nil, since, err
		}
		if _, ok := chatMap[chatTitle]; !ok {
			chatMap[chatTitle] = &ChatMessages{ChatTitle: chatTitle}
			order = append(order, chatTitle)
		}
		chatMap[chatTitle].Messages = append(chatMap[chatTitle].Messages, m)
	}
	if err := rows.Err(); err != nil {
		return nil, since, err
	}

	result := make([]ChatMessages, 0, len(order))
	for _, title := range order {
		result = append(result, *chatMap[title])
	}
	return result, since, nil
}

func CreateDigest(ctx context.Context, pool *pgxpool.Pool, periodStart, periodEnd time.Time, summary string, messageIDs []int64) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var digestID int64
	err = tx.QueryRow(ctx,
		`INSERT INTO digests (period_start, period_end, summary) VALUES ($1, $2, $3) RETURNING id`,
		periodStart, periodEnd, summary,
	).Scan(&digestID)
	if err != nil {
		return err
	}

	if len(messageIDs) > 0 {
		batch := &pgx.Batch{}
		for _, msgID := range messageIDs {
			batch.Queue(`INSERT INTO digest_messages (digest_id, message_id) VALUES ($1, $2)`, digestID, msgID)
		}
		br := tx.SendBatch(ctx, batch)
		if err := br.Close(); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func GetMessageCountSinceLastDigest(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	var since time.Time
	err := pool.QueryRow(ctx, `SELECT period_end FROM digests ORDER BY created_at DESC LIMIT 1`).Scan(&since)
	if err != nil {
		since = time.Now().Add(-24 * time.Hour)
	}

	var count int
	err = pool.QueryRow(ctx, `SELECT COUNT(*) FROM messages WHERE sent_at > $1`, since).Scan(&count)
	return count, err
}

func GetLastDigestTime(ctx context.Context, pool *pgxpool.Pool) (time.Time, error) {
	var t time.Time
	err := pool.QueryRow(ctx, `SELECT created_at FROM digests ORDER BY created_at DESC LIMIT 1`).Scan(&t)
	return t, err
}
