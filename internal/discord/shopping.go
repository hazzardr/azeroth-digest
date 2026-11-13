package discord

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"

	"azeroth-digest/internal/link"
	"azeroth-digest/internal/trends"
)

// shoppingCommand is /shopping: a week's materials for the user's top crafts, each bought when it's cheapest.
func shoppingCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "shopping",
			Description:      "A week's materials for your top crafts, each with when it's usually cheapest",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/shopping",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			return handleCraftCommand(d, e, "shopping", "the list", d.shoppingMessage)
		},
	}
}

func (d *Deps) shoppingMessage(ctx context.Context, userID int64, chars []link.Character, now time.Time) (
	discord.MessageUpdate, error,
) {
	r, err := d.Analyzer.Shopping(ctx, userID, chars, now)
	if err != nil {
		return discord.MessageUpdate{}, err
	}
	var ids []int64
	for _, c := range r.Crafts {
		ids = append(ids, c.ItemID)
	}
	for _, it := range r.Items {
		ids = append(ids, it.ItemID)
	}
	return discord.NewMessageUpdateV2(shoppingCard(r, d.emoji.For(ctx, ids))...), nil
}

// shoppingCard is /shopping: what to make, then each material with when to buy it.
func shoppingCard(r trends.ShoppingReport, icons map[int64]string) []discord.LayoutComponent {
	return fitCard(icons, func(style itemStyle) []discord.LayoutComponent {
		head := "## 🧺 Shopping list\n-# " + r.Market.Name + " auction house · a week of selling your top crafts"
		if !r.At.IsZero() {
			head += fmt.Sprintf(" · prices from <t:%d:t>", r.At.Unix())
		}
		head += style.note()
		parts := []discord.ContainerSubComponent{discord.NewTextDisplay(head), discord.NewLargeSeparator()}
		switch {
		case !r.Followed:
			return planCard(append(parts, discord.NewTextDisplay("The shopping list covers the "+
				trends.Markets[0].Name+" auction house for now, and none of your digest characters trades there.")))
		case len(r.Crafts) == 0:
			return planCard(append(parts, discord.NewTextDisplay("None of your crafts makes a profit at usual "+
				"prices, so there's nothing to shop for.")))
		}
		parts = append(parts, discord.NewTextDisplay(shoppingCraftsText(r, style)), discord.NewSmallSeparator(),
			discord.NewTextDisplay(shoppingItemsText(r, style)))
		foot := "-# Materials keep, so buy each when it's usually cheapest and craft whenever. A week of selling is " +
			fmt.Sprintf("%s of the market's sales for 7 days, at most %d a day; 1 craft without sales estimates.",
				percent(trends.MarketShare), trends.MaxSoldPerDay)
		if saving := r.Saving(); saving > 0 {
			foot += " Buying at those times saves about **" + trends.Money(saving) + "** over usual prices."
		}
		if r.Days < trends.WeekPlanDays {
			foot += "\n-# " + strings.Replace(weekPlanWait(r.Days, "your items have"), "Plans by day of the week",
				"The cheapest days of the week", 1)
		}
		parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(foot))
		return planCard(parts)
	})
}

// shoppingCraftsText is what the list makes: each craft, how many, and when it usually sells best.
func shoppingCraftsText(r trends.ShoppingReport, style itemStyle) string {
	var b strings.Builder
	b.WriteString("### 🧵 To make\n")
	for _, c := range r.Crafts {
		fmt.Fprintf(&b, "**%d × %s** · %s a craft", c.Crafts, style.name(c.ItemID, c.Item),
			trends.Money(c.Profit[trends.Now]))
		if when := bestTimeText(c.Sell, style.brief); when != "" {
			b.WriteString(" · sells best " + when)
		}
		if c.Batch != nil && !style.brief {
			b.WriteString(" · " + strings.ReplaceAll(sellDaysText(*c.Batch), "**", "") + " to sell")
		}
		b.WriteString("\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// shoppingItemsText is the materials: each with how many, what for, when it's cheapest and its price now.
func shoppingItemsText(r trends.ShoppingReport, style itemStyle) string {
	var b strings.Builder
	b.WriteString("### 🛒 To buy\n")
	for _, it := range r.Items {
		fmt.Fprintf(&b, "**%s × %s**", units(float64(it.Quantity)), style.name(it.ItemID, it.Item))
		if style.brief { // one line each, without what it's for
			b.WriteString(" · ")
		} else {
			b.WriteString(" · for " + strings.Join(it.For, ", ") + "\n-# ")
		}
		if when := bestTimeText(it.Buy, style.brief); when != "" {
			b.WriteString("Cheapest " + when)
		} else {
			b.WriteString("No cheapest time")
		}
		switch {
		case it.NowOK && it.Good > 0 && it.Now <= it.Good:
			fmt.Fprintf(&b, " · ✅ now %s (good ≤ %s)", trends.Money(it.Now), trends.Money(it.Good))
		case it.NowOK && it.Good > 0:
			fmt.Fprintf(&b, " · now %s (good ≤ %s)", trends.Money(it.Now), trends.Money(it.Good))
		case it.Usual > 0:
			fmt.Fprintf(&b, " · about %s each", trends.Money(it.Usual))
		}
		b.WriteString("\n")
	}
	if r.More > 0 {
		fmt.Fprintf(&b, "-# …and %d more %s.\n", r.More, plural(r.More, "material", "materials"))
	}
	if len(r.Vendor) > 0 {
		vendor := make([]string, len(r.Vendor))
		for i, it := range r.Vendor {
			vendor[i] = fmt.Sprintf("%s × %s (%s)", units(float64(it.Quantity)), it.Item, trends.Money(it.Vendor))
		}
		b.WriteString("-# From vendors: " + strings.Join(vendor, " · ") + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// bestTimeText is when an item is usually cheapest or most expensive: "**at night** (−12%) and on **Tuesdays**
// (−6%)", without the changes when brief; "" when neither is a pattern.
func bestTimeText(t trends.BestTime, brief bool) string {
	change := func(f float64) string {
		if brief {
			return ""
		}
		return " (" + signedPercent(f) + ")"
	}
	var when []string
	if t.PartOK {
		when = append(when, partWhen(t.Part)+change(t.PartChange))
	}
	if t.DayOK {
		when = append(when, fmt.Sprintf("on **%ss**%s", t.Day, change(t.DayChange)))
	}
	return strings.Join(when, " and ")
}
