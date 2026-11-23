package discord

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"

	"azeroth-digest/internal/addon"
)

const (
	addonOption = "do"
	addonNew    = "new"
	addonOff    = "off"
)

// addonCommand is /addon: a token for the addon's sync, which brings the bot's trends and the user's digest into
// the game. The first run makes one; after that it says when the token was made and last used, and do:
// replaces it or turns it off.
func addonCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "addon",
			Description:      "A token for the Azeroth Digest addon's sync, to see these trends in the game",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:        addonOption,
					Description: "Leave it out to see your token's status",
					Choices: []discord.ApplicationCommandOptionChoiceString{
						{Name: "New token (the old one stops working)", Value: addonNew},
						{Name: "Turn off (delete my token)", Value: addonOff},
					},
				},
			},
		},
		Path: "/addon",
		HandleFunc: func(data discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			return handleAddon(d, data, e)
		},
	}
}

// replyPrivately is a reply only the user sees, which leaves no copy in the DM's history once dismissed.
func replyPrivately(e *handler.CommandEvent, content string) error {
	return e.CreateMessage(discord.NewMessageCreate().WithContent(content).WithEphemeral(true), rest.WithCtx(e.Ctx))
}

func handleAddon(d *Deps, data discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
	userID := callerID(e.User())
	choice, _ := data.OptString(addonOption)
	if choice == addonOff {
		gone, err := addon.Revoke(e.Ctx, d.Linker.DB, userID)
		if err != nil {
			slog.ErrorContext(e.Ctx, "revoke addon token", slog.Any("err", err))
			return replyPrivately(e, "Something went wrong deleting your token. Try again in a minute.")
		}
		if !gone {
			return replyPrivately(e, "You have no addon token. `/addon` makes one.")
		}
		return replyPrivately(e, "🔒 Your addon token is deleted: the sync can't download with it any more.")
	}
	if choice != addonNew {
		info, ok, err := addon.Token(e.Ctx, d.Linker.DB, userID)
		if err != nil {
			slog.ErrorContext(e.Ctx, "get addon token", slog.Any("err", err))
			return replyPrivately(e, "Something went wrong reading your token. Try again in a minute.")
		}
		if ok {
			return replyPrivately(e, addonStatus(info))
		}
	}
	token, err := addon.Issue(e.Ctx, d.Linker.DB, userID, e.User().Username, time.Now())
	switch {
	case errors.Is(err, addon.ErrNotLinked):
		return replyPrivately(e, "Link your Battle.net account with /link first: the addon shows your digest, "+
			"which follows your characters.")
	case err != nil:
		slog.ErrorContext(e.Ctx, "issue addon token", slog.Any("err", err))
		return replyPrivately(e, "Something went wrong making your token. Try again in a minute.")
	}
	slog.InfoContext(e.Ctx, "addon token issued", slog.String("client", addon.ClientName(e.User().Username)))
	return replyPrivately(e, addonTokenText(d.BaseURL, token))
}

// addonTokenText is the reply with a new token: what to put in the sync's settings.
func addonTokenText(baseURL, token string) string {
	return "🔑 **Your addon token.** This is the only time it's shown, so copy it now; only you can see this " +
		"message.\n```\n" + token + "\n```\n" +
		"Put these in your sync's settings file (`addon-sync.env`):\n```\nAZDG_ADDON_URL=" + baseURL +
		"\nAZDG_ADDON_TOKEN=" + token + "\n```\n" +
		"-# Lost it, or think someone else has it? `/addon do:New token` makes another, and this one stops " +
		"working. Setting it up: docs/addon-sync-linux.md in the bot's repo."
}

// addonStatus is the reply for someone who has a token: when it was made and last used.
func addonStatus(info addon.TokenInfo) string {
	used := "Not used yet."
	if !info.LastUsed.IsZero() {
		used = fmt.Sprintf("Last used <t:%d:R>.", info.LastUsed.Unix())
	}
	return fmt.Sprintf("🔑 You have an addon token, made <t:%d:D>. %s\n"+
		"-# The bot keeps only a fingerprint of it, so it can't show it again. `/addon do:New token` makes a "+
		"new one (the old one stops working); `/addon do:Turn off` deletes it.", info.Created.Unix(), used)
}
