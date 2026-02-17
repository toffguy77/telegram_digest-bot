# Telegram Digest Bot - Design

Single-user Telegram digest bot. Two Go services communicate through Postgres 18. A collector ingests messages via MTProto, a bot delivers AI-generated summaries on schedule or on demand.

## System Overview

```
┌─────────────┐         ┌──────────┐         ┌─────────────┐
│  Collector   │──write──│ Postgres │──read───│    Bot      │
│  (gotd/td)   │         │    18    │         │ (Bot API)   │
│              │         │          │         │ + Claude    │
│  MTProto     │         │ messages │         │ + Scheduler │
│  userbot     │         │ chats    │         │             │
└─────────────┘         └──────────┘         └─────────────┘
```

Two independent Go services. The database is the sole integration point - no message queues, no RPC.

## Database Schema

```sql
chats (
    id          BIGINT PRIMARY KEY,     -- Telegram chat ID
    title       TEXT NOT NULL,
    chat_type   TEXT NOT NULL,          -- 'group', 'channel', 'private'
    added_at    TIMESTAMPTZ DEFAULT now()
)

messages (
    id          BIGSERIAL PRIMARY KEY,
    chat_id     BIGINT REFERENCES chats(id),
    telegram_id BIGINT NOT NULL,
    sender_name TEXT,
    text        TEXT,
    sent_at     TIMESTAMPTZ NOT NULL,
    collected_at TIMESTAMPTZ DEFAULT now(),
    UNIQUE(chat_id, telegram_id)
)

digests (
    id          BIGSERIAL PRIMARY KEY,
    created_at  TIMESTAMPTZ DEFAULT now(),
    period_start TIMESTAMPTZ NOT NULL,
    period_end   TIMESTAMPTZ NOT NULL,
    summary     TEXT NOT NULL
)

digest_messages (
    digest_id   BIGINT REFERENCES digests(id),
    message_id  BIGINT REFERENCES messages(id),
    PRIMARY KEY (digest_id, message_id)
)
```

- Raw text only, no media or attachments.
- `digests` tracks history so scheduled runs know the cutoff ("messages since last digest").
- On-demand `/digest` also creates a record so nothing gets summarized twice.

## Collector Service

Long-running Go process. Authenticates as user account via gotd/td, persists incoming messages.

**Responsibilities:**
- Authenticate with MTProto (session on disk, mounted via Docker volume)
- Listen to UpdateNewMessage / UpdateNewChannelMessage events
- Filter: only process messages from chats in the `chats` table
- Extract sender name, text, timestamp
- Upsert into `messages` (skip duplicates via unique constraint)
- Reload `chats` allowlist periodically (every 30s)

**Ignores:** media-only messages, service messages, messages from chats not in allowlist.

**Resilience:** auto-reconnect (gotd/td built-in), log errors without crashing on individual message failures, graceful shutdown on SIGTERM.

## Bot Service

Telegram Bot API for user interface, Claude for summarization, cron for scheduled delivery.

### Commands

| Command | Description |
|---------|-------------|
| `/add <chat_id or title>` | Add chat to allowlist |
| `/remove <chat_id>` | Remove chat from allowlist |
| `/list` | Show tracked chats |
| `/digest` | Generate and send digest now |
| `/status` | Stats: tracked chats, pending messages, next schedule |

### Digest Generation Flow

1. Query messages where `sent_at > last digest's period_end` (or last 24h if no prior digest), grouped by chat
2. No messages -> send "Nothing new", skip
3. Build prompt: system instructions + messages formatted as `[ChatTitle] SenderName: text`
4. Call Claude API, get combined summary
5. Split at 4096-char boundaries (break at paragraph boundaries, not mid-sentence)
6. Send message(s) to owner via Bot API
7. Write digest record + link messages in `digest_messages`

### Scheduler

`robfig/cron/v3`, timezone-aware. Configured via `DIGEST_SCHEDULE_HOURS` and `DIGEST_TIMEZONE` env vars.

### Claude Prompt

- System: "Summarize Telegram messages. Be concise. Group by chat. Highlight key discussions, decisions, and action items."
- Model: configurable via env var, default to latest Sonnet.

## Project Structure

```
telegram-digest-bot/
├── cmd/
│   ├── collector/main.go
│   └── bot/main.go
├── internal/
│   ├── db/              # Postgres connection, queries, migrations
│   ├── collector/       # MTProto listener logic
│   ├── bot/             # Bot commands, digest generation
│   ├── summarizer/      # Claude API client
│   └── config/          # Env parsing
├── migrations/          # SQL migration files
├── docker-compose.yml
├── Dockerfile.collector
├── Dockerfile.bot
├── go.mod
├── go.sum
└── .env.example
```

## Libraries

| Purpose | Library |
|---------|---------|
| MTProto | `gotd/td` |
| Bot API | `go-telegram/bot` |
| Postgres | `jackc/pgx/v5` |
| Migrations | `golang-migrate/migrate` |
| Cron | `robfig/cron/v3` |
| Claude | `anthropics/anthropic-sdk-go` |
| Config | `caarlos0/env` |

## Deployment

Docker Compose with three services: `collector`, `bot`, `db` (postgres:18-alpine). Each Go service gets its own Dockerfile. Collector mounts a volume for MTProto session persistence.

## Error Handling

**Collector:**
- Media-only messages: skip silently
- DB connection lost: retry with exponential backoff, buffer in memory (max 1000 messages)
- MTProto session expires: exit non-zero, Docker restarts (re-auth needed manually)

**Bot:**
- Claude API failure: retry once, then send error message to owner
- Response too long: truncate at last complete section before 4096 chars
- No messages since last digest: send "Nothing new" without calling Claude
- `/add` invalid chat: respond with error, don't insert

**Scheduler:**
- Overlap with recent on-demand digest: scheduled run sees no new messages, sends "Nothing new"
- Missed schedule (downtime): on startup, check if overdue and run immediately
