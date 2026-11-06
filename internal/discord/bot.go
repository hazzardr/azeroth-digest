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
)

type SlashCommand struct {
	Metadata   discord.ApplicationCommandCreate
	Path       string
	HandleFunc handler.SlashCommandHandler
}

var commands = []SlashCommand{
	pingCommand,
}

// The bot is DM-only: users install it to their own account (not to a server) and use its commands in their DM
// with the bot. Every command sets both fields; TestCommandsAreDMOnly enforces it.
var (
	userInstall = []discord.ApplicationIntegrationType{discord.ApplicationIntegrationTypeUserInstall}
	botDMOnly   = []discord.InteractionContextType{discord.InteractionContextTypeBotDM}
)

type Bot struct {
	client *bot.Client
}

func NewBot(discordToken string) (*Bot, error) {
	b := &Bot{}
	r := initializeEventListeners()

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
	creates := make([]discord.ApplicationCommandCreate, len(commands))
	for i, cmd := range commands {
		creates[i] = cmd.Metadata
	}
	err := handler.SyncCommands(b.client, creates, make([]snowflake.ID, 0))
	return err
}

// Close disconnects from the gateway, waiting for it until ctx is done.
func (b *Bot) Close(ctx context.Context) {
	b.client.Close(ctx)
}

func initializeEventListeners() *handler.Mux {
	r := handler.New()
	r.Use(middleware.Logger)
	for _, cmd := range commands {
		r.SlashCommand(cmd.Path, cmd.HandleFunc)
	}
	return r
}
