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

// packKodoFavor is what the Pack Kodo, the costliest Favor reward, costs: /crates prices it at the best rate.
const packKodoFavor = 6000

// cratesCommand is /crates: the cheapest Merchant's Favor, buying a Waylaid Crate and what fills it now.
func cratesCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "crates",
			Description:      "The cheapest Merchant's Favor right now: which Waylaid Crate to buy and what to fill it with",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/crates",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			return handleLinkedCommand(d, e, "crates", "/crates", "levels and recipes", false, d.cratesMessage)
		},
	}
}

func (d *Deps) cratesMessage(ctx context.Context, userID int64, chars []link.Character, now time.Time) (
	discord.MessageUpdate, error,
) {
	r, err := d.Analyzer.Crates(ctx, userID, chars, now)
	if err != nil {
		return discord.MessageUpdate{}, err
	}
	var ids []int64
	for _, o := range r.Offers {
		ids = append(ids, o.Crate.ID, o.Option.ItemID)
	}
	return discord.NewMessageUpdateV2(cratesCard(r, d.emoji.For(ctx, ids))...), nil
}

// cratesCard is /crates: the crates whose Favor is cheapest now, each with the option to fill it with.
func cratesCard(r trends.CratesReport, icons map[int64]string) []discord.LayoutComponent {
	return fitCard(icons, func(style itemStyle) []discord.LayoutComponent {
		head := "## 📦 Cheapest Merchant's Favor\n-# " + r.Market.Name + " auction house"
		if !r.At.IsZero() {
			head += fmt.Sprintf(" · prices from <t:%d:t> (<t:%d:R>)", r.At.Unix(), r.At.Unix())
		}
		if r.Followed {
			head += fmt.Sprintf(" · crates up to level %d", r.Level)
		}
		head += style.note()
		parts := []discord.ContainerSubComponent{discord.NewTextDisplay(head), discord.NewLargeSeparator()}
		var body string
		switch {
		case !r.Followed:
			body = "/crates covers the " + trends.Markets[0].Name + " auction house for now, and none of your " +
				"characters trades there."
		case r.Level < minCrateLevel():
			body = fmt.Sprintf("Waylaid Crates need a level %d character to fill, and your highest on %s is level %d.",
				minCrateLevel(), r.Market.Name, r.Level)
		case r.At.IsZero():
			body = fmt.Sprintf("The newest auction house prices are over %d hours old, so there's no price to go by "+
				"right now. Try again in a while.", int(trends.NowMaxAge.Hours()))
		case len(r.Offers) == 0:
			body = "None of the crates you can fill is listed with an option you can buy or make right now. Try " +
				"again in a while."
		default:
			var b strings.Builder
			for i, o := range r.Offers {
				writeCrateOffer(&b, i+1, o, style)
			}
			body = strings.TrimSuffix(b.String(), "\n")
		}
		parts = append(parts, discord.NewTextDisplay(body))
		foot := "-# Each crate is filled with its cheapest option now: bought on the auction house, with enough " +
			"listed, or 🔨 made with your recipes. Prices are the newest hourly snapshot's 25th percentile unit. " +
			"Fills and rewards are from beta datamining; Artisan crates are left out until theirs are known."
		if len(r.Offers) > 0 && r.Offers[0].PerFavor() > 0 {
			best := r.Offers[0]
			foot += fmt.Sprintf("\n-# At the best rate, the Pack Kodo's %s Favor is about **%s**, though only %s "+
				"of those crates %s listed.", units(packKodoFavor),
				trends.Money(int64(math.Round(best.PerFavor()*packKodoFavor))), units(float64(best.Listed)),
				plural(int(best.Listed), "is", "are"))
		}
		parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(foot))
		return planCard(parts)
	})
}

// writeCrateOffer is one crate in /crates: what a Favor costs, then what goes into it.
func writeCrateOffer(b *strings.Builder, n int, o trends.CrateOffer, style itemStyle) {
	name := strings.TrimPrefix(o.Crate.Name, "Waylaid Crate: ") + " crate"
	fmt.Fprintf(b, "**%d. %s** + **%s × %s**", n, style.name(o.Crate.ID, name), units(float64(o.Option.Count)),
		style.name(o.Option.ItemID, o.Option.Name))
	if o.Made {
		b.WriteString(" 🔨")
	}
	fmt.Fprintf(b, " · **%s** a Favor\n", trends.Money(int64(math.Round(o.PerFavor()))))
	if style.brief {
		return
	}
	fmt.Fprintf(b, "-# %d Favor for %s: the crate at %s (%s listed) and %s of %s, less %s paid back\n",
		o.Crate.Favor, trends.Money(o.Cost()), trends.Money(o.Price), units(float64(o.Listed)),
		trends.Money(o.OptionCost), o.Option.Name, trends.Money(o.Crate.Reward))
}

// minCrateLevel is the lowest level that fills any crate.
func minCrateLevel() int {
	level := math.MaxInt
	for _, c := range gamedata.Crates {
		level = min(level, c.Level)
	}
	return level
}
