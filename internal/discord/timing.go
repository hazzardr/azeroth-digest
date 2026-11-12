package discord

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"

	"azeroth-digest/internal/link"
	"azeroth-digest/internal/pricing"
	"azeroth-digest/internal/trends"
)

const timingItemOption = "item"

// timingCommand is /timing: when the user's crafts and materials are usually cheapest and most expensive, or, with an
// item, that item's day and week.
func timingCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "timing",
			Description:      "When your crafts and materials are usually cheapest and most expensive on the auction house",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:         timingItemOption,
					Description:  "One item, to see its whole day and week",
					Autocomplete: true,
				},
			},
		},
		Path: "/timing",
		HandleFunc: func(data discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			return handleTiming(d, data, e)
		},
	}
}

// flipsCommand is /flips: items that usually sell for more later in the day than they cost earlier.
func flipsCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "flips",
			Description:      "Items to buy when they're usually cheap and resell when they're usually expensive",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/flips",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			return handleFlips(d, e)
		},
	}
}

// registerTimingHandlers adds /timing's item autocomplete: items with prices by time of day on the user's
// market, by name.
func registerTimingHandlers(r *handler.Mux, d *Deps) {
	r.Autocomplete("/timing", func(e *handler.AutocompleteEvent) error {
		chars, err := d.Linker.Characters(e.Ctx, callerID(e.User()))
		if err != nil {
			slog.WarnContext(e.Ctx, "list characters for autocomplete", slog.Any("err", err))
		}
		found, err := d.Analyzer.SearchItems(e.Ctx, chars, e.Data.String(timingItemOption))
		if err != nil {
			slog.WarnContext(e.Ctx, "search items for autocomplete", slog.Any("err", err))
		}
		choices := make([]discord.AutocompleteChoice, len(found))
		for i, f := range found {
			choices[i] = discord.AutocompleteChoiceString{Name: truncate(f.Name, 100), Value: strconv.FormatInt(f.ID, 10)}
		}
		return e.AutocompleteResult(choices)
	})
}

func handleTiming(d *Deps, data discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
	userID := callerID(e.User())
	chars, err := d.Linker.Characters(e.Ctx, userID)
	if err != nil {
		slog.ErrorContext(e.Ctx, "list characters for timing", slog.Any("err", err))
		return reply(e, "Something went wrong reading your account. Try again in a minute.")
	}
	query, oneItem := data.OptString(timingItemOption)
	if !oneItem {
		if len(chars) == 0 {
			return reply(e, "Link your Battle.net account with /link first, or pick an item: /timing item:<name>.")
		}
		if !anySelected(chars) {
			return reply(e, "Choose your professions with /link first, or pick an item: /timing item:<name>.")
		}
	}
	if err := e.DeferCreateMessage(false, rest.WithCtx(e.Ctx)); err != nil {
		return err
	}
	var msg discord.MessageUpdate
	if oneItem {
		msg, err = d.itemTimingMessage(e.Ctx, chars, query, time.Now())
	} else {
		msg, err = d.timingMessage(e.Ctx, userID, chars, time.Now())
	}
	if err != nil {
		slog.ErrorContext(e.Ctx, "work out timing", slog.Bool("one_item", oneItem), slog.Any("err", err))
		msg = discord.NewMessageUpdate().WithContent("Something went wrong working out the timing. Try again in a " +
			"minute.")
	}
	_, err = e.UpdateInteractionResponse(msg, rest.WithCtx(e.Ctx))
	return err
}

// timingMessage is /timing for the user's own items.
func (d *Deps) timingMessage(ctx context.Context, userID int64, chars []link.Character, now time.Time) (
	discord.MessageUpdate, error,
) {
	r, err := d.Analyzer.Timings(ctx, userID, chars, now)
	if err != nil {
		return discord.MessageUpdate{}, err
	}
	ids := make([]int64, len(r.Items))
	for i, it := range r.Items {
		ids[i] = it.ItemID
	}
	return discord.NewMessageUpdateV2(timingCard(r, d.emoji.For(ctx, ids))...), nil
}

// itemTimingMessage is /timing for one item, picked from autocomplete (its ID) or typed (its name).
func (d *Deps) itemTimingMessage(ctx context.Context, chars []link.Character, query string, now time.Time) (
	discord.MessageUpdate, error,
) {
	id, err := strconv.ParseInt(query, 10, 64)
	if err != nil {
		found, err := d.Analyzer.SearchItems(ctx, chars, strings.TrimSpace(query))
		if err != nil {
			return discord.MessageUpdate{}, err
		}
		for _, f := range found {
			if strings.EqualFold(f.Name, strings.TrimSpace(query)) || id == 0 {
				id = f.ID
			}
		}
	}
	if id == 0 {
		m, _ := trends.MarketOf(chars)
		return discord.NewMessageUpdate().WithContent(fmt.Sprintf("No item matching %q has prices by time of day "+
			"on the %s auction house yet. Pick one from the list as you type.", query, m.Name)), nil
	}
	it, err := d.Analyzer.ItemTiming(ctx, chars, id, now)
	if err != nil {
		return discord.MessageUpdate{}, err
	}
	return discord.NewMessageUpdateV2(itemTimingCard(it, d.emoji.For(ctx, []int64{id}))...), nil
}

func handleFlips(d *Deps, e *handler.CommandEvent) error {
	chars, err := d.Linker.Characters(e.Ctx, callerID(e.User()))
	if err != nil {
		slog.ErrorContext(e.Ctx, "list characters for flips", slog.Any("err", err))
		return reply(e, "Something went wrong reading your account. Try again in a minute.")
	}
	if err := e.DeferCreateMessage(false, rest.WithCtx(e.Ctx)); err != nil {
		return err
	}
	msg := discord.NewMessageUpdate().WithContent("Something went wrong working out flips. Try again in a minute.")
	if r, err := d.Analyzer.Flips(e.Ctx, chars, time.Now()); err != nil {
		slog.ErrorContext(e.Ctx, "work out flips", slog.Any("err", err))
	} else {
		ids := make([]int64, len(r.Flips))
		for i, f := range r.Flips {
			ids[i] = f.ItemID
		}
		msg = discord.NewMessageUpdateV2(flipsCard(r, d.emoji.For(e.Ctx, ids))...)
	}
	_, err = e.UpdateInteractionResponse(msg, rest.WithCtx(e.Ctx))
	return err
}

// timingCard is /timing for the user's own items.
func timingCard(r trends.TimingReport, icons map[int64]string) []discord.LayoutComponent {
	return fitCard(icons, func(style itemStyle) []discord.LayoutComponent {
		head := "## ⏰ Best times to buy and sell\n-# " + timingScope(r.Market, r.Days) + style.note()
		parts := []discord.ContainerSubComponent{discord.NewTextDisplay(head), discord.NewLargeSeparator()}
		var body string
		switch {
		case !r.Followed:
			body = "Timing covers the " + trends.Markets[0].Name + " auction house for now, and none of your digest " +
				"characters trades there. /timing item:<name> shows any item there."
		case len(r.Items) == 0 && r.Days < trends.MinTimingDays:
			body = fmt.Sprintf("📈 Not enough history yet: patterns need %d days of prices by time of day, and your "+
				"items have %d so far.", trends.MinTimingDays, r.Days)
		case len(r.Items) == 0:
			body = "None of your crafts or materials has a clear pattern yet: no part of the day is usually 10% or " +
				"more off its day's price."
		default:
			var b strings.Builder
			for i, it := range r.Items {
				if i > 0 {
					b.WriteString("\n")
				}
				writeTimedItem(&b, i+1, it, style)
			}
			body = b.String()
		}
		parts = append(parts, discord.NewTextDisplay(body))
		if foot := timingFooter(r); foot != "" {
			parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(foot))
		}
		return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
	})
}

// timingScope is the subtitle under a timing heading: the market, the history and how to read it.
func timingScope(m trends.Market, days int) string {
	return fmt.Sprintf("%s auction house · %s, Eastern time · each part of the day against that day's usual price",
		m.Name, history(days))
}

func history(days int) string {
	if days == 1 {
		return "the last day"
	}
	return fmt.Sprintf("the last %d days", min(days, trends.TimingDays))
}

func writeTimedItem(b *strings.Builder, n int, it trends.TimedItem, style itemStyle) {
	lo, hi := it.Pattern()
	fmt.Fprintf(b, "**%d. %s** · %s\n", n, style.name(it.ItemID, it.Item), it.Label)
	var sides []string
	if lo.OK {
		sides = append(sides, fmt.Sprintf("Cheapest %s, **%s below** (%d of %d days)", partWhen(lo.Part),
			percent(-lo.Change), lo.Below, lo.Days))
	}
	if hi.OK {
		sides = append(sides, fmt.Sprintf("most expensive %s, **%s above** (%d of %d days)", partWhen(hi.Part),
			percent(hi.Change), hi.Above, hi.Days))
	}
	if !lo.OK {
		sides[0] = "Most expensive" + strings.TrimPrefix(sides[0], "most expensive")
	}
	b.WriteString(strings.Join(sides, " · "))
	fmt.Fprintf(b, "\n-# Usually %s · %s listed", trends.Money(it.Price), units(it.Listed))
	if perDay, ok := it.Sales(); ok {
		b.WriteString(" · " + soldText(perDay))
	}
}

func timingFooter(r trends.TimingReport) string {
	var notes []string
	if r.Unclear > 0 {
		notes = append(notes, fmt.Sprintf("%d more of your items have no clear pattern", r.Unclear))
	}
	if r.Young > 0 {
		notes = append(notes, fmt.Sprintf("%d have under %d days of history", r.Young, trends.MinTimingDays))
	}
	foot := "-# "
	if len(notes) > 0 {
		foot += strings.Join(notes, ", and ") + ". "
	}
	return foot + "A pattern is a part of the day usually 10% or more off its day's price, on most days. " +
		"/timing item:<name> shows one item's whole day and week."
}

// itemTimingCard is /timing for one item: each part of its day, and its week once there's enough history.
func itemTimingCard(it trends.ItemTiming, icons map[int64]string) []discord.LayoutComponent {
	t := it.Timing
	return fitCard(icons, func(style itemStyle) []discord.LayoutComponent {
		head := "## ⏰ " + style.name(t.ItemID, it.Name) + "\n-# " + timingScope(it.Market, t.Days) + style.note()
		if !it.Followed {
			head += "\n-# None of your digest characters trades on a followed auction house, so this is " +
				it.Market.Name + "'s."
		}
		parts := []discord.ContainerSubComponent{discord.NewTextDisplay(head), discord.NewLargeSeparator()}
		if t.Days == 0 {
			parts = append(parts, discord.NewTextDisplay(fmt.Sprintf("No prices by time of day for %s on the %s "+
				"auction house yet.", it.Name, it.Market.Name)))
			return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
		}
		var b strings.Builder
		if t.Days < trends.MinTimingDays {
			fmt.Fprintf(&b, "📈 Early: %d of the %d days a pattern needs.\n", t.Days, trends.MinTimingDays)
		}
		for p := pricing.Night; p <= pricing.Evening; p++ {
			s := t.Parts[p]
			if s.Days == 0 {
				fmt.Fprintf(&b, "%s %s · ⬜ no data\n", partEmoji[p], partNames[p])
				continue
			}
			fmt.Fprintf(&b, "%s %s · %s **%s** · %s · %s listed", partEmoji[p], partNames[p],
				signalSquare(s.Signal(trends.MinTimingDays)), signedPercent(s.Change), heldText(s), units(s.Listed))
			if _, ok := t.Sales(); ok {
				fmt.Fprintf(&b, ", %s sold", units(s.Sold))
			}
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "-# Usually %s · %s listed", trends.Money(t.Price), units(t.Listed))
		if perDay, ok := t.Sales(); ok {
			b.WriteString(" · " + soldText(perDay))
		}
		b.WriteString(". 🟩 a cheap part, 🟥 an expensive one: 10% or more off, on most days.")
		parts = append(parts, discord.NewTextDisplay(b.String()), discord.NewSmallSeparator(),
			discord.NewTextDisplay(weekText(t)))
		return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
	})
}

// heldText says how often a part leaned the way its median does: "below on 9 of 10 days".
func heldText(s trends.PartStat) string {
	days := plural(s.Days, "day", "days")
	if signedPercent(s.Change) == "0%" {
		return fmt.Sprintf("even over %d %s", s.Days, days)
	}
	if s.Change < 0 {
		return fmt.Sprintf("below on %d of %d %s", s.Below, s.Days, days)
	}
	return fmt.Sprintf("above on %d of %d %s", s.Above, s.Days, days)
}

// weekText is the item's week: a row per weekday with enough history, a square per part of the day.
func weekText(t trends.Timing) string {
	var b strings.Builder
	b.WriteString("### By day of the week\n")
	rows := 0
	for _, d := range []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday,
		time.Saturday, time.Sunday} {
		cells := 0
		var row strings.Builder
		for p := pricing.Night; p <= pricing.Evening; p++ {
			s := t.Week[d][p]
			if s.Days < trends.MinWeekdayDays {
				row.WriteString("⬜")
				continue
			}
			cells++
			row.WriteString(signalSquare(s.Signal(trends.MinWeekdayDays)))
		}
		if cells > 0 {
			fmt.Fprintf(&b, "`%s` %s\n", d.String()[:3], row.String())
			rows++
		}
	}
	if rows == 0 {
		return fmt.Sprintf("### By day of the week\n-# Shows once there are %d weeks of prices by time of day: "+
			"%d %s so far.", trends.MinWeekdayDays, t.Days, plural(t.Days, "day", "days"))
	}
	b.WriteString("-# Columns: night, morning, afternoon, evening. ⬜ not enough history yet.")
	return b.String()
}

// flipsCard is /flips.
func flipsCard(r trends.FlipReport, icons map[int64]string) []discord.LayoutComponent {
	return fitCard(icons, func(style itemStyle) []discord.LayoutComponent {
		head := "## 💱 Flips · " + r.Market.Name + " auction house\n-# Buy when an item is usually cheap and post " +
			"it when it's usually expensive, from " + history(r.Days) + " in Eastern time. Profit is after the 5% " +
			"auction house cut, before deposits." + style.note()
		if !r.Followed {
			head += "\n-# None of your digest characters trades on a followed auction house, so these are " +
				r.Market.Name + "'s."
		}
		if r.Days < trends.FlipEarlyDays {
			head += fmt.Sprintf("\n-# ⚠️ Early data: %d %s of history. Patterns this young can break; they're more "+
				"trustworthy after %d days.", r.Days, plural(r.Days, "day", "days"), trends.FlipEarlyDays)
		}
		parts := []discord.ContainerSubComponent{discord.NewTextDisplay(head), discord.NewLargeSeparator()}
		if len(r.Flips) == 0 {
			parts = append(parts, discord.NewTextDisplay("No flips right now: nothing is usually cheap and then "+
				"expensive enough later to clear the cut by 10% or more."))
			return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
		}
		var b strings.Builder
		for i, f := range r.Flips {
			if i > 0 {
				b.WriteString("\n")
			}
			fmt.Fprintf(&b, "**%d. %s**\nBuy %s ≈ %s · post %s ≈ %s · **+%s** each (%s)\n"+
				"-# Held on %d of %d days · about %s listed when it's cheap",
				i+1, style.name(f.ItemID, f.Item), partWhen(f.Buy), trends.Money(f.BuyPrice), partWhen(f.Sell),
				trends.Money(f.SellPrice), trends.Money(f.Profit), percent(f.Margin), f.Held, f.Days, units(f.Listed))
			if f.SalesOK {
				fmt.Fprintf(&b, " · %s, %s of them %s", soldText(f.SoldPerDay), units(f.SoldWhenDear),
					strings.Trim(partWhen(f.Sell), "*"))
			}
		}
		parts = append(parts, discord.NewTextDisplay(b.String()))
		return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
	})
}

var (
	partNames = [4]string{"Night", "Morning", "Afternoon", "Evening"}
	partEmoji = [4]string{"🌙", "🌅", "☀️", "🌆"}
)

// partWhen is a part of the day in a sentence: "**in the evening**".
func partWhen(p pricing.Part) string {
	if p == pricing.Night {
		return "**at night**"
	}
	return "**in the " + strings.ToLower(partNames[p]) + "**"
}

// upcomingPart is a part of the day relative to now: "this evening", "tomorrow morning", "overnight".
func upcomingPart(p pricing.Part, tomorrow bool) string {
	if p == pricing.Night {
		return "overnight"
	}
	when := "this "
	if tomorrow {
		when = "tomorrow "
	}
	return when + strings.ToLower(partNames[p])
}

func signalSquare(signal int) string {
	switch signal {
	case -1:
		return "🟩"
	case 1:
		return "🟥"
	}
	return "🟨"
}

// percent is a fraction as a whole percentage: "37%".
func percent(f float64) string { return fmt.Sprintf("%.0f%%", f*100) }

// signedPercent is a change as a signed whole percentage: "+21%", "−37%", "0%".
func signedPercent(f float64) string {
	switch pct := f * 100; {
	case pct >= 0.5:
		return fmt.Sprintf("+%.0f%%", pct)
	case pct <= -0.5:
		return fmt.Sprintf("−%.0f%%", -pct)
	}
	return "0%"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
