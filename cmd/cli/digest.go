package cli

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/discord"
	"azeroth-digest/internal/link"
)

type DigestCommand struct {
	Send DigestSendCommand `cmd:"" help:"Send one digest now, outside the schedule, to see how it looks."`
}

// DigestSendCommand renders a user's digest from the database and DMs it at once. It uses Discord's REST API
// only (no gateway connection), so it doesn't compete with a running serve, and it records no delivery, so the
// schedule is unaffected.
type DigestSendCommand struct {
	Token string `required:"" env:"AZDG_DISC_TOKEN" help:"Discord bot token." hidden:""`
	DB    string `default:"data/azdg.db" env:"AZDG_DB" type:"path" help:"SQLite database path."`
	User  int64  `required:"" help:"Discord user ID to send the digest to (their linked characters are used)."`
}

func (s *DigestSendCommand) Run() error {
	ctx := context.Background()
	sqlDB, err := db.Open(ctx, s.DB)
	if err != nil {
		return err
	}
	defer sqlDB.Close()

	chars, err := (&link.Linker{DB: sqlDB}).Characters(ctx, s.User)
	if err != nil {
		return err
	}
	bot, err := discord.NewBot(s.Token, nil)
	if err != nil {
		return fmt.Errorf("create discord bot: %w", err)
	}
	if err := bot.SendDigest(ctx, s.User, time.Now(), chars); err != nil {
		return err
	}
	slog.Info("digest sent", slog.Int64("discord_user", s.User), slog.Int("characters", len(chars)))
	return nil
}
