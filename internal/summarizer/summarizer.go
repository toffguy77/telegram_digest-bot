package summarizer

import (
	"context"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

type ChatMessages struct {
	ChatTitle string
	Messages  []Message
}

type Message struct {
	SenderName string
	Text       string
}

type Summarizer struct {
	client *anthropic.Client
	model  string
}

func New(apiKey, model string) *Summarizer {
	client := anthropic.NewClient(option.WithAPIKey(apiKey))
	return &Summarizer{
		client: &client,
		model:  model,
	}
}

func (s *Summarizer) Summarize(ctx context.Context, chatMessages []ChatMessages) (string, error) {
	totalMessages := 0
	for _, cm := range chatMessages {
		totalMessages += len(cm.Messages)
	}
	if totalMessages == 0 {
		return "", nil
	}

	var b strings.Builder
	for _, cm := range chatMessages {
		for _, m := range cm.Messages {
			fmt.Fprintf(&b, "[%s] %s: %s\n", cm.ChatTitle, m.SenderName, m.Text)
		}
	}

	message, err := s.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(s.model),
		MaxTokens: 4096,
		System: []anthropic.TextBlockParam{
			{Text: "Summarize Telegram messages. Be concise. Group by chat. Highlight key discussions, decisions, and action items."},
		},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(b.String())),
		},
	})
	if err != nil {
		return "", fmt.Errorf("claude api error: %w", err)
	}

	for _, block := range message.Content {
		if block.Type == "text" {
			return block.Text, nil
		}
	}

	return "", fmt.Errorf("no text content in response")
}
