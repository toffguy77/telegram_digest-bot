CREATE TABLE IF NOT EXISTS chats (
    id          BIGINT PRIMARY KEY,
    title       TEXT NOT NULL,
    chat_type   TEXT NOT NULL,
    added_at    TIMESTAMPTZ DEFAULT now()
);

CREATE TABLE IF NOT EXISTS messages (
    id           BIGSERIAL PRIMARY KEY,
    chat_id      BIGINT REFERENCES chats(id),
    telegram_id  BIGINT NOT NULL,
    sender_name  TEXT,
    text         TEXT,
    sent_at      TIMESTAMPTZ NOT NULL,
    collected_at TIMESTAMPTZ DEFAULT now(),
    UNIQUE(chat_id, telegram_id)
);

CREATE INDEX IF NOT EXISTS idx_messages_sent_at ON messages(sent_at);
CREATE INDEX IF NOT EXISTS idx_messages_chat_id ON messages(chat_id);

CREATE TABLE IF NOT EXISTS digests (
    id           BIGSERIAL PRIMARY KEY,
    created_at   TIMESTAMPTZ DEFAULT now(),
    period_start TIMESTAMPTZ NOT NULL,
    period_end   TIMESTAMPTZ NOT NULL,
    summary      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS digest_messages (
    digest_id  BIGINT REFERENCES digests(id),
    message_id BIGINT REFERENCES messages(id),
    PRIMARY KEY (digest_id, message_id)
);
