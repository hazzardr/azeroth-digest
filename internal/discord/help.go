package discord

import (
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"

	"azeroth-digest/internal/trends"
)

// helpCommand is /help: what each command does, grouped by what it's for.
var helpCommand = SlashCommand{
	Metadata: discord.SlashCommandCreate{
		Name:             "help",
		Description:      "What each command does",
		IntegrationTypes: userInstall,
		Contexts:         botDMOnly,
	},
	Path: "/help",
	HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
		return e.CreateMessage(discord.NewMessageCreateV2(helpCard()...), rest.WithCtx(e.Ctx))
	},
}

type helpEntry struct {
	command string // its name, without the slash
	text    string
}

type helpSection struct {
	title   string
	entries []helpEntry
}

// helpSections is every command in commandList, once; TestHelpCoversEveryCommand enforces it.
var helpSections = []helpSection{
	{"🔗 Getting started", []helpEntry{
		{"link", "Link your Battle.net account, then choose the professions your digest follows. Run it again " +
			"to see your characters, relink or unlink."},
		{"schedule", "Get your digest by DM at 9 AM, 6 PM or both (Eastern), on the days you pick."},
		{"mute", "Pause your digest, keeping your schedule; run it again to turn it back on."},
	}},
	{"📰 Your digest", []helpEntry{
		{"digest", "Your digest right now: your most profitable crafts, recipes worth learning and what's worth " +
			"farming, against the last day, week and month."},
	}},
	{"💰 When to buy and sell", []helpEntry{
		{"now", "Whether now is a good time to buy your crafts' materials or sell what they make, with a good " +
			"price for each and the least to sell for."},
		{planName, "When to buy each craft's materials and when to sell it. `item:` shows one craft in full: its " +
			"materials, how many to make and how long they'd take to sell."},
		{"shopping", "A week's materials for your top crafts, summed up, each with when it's usually cheapest."},
		{"timing", "When your crafts and materials are usually cheapest and most expensive. `item:` shows any " +
			"item's whole day and week."},
		{"flips", "Items to buy when they're usually cheap and resell when they're usually expensive."},
		{"remind", "A DM when it's time to buy or sell one of your crafts. `when:Off` stops them."},
		{"crates", "The cheapest Merchant's Favor right now: which Waylaid Crate to buy and what to fill it with."},
		{"writs", "The cheapest supply camp reputation right now: which Craftsman's Writs to buy and fill."},
	}},
	{"🎮 In the game", []helpEntry{
		{"addon", "A token for the Azeroth Digest addon's sync, which brings these trends and your digest into " +
			"WoW. `do:New token` replaces it, `do:Turn off` stops it."},
	}},
	{"🛠️ Other", []helpEntry{
		{"ping", "Check that the bot is up."},
		{"help", "This list."},
	}},
}

// helpCard is /help's reply.
func helpCard() []discord.LayoutComponent {
	parts := []discord.ContainerSubComponent{
		discord.NewTextDisplay("## ❓ What I can do\n-# Everything works here, in our DM."),
		discord.NewLargeSeparator(),
	}
	for _, s := range helpSections {
		var b strings.Builder
		b.WriteString("### " + s.title)
		for _, e := range s.entries {
			b.WriteString("\n**/" + e.command + "** · " + e.text)
		}
		parts = append(parts, discord.NewTextDisplay(b.String()))
	}
	foot := "-# Most commands follow your linked characters' recipes, so start with /link. Prices are from the " +
		trends.Markets[0].Name + " auction house."
	parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(foot))
	return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
}
