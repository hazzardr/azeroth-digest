package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"azeroth-digest/internal/link"
)

// Every lookup uses the Discord user who sent the interaction (e.User()), never an option or a custom ID, so
// nobody can act on someone else's link.

const (
	welcomeIntro = "## Account linked!\n" +
		"Welcome to Azeroth Digest. These are the WoW: Forever characters on your Battle.net account. " +
		"Choose the professions you want in your digest, and it will follow the auction house prices behind " +
		"those recipes. Change them any time with /characters, and choose when the digest arrives with /schedule."
	charactersIntro = "## Your characters"
	savedIntro      = "## Your characters\n✅ Saved. Your digest follows auction house prices for the ticked " +
		"professions. Choose when it arrives with /schedule."
)

func linkCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "link",
			Description:      "Link Battle.net so your digest can track auction house prices for your recipes",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/link",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			authURL, err := d.Linker.Start(e.Ctx, callerID(e.User()))
			if err != nil {
				slog.ErrorContext(e.Ctx, "start battle.net link", slog.Any("err", err))
				return reply(e, "Something went wrong starting the link. Try again in a minute.")
			}
			card := discord.NewContainer(
				discord.NewTextDisplay("## Link your Battle.net account\n"+
					"Log in with Battle.net so Azeroth Digest knows your WoW: Forever characters' professions and "+
					"recipes. Your digest then tracks auction house prices for the crafts and materials behind them."),
				discord.NewSmallSeparator(),
				discord.NewTextDisplay(fmt.Sprintf("-# The button works once and expires in %d minutes. "+
					"Azeroth Digest reads your character list once and never keeps your Battle.net login.",
					int(link.StateTTL.Minutes()))),
				discord.NewActionRow(discord.NewLinkButton("Log in with Battle.net", authURL)),
			).WithAccentColor(colorSuccess)
			// Ephemeral: the login URL is tied to this user, so it shouldn't stay in the DM history.
			msg := discord.NewMessageCreateV2(card).WithEphemeral(true)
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
			ok, err := d.Linker.Unlink(e.Ctx, callerID(e.User()))
			switch {
			case err != nil:
				slog.ErrorContext(e.Ctx, "unlink", slog.Any("err", err))
				return reply(e, "Something went wrong unlinking. Try again in a minute.")
			case !ok:
				return reply(e, "You don't have a linked Battle.net account.")
			default:
				return reply(e, "Unlinked. Your characters, professions and digest choices are deleted.")
			}
		},
	}
}

func charactersCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "characters",
			Description:      "Show your characters and choose which professions your digest tracks",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/characters",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			chars, err := d.Linker.Characters(e.Ctx, callerID(e.User()))
			switch {
			case err != nil:
				slog.ErrorContext(e.Ctx, "list characters", slog.Any("err", err))
				return reply(e, "Something went wrong reading your characters. Try again in a minute.")
			case len(chars) == 0:
				return reply(e, "No linked characters. Run /link to link your Battle.net account.")
			default:
				return e.CreateMessage(discord.NewMessageCreateV2(characterCard(charactersIntro, chars)...),
					rest.WithCtx(e.Ctx))
			}
		},
	}
}

// registerDigestHandlers adds the "Choose professions" button and the modal it opens.
func registerDigestHandlers(r *handler.Mux, d *Deps) {
	r.ButtonComponent(chooseProfessionsID, func(_ discord.ButtonInteractionData, e *handler.ComponentEvent) error {
		chars, err := d.Linker.Characters(e.Ctx, callerID(e.User()))
		if err != nil {
			slog.ErrorContext(e.Ctx, "list characters for modal", slog.Any("err", err))
			return e.CreateMessage(discord.NewMessageCreate().
				WithContent("Something went wrong reading your characters. Try again in a minute.").
				WithEphemeral(true), rest.WithCtx(e.Ctx))
		}
		if picked, _ := choosable(chars); len(picked) == 0 {
			return e.CreateMessage(discord.NewMessageCreate().
				WithContent("None of your linked characters has a profession yet. Run /link after learning one.").
				WithEphemeral(true), rest.WithCtx(e.Ctx))
		}
		return e.Modal(professionsModal(chars), rest.WithCtx(e.Ctx))
	})

	r.Modal(saveProfessionsID, func(e *handler.ModalEvent) error {
		userID := callerID(e.User())
		if err := d.Linker.SaveChoices(e.Ctx, userID, modalChoices(e.Data)); err != nil {
			slog.ErrorContext(e.Ctx, "save digest choices", slog.Any("err", err))
			return e.CreateMessage(discord.NewMessageCreate().
				WithContent("Something went wrong saving your choices. Try again in a minute.").
				WithEphemeral(true), rest.WithCtx(e.Ctx))
		}
		chars, err := d.Linker.Characters(e.Ctx, userID)
		if err != nil {
			slog.ErrorContext(e.Ctx, "list characters after save", slog.Any("err", err))
			return e.CreateMessage(discord.NewMessageCreate().WithContent("✅ Saved.").WithEphemeral(true),
				rest.WithCtx(e.Ctx))
		}
		// Redraw the card the button was on, so the ticks match what was saved.
		return e.UpdateMessage(discord.NewMessageUpdateV2(characterCard(savedIntro, chars)...), rest.WithCtx(e.Ctx))
	})
}

// callerID is the Discord user who sent the interaction, as stored in the database.
func callerID(u discord.User) int64 {
	return int64(u.ID) //nolint:gosec // snowflakes are 63-bit
}

func reply(e *handler.CommandEvent, content string) error {
	return e.CreateMessage(discord.NewMessageCreate().WithContent(content), rest.WithCtx(e.Ctx))
}

// NotifyLinked DMs the user their characters with a button to choose digest professions. Errors are logged:
// the link itself already succeeded.
func (b *Bot) NotifyLinked(ctx context.Context, linked link.Linked) {
	if err := b.notifyLinked(ctx, linked.DiscordUserID); err != nil {
		slog.WarnContext(ctx, "send link summary", slog.Int64("discord_user", linked.DiscordUserID), slog.Any("err", err))
	}
}

func (b *Bot) notifyLinked(ctx context.Context, discordUserID int64) error {
	if b.deps == nil {
		return errors.New("bot built without dependencies")
	}
	chars, err := b.deps.Linker.Characters(ctx, discordUserID) // includes saved choices from earlier links
	if err != nil {
		return err
	}
	return b.SendDM(ctx, discordUserID, discord.NewMessageCreateV2(characterCard(welcomeIntro, chars)...))
}

// SendDM sends a direct message. It works for anyone who installed the app to their account, even with no
// server in common, unless they've turned off DMs from apps (Discord error 50007).
func (b *Bot) SendDM(ctx context.Context, discordUserID int64, msg discord.MessageCreate) error {
	userID := snowflake.ID(discordUserID) //nolint:gosec // stored from a snowflake, so never negative
	channel, err := b.client.Rest.CreateDMChannel(userID, rest.WithCtx(ctx))
	if err != nil {
		return fmt.Errorf("open DM: %w", err)
	}
	if _, err := b.client.Rest.CreateMessage(channel.ID(), msg, rest.WithCtx(ctx)); err != nil {
		return fmt.Errorf("send DM: %w", err)
	}
	return nil
}
