package discord

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"

	"azeroth-digest/internal/gamedata"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/trends"
)

// writsCommand is /writs: the cheapest supply camp reputation, buying a Craftsman's Writ and what it asks for now.
func writsCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "writs",
			Description:      "The cheapest supply camp reputation right now: which Craftsman's Writs to buy and fill",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/writs",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			return handleLinkedCommand(d, e, "writs", "/writs", "levels and recipes", false, d.writsMessage)
		},
	}
}

func (d *Deps) writsMessage(ctx context.Context, userID int64, chars []link.Character, now time.Time) (
	discord.MessageUpdate, error,
) {
	r, err := d.Analyzer.Writs(ctx, userID, chars, now)
	if err != nil {
		return discord.MessageUpdate{}, err
	}
	// Only the items get icons: every writ has the same scroll.
	ids := make([]int64, 0, len(r.Offers))
	for _, o := range r.Offers {
		ids = append(ids, o.Writ.ItemID)
	}
	return discord.NewMessageUpdateV2(writsCard(r, d.emoji.For(ctx, ids))...), nil
}

// supplyCamp is the faction a market's writs pay reputation with.
func supplyCamp(m trends.Market) string {
	if m.Faction == "Alliance" {
		return "Azeroth Commerce Authority"
	}
	return "Durotar Supply and Logistics"
}

// writsCard is /writs: the writs whose reputation is cheapest now, each with what it asks for.
func writsCard(r trends.WritsReport, icons map[int64]string) []discord.LayoutComponent {
	return fitCard(icons, func(style itemStyle) []discord.LayoutComponent {
		head := "## 📜 Cheapest supply camp reputation\n-# " + r.Market.Name + " auction house"
		if r.Followed {
			head = "## 📜 Cheapest " + supplyCamp(r.Market) + " reputation\n-# " + r.Market.Name + " auction house"
		}
		if !r.At.IsZero() {
			head += fmt.Sprintf(" · prices from <t:%d:t> (<t:%d:R>)", r.At.Unix(), r.At.Unix())
		}
		head += style.note()
		parts := []discord.ContainerSubComponent{discord.NewTextDisplay(head), discord.NewLargeSeparator()}
		var body string
		switch {
		case !r.Followed:
			body = "/writs covers the " + trends.Markets[0].Name + " auction house for now, and none of your " +
				"characters trades there."
		case r.Level < gamedata.WritLevel:
			body = fmt.Sprintf("Craftsman's Writs need a level %d character, and your highest on %s is level %d.",
				gamedata.WritLevel, r.Market.Name, r.Level)
		case r.At.IsZero():
			body = fmt.Sprintf("The newest auction house prices are over %d hours old, so there's no price to go by "+
				"right now. Try again in a while.", int(trends.NowMaxAge.Hours()))
		case len(r.Offers) == 0:
			body = "No writ is listed with an item you can buy or make right now. Try again in a while."
		default:
			var b strings.Builder
			for i, o := range r.Offers {
				writeWritOffer(&b, i+1, o, style)
			}
			body = strings.TrimSuffix(b.String(), "\n")
		}
		parts = append(parts, discord.NewTextDisplay(body))
		foot := "-# Each writ's item is bought on the auction house, with enough listed, or 🔨 made with your " +
			"recipes. Prices are the newest hourly snapshot's 25th percentile unit. Each order can be delivered " +
			"once a day. Orders and recipients are from fan sites' lists."
		if len(r.Offers) > 1 {
			var rep, cost int64
			for _, o := range r.Offers {
				rep += int64(o.Writ.Tier.Rep())
				cost += o.Cost()
			}
			foot += fmt.Sprintf("\n-# All %d today: **%s** reputation for %s.", len(r.Offers), units(float64(rep)),
				trends.Money(cost))
		}
		parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(foot))
		return planCard(parts)
	})
}

// writeWritOffer is one writ in /writs: what a point of reputation costs, then what goes into it.
func writeWritOffer(b *strings.Builder, n int, o trends.WritOffer, style itemStyle) {
	w := o.Writ
	fmt.Fprintf(b, "**%d. ", n)
	if w.Count > 1 {
		fmt.Fprintf(b, "%s × ", units(float64(w.Count)))
	}
	b.WriteString(style.name(w.ItemID, w.ItemName) + "**")
	if o.Made {
		b.WriteString(" 🔨")
	}
	fmt.Fprintf(b, " · **%s** a rep\n", trends.Money(int64(math.Round(o.PerRep()))))
	if style.brief {
		return
	}
	fmt.Fprintf(b, "-# %s %s: %d rep for %s, the %s at %s (%s listed) and %s for the item",
		w.Tier, w.Profession, w.Tier.Rep(), trends.Money(o.Cost()), style.name(w.ID, "writ"), trends.Money(o.Price),
		units(float64(o.Listed)), trends.Money(o.ItemCost))
	if w.To != "" {
		b.WriteString(" · to " + w.To)
	}
	b.WriteString("\n")
}
