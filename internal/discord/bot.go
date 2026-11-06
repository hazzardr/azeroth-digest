package discord

import (
	"context"

	"github.com/disgoorg/disgo"
	"github.com/disgoorg/disgo/bot"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/handler/middleware"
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

type Bot struct {
	client *bot.Client
}

func NewBot(discordToken string) (*Bot, error) {
	b := &Bot{}
	r := initializeEventListeners()

	client, err := disgo.New(discordToken,
		bot.WithGatewayConfigOpts(
			gateway.WithIntents(
				gateway.IntentGuildMessages,
				gateway.IntentMessageContent,
				gateway.IntentGuilds,
				gateway.IntentDirectMessages,
			),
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

// Start connects the bot to the Discord gateway. ctx bounds only the connection attempt.
func (b *Bot) Start(ctx context.Context) error {
	return b.client.OpenGateway(ctx)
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
