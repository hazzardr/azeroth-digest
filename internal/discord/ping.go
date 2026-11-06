package discord

import (
	"log/slog"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
)

var pingCommand = SlashCommand{
	Metadata: discord.SlashCommandCreate{
		Name:             "ping",
		Description:      "Pings the bot server",
		IntegrationTypes: userInstall,
		Contexts:         botDMOnly,
	},
	Path:       "/ping",
	HandleFunc: HandlePing,
}

func HandlePing(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
	var gatewayPing string
	if e.Client().HasGateway() {
		gatewayPing = e.Client().Gateway.Latency().String()
	}

	// Embeds are immutable values in disgo v0.20: every With*/Add* returns a copy.
	embed := discord.NewEmbed().
		WithTitle("Pong!").
		AddField("Rest", "loading...", false).
		AddField("Gateway", gatewayPing, false).
		WithColor(colorSuccess)
	defer func() {
		start := time.Now()
		_, _ = e.Client().Rest.GetBotApplicationInfo()
		updated := embed.WithField(0, "Round Trip", time.Since(start).String(), false)
		if _, err := e.Client().Rest.UpdateInteractionResponse(
			e.ApplicationID(),
			e.Token(),
			discord.MessageUpdate{Embeds: &[]discord.Embed{updated}},
		); err != nil {
			slog.Error("failed to update ping embed: ", slog.Any("err", err))
		}
	}()
	return e.Respond(discord.InteractionResponseTypeCreateMessage, discord.NewMessageCreate().WithEmbeds(embed))
}
