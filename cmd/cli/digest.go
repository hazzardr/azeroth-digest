package cli

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/discord"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/trends"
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

	Region string `default:"us" enum:"us,eu,kr,tw" env:"AZDG_REGION" help:"API region the characters are in."`
	Print  bool   `help:"Print the digest's text instead of sending it."`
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
	analyzer := &trends.Analyzer{DB: sqlDB, Region: s.Region}
	if s.Print {
		report, err := analyzer.Report(ctx, s.User, chars, time.Now())
		if err != nil {
			return err
		}
		fmt.Println(discord.DigestText(time.Now(), chars, report))
		return nil
	}
	if err := digestDelivery(analyzer, bot)(ctx, s.User, time.Now(), chars); err != nil {
		return err
	}
	slog.Info("digest sent", slog.Int64("discord_user", s.User), slog.Int("characters", len(chars)))
	return nil
}

// digestDelivery renders each digest with its trends worked out when it's sent.
func digestDelivery(analyzer *trends.Analyzer, bot *discord.Bot) digest.Deliver {
	return func(ctx context.Context, discordUserID int64, slot time.Time, chars []link.Character) error {
		report, err := analyzer.Report(ctx, discordUserID, chars, time.Now())
		if err != nil {
			return fmt.Errorf("work out trends: %w", err)
		}
		return bot.SendDigest(ctx, discordUserID, slot, chars, report)
	}
}

// reminderDelivery works out each reminder when it's due and DMs it if there's anything to say.
func reminderDelivery(analyzer *trends.Analyzer, bot *discord.Bot) digest.Remind {
	return func(ctx context.Context, discordUserID int64, partAt time.Time, chars []link.Character, first bool,
	) (bool, error) {
		r, err := analyzer.Reminder(ctx, discordUserID, chars, time.Now(), first)
		if err != nil {
			return false, fmt.Errorf("work out reminder: %w", err)
		}
		return bot.SendReminder(ctx, discordUserID, partAt, r)
	}
}
