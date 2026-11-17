package discord

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/handler"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/pricing"
	"azeroth-digest/internal/trends"
)

// digestCommand replies with the digest right away, outside the schedule. It doesn't count as a delivery, so the
// next scheduled one still goes out.
func digestCommand(d *Deps) SlashCommand {
	return SlashCommand{
		Metadata: discord.SlashCommandCreate{
			Name:             "digest",
			Description:      "Get your digest now, with the latest auction house trends",
			IntegrationTypes: userInstall,
			Contexts:         botDMOnly,
		},
		Path: "/digest",
		HandleFunc: func(_ discord.SlashCommandInteractionData, e *handler.CommandEvent) error {
			return handleDigest(d, e)
		},
	}
}

// handleDigest is /digest: checks there is something to send, then the digest as the reply.
func handleDigest(d *Deps, e *handler.CommandEvent) error {
	userID := callerID(e.User())
	chars, err := d.Linker.Characters(e.Ctx, userID)
	if err != nil {
		slog.ErrorContext(e.Ctx, "list characters for digest", slog.Any("err", err))
		return reply(e, "Something went wrong reading your account. Try again in a minute.")
	}
	if len(chars) == 0 {
		return reply(e, "Link your Battle.net account with /link first; your digest follows your characters.")
	}
	if !anySelected(chars) {
		return reply(e, "Choose the professions your digest follows with /link first.")
	}
	// Working out the trends can outlast Discord's 3-second reply deadline while a scrape is writing.
	if err := e.DeferCreateMessage(false, rest.WithCtx(e.Ctx)); err != nil {
		return err
	}
	now := time.Now()
	msg := discord.NewMessageUpdate().
		WithContent("Something went wrong working out your trends. Try again in a minute.")
	if report, err := d.Analyzer.Report(e.Ctx, userID, chars, now); err != nil {
		slog.ErrorContext(e.Ctx, "work out trends for digest", slog.Any("err", err))
	} else {
		msg = discord.NewMessageUpdateV2(digestCard(now, chars, report, d.emoji.For(e.Ctx, reportItems(report)))...)
	}
	_, err = e.UpdateInteractionResponse(msg, rest.WithCtx(e.Ctx))
	return err
}

// SendDigest renders one digest and DMs it. With no profession in the digest, nothing is sent.
func (b *Bot) SendDigest(ctx context.Context, discordUserID int64, slot time.Time, chars []link.Character,
	report trends.Report,
) error {
	if followingLine(chars) == "" {
		return nil
	}
	card := digestCard(slot, chars, report, b.emoji.For(ctx, reportItems(report)))
	return b.SendDM(ctx, discordUserID, discord.NewMessageCreateV2(card...))
}

// SendDigestFailed tells the user their scheduled digest for slot couldn't be put together or sent.
func (b *Bot) SendDigestFailed(ctx context.Context, discordUserID int64, slot time.Time) error {
	when := "morning"
	if slot.In(digest.Location).Hour() >= 12 {
		when = "evening"
	}
	return b.SendDM(ctx, discordUserID, discord.MessageCreate{Content: fmt.Sprintf("⚠️ Your %s digest couldn't "+
		"be put together this time. Run /digest to try again, or wait for your next one.", when)})
}

// reportItems is every item a digest names, for their icons.
func reportItems(r trends.Report) []int64 {
	var ids []int64
	for _, cs := range [][]trends.Craft{r.Crafts, r.Learnable} {
		for _, c := range cs {
			ids = append(ids, c.ItemID)
		}
	}
	for _, m := range r.Materials {
		ids = append(ids, m.ItemID)
	}
	if r.Tip != nil {
		ids = append(ids, r.Tip.ItemID)
	}
	return ids
}

// maxCardText is Discord's limit on the text in one message's text displays, counted conservatively in UTF-16
// code units.
const maxCardText = 4000

// wowheadItem is an item's page on Wowhead's Forever database, without the item ID.
const wowheadItem = "https://www.wowhead.com/forever/item="

// itemStyle is how a digest shows an item's name: after its emoji (icons, by item ID) and as a link to it on
// Wowhead. left names what's left out to fit Discord's limit, for a note under the header.
type itemStyle struct {
	icons map[int64]string
	links bool
	// brief leaves out the details beyond each item's price and sales: profit a day, days of stock,
	// consistency, craft plans and the digest's line on right now.
	brief bool
	left  string
}

func (s itemStyle) name(itemID int64, name string) string {
	if s.links && itemID > 0 {
		// The angle brackets stop Discord previewing every link.
		name = fmt.Sprintf("[%s](<%s%d>)", name, wowheadItem, itemID)
	}
	if m := s.icons[itemID]; m != "" {
		name = m + " " + name
	}
	return name
}

// digestCard is the digest message, or nil if no character has a chosen profession. icons are the items' emoji,
// by item ID; an item without one is listed without an icon. Items link to Wowhead, unless that would take the
// message past Discord's text limit: then it goes without the links, and if need be the icons, and says so.
func digestCard(slot time.Time, chars []link.Character, r trends.Report, icons map[int64]string,
) []discord.LayoutComponent {
	return fitCard(icons, func(style itemStyle) []discord.LayoutComponent {
		return buildCard(slot, chars, r, style)
	})
}

// fitCard builds a card listing items, with their icons and Wowhead links, unless that would take it past
// Discord's text limit: then it builds it again without the links, and if need be the icons. build shows
// style.note() under its heading, saying what was left out.
func fitCard(icons map[int64]string, build func(itemStyle) []discord.LayoutComponent) []discord.LayoutComponent {
	styles := []itemStyle{{icons: icons, links: true}, {icons: icons, left: "item links"}}
	if len(icons) > 0 {
		styles = append(styles, itemStyle{left: "item links and icons"})
	}
	styles = append(styles, itemStyle{brief: true, left: "item links, icons and details"})
	var card []discord.LayoutComponent
	for _, style := range styles {
		card = build(style)
		if card == nil || cardTextLen(card) <= maxCardText {
			break
		}
	}
	return card
}

// note is a line saying what the style left out to fit Discord's limit, starting with a newline; "" for nothing.
func (s itemStyle) note() string {
	if s.left == "" {
		return ""
	}
	return "\n-# ⚠️ This is too long for Discord with " + s.left + ", so they're left out this time."
}

func buildCard(slot time.Time, chars []link.Character, r trends.Report, style itemStyle,
) []discord.LayoutComponent {
	following := followingLine(chars)
	if following == "" {
		return nil
	}
	local := slot.In(digest.Location)
	part := "morning"
	if local.Hour() >= 12 {
		part = "evening"
	}
	header := fmt.Sprintf("## Your Azeroth Digest\n-# %s %s · <t:%d:D>", local.Weekday(), part, slot.Unix())
	if r.Followed {
		header += " · " + r.Market.Name + " auction house"
	}
	header += "\n" + following + style.note()
	parts := []discord.ContainerSubComponent{
		discord.NewTextDisplay(header),
		discord.NewLargeSeparator(),
	}
	switch {
	case !r.Followed:
		parts = append(parts, discord.NewTextDisplay(unfollowedText(r)))
	case !r.History:
		parts = append(parts, discord.NewTextDisplay("📈 Not enough auction house history yet. Trends start "+
			"once Azeroth Digest has watched the "+r.Market.Name+" auction house for a few hours."))
	default:
		parts = append(parts, marketParts(r, style)...)
	}
	return []discord.LayoutComponent{discord.NewContainer(parts...).WithAccentColor(colorSuccess)}
}

// marketParts is the digest's lists, for a market with history: crafts, recipes worth learning, materials, the
// tip, the best craft to buy or sell for right now, and the Details dropdown.
func marketParts(r trends.Report, style itemStyle) []discord.ContainerSubComponent {
	var parts []discord.ContainerSubComponent
	switch {
	case r.Crafting:
		parts = append(parts, discord.NewTextDisplay(craftsText(r.Crafts, r.Pending, style)))
	case r.Pending:
		parts = append(parts, discord.NewTextDisplay("### 🧵 Your crafts\n⏳ Your recipes are still being "+
			"looked up from Battle.net, which takes up to an hour. Run /digest again then, or wait for your "+
			"next one."))
	}
	if len(r.Learnable) > 0 {
		parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(learnableText(r.Learnable, style)))
	}
	if (r.Crafting || r.Pending) && r.Gathering {
		parts = append(parts, discord.NewSmallSeparator())
	}
	if r.Gathering {
		parts = append(parts, discord.NewTextDisplay(materialsText(r.Materials, style)))
	}
	if !r.Crafting && !r.Gathering && !r.Pending {
		parts = append(parts, discord.NewTextDisplay("None of your chosen professions crafts or gathers "+
			"anything sold on the auction house. Choose others with /link."))
	}
	var hints []string
	if r.Tip != nil {
		hints = append(hints, tipText(*r.Tip, style))
	}
	if line := nowLine(r.Crafts, style); line != "" && !style.brief {
		hints = append(hints, line)
	}
	if len(hints) > 0 {
		parts = append(parts, discord.NewSmallSeparator(), discord.NewTextDisplay(strings.Join(hints, "\n")))
	}
	if row, ok := detailsRow(r, style.icons); ok {
		parts = append(parts, row)
	}
	return parts
}

// tipText is the digest's ⏰ line: one of the user's items that's usually much cheaper or more expensive soon.
func tipText(t trends.Tip, style itemStyle) string {
	when := upcomingPart(t.Part, t.Tomorrow)
	name := "**" + style.name(t.ItemID, t.Item) + "**"
	if t.Change < 0 {
		return fmt.Sprintf("-# ⏰ %s is usually %.0f%% cheaper %s · /timing", name, -t.Change*100, when)
	}
	return fmt.Sprintf("-# ⏰ %s usually sells for %.0f%% more %s · /timing", name, t.Change*100, when)
}

// DigestText is the digest's text as it would be sent, for previewing; "" if nothing would be sent.
func DigestText(slot time.Time, chars []link.Character, r trends.Report) string {
	return strings.Join(cardTexts(digestCard(slot, chars, r, nil)), "\n\n")
}

// cardTexts is the content of each text display in a card.
func cardTexts(card []discord.LayoutComponent) []string {
	var texts []string
	for _, layout := range card {
		container, ok := layout.(discord.ContainerComponent)
		if !ok {
			continue
		}
		for _, sub := range container.Components {
			if t, ok := sub.(discord.TextDisplayComponent); ok {
				texts = append(texts, t.Content)
			}
		}
	}
	return texts
}

func cardTextLen(card []discord.LayoutComponent) int {
	n := 0
	for _, t := range cardTexts(card) {
		for _, r := range t {
			n += utf16.RuneLen(r)
		}
	}
	return n
}

// followingLine names the characters and professions in the digest, one line each, at most maxChoosable.
func followingLine(chars []link.Character) string {
	var lines []string
	for _, c := range chars {
		var names []string
		for _, p := range selectedProfessions(c) {
			names = append(names, p.Name)
		}
		if len(names) > 0 && len(lines) < maxChoosable {
			lines = append(lines, "-# "+fullName(c)+" · "+strings.Join(names, ", "))
		}
	}
	return strings.Join(lines, "\n")
}

func unfollowedText(r trends.Report) string {
	var followed []string
	for _, m := range trends.Markets {
		followed = append(followed, m.Name)
	}
	if len(r.Unfollowed) == 0 {
		return "Your characters' realm type hasn't been read from Battle.net yet, so there are no trends this " +
			"time. They should be in your next digest."
	}
	return fmt.Sprintf("Trends cover the %s auction house for now, and your digest characters are on %s. "+
		"More auction houses are on the way.", strings.Join(followed, " and "), strings.Join(r.Unfollowed, " and "))
}

// craftsText lists the user's crafts; pending notes that some of their recipes aren't in it yet.
func craftsText(crafts []trends.Craft, pending bool, style itemStyle) string {
	var b strings.Builder
	b.WriteString("### 🧵 Your crafts\n")
	if len(crafts) == 0 {
		b.WriteString("Nothing you craft sells for more than its materials right now. Recipes need their item " +
			"and materials listed through most of the day to be priced.\n")
	} else {
		writeCrafts(&b, crafts, style, true)
	}
	if pending {
		b.WriteString("-# Some of your recipes are still being looked up from Battle.net, so they're left out " +
			"for up to an hour.\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func learnableText(crafts []trends.Craft, style itemStyle) string {
	var b strings.Builder
	b.WriteString("### 📜 Recipes worth learning\n-# Recipes none of your characters know yet, within reach of " +
		"your skill, from a trainer or a pattern.\n")
	writeCrafts(&b, crafts, style, false)
	return strings.TrimSuffix(b.String(), "\n")
}

// writeCrafts lists crafts with their profit, its trend, and what goes into it.
func writeCrafts(b *strings.Builder, crafts []trends.Craft, style itemStyle, plans bool) {
	for i, c := range crafts {
		each := "each"
		if c.Makes != 1 {
			each = fmt.Sprintf("per craft (makes %s)", strings.TrimSuffix(fmt.Sprintf("%.1f", c.Makes), ".0"))
		}
		fmt.Fprintf(b, "**%d. %s** · %s\nProfit **%s** %s%s", i+1, style.name(c.ItemID, c.Item), c.Profession,
			trends.Money(c.Profit[trends.Now]), each, perDayText(c, style))
		for _, w := range trends.Compared {
			if d, ok := c.ProfitChange(w); ok {
				fmt.Fprintf(b, " · %s vs %s", moneyChange(d), w.Label())
			}
		}
		fmt.Fprintf(b, "\n-# Sells for %s after the auction house cut · materials %s", trends.Money(c.Sell),
			trends.Money(c.Cost))
		if len(c.Made) > 0 {
			fmt.Fprintf(b, ", making your own %s", strings.Join(c.Made, " and "))
		}
		if c.SoldOK {
			b.WriteString(" · " + soldText(c.SoldPerDay))
		}
		if !style.brief {
			writeCraftDetails(b, c, plans)
		}
		b.WriteString("\n")
	}
}

// writeCraftDetails adds a craft's days of stock and consistency to its line, and with plans its plan's line: by
// part of the day, else by day of the week.
func writeCraftDetails(b *strings.Builder, c trends.Craft, plans bool) {
	if days, ok := c.DaysOfStock(); ok {
		b.WriteString(" · " + stockText(days))
	}
	if profitable, of, ok := c.Consistent(); ok {
		fmt.Fprintf(b, " · profitable %d of %d days", profitable, of)
	}
	switch {
	case plans && c.Plan != nil:
		b.WriteString("\n-# " + planLine(*c.Plan) + " · /plan")
	case plans && c.WeekPlan != nil:
		b.WriteString("\n-# " + weekPlanLine(*c.WeekPlan) + " · /plan")
	}
}

// perDayText is " · ≈ **4g a day**" for a craft with a profit a day, unless the style is brief.
func perDayText(c trends.Craft, style itemStyle) string {
	if perDay, ok := c.ProfitPerDay(); ok && perDay > 0 && !style.brief {
		return " · ≈ **" + trends.Money(perDay) + " a day**"
	}
	return ""
}

// stockText is days of stock with how fast that is: "🐇 under a day of stock", "4 days of stock", "🐢 45 days
// of stock".
func stockText(days float64) string {
	switch {
	case days < 1:
		return "🐇 under a day of stock"
	case days > 7:
		return "🐢 " + units(days) + " days of stock"
	}
	return units(days) + plural(int(math.Round(days)), " day", " days") + " of stock"
}

// planLine is a craft plan in a line: "⏰ Buy materials at night, sell the next morning: +44s a craft (9 of 10
// days)".
func planLine(p trends.CraftPlan) string {
	return fmt.Sprintf("⏰ %s: **+%s** a craft (%d of %d days)", planTiming(p), trends.Money(p.Gain), p.Held, p.Days)
}

// weekPlanLine is a plan by day of the week in a line: "📅 Buy materials on Tuesdays, sell on Saturdays: +40s a
// craft (2 of 2 weeks)".
func weekPlanLine(p trends.WeekPlan) string {
	return fmt.Sprintf("📅 %s: **+%s** a craft (%d of %d weeks)", weekPlanTiming(p), trends.Money(p.Gain), p.Held,
		p.Weeks)
}

// weekPlanTiming is when a plan by day of the week buys and sells: "Buy materials on **Tuesdays**, sell on
// **Saturdays**", or "Buy materials and sell on **Saturdays**".
func weekPlanTiming(p trends.WeekPlan) string {
	if p.SameDay() {
		return "Buy materials and sell on **" + p.Sell.String() + "s**"
	}
	return "Buy materials on **" + p.Buy.String() + "s**, sell on **" + p.Sell.String() + "s**"
}

// planTiming is when a plan buys and sells: "Buy materials **at night**, sell **the next morning**", or "Buy
// materials and sell **in the evening**" when it's the same part.
func planTiming(p trends.CraftPlan) string {
	if p.Buy == p.Sell && !p.NextDay {
		return "Buy materials and sell " + partWhen(p.Sell)
	}
	return "Buy materials " + partWhen(p.Buy) + ", sell " + sellWhen(p.Sell, p.NextDay)
}

// sellWhen is a plan's sell part: "**in the morning**", or "**the next morning**" when it comes after the buy
// part's day, "**that night**" for the night after an evening.
func sellWhen(p pricing.Part, nextDay bool) string {
	switch {
	case !nextDay:
		return partWhen(p)
	case p == pricing.Night:
		return "**that night**"
	}
	return "**the next " + strings.ToLower(partNames[p]) + "**"
}

// soldText is an estimate of units sold a day: "about 40 sold a day", or "rarely sells" under one every two
// days. It's a lower bound (what's posted and bought within an hour isn't seen), so "about" rounds down.
func soldText(perDay float64) string {
	if perDay < 0.5 {
		return "rarely sells"
	}
	return "about " + units(perDay) + " sold a day"
}

func materialsText(materials []trends.Material, style itemStyle) string {
	var b strings.Builder
	b.WriteString("### ⛏️ Worth farming\n")
	if len(materials) == 0 {
		b.WriteString("None of the materials you gather is listed often enough to follow yet.")
		return b.String()
	}
	for i, m := range materials {
		s := m.Series
		fmt.Fprintf(&b, "**%d. %s** · %s\n**%s** each", i+1, style.name(m.ItemID, m.Item), m.Profession,
			trends.Money(s[trends.Now].Price))
		for _, w := range trends.Compared {
			if d, ok := s.PriceChange(w); ok {
				fmt.Fprintf(&b, " · %s vs %s", percentChange(d), w.Label())
			}
		}
		fmt.Fprintf(&b, "\n-# %s listed", units(s[trends.Now].Supply))
		// Supply against the longest window with data: the slow trend matters more than one day's swing.
		for _, w := range []trends.Window{trends.Month, trends.Week, trends.Yesterday} {
			if d, ok := s.SupplyChange(w); ok {
				fmt.Fprintf(&b, " · %s vs %s", percentChange(d), w.Label())
				break
			}
		}
		if m.SoldOK {
			b.WriteString(" · " + soldText(m.SoldPerDay))
		}
		if days, ok := m.DaysOfStock(); ok && !style.brief {
			b.WriteString(" · " + stockText(days))
		}
		b.WriteString("\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// percentChange is a fractional change as a chart emoji and a whole percentage: "📈 12%", "📉 3%", "→ 0%".
func percentChange(f float64) string {
	pct := math.Round(f * 100)
	switch {
	case pct > 0:
		return fmt.Sprintf("📈 %.0f%%", pct)
	case pct < 0:
		return fmt.Sprintf("📉 %.0f%%", -pct)
	default:
		return "→ 0%"
	}
}

// moneyChange is a change in copper as a chart emoji and an amount: "📈 30c", "📉 1s 5c".
func moneyChange(d int64) string {
	switch {
	case d > 0:
		return "📈 " + trends.Money(d)
	case d < 0:
		return "📉 " + trends.Money(-d)
	default:
		return "→ 0c"
	}
}

// units is an average quantity listed, rounded: "1,240".
func units(q float64) string {
	n := int64(math.Round(q))
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// detailsID is the digest's Details dropdown. Its values are "plan:<item ID>" for a craft (/plan) and
// "item:<item ID>" for anything else (/timing item).
const detailsID = "/digest/details"

// detailsRow is the digest's 🔎 Details dropdown: one option per listed item. An item can be listed twice (a
// craft the user knows can also be made by a recipe they don't), but Discord rejects a dropdown with the same
// value twice, so the first listing wins.
func detailsRow(r trends.Report, icons map[int64]string) (discord.ActionRowComponent, bool) {
	var options []discord.StringSelectMenuOption
	seen := map[string]bool{}
	add := func(value, name, desc string, item int64) {
		if seen[value] {
			return
		}
		seen[value] = true
		o := discord.NewStringSelectMenuOption(truncate(name, 100), value).WithDescription(truncate(desc, 100))
		if e, ok := emojiOf(icons[item]); ok {
			o = o.WithEmoji(e)
		}
		options = append(options, o)
	}
	for _, c := range r.Crafts {
		add(fmt.Sprintf("plan:%d", c.ItemID), c.Item, "Your craft · "+c.Profession, c.ItemID)
	}
	for _, c := range r.Learnable {
		add(fmt.Sprintf("plan:%d", c.ItemID), c.Item, "Recipe worth learning · "+c.Profession, c.ItemID)
	}
	for _, m := range r.Materials {
		add(fmt.Sprintf("item:%d", m.ItemID), m.Item, "Worth farming · "+m.Profession, m.ItemID)
	}
	if len(options) == 0 {
		return discord.ActionRowComponent{}, false
	}
	return discord.NewActionRow(discord.NewStringSelectMenu(detailsID, "🔎 Details on an item…",
		options[:min(len(options), 25)]...)), true
}

// emojiOf is the component emoji for an emoji's mention ("<:item_2589:123>").
func emojiOf(mention string) (discord.ComponentEmoji, bool) {
	name, id, ok := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(mention, "<:"), ">"), ":")
	if !ok {
		return discord.ComponentEmoji{}, false
	}
	sf, err := snowflake.Parse(id)
	if err != nil {
		return discord.ComponentEmoji{}, false
	}
	return discord.ComponentEmoji{ID: sf, Name: name}, true
}
