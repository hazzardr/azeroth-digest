package cli

import (
	"fmt"
	"log/slog"

	"azeroth-digest/internal/discord"
)

type BotCommand struct {
	Sync SyncCommand `cmd:"" help:"Sync the Discord Application Commands. Necessary when adding a new slash command."`
}

type SyncCommand struct {
	Token string `required:"true" env:"AZDG_DISC_TOKEN" help:"Discord bot token."`
}

func (s *SyncCommand) Run() error {
	b, err := discord.NewBot(s.Token, nil)
	if err != nil {
		return fmt.Errorf("failed to create discord bot: %w", err)
	}
	err = b.SyncCommands()
	if err != nil {
		return fmt.Errorf("failed to sync commands: %w", err)
	}
	slog.Info("discord command sync successful")
	return nil
}
