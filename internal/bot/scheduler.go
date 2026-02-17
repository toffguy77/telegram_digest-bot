package bot

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/robfig/cron/v3"

	"github.com/thatguy/telegram-digest-bot/internal/db"
)

func (b *Bot) startScheduler(ctx context.Context) error {
	if b.schedHrs == "" {
		slog.Info("no schedule configured, skipping scheduler")
		return nil
	}

	loc, err := time.LoadLocation(b.timezone)
	if err != nil {
		return fmt.Errorf("invalid timezone %q: %w", b.timezone, err)
	}

	hours, err := parseHours(b.schedHrs)
	if err != nil {
		return fmt.Errorf("parse schedule hours: %w", err)
	}

	c := cron.New(cron.WithLocation(loc))

	for _, hour := range hours {
		h := hour
		spec := fmt.Sprintf("0 %d * * *", h)
		_, err := c.AddFunc(spec, func() {
			slog.Info("scheduled digest triggered", "hour", h)
			if err := b.GenerateAndSendDigest(ctx, b.tgbot); err != nil {
				slog.Error("scheduled digest failed", "error", err)
			}
		})
		if err != nil {
			return fmt.Errorf("add cron job for hour %d: %w", h, err)
		}
		slog.Info("digest scheduled", "hour", h, "timezone", b.timezone)
	}

	// Check if a digest is overdue.
	go b.checkOverdue(ctx, hours, loc)

	c.Start()

	go func() {
		<-ctx.Done()
		c.Stop()
	}()

	return nil
}

func (b *Bot) checkOverdue(ctx context.Context, hours []int, loc *time.Location) {
	lastDigest, err := db.GetLastDigestTime(ctx, b.pool)
	if err != nil {
		return
	}

	minGap := smallestGap(hours)
	overdueDuration := time.Duration(minGap) * time.Hour

	if time.Since(lastDigest) > overdueDuration {
		slog.Info("digest is overdue, running now",
			"last_digest", lastDigest.Format(time.RFC3339),
			"overdue_threshold", overdueDuration)
		if err := b.GenerateAndSendDigest(ctx, b.tgbot); err != nil {
			slog.Error("overdue digest failed", "err", err)
		}
	}
}

func parseHours(s string) ([]int, error) {
	parts := strings.Split(s, ",")
	hours := make([]int, 0, len(parts))
	for _, p := range parts {
		h, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			return nil, fmt.Errorf("invalid hour %q: %w", p, err)
		}
		if h < 0 || h > 23 {
			return nil, fmt.Errorf("hour %d out of range (0-23)", h)
		}
		hours = append(hours, h)
	}
	sort.Ints(hours)
	return hours, nil
}

func smallestGap(hours []int) int {
	if len(hours) <= 1 {
		return 24
	}
	minGap := math.MaxInt
	for i := 1; i < len(hours); i++ {
		gap := hours[i] - hours[i-1]
		if gap < minGap {
			minGap = gap
		}
	}
	wrapGap := 24 - hours[len(hours)-1] + hours[0]
	if wrapGap < minGap {
		minGap = wrapGap
	}
	return minGap
}
