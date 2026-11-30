package discord

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"azeroth-digest/internal/link"
	"azeroth-digest/internal/metrics"
	"azeroth-digest/internal/trends"
)

type SlashCommand struct {
	Metadata   discord.ApplicationCommandCreate
	Path       string
	HandleFunc handler.SlashCommandHandler
}

// Deps are what the command handlers need. Syncing commands passes nil: it only reads their metadata.
type Deps struct {
	Linker *link.Linker
	// Analyzer works out the trends for /digest.
	Analyzer *trends.Analyzer
	// ItemIcon is an item's icon URL, "" for none, for the icons digests show next to items. It's cached, so
	// Battle.net is asked once per item. Nil shows only icons the bot has already uploaded.
	ItemIcon func(ctx context.Context, itemID int64) (string, error)
	// BaseURL is the bot's public URL, which /addon tells users to sync from.
	BaseURL string

	emoji *itemEmoji // set by NewBot
}

func commandList(d *Deps) []SlashCommand {
	return []SlashCommand{
		pingCommand,
		linkCommand(d),
		scheduleCommand(d),
		muteCommand(d),
		digestCommand(d),
		timingCommand(d),
		flipsCommand(d),
		planCommand(d),
		nowCommand(d),
		shoppingCommand(d),
		cratesCommand(d),
		writsCommand(d),
		remindCommand(d),
		addonCommand(d),
		helpCommand,
	}
}

// The bot is DM-only: users install it to their own account (not to a server) and use its commands in their DM
// with the bot. Every command sets both fields; TestCommandsAreDMOnly enforces it. /link alone also runs
// elsewhere (linkContexts), as the way in.
var (
	userInstall = []discord.ApplicationIntegrationType{discord.ApplicationIntegrationTypeUserInstall}
	botDMOnly   = []discord.InteractionContextType{discord.InteractionContextTypeBotDM}
)

type Bot struct {
	client   *bot.Client
	commands []SlashCommand
	deps     *Deps
	emoji    *itemEmoji
	// publicKey checks the signature on Discord's webhook events. Connect reads it from the application.
	publicKey ed25519.PublicKey
}

// NewBot builds the bot. deps may be nil when only syncing commands.
func NewBot(discordToken string, deps *Deps) (*Bot, error) {
	b := &Bot{commands: commandList(deps), deps: deps}
	r := initializeEventListeners(b.commands)
	if deps != nil {
		registerLinkHandlers(r, deps)
		registerDigestHandlers(r, deps)
		registerScheduleHandlers(r, deps)
		registerTimingHandlers(r, deps)
		registerPlanHandlers(r, deps)
	}

	client, err := disgo.New(discordToken,
		bot.WithGatewayConfigOpts(
			// Slash commands arrive as interactions, which need no intents. Asking for none also means no privileged
			// intent (Message Content) has to be enabled in the Developer Portal.
			gateway.WithIntents(gateway.IntentsNone),
			gateway.WithPresenceOpts(
				gateway.WithListeningActivity("Crunching the numbers..."),
				gateway.WithOnlineStatus(discord.OnlineStatusOnline),
			),
		),
		bot.WithEventListeners(r),
	)
	if err != nil {
		return nil, err
	}
	b.client = client
	var iconURL func(context.Context, int64) (string, error)
	if deps != nil {
		iconURL = deps.ItemIcon
	}
	b.emoji = newItemEmoji(client.Rest, client.ApplicationID, iconURL)
	if deps != nil {
		deps.emoji = b.emoji
	}
	return b, nil
}

// readyPoll is how often Connect checks whether the gateway is ready.
const readyPoll = 100 * time.Millisecond

// Connect checks the token over REST, opens the gateway, and waits until Discord sends READY. Discord rejects a
// bad token or a privileged intent the app isn't granted by closing the gateway after it opens, so without the
// wait those failures would only show up in the background. ctx bounds the whole attempt.
func (b *Bot) Connect(ctx context.Context) error {
	app, err := b.client.Rest.GetBotApplicationInfo(rest.WithCtx(ctx))
	if err != nil {
		return fmt.Errorf("check bot token: %w", err)
	}
	if b.publicKey, err = parsePublicKey(app.VerifyKey); err != nil {
		return fmt.Errorf("read the application's public key: %w", err)
	}
	if err := b.client.OpenGateway(ctx); err != nil {
		return fmt.Errorf("open gateway: %w", err)
	}
	ticker := time.NewTicker(readyPoll)
	defer ticker.Stop()
	for {
		switch b.client.Gateway.Status() {
		case gateway.StatusReady:
			return nil
		case gateway.StatusDisconnected:
			return errors.New("gateway closed before READY: check the bot token, " +
				"and that any privileged intents the bot asks for are enabled in the Developer Portal")
		default:
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for gateway READY (status %s): %w", b.client.Gateway.Status(), ctx.Err())
		case <-ticker.C:
		}
	}
}

// PublicKey is the application's Ed25519 public key, which signs Discord's webhook events. It's set by Connect.
func (b *Bot) PublicKey() ed25519.PublicKey {
	return b.publicKey
}

func parsePublicKey(hexKey string) (ed25519.PublicKey, error) {
	key, err := hex.DecodeString(hexKey)
	if err != nil {
		return nil, err
	}
	if len(key) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%d bytes, want %d", len(key), ed25519.PublicKeySize)
	}
	return key, nil
}

// Check reports whether the gateway connection is up. disgo reconnects on its own after a drop, so a failure
// here is usually brief.
func (b *Bot) Check(context.Context) error {
	if status := b.client.Gateway.Status(); status != gateway.StatusReady {
		return fmt.Errorf("gateway %s", status)
	}
	return nil
}

func (b *Bot) SyncCommands() error {
	creates := make([]discord.ApplicationCommandCreate, len(b.commands))
	for i, cmd := range b.commands {
		creates[i] = cmd.Metadata
	}
	err := handler.SyncCommands(b.client, creates, make([]snowflake.ID, 0))
	return err
}

// InstallURL is the link that adds the bot to a person's own Discord account (user install), for the landing
// page. It needs the application ID, which disgo reads from the token.
func (b *Bot) InstallURL() string {
	return "https://discord.com/oauth2/authorize?client_id=" + b.client.ApplicationID.String() +
		"&integration_type=1&scope=applications.commands"
}

// Close disconnects from the gateway, waiting for it until ctx is done.
func (b *Bot) Close(ctx context.Context) {
	b.client.Close(ctx)
}

func initializeEventListeners(commands []SlashCommand) *handler.Mux {
	r := handler.New()
	r.Use(logInteraction)
	for _, cmd := range commands {
		r.SlashCommand(cmd.Path, cmd.HandleFunc)
	}
	return r
}

// logInteraction logs who ran which command, and counts it for /metrics. It replaces disgo's middleware.Logger,
// which logs the whole interaction, including its token: anyone holding that can reply as the bot for 15 minutes.
func logInteraction(next handler.Handler) handler.Handler {
	return func(e *handler.InteractionEvent) error {
		attrs := []slog.Attr{slog.String("user", e.User().ID.String())}
		kind, command := interactionKind(e.Interaction)
		if kind == metrics.KindCommand {
			attrs = append(attrs, slog.String("command", command))
		}
		slog.LogAttrs(e.Ctx, slog.LevelInfo, "interaction", attrs...)
		err := next(e)
		result := "ok"
		if err != nil {
			result = "error"
		}
		metrics.Interactions.WithLabelValues(kind, command, result).Inc()
		return err
	}
}

// interactionKind is an interaction's kind for /metrics, and its command name for commands and autocompletes.
func interactionKind(i discord.Interaction) (kind, command string) { //nolint:nonamedreturns // documents the pair
	switch i := i.(type) {
	case discord.ApplicationCommandInteraction:
		return metrics.KindCommand, i.Data.CommandName()
	case discord.AutocompleteInteraction:
		return metrics.KindAutocomplete, i.Data.CommandName
	case discord.ComponentInteraction:
		return metrics.KindComponent, ""
	case discord.ModalSubmitInteraction:
		return metrics.KindModal, ""
	default:
		return metrics.KindOther, ""
	}
}
