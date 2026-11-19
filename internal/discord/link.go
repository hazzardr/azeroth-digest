package discord

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/link"
)

// Every lookup uses the Discord user who sent the interaction (e.User()), never an option or a custom ID, so
// nobody can act on someone else's link.

const (
	welcomeIntro = "## Account linked!\n" +
		"Welcome to Azeroth Digest. These are the WoW: Forever characters on your Battle.net account. " +
		"Choose the professions you want in your digest, and it will follow the auction house prices behind " +
		"those recipes. Change them any time with /link, and choose when the digest arrives with /schedule."
	charactersIntro = "## Your characters"
	savedIntro      = "## Your characters\n✅ Saved. Your digest follows auction house prices for the ticked " +
		"professions. Choose when it arrives with /schedule."
)

// linkContexts lets /link run in any chat, not just the bot's DM. Installing the app doesn't open a DM with the
// bot, so someone whose welcome DM didn't arrive would otherwise have nowhere to start. Outside the bot's DM
// every reply is ephemeral; once they link, NotifyLinked opens the DM, where the other commands work.
var linkContexts = []discord.InteractionContextType{
	discord.InteractionContextTypeBotDM,
	discord.InteractionContextTypePrivateChannel,
	discord.InteractionContextTypeGuild,
}

func linkCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "link",
			Description:      "Link Battle.net, or see your linked characters and choose your digest's professions",
			IntegrationTypes: userInstall,
			Contexts:         linkContexts,
		},
		Path: "/link",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			// Outside the bot's DM, only the user sees the reply: it's their characters and login.
			private := e.Context() != discord.InteractionContextTypeBotDM
			send := func(msg discord.MessageCreate) error {
				if private {
					msg = msg.WithEphemeral(true)
				}
				return e.CreateMessage(msg, rest.WithCtx(e.Ctx))
			}
			userID := callerID(e.User())
			// A link always stores at least one character (no characters fails the link), so having characters
			// is being linked.
			chars, err := d.Linker.Characters(e.Ctx, userID)
			if err != nil {
				slog.ErrorContext(e.Ctx, "list characters", slog.Any("err", err))
				return send(discord.NewMessageCreate().
					WithContent("Something went wrong reading your account. Try again in a minute."))
			}
			if len(chars) > 0 {
				return send(discord.NewMessageCreateV2(characterCard(charactersIntro, chars)...))
			}
			msg, err := loginMessage(e.Ctx, d, userID)
			if err != nil {
				return send(discord.NewMessageCreate().
					WithContent("Something went wrong starting the link. Try again in a minute."))
			}
			return send(msg)
		},
	}
}

// loginMessage is the "Log in with Battle.net" card, starting a new link for the user.
func loginMessage(ctx context.Context, d *Deps, userID int64) (discord.MessageCreate, error) {
	authURL, err := d.Linker.Start(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "start battle.net link", slog.Any("err", err))
		return discord.MessageCreate{}, err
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
	return discord.NewMessageCreateV2(card).WithEphemeral(true), nil
}

// ephemeral is a short reply to a button or modal that only the user sees.
func ephemeral(content string) discord.MessageCreate {
	return discord.NewMessageCreate().WithContent(content).WithEphemeral(true)
}

// registerLinkHandlers adds the character card's Relink and Unlink buttons, and the unlink confirmation.
func registerLinkHandlers(r *handler.Mux, d *Deps) {
	r.ButtonComponent(relinkID, func(_ discord.ButtonInteractionData, e *handler.ComponentEvent) error {
		msg, err := loginMessage(e.Ctx, d, callerID(e.User()))
		if err != nil {
			msg = ephemeral("Something went wrong starting the link. Try again in a minute.")
		}
		return e.CreateMessage(msg, rest.WithCtx(e.Ctx))
	})

	r.ButtonComponent(unlinkID, func(_ discord.ButtonInteractionData, e *handler.ComponentEvent) error {
		card := discord.NewContainer(
			discord.NewTextDisplay("## Unlink Battle.net?\nThis deletes your characters, profession choices and "+
				"digest schedule, and the digest stops. You can link again any time with /link."),
			discord.NewActionRow(discord.NewDangerButton("Unlink and delete", confirmUnlinkID)),
		).WithAccentColor(colorDanger)
		return e.CreateMessage(discord.NewMessageCreateV2(card).WithEphemeral(true), rest.WithCtx(e.Ctx))
	})

	r.ButtonComponent(confirmUnlinkID, func(_ discord.ButtonInteractionData, e *handler.ComponentEvent) error {
		text := "Unlinked. Your characters, profession choices and digest schedule are deleted."
		ok, err := d.Linker.Unlink(e.Ctx, callerID(e.User()))
		switch {
		case err != nil:
			slog.ErrorContext(e.Ctx, "unlink", slog.Any("err", err))
			text = "Something went wrong unlinking. Try again in a minute."
		case !ok:
			text = "You don't have a linked Battle.net account."
		}
		// Replace the confirmation, so its button can't be pressed again.
		return e.UpdateMessage(discord.NewMessageUpdateV2(discord.NewContainer(discord.NewTextDisplay(text))),
			rest.WithCtx(e.Ctx))
	})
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
		if len(chars) == 0 {
			return e.CreateMessage(ephemeral("Your Battle.net account isn't linked. Run /link to link it."),
				rest.WithCtx(e.Ctx))
		}
		if picked, _ := choosable(chars); len(picked) == 0 {
			return e.CreateMessage(discord.NewMessageCreate().
				WithContent("None of your linked characters has a profession yet. Relink after learning one.").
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
		// Discord answering 4xx means it refused the message. No answer, or a 5xx, and it may have been posted.
		if rerr := (*rest.Error)(nil); errors.As(err, &rerr) && rerr.Response != nil &&
			rerr.Response.StatusCode < http.StatusInternalServerError {
			return fmt.Errorf("send DM: %w", err)
		}
		return fmt.Errorf("send DM: %w: %w", digest.ErrMaybeSent, err)
	}
	return nil
}
