package discord

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"

	"azeroth-digest/internal/link"
	"azeroth-digest/internal/trends"
)

// nowCommand is /now: whether now is a good time to buy the user's crafts' materials or sell what they make.
func nowCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "now",
			Description:      "Whether now is a good time to buy your crafts' materials or sell what you make",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/now",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			return handleCraftCommand(d, e, "now", "/now", d.nowMessage)
		},
	}
}

// handleCraftCommand answers a command about the user's crafts with no options: name is the command, for logs,
// and what is what follows their recipes, as in "/now follows your characters' recipes".
func handleCraftCommand(d *Deps, e *handler.CommandEvent, name, what string,
	build func(context.Context, int64, []link.Character, time.Time) (discord.MessageUpdate, error),
) error {
	return handleLinkedCommand(d, e, name, what, "recipes", true, build)
}

// handleLinkedCommand answers a command about the user's characters with no options, as handleCraftCommand does:
// follows is what of the characters it follows, as in "/crates follows your characters' levels and recipes",
// and professions is whether it needs professions chosen.
func handleLinkedCommand(d *Deps, e *handler.CommandEvent, name, what, follows string, professions bool,
	build func(context.Context, int64, []link.Character, time.Time) (discord.MessageUpdate, error),
) error {
	userID := callerID(e.User())
	chars, err := d.Linker.Characters(e.Ctx, userID)
	if err != nil {
		slog.ErrorContext(e.Ctx, "list characters", slog.String("command", name), slog.Any("err", err))
		return reply(e, "Something went wrong reading your account. Try again in a minute.")
	}
	if len(chars) == 0 {
		return reply(e, "Link your Battle.net account with /link first; "+what+" follows your characters' "+
			follows+".")
	}
	if professions && !anySelected(chars) {
		return reply(e, "Choose your professions with /link first; "+what+" follows their recipes.")
	}
	if err := e.DeferCreateMessage(false, rest.WithCtx(e.Ctx)); err != nil {
		return err
	}
	msg, err := build(e.Ctx, userID, chars, time.Now())
	if err != nil {
		slog.ErrorContext(e.Ctx, "work out a craft command", slog.String("command", name), slog.Any("err", err))
		msg = discord.NewMessageUpdate().WithContent("Something went wrong working that out. Try again in a minute.")
	}
	_, err = e.UpdateInteractionResponse(msg, rest.WithCtx(e.Ctx))
	return err
}

func (d *Deps) nowMessage(ctx context.Context, userID int64, chars []link.Character, now time.Time) (
	discord.MessageUpdate, error,
) {
	r, err := d.Analyzer.Now(ctx, userID, chars, now)
	if err != nil {
		return discord.MessageUpdate{}, err
	}
	ids := make([]int64, len(r.Crafts))
	for i, c := range r.Crafts {
		ids[i] = c.ItemID
	}
	return discord.NewMessageUpdateV2(nowCard(r, d.emoji.For(ctx, ids))...), nil
}

// nowCard is /now: the user's crafts at the newest prices, good times to buy or sell first.
func nowCard(r trends.NowReport, icons map[int64]string) []discord.LayoutComponent {
	return fitCard(icons, func(style itemStyle) []discord.LayoutComponent {
		head := "## 🛒 Right now\n-# " + r.Market.Name + " auction house"
		if !r.At.IsZero() {
			head += fmt.Sprintf(" · prices from <t:%d:t> (<t:%d:R>) against the last %d days'", r.At.Unix(),
				r.At.Unix(), trends.RecentDays)
		}
		head += style.note()
		parts := []discord.ContainerSubComponent{discord.NewTextDisplay(head), discord.NewLargeSeparator()}
		var body string
		switch {
		case !r.Followed:
			body = "/now covers the " + trends.Markets[0].Name + " auction house for now, and none of your digest " +
				"characters trades there."
		case r.At.IsZero():
			body = fmt.Sprintf("The newest auction house prices are over %d hours old, so there's nothing to say about "+
				"right now. Try again in a while.", int(trends.NowMaxAge.Hours()))
		case len(r.Crafts) == 0 && r.Unpriced > 0:
			body = fmt.Sprintf("📈 Not enough history yet: right now compares with each item's usual price over the "+
				"last %d days, which needs prices by time of day on at least %d. %d of your crafts are waiting on "+
				"that.", trends.RecentDays, trends.RecentMinDays, r.Unpriced)
		case len(r.Crafts) == 0:
			body = "None of your crafts makes a profit now or at usual prices."
		default:
			var b strings.Builder
			for i, c := range r.Crafts {
				if i > 0 {
					b.WriteString("\n")
				}
				writeNowCraft(&b, i+1, c, style)
			}
			body = strings.TrimSuffix(b.String(), "\n")
		}
		parts = append(parts, discord.NewTextDisplay(body))
		foot := fmt.Sprintf("-# Now is the newest hourly snapshot; usual is the median of the last %d days, both "+
			"for the 25th percentile unit. Now is good when it's %s or more better than usual. Good prices are the "+
			"usual price in an item's best part of the day; break-even is where the craft stops making money. "+
			"/plan item:<craft> for one craft's materials.", trends.RecentDays, percent(trends.NowSignal))
		parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(foot))
		return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
	})
}

// writeNowCraft is one craft in /now: its profit now, whether to buy and sell, and its price targets.
func writeNowCraft(b *strings.Builder, n int, c trends.Craft, style itemStyle) {
	r := c.Now
	fmt.Fprintf(b, "**%d. %s** · %s", n, style.name(c.ItemID, c.Item), c.Profession)
	if profit, ok := r.Profit(); ok {
		fmt.Fprintf(b, " · profit now **%s** a craft (usually %s)", trends.Money(profit),
			trends.Money(r.UsualProfit()))
	}
	b.WriteString("\n" + buyNowText(c) + "\n" + sellNowText(*r))
	if targets := targetsText(*r); targets != "" && !style.brief {
		b.WriteString("\n-# " + targets)
	}
	b.WriteString("\n")
}

// buyNowText says whether now is a good time to buy a craft's materials.
func buyNowText(c trends.Craft) string {
	r := c.Now
	change, ok := r.BuyChange()
	switch {
	case !ok:
		var missing, stale []string
		for _, m := range r.Materials {
			switch {
			case m.Stale:
				stale = append(stale, m.Item)
			case !m.Priced:
				missing = append(missing, m.Item)
			}
		}
		var says []string
		if len(missing) > 0 {
			says = append(says, strings.Join(missing, " and ")+plural(len(missing), " isn't", " aren't")+
				" listed right now")
		}
		if len(stale) > 0 {
			says = append(says, fmt.Sprintf("%s %s no prices from the last %d hours", strings.Join(stale, " and "),
				plural(len(stale), "has", "have"), int(trends.NowMaxAge.Hours())))
		}
		return "🛒 " + strings.Join(says, "; ") + "."
	case r.BuyNow():
		return fmt.Sprintf("🛒 Materials **%s under** usual: a good time to buy.", percent(-change))
	case change <= -trends.NowSignal:
		var thin []string
		for _, m := range r.Materials {
			if m.Thin() {
				thin = append(thin, fmt.Sprintf("%s %s", units(float64(m.Listed)), m.Item))
			}
		}
		return fmt.Sprintf("🛒 Materials %s under usual, but only %s listed.", percent(-change),
			strings.Join(thin, " and "))
	case change >= trends.NowSignal:
		text := fmt.Sprintf("🛒 Materials **%s over** usual: wait if you can", percent(change))
		if c.Plan != nil {
			text += ", they're usually cheapest " + strings.Trim(partWhen(c.Plan.Buy), "*")
		}
		return text + "."
	}
	return fmt.Sprintf("🛒 Materials about usual (%s).", signedPercent(change))
}

// sellNowText says whether now is a good time to sell a craft's product, and at what price.
func sellNowText(r trends.RightNow) string {
	p := r.Product
	change, ok := r.SellChange()
	switch {
	case !ok && p.Stale:
		return fmt.Sprintf("🏷️ No prices from the last %d hours: list at **%s** or more.",
			int(trends.NowMaxAge.Hours()), trends.Money(max(p.Good, p.Limit)))
	case !ok:
		return "🏷️ None listed right now: list at **" + trends.Money(max(p.Good, p.Limit)) + "** or more."
	case r.SellNow():
		return fmt.Sprintf("🏷️ Selling **%s over** usual: a good time to list, at about **%s**.", percent(change),
			trends.Money(p.Now))
	case r.HoldNow():
		text := fmt.Sprintf("🏷️ Selling **%s under** usual: hold if you can", percent(-change))
		if p.GoodPartOK {
			text += ", it's usually highest " + strings.Trim(partWhen(p.GoodPart), "*")
		}
		return text + "."
	}
	text := fmt.Sprintf("🏷️ Selling about usual (%s): list at **%s** or more", signedPercent(change),
		trends.Money(max(p.Good, p.Now)))
	if p.GoodPartOK && p.Good > p.Now {
		text += ", usual " + strings.Trim(partWhen(p.GoodPart), "*")
	}
	return text + "."
}

// targetsText is a craft's price targets in a line: a good price for each auction house material, and the
// product's break-even. "" with none.
func targetsText(r trends.RightNow) string {
	var targets []string
	for _, m := range r.Materials {
		if m.Fixed {
			continue
		}
		t := fmt.Sprintf("%s ≤ %s", m.Item, trends.Money(m.Good))
		if m.GoodPartOK {
			t += " " + strings.Trim(partWhen(m.GoodPart), "*")
		}
		targets = append(targets, t)
	}
	text := ""
	if len(targets) > 0 {
		text = "Good prices: " + strings.Join(targets, " · ")
	}
	if r.Product.LimitOK {
		if text != "" {
			text += " · "
		}
		text += "don't sell under " + trends.Money(r.Product.Limit)
	}
	return text
}

// nowLine is the digest's 🛒 line: the best of its crafts to buy or sell for right now, "" for none.
func nowLine(crafts []trends.Craft, style itemStyle) string {
	var best *trends.Craft
	for i := range crafts {
		c := &crafts[i]
		if c.Now != nil && c.Now.Gain() > 0 && (best == nil || c.Now.Gain() > best.Now.Gain()) {
			best = c
		}
	}
	if best == nil {
		return ""
	}
	r := best.Now
	name := "**" + style.name(best.ItemID, best.Item) + "**"
	buy, _ := r.BuyChange()
	sell, _ := r.SellChange()
	switch {
	case r.BuyNow() && r.SellNow():
		return fmt.Sprintf("-# 🛒 Right now %s's materials are %s under usual and it sells for %s over · /now", name,
			percent(-buy), percent(sell))
	case r.BuyNow():
		return fmt.Sprintf("-# 🛒 Right now %s's materials are %s under usual: a good time to buy · /now", name,
			percent(-buy))
	}
	return fmt.Sprintf("-# 🛒 Right now %s sells for %s over usual: a good time to sell · /now", name, percent(sell))
}
