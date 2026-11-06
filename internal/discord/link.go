package discord

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"azeroth-digest/internal/link"
)

// Every lookup uses the Discord user who ran the command (e.User()), never an option, so nobody can act on
// someone else's link.

func linkCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "link",
			Description:      "Link your Battle.net account to see your WoW: Forever characters and professions",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/link",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			authURL, err := d.Linker.Start(e.Ctx, callerID(e))
			if err != nil {
				slog.ErrorContext(e.Ctx, "start battle.net link", slog.Any("err", err))
				return reply(e, "Something went wrong starting the link. Try again in a minute.")
			}
			// Ephemeral: the login URL is tied to this user, so it shouldn't sit in the DM history.
			msg := discord.NewMessageCreate().
				WithContent(fmt.Sprintf("Log in with Battle.net to link your WoW: Forever characters. "+
					"The button works once and expires in %d minutes. "+
					"The bot reads your character list once and doesn't keep your login.", int(link.StateTTL.Minutes()))).
				AddActionRow(discord.NewLinkButton("Log in with Battle.net", authURL)).
				WithEphemeral(true)
			return e.CreateMessage(msg, rest.WithCtx(e.Ctx))
		},
	}
}

func unlinkCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "unlink",
			Description:      "Unlink your Battle.net account and delete your stored characters",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/unlink",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			ok, err := d.Linker.Unlink(e.Ctx, callerID(e))
			switch {
			case err != nil:
				slog.ErrorContext(e.Ctx, "unlink", slog.Any("err", err))
				return reply(e, "Something went wrong unlinking. Try again in a minute.")
			case !ok:
				return reply(e, "You don't have a linked Battle.net account.")
			default:
				return reply(e, "Unlinked. Your characters and professions are deleted.")
			}
		},
	}
}

func charactersCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "characters",
			Description:      "Show your linked WoW: Forever characters and professions",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/characters",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			chars, err := d.Linker.Characters(e.Ctx, callerID(e))
			switch {
			case err != nil:
				slog.ErrorContext(e.Ctx, "list characters", slog.Any("err", err))
				return reply(e, "Something went wrong reading your characters. Try again in a minute.")
			case len(chars) == 0:
				return reply(e, "No linked characters. Run /link to link your Battle.net account.")
			default:
				return reply(e, formatCharacters(chars))
			}
		},
	}
}

// callerID is the Discord user who ran the command, as stored in the database.
func callerID(e *handler.CommandEvent) int64 {
	return int64(e.User().ID) //nolint:gosec // snowflakes are 63-bit
}

func reply(e *handler.CommandEvent, content string) error {
	return e.CreateMessage(discord.NewMessageCreate().WithContent(content), rest.WithCtx(e.Ctx))
}

// maxMessage is Discord's limit on message content.
const maxMessage = 2000

// formatCharacters lists characters, one paragraph each, cut short to fit in a message.
func formatCharacters(chars []link.Character) string {
	var b strings.Builder
	for i, c := range chars {
		var entry strings.Builder
		name := strings.TrimSpace(c.Name + " " + c.Surname)
		fmt.Fprintf(&entry, "**%s**: level %d %s %s %s\n", name, c.Level, c.Faction, c.Race, c.Class)
		var profs []string
		for _, p := range c.Professions {
			s := fmt.Sprintf("%s %d/%d", p.Name, p.Skill, p.MaxSkill)
			profs = append(profs, s)
		}
		if len(profs) > 0 {
			fmt.Fprintf(&entry, "-# %s\n", strings.Join(profs, " · "))
		}
		more := fmt.Sprintf("…and %d more", len(chars)-i)
		if b.Len()+entry.Len()+len(more) > maxMessage {
			b.WriteString(more)
			break
		}
		b.WriteString(entry.String())
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// NotifyLinked DMs the user a summary of what was linked. Errors are logged: the link itself already succeeded.
func (b *Bot) NotifyLinked(ctx context.Context, linked link.Linked) {
	content := fmt.Sprintf("Linked %d WoW: Forever character(s):\n%s",
		len(linked.Characters), formatCharacters(linked.Characters))
	if len(content) > maxMessage {
		content = fmt.Sprintf("Linked %d WoW: Forever characters. Run /characters to see them.", len(linked.Characters))
	}
	if err := b.SendDM(ctx, linked.DiscordUserID, content); err != nil {
		slog.WarnContext(ctx, "send link summary", slog.Int64("discord_user", linked.DiscordUserID), slog.Any("err", err))
	}
}

// SendDM sends a direct message. It works for anyone who installed the app to their account, even with no
// server in common, unless they've turned off DMs from apps (Discord error 50007).
func (b *Bot) SendDM(ctx context.Context, discordUserID int64, content string) error {
	userID := snowflake.ID(discordUserID) //nolint:gosec // stored from a snowflake, so never negative
	channel, err := b.client.Rest.CreateDMChannel(userID, rest.WithCtx(ctx))
	if err != nil {
		return fmt.Errorf("open DM: %w", err)
	}
	if _, err := b.client.Rest.CreateMessage(channel.ID(), discord.NewMessageCreate().WithContent(content),
		rest.WithCtx(ctx)); err != nil {
		return fmt.Errorf("send DM: %w", err)
	}
	return nil
}
