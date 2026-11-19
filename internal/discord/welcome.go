package discord

import (
	"context"
	"log/slog"

	"github.com/disgoorg/disgo/discord"
)

// Welcome DMs someone who just installed the app. Installing doesn't open a DM with the bot, and every command
// but /link only works there, so this gives them one to start from. Errors are logged: nothing waits on it.
func (b *Bot) Welcome(ctx context.Context, discordUserID int64) {
	msg, err := b.welcomeMessage(ctx, discordUserID)
	if err == nil {
		err = b.SendDM(ctx, discordUserID, msg)
	}
	if err != nil {
		slog.WarnContext(ctx, "send welcome DM", slog.Int64("discord_user", discordUserID), slog.Any("err", err))
		return
	}
	slog.InfoContext(ctx, "sent welcome DM", slog.Int64("discord_user", discordUserID))
}

func (b *Bot) welcomeMessage(ctx context.Context, discordUserID int64) (discord.MessageCreate, error) {
	linked := false
	if b.deps != nil {
		// Someone who removes the app and adds it back keeps their link.
		chars, err := b.deps.Linker.Characters(ctx, discordUserID)
		if err != nil {
			return discord.MessageCreate{}, err
		}
		linked = len(chars) > 0
	}
	return welcomeMessage(linked), nil
}

// welcomeMessage greets a new install. Its button opens the same one-time Battle.net login as Relink, so the
// login link itself is ephemeral and never sits in the DM history.
func welcomeMessage(linked bool) discord.MessageCreate {
	if linked {
		return discord.NewMessageCreateV2(discord.NewContainer(
			discord.NewTextDisplay("## Welcome back to Azeroth Digest!\n" +
				"Your Battle.net account is still linked. Run /link to see your characters and choose the " +
				"professions your digest follows, or /help for everything else."),
		).WithAccentColor(colorSuccess))
	}
	return discord.NewMessageCreateV2(discord.NewContainer(
		discord.NewTextDisplay("## Welcome to Azeroth Digest!\n"+
			"Thanks for adding it. Link your Battle.net account so Azeroth Digest knows your WoW: Forever "+
			"characters' professions and recipes. Then choose the professions you want, and your digest follows "+
			"the auction house prices behind them."),
		discord.NewActionRow(discord.NewPrimaryButton("Link Battle.net", relinkID).
			WithEmoji(discord.ComponentEmoji{Name: "🔗"})),
		discord.NewTextDisplay("-# You can also run /link any time, here or in any chat. /help lists every command."),
	).WithAccentColor(colorSuccess))
}
