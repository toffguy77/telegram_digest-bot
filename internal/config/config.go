package config

import (
	"github.com/caarlos0/env/v11"
)

type Collector struct {
	TelegramAPIID    int    `env:"TELEGRAM_API_ID,required"`
	TelegramAPIHash  string `env:"TELEGRAM_API_HASH,required"`
	TelegramSession  string `env:"TELEGRAM_SESSION_DIR" envDefault:"./sessions"`
	DatabaseURL      string `env:"DATABASE_URL,required"`
}

type Bot struct {
	TelegramBotToken string `env:"TELEGRAM_BOT_TOKEN,required"`
	TelegramOwnerID  int64  `env:"TELEGRAM_OWNER_ID,required"`
	AnthropicAPIKey  string `env:"ANTHROPIC_API_KEY,required"`
	ClaudeModel      string `env:"CLAUDE_MODEL" envDefault:"claude-sonnet-4-5-20250929"`
	DatabaseURL      string `env:"DATABASE_URL,required"`
	ScheduleHours    string `env:"DIGEST_SCHEDULE_HOURS" envDefault:"9,21"`
	Timezone         string `env:"DIGEST_TIMEZONE" envDefault:"UTC"`
}

func LoadCollector() (Collector, error) {
	return env.ParseAs[Collector]()
}

func LoadBot() (Bot, error) {
	return env.ParseAs[Bot]()
}
