# Telegram Digest Bot

Два Go-сервиса: **collector** собирает сообщения из Telegram-чатов через MTProto, **bot** отправляет AI-сводки по расписанию или по команде.

## Требования

- Docker и Docker Compose
- Telegram API credentials (api_id + api_hash) — получить на https://my.telegram.org
- Telegram Bot Token — создать через [@BotFather](https://t.me/BotFather)
- Anthropic API Key — получить на https://console.anthropic.com

## Быстрый старт

### 1. Создать `.env`

```bash
cp .env.example .env
```

Заполнить все значения:

| Переменная | Описание |
|---|---|
| `TELEGRAM_API_ID` | API ID приложения с my.telegram.org |
| `TELEGRAM_API_HASH` | API Hash приложения с my.telegram.org |
| `TELEGRAM_SESSION_DIR` | Папка для хранения сессии MTProto (по умолчанию `./sessions`) |
| `TELEGRAM_BOT_TOKEN` | Токен бота от BotFather |
| `TELEGRAM_OWNER_ID` | Ваш Telegram user ID (узнать: отправить любое сообщение [@userinfobot](https://t.me/userinfobot)) |
| `ANTHROPIC_API_KEY` | API-ключ Anthropic |
| `CLAUDE_MODEL` | Модель Claude (по умолчанию `claude-sonnet-4-5-20250929`) |
| `DATABASE_URL` | URL подключения к PostgreSQL |
| `DIGEST_SCHEDULE_HOURS` | Часы отправки дайджестов через запятую, 24ч формат (например `9,21`) |
| `DIGEST_TIMEZONE` | Часовой пояс для расписания (например `Europe/Moscow`) |

### 2. Первый запуск collector (аутентификация)

Collector работает как userbot — он подключается к Telegram от имени вашего аккаунта. Первый запуск требует аутентификации:

```bash
# Запустить базу данных
docker compose up db -d

# Запустить collector локально (нужен ввод кода)
TELEGRAM_AUTH_PHONE=+79001234567 go run ./cmd/collector
```

При первом запуске Telegram отправит код подтверждения. Установите его в env и перезапустите:

```bash
TELEGRAM_AUTH_PHONE=+79001234567 TELEGRAM_AUTH_CODE=12345 go run ./cmd/collector
```

После успешной аутентификации сессия сохранится в `sessions/collector.session.json`. Последующие запуски не потребуют ввода кода.

### 3. Запуск всего стека

```bash
docker compose up -d
```

Три сервиса:
- `db` — PostgreSQL 18
- `collector` — слушает сообщения из отслеживаемых чатов
- `bot` — принимает команды и отправляет дайджесты

## Использование

Все команды отправляются вашему боту в Telegram. Бот отвечает только владельцу (`TELEGRAM_OWNER_ID`).

### Добавить чат для отслеживания

```
/add <chat_id> <название>
```

Пример: `/add -1001234567890 Рабочий чат`

Chat ID можно узнать:
- Для групп/каналов: переслать сообщение из чата боту [@getidsbot](https://t.me/getidsbot)
- Или через веб-версию Telegram: в URL чата число после `#-` (добавить `-100` перед ним)

### Удалить чат

```
/remove <chat_id>
```

Пример: `/remove -1001234567890`

### Список отслеживаемых чатов

```
/list
```

### Получить дайджест сейчас

```
/digest
```

Бот соберёт все непрочитанные сообщения с момента последнего дайджеста, отправит их Claude для суммаризации и пришлёт результат.

### Статус

```
/status
```

Покажет: количество отслеживаемых чатов, сообщений с последнего дайджеста, время последнего дайджеста.

## Расписание

Дайджесты отправляются автоматически по расписанию из `DIGEST_SCHEDULE_HOURS`. Например, `9,21` означает дайджест в 9:00 и 21:00 по часовому поясу `DIGEST_TIMEZONE`.

Если бот был выключен и пропустил запланированный дайджест — при запуске он обнаружит это и отправит дайджест сразу.

## Запуск без Docker

```bash
# Запустить PostgreSQL отдельно
docker compose up db -d

# Collector
DATABASE_URL=postgres://digest:digest@localhost:5432/digest_bot?sslmode=disable \
TELEGRAM_API_ID=... TELEGRAM_API_HASH=... \
go run ./cmd/collector

# Bot (в отдельном терминале)
DATABASE_URL=postgres://digest:digest@localhost:5432/digest_bot?sslmode=disable \
TELEGRAM_BOT_TOKEN=... TELEGRAM_OWNER_ID=... ANTHROPIC_API_KEY=... \
go run ./cmd/bot
```

## Структура проекта

```
cmd/
  collector/main.go     — точка входа collector
  bot/main.go           — точка входа bot
internal/
  config/               — парсинг переменных окружения
  db/                   — подключение к Postgres, запросы, миграции
  collector/            — MTProto слушатель (gotd/td)
  bot/                  — обработка команд, генерация дайджестов, планировщик
  summarizer/           — клиент Claude API
migrations/             — SQL-миграции
```

## Решение проблем

**Collector не запускается / ошибка авторизации:**
Удалите `sessions/collector.session.json` и пройдите аутентификацию заново.

**Бот не отвечает на команды:**
Проверьте что `TELEGRAM_OWNER_ID` совпадает с вашим user ID (не chat ID группы).

**"Nothing new since last digest":**
Нет новых сообщений в отслеживаемых чатах с момента последнего дайджеста. Проверьте что collector запущен и чаты добавлены через `/add`.

**Ошибка Claude API:**
Проверьте `ANTHROPIC_API_KEY` и что модель `CLAUDE_MODEL` существует.
