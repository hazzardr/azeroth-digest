package discord

import (
	"context"
	"fmt"
	"log/slog"
	"math"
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

const (
	planName       = "plan"
	planItemOption = "item"
)

// planCommand is /plan: when to buy a craft's materials and sell what it makes, for the user's crafts or one.
func planCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             planName,
			Description:      "When to buy your crafts' materials and when to sell what you make",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
			Options: []discord.ApplicationCommandOption{
				discord.ApplicationCommandOptionString{
					Name:         planItemOption,
					Description:  "One of your crafts, for its full plan",
					Autocomplete: true,
				},
			},
		},
		Path: "/plan",
		HandleFunc: func(data discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			return handlePlan(d, data, e)
		},
	}
}

// registerPlanHandlers adds /plan's autocomplete (the user's crafts by name) and the digest's Details dropdown.
func registerPlanHandlers(r *handler.Mux, d *Deps) {
	r.Autocomplete("/plan", func(e *handler.AutocompleteEvent) error {
		userID := callerID(e.User())
		chars, err := d.Linker.Characters(e.Ctx, userID)
		if err != nil {
			slog.WarnContext(e.Ctx, "list characters for autocomplete", slog.Any("err", err))
		}
		found, err := d.Analyzer.SearchCrafts(e.Ctx, userID, chars, e.Data.String(planItemOption))
		if err != nil {
			slog.WarnContext(e.Ctx, "search crafts for autocomplete", slog.Any("err", err))
		}
		choices := make([]discord.AutocompleteChoice, len(found))
		for i, f := range found {
			choices[i] = discord.AutocompleteChoiceString{Name: truncate(f.Name, 100), Value: strconv.FormatInt(f.ID, 10)}
		}
		return e.AutocompleteResult(choices)
	})
	r.SelectMenuComponent(detailsID, func(data discord.SelectMenuInteractionData, e *handler.ComponentEvent) error {
		sel, ok := data.(discord.StringSelectMenuInteractionData)
		if !ok || len(sel.Values) == 0 {
			return nil
		}
		values := sel.Values
		kind, idText, _ := strings.Cut(values[0], ":")
		id, err := strconv.ParseInt(idText, 10, 64)
		if err != nil {
			return fmt.Errorf("details value %q: %w", values[0], err)
		}
		userID := callerID(e.User())
		chars, err := d.Linker.Characters(e.Ctx, userID)
		if err != nil {
			return fmt.Errorf("list characters for details: %w", err)
		}
		// A new message, so the digest stays as it was.
		if err := e.DeferCreateMessage(false, rest.WithCtx(e.Ctx)); err != nil {
			return err
		}
		var msg discord.MessageUpdate
		if kind == "plan" {
			msg, err = d.craftPlanMessage(e.Ctx, userID, chars, id, time.Now())
		} else {
			msg, err = d.itemTimingMessage(e.Ctx, chars, idText, time.Now())
		}
		if err != nil {
			slog.ErrorContext(e.Ctx, "work out details", slog.String("value", values[0]), slog.Any("err", err))
			msg = discord.NewMessageUpdate().WithContent("Something went wrong working that out. Try again in a minute.")
		}
		_, err = e.UpdateInteractionResponse(msg, rest.WithCtx(e.Ctx))
		return err
	})
}

func handlePlan(d *Deps, data discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
	userID := callerID(e.User())
	chars, err := d.Linker.Characters(e.Ctx, userID)
	if err != nil {
		slog.ErrorContext(e.Ctx, "list characters for plan", slog.Any("err", err))
		return reply(e, "Something went wrong reading your account. Try again in a minute.")
	}
	if len(chars) == 0 {
		return reply(e, "Link your Battle.net account with /link first; plans follow your characters' recipes.")
	}
	if !anySelected(chars) {
		return reply(e, "Choose your professions with /link first; plans follow their recipes.")
	}
	if err := e.DeferCreateMessage(false, rest.WithCtx(e.Ctx)); err != nil {
		return err
	}
	var msg discord.MessageUpdate
	if query, one := data.OptString(planItemOption); one {
		msg, err = d.craftPlanByName(e.Ctx, userID, chars, query, time.Now())
	} else {
		msg, err = d.plansMessage(e.Ctx, userID, chars, time.Now())
	}
	if err != nil {
		slog.ErrorContext(e.Ctx, "work out plans", slog.Any("err", err))
		msg = discord.NewMessageUpdate().WithContent("Something went wrong working out the plan. Try again in a minute.")
	}
	_, err = e.UpdateInteractionResponse(msg, rest.WithCtx(e.Ctx))
	return err
}

// plansMessage is /plan without an item: the user's crafts with a plan.
func (d *Deps) plansMessage(ctx context.Context, userID int64, chars []link.Character, now time.Time) (
	discord.MessageUpdate, error,
) {
	r, err := d.Analyzer.Plans(ctx, userID, chars, now)
	if err != nil {
		return discord.MessageUpdate{}, err
	}
	ids := make([]int64, len(r.Crafts))
	for i, c := range r.Crafts {
		ids[i] = c.ItemID
	}
	return discord.NewMessageUpdateV2(plansCard(r, d.emoji.For(ctx, ids))...), nil
}

// craftPlanByName is /plan item:<x>, picked from autocomplete (the item's ID) or typed (its name).
func (d *Deps) craftPlanByName(ctx context.Context, userID int64, chars []link.Character, query string,
	now time.Time,
) (discord.MessageUpdate, error) {
	id, err := strconv.ParseInt(query, 10, 64)
	if err != nil {
		found, err := d.Analyzer.SearchCrafts(ctx, userID, chars, query)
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
		return discord.NewMessageUpdate().WithContent(fmt.Sprintf("None of your recipes makes anything matching %q. "+
			"Pick one from the list as you type.", query)), nil
	}
	return d.craftPlanMessage(ctx, userID, chars, id, now)
}

// craftPlanMessage is one craft's full plan.
func (d *Deps) craftPlanMessage(ctx context.Context, userID int64, chars []link.Character, itemID int64,
	now time.Time,
) (discord.MessageUpdate, error) {
	detail, err := d.Analyzer.CraftDetail(ctx, userID, chars, itemID, now)
	if err != nil {
		return discord.MessageUpdate{}, err
	}
	ids := []int64{itemID}
	if detail.Craft.Plan != nil {
		for _, m := range detail.Craft.Plan.Materials {
			ids = append(ids, m.ItemID)
		}
	}
	if detail.Craft.Now != nil {
		for _, m := range detail.Craft.Now.Materials {
			ids = append(ids, m.ItemID)
		}
	}
	return discord.NewMessageUpdateV2(craftPlanCard(detail, d.emoji.For(ctx, ids))...), nil
}

// plansCard is /plan without an item.
func plansCard(r trends.PlanReport, icons map[int64]string) []discord.LayoutComponent {
	return fitCard(icons, func(style itemStyle) []discord.LayoutComponent {
		head := "## ⏰ Craft plans\n-# " + timingScope(r.Market, r.Days) + style.note()
		parts := []discord.ContainerSubComponent{discord.NewTextDisplay(head), discord.NewLargeSeparator()}
		var body string
		switch {
		case !r.Followed:
			body = "Plans cover the " + trends.Markets[0].Name + " auction house for now, and none of your digest " +
				"characters trades there."
		case len(r.Crafts) == 0 && r.Days < trends.MinTimingDays:
			body = fmt.Sprintf("📈 Not enough history yet: plans need %d days of prices by time of day, and your "+
				"crafts have %d so far.", trends.MinTimingDays, r.Days)
		case len(r.Crafts) == 0:
			body = "None of your crafts has a plan yet: no time to buy materials and sell beats usual prices on most " +
				"days, by enough to bother."
		default:
			var b strings.Builder
			for i, c := range r.Crafts {
				if i > 0 {
					b.WriteString("\n")
				}
				fmt.Fprintf(&b, "**%d. %s** · %s", i+1, style.name(c.ItemID, c.Item), c.Profession)
				writeListedPlans(&b, c, style)
				if extra := craftExtras(c); extra != "" && !style.brief {
					b.WriteString("\n-# " + extra)
				}
			}
			body = b.String()
		}
		parts = append(parts, discord.NewTextDisplay(body), discord.NewSmallSeparator(),
			discord.NewTextDisplay(plansFoot(r)))
		return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
	})
}

// plansFoot is /plan's footnotes: how plans work, the crafts without one, the scorecard and the wait for plans by
// day of the week.
func plansFoot(r trends.PlanReport) string {
	foot := "-# ⏰ A plan buys every material in one part of the day and sells in another, tested day by day " +
		"on the history; 📅 one by day of the week buys on one weekday and sells on another, tested week by " +
		"week. /plan item:<craft> shows one craft's materials and selling."
	if r.Unplanned > 0 {
		foot = fmt.Sprintf("-# %d more of your crafts have no plan that beats usual prices. ", r.Unplanned) +
			strings.TrimPrefix(foot, "-# ")
	}
	if line := scorecardText(r.Score); line != "" {
		foot += "\n" + line
	}
	if r.Followed && r.Days < trends.WeekPlanDays {
		foot += "\n-# " + weekPlanWait(r.Days, "your crafts have")
	}
	return foot
}

// writeListedPlans adds a craft's plans to /plan's list: by part of the day and by day of the week, each with its
// profit, or in the digest's shorter lines when the style is brief.
func writeListedPlans(b *strings.Builder, c trends.Craft, style itemStyle) {
	if p := c.Plan; p != nil && style.brief {
		b.WriteString("\n" + planLine(*p))
	} else if p != nil {
		fmt.Fprintf(b, "\n⏰ %s: **%s** a craft, **+%s** over usual prices (%d of %d days)", planTiming(*p),
			trends.Money(p.Profit), trends.Money(p.Gain), p.Held, p.Days)
	}
	if p := c.WeekPlan; p != nil && style.brief {
		b.WriteString("\n" + weekPlanLine(*p))
	} else if p != nil {
		fmt.Fprintf(b, "\n📅 %s: **%s** a craft, **+%s** over the week's usual prices (%d of %d weeks)",
			weekPlanTiming(*p), trends.Money(p.Profit), trends.Money(p.Gain), p.Held, p.Weeks)
	}
}

// craftExtras is a craft's sales, days of stock, profit a day and consistency, as one line; "" for none.
func craftExtras(c trends.Craft) string {
	var extras []string
	if c.SoldOK {
		extras = append(extras, soldText(c.SoldPerDay))
	}
	if days, ok := c.DaysOfStock(); ok {
		extras = append(extras, stockText(days))
	}
	if perDay, ok := c.ProfitPerDay(); ok && perDay > 0 {
		extras = append(extras, "≈ "+trends.Money(perDay)+" a day at usual prices")
	}
	if profitable, of, ok := c.Consistent(); ok {
		extras = append(extras, fmt.Sprintf("profitable %d of %d days", profitable, of))
	}
	return strings.Join(extras, " · ")
}

// craftPlanCard is one craft's full plan: the plan, its materials and its selling.
func craftPlanCard(d trends.CraftDetail, icons map[int64]string) []discord.LayoutComponent {
	return fitCard(icons, func(style itemStyle) []discord.LayoutComponent {
		c := d.Craft
		head := "## ⏰ Plan: " + style.name(c.ItemID, d.Name)
		if d.Priced {
			head += " · " + c.Profession
		}
		days := 0
		if d.Timing != nil {
			days = d.Timing.Days
		}
		head += "\n-# " + timingScope(d.Market, days) + style.note()
		parts := []discord.ContainerSubComponent{discord.NewTextDisplay(head), discord.NewLargeSeparator()}
		switch {
		case !d.Followed:
			return planCard(append(parts, discord.NewTextDisplay("Plans cover the "+trends.Markets[0].Name+
				" auction house for now, and none of your digest characters trades there.")))
		case !d.Found:
			return planCard(append(parts, discord.NewTextDisplay(fmt.Sprintf("None of your recipes in your digest "+
				"professions makes %s.", d.Name))))
		case !d.Priced:
			return planCard(append(parts, discord.NewTextDisplay(fmt.Sprintf("%s or its materials have no prices "+
				"right now, so it can't be planned.", d.Name))))
		}
		parts = append(parts, discord.NewTextDisplay(craftPlanSummary(d)))
		if p := c.Plan; p != nil {
			parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(materialsPlanText(*p, style)))
		}
		parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(sellingText(d)))
		if c.Now != nil {
			parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(rightNowText(c, style)))
		}
		return planCard(parts)
	})
}

// craftPlanSummary is one craft's profit at usual prices and its plans, with their scores.
func craftPlanSummary(d trends.CraftDetail) string {
	c := d.Craft
	var b strings.Builder
	if d.Learnable {
		b.WriteString("📜 A recipe you don't know yet.\n")
	}
	each := "a craft"
	if c.Makes != 1 {
		each = fmt.Sprintf("a craft (makes %s)", strings.TrimSuffix(fmt.Sprintf("%.1f", c.Makes), ".0"))
	}
	fmt.Fprintf(&b, "At usual prices: sells for %s after the cut, materials %s, profit **%s** %s.",
		trends.Money(c.Sell), trends.Money(c.Cost), trends.Money(c.Profit[trends.Now]), each)
	if p := c.Plan; p != nil {
		fmt.Fprintf(&b, "\n⏰ **Plan:** %s: profit **%s** a craft, **+%s** over usual prices, on %d of the last "+
			"%d days.", lowerFirst(planTiming(*p)), trends.Money(p.Profit), trends.Money(p.Gain), p.Held, p.Days)
	} else {
		fmt.Fprintf(&b, "\n⏰ No plan: %s.", noPlanReason(d))
	}
	if score := scoreText(c.PlanScore, "days"); score != "" {
		b.WriteString("\n-# " + score)
	}
	if week := weekPlanText(d); week != "" {
		b.WriteString("\n" + week)
	}
	if score := scoreText(c.WeekPlanScore, "weeks"); score != "" {
		b.WriteString("\n-# " + score)
	}
	return b.String()
}

func planCard(parts []discord.ContainerSubComponent) []discord.LayoutComponent {
	return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
}

// weekPlanText is a craft's plan by day of the week, or why it has none; "" when it has no prices by time of
// day, which the plan by part of the day already says.
func weekPlanText(d trends.CraftDetail) string {
	p := d.Craft.WeekPlan
	switch {
	case p != nil:
		return fmt.Sprintf("📅 **By day of the week:** %s: profit **%s** a craft, **+%s** over the week's usual "+
			"prices, in %d of the last %d weeks.", lowerFirst(weekPlanTiming(*p)), trends.Money(p.Profit),
			trends.Money(p.Gain), p.Held, p.Weeks)
	case d.Timing == nil:
		return ""
	case d.Timing.Days < trends.WeekPlanDays:
		return "📅 " + weekPlanWait(d.Timing.Days, "it has")
	}
	return "📅 No plan by day of the week: no day to buy its materials and day to sell beats the week's usual " +
		"prices most weeks, by enough to bother."
}

// weekPlanWait says plans by day of the week aren't worked out yet, as in "Plans by day of the week need 2 weeks
// of prices by time of day; your crafts have 9 days so far (5 to go).".
func weekPlanWait(days int, have string) string {
	return fmt.Sprintf("Plans by day of the week need %d weeks of prices by time of day; %s %d %s so far (%d to "+
		"go).", trends.WeekPlanDays/7, have, days, plural(days, "day", "days"), trends.WeekPlanDays-days)
}

// lowerFirst lowercases a sentence's first letter, to go after a colon.
func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// noPlanReason says why a priced craft has no plan.
func noPlanReason(d trends.CraftDetail) string {
	switch {
	case d.Timing == nil:
		return "it isn't listed often enough to have prices by time of day"
	case d.Timing.Days < trends.MinTimingDays:
		return fmt.Sprintf("plans need %d days of prices by time of day, and it has %d so far", trends.MinTimingDays,
			d.Timing.Days)
	}
	return "no time to buy its materials and sell it beats usual prices on most days, by enough to bother"
}

// materialsPlanText lists a plan's materials: each one's price when the plan buys it, and its share of the cost.
func materialsPlanText(p trends.CraftPlan, style itemStyle) string {
	var b strings.Builder
	fmt.Fprintf(&b, "### 🧺 Materials, bought %s\n", partWhen(p.Buy))
	for _, m := range p.Materials {
		fmt.Fprintf(&b, "%d × **%s** · ", m.Quantity, style.name(m.ItemID, m.Item))
		if m.Vendor > 0 {
			fmt.Fprintf(&b, "from a vendor, %s each", trends.Money(m.Vendor))
		} else {
			fmt.Fprintf(&b, "%s then · %s listed", signedPercent(m.Change), units(m.Listed))
		}
		share := percent(m.Share)
		if m.Share < 0.005 {
			share = "under 1%"
		}
		fmt.Fprintf(&b, " · %s of the cost\n", share)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// sellingText is how the product sells: by part of the day, its sales, stock, profit a day and consistency.
func sellingText(d trends.CraftDetail) string {
	var b strings.Builder
	b.WriteString("### 🏷️ Selling\n")
	if t := d.Timing; t != nil {
		for p := pricing.Night; p <= pricing.Evening; p++ {
			s := t.Parts[p]
			if s.Days == 0 {
				continue
			}
			fmt.Fprintf(&b, "%s %s %s **%s**", partEmoji[p], partNames[p],
				signalSquare(s.Signal(trends.MinTimingDays)), signedPercent(s.Change))
			if _, ok := t.Sales(); ok {
				fmt.Fprintf(&b, " · %s sold", units(s.Sold))
			}
			b.WriteString("\n")
		}
	}
	if bt := d.Craft.Batch; bt != nil {
		b.WriteString(batchText(*bt, d.Craft.Makes) + "\n")
	}
	if extra := craftExtras(d.Craft); extra != "" {
		b.WriteString("-# " + extra + "\n")
	}
	if _, ok := d.Craft.ProfitPerDay(); ok {
		fmt.Fprintf(&b, "-# Profit a day assumes you sell %s of the market's daily sales, at most %d.\n",
			percent(trends.MarketShare), trends.MaxSoldPerDay)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// rightNowText is one craft at the newest prices: each material against usual with its good price and
// break-even, then whether to buy and sell.
func rightNowText(c trends.Craft, style itemStyle) string {
	r := c.Now
	var b strings.Builder
	fmt.Fprintf(&b, "### 🎯 Right now · prices from <t:%d:t>\n", r.At.Unix())
	for _, m := range r.Materials {
		fmt.Fprintf(&b, "%d × **%s** · ", m.Quantity, style.name(m.ItemID, m.Item))
		switch {
		case m.Vendor > 0:
			fmt.Fprintf(&b, "from a vendor, %s each\n", trends.Money(m.Vendor))
			continue
		case m.Made:
			fmt.Fprintf(&b, "made yourself, about %s each\n", trends.Money(m.Usual))
			continue
		case m.Fixed:
			fmt.Fprintf(&b, "about %s each\n", trends.Money(m.Usual))
			continue
		case m.Stale:
			fmt.Fprintf(&b, "no prices from the last %d hours", int(trends.NowMaxAge.Hours()))
		case !m.Priced:
			b.WriteString("none listed now")
		default:
			fmt.Fprintf(&b, "now **%s** (%s) · %s listed", trends.Money(m.Now), signedPercent(m.Change()),
				units(float64(m.Listed)))
		}
		fmt.Fprintf(&b, " · good ≤ %s", trends.Money(m.Good))
		if m.GoodPartOK {
			b.WriteString(" " + strings.Trim(partWhen(m.GoodPart), "*"))
		}
		if m.LimitOK && m.Limit > m.Good {
			fmt.Fprintf(&b, " · break-even %s", trends.Money(m.Limit))
		}
		b.WriteString("\n")
	}
	b.WriteString(buyNowText(c) + "\n" + sellNowText(*r))
	if r.Product.LimitOK {
		fmt.Fprintf(&b, "\n-# Don't sell under %s: that's break-even with materials at usual prices.",
			trends.Money(r.Product.Limit))
	}
	return b.String()
}

// scoreText is how a plan picked without the last days did on them: "📊 Picked without the last 7 days, the
// plan beat usual prices on 5 of 7 of them, +40s a craft on median."; "" with no score. unit is "days" or
// "weeks", for what Held and Days count.
func scoreText(s *trends.PlanScore, unit string) string {
	if s == nil {
		return ""
	}
	text := fmt.Sprintf("📊 Picked without the last %d days, the plan beat usual prices on %d of %d %s of them, "+
		"%s a craft on median", trends.ScoreDays, s.Held, s.Days, plural(s.Days, strings.TrimSuffix(unit, "s"), unit),
		signedMoney(s.Gain))
	if !s.Same {
		text += "; it was a different plan from today's"
	}
	return text + "."
}

// scorecardText is /plan's line on how the user's plans did on days they didn't see; "" with none scored.
func scorecardText(s trends.Scorecard) string {
	if s.Plans == 0 {
		return ""
	}
	return fmt.Sprintf("-# 📊 Picked without the last %d days and run on them, %d of %d %s beat usual prices on "+
		"most days (%d of %d days), %s a craft on median.", trends.ScoreDays, s.Beat, s.Plans,
		plural(s.Plans, "plan", "plans"), s.Held, s.Days, signedMoney(s.Gain))
}

// signedMoney is copper with its sign: "+40s", "-12c", "+0c".
func signedMoney(c int64) string {
	if c < 0 {
		return trends.Money(c)
	}
	return "+" + trends.Money(c)
}

// batchText is how many of a craft to make and how long they'd take to sell, as in "📦 Make **34** for a week
// of selling. About 250 are listed under 1s 30c now, so they'd take about **6 days** to sell.".
func batchText(b trends.Batch, makes float64) string {
	text := fmt.Sprintf("📦 Make **%s** for a week of selling", units(float64(b.Crafts)))
	if makes != 1 {
		text += fmt.Sprintf(" (%s items)", units(b.Units))
	}
	ahead := "None are"
	switch {
	case b.AheadMore && b.Ahead < 0.5:
		ahead = "Some are"
	case b.AheadMore:
		ahead = "Over " + units(b.Ahead) + " are"
	case b.Ahead >= 0.5:
		ahead = "About " + units(b.Ahead) + plural(int(math.Round(b.Ahead)), " is", " are")
	}
	return text + fmt.Sprintf(". %s listed under %s now, so they'd take %s to sell.", ahead,
		trends.Money(b.ListAt), sellDaysText(b))
}

// sellDaysText is how long a batch takes to sell: "about **6 days**", "under a day", "at least **9 days**" when
// there may be more listed ahead than counted.
func sellDaysText(b trends.Batch) string {
	if b.Days < 1 && !b.AheadMore {
		return "**under a day**"
	}
	about := "about"
	if b.AheadMore {
		about = "at least"
	}
	n := max(1, int(math.Round(b.Days)))
	return fmt.Sprintf("%s **%d %s**", about, n, plural(n, "day", "days"))
}
