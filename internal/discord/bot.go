package discord

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/handler/middleware"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"azeroth-digest/internal/link"
)

type SlashCommand struct {
	Metadata   discord.ApplicationCommandCreate
	Path       string
	HandleFunc handler.SlashCommandHandler
}

// Deps are what the command handlers need. Syncing commands passes nil: it only reads their metadata.
type Deps struct {
	Linker *link.Linker
}

func commandList(d *Deps) []SlashCommand {
	return []SlashCommand{
		pingCommand,
		linkCommand(d),
		unlinkCommand(d),
		charactersCommand(d),
	}
}

// The bot is DM-only: users install it to their own account (not to a server) and use its commands in their DM
// with the bot. Every command sets both fields; TestCommandsAreDMOnly enforces it.
var (
	userInstall = []discord.ApplicationIntegrationType{discord.ApplicationIntegrationTypeUserInstall}
	botDMOnly   = []discord.InteractionContextType{discord.InteractionContextTypeBotDM}
)

type Bot struct {
	client   *bot.Client
	commands []SlashCommand
}

// NewBot builds the bot. deps may be nil when only syncing commands.
func NewBot(discordToken string, deps *Deps) (*Bot, error) {
	b := &Bot{commands: commandList(deps)}
	r := initializeEventListeners(b.commands)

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
	return b, nil
}

// readyPoll is how often Connect checks whether the gateway is ready.
const readyPoll = 100 * time.Millisecond

// Connect checks the token over REST, opens the gateway, and waits until Discord sends READY. Discord rejects a
// bad token or a privileged intent the app isn't granted by closing the gateway after it opens, so without the
// wait those failures would only show up in the background. ctx bounds the whole attempt.
func (b *Bot) Connect(ctx context.Context) error {
	if _, err := b.client.Rest.GetBotApplicationInfo(rest.WithCtx(ctx)); err != nil {
		return fmt.Errorf("check bot token: %w", err)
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

// Close disconnects from the gateway, waiting for it until ctx is done.
func (b *Bot) Close(ctx context.Context) {
	b.client.Close(ctx)
}

func initializeEventListeners(commands []SlashCommand) *handler.Mux {
	r := handler.New()
	r.Use(middleware.Logger)
	for _, cmd := range commands {
		r.SlashCommand(cmd.Path, cmd.HandleFunc)
	}
	return r
}
