package discord

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/pricing"
	"azeroth-digest/internal/trends"
)

// wildvine is an item that's cheap in the evening and expensive in the morning, over 10 days.
func wildvine(id int64) trends.Timing {
	t := trends.Timing{ItemID: id, Item: "Wildvine", Days: 10, Price: 660, Listed: 1216}
	t.Parts[pricing.Night] = trends.PartStat{Change: 0.03, Above: 5, Below: 5, Days: 10, Listed: 1100}
	t.Parts[pricing.Morning] = trends.PartStat{Change: 0.21, Above: 8, Below: 2, Days: 10, Listed: 900}
	t.Parts[pricing.Afternoon] = trends.PartStat{Change: -0.02, Above: 4, Below: 6, Days: 10, Listed: 1200}
	t.Parts[pricing.Evening] = trends.PartStat{Change: -0.37, Below: 9, Above: 1, Days: 10, Listed: 1700}
	return t
}

func cardText(t *testing.T, card any) string {
	t.Helper()
	n, text := countComponents(t, card)
	if n > 40 || len([]rune(text)) > maxCardText {
		t.Errorf("%d components, %d characters: over Discord's limits", n, len([]rune(text)))
	}
	return text
}

func TestTimingCard(t *testing.T) {
	r := trends.TimingReport{
		Market: trends.Markets[0], Followed: true, Days: 10, Unclear: 3, Young: 2,
		Items: []trends.TimedItem{{Timing: wildvine(2449), Label: "Herbalism", Sell: true}},
	}
	text := cardText(t, timingCard(r, map[int64]string{2449: "<:item_2449:1>"}))
	for _, want := range []string{
		"## ⏰ Best times to buy and sell", "PvP Horde auction house · the last 10 days, Eastern time",
		"**1. <:item_2449:1> [Wildvine](<https://www.wowhead.com/forever/item=2449>)** · Herbalism",
		"Cheapest **in the evening**, **37% below** (9 of 10 days) · most expensive **in the morning**, **21% above** " +
			"(8 of 10 days)",
		"Usually 6s 60c · 1,216 listed", "3 more of your items have no clear pattern, and 2 have under 5 days",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}

	// Only an expensive side: it leads, capitalized.
	dearOnly := wildvine(2449)
	dearOnly.Parts[pricing.Evening].Below = 5
	r.Items = []trends.TimedItem{{Timing: dearOnly, Label: "Herbalism"}}
	if text := cardText(t, timingCard(r, nil)); !strings.Contains(text, "\nMost expensive **in the morning**") ||
		strings.Contains(text, "Cheapest") {
		t.Errorf("expensive side only:\n%s", text)
	}

	for name, tt := range map[string]struct {
		r    trends.TimingReport
		want string
	}{
		"young": {trends.TimingReport{Followed: true, Days: 2},
			"patterns need 5 days of prices by time of day, and your items have 2"},
		"no pattern": {trends.TimingReport{Followed: true, Days: 10, Unclear: 4},
			"None of your crafts or materials has a clear pattern"},
		"unfollowed": {trends.TimingReport{}, "none of your digest characters trades there"},
	} {
		if text := cardText(t, timingCard(tt.r, nil)); !strings.Contains(text, tt.want) {
			t.Errorf("%s: missing %q in:\n%s", name, tt.want, text)
		}
	}
}

func TestTimingCardFitsTheMostItems(t *testing.T) {
	r := trends.TimingReport{Market: trends.Markets[0], Followed: true, Days: 28, Unclear: 99, Young: 99}
	icons := map[int64]string{}
	for i := range trends.TimingN {
		id := int64(100000 + i)
		w := wildvine(id)
		w.Item = "Waylaid Crate: Flowering Expert Herbs of the Longest Name"
		r.Items = append(r.Items, trends.TimedItem{Timing: w, Label: "for Engineering"})
		icons[id] = fmt.Sprintf("<:item_%d:1234567890123456789>", id)
	}
	cardText(t, timingCard(r, icons)) // checks the limits
}

func TestItemTimingCard(t *testing.T) {
	w := wildvine(2449)
	// Two Mondays: evenings cheap; Tuesdays only once, so not shown.
	w.Week[time.Monday][pricing.Evening] = trends.PartStat{Change: -0.4, Below: 2, Days: 2}
	w.Week[time.Monday][pricing.Morning] = trends.PartStat{Change: 0.02, Above: 1, Below: 1, Days: 2}
	w.Week[time.Tuesday][pricing.Evening] = trends.PartStat{Change: -0.4, Below: 1, Days: 1}
	it := trends.ItemTiming{Market: trends.Markets[0], Followed: true, Timing: w, Name: "Wildvine"}
	text := cardText(t, itemTimingCard(it, nil))
	for _, want := range []string{
		"## ⏰ [Wildvine](<https://www.wowhead.com/forever/item=2449>)",
		"🌅 Morning · 🟥 **+21%** · above on 8 of 10 days · 900 listed",
		"🌆 Evening · 🟩 **−37%** · below on 9 of 10 days · 1,700 listed",
		"🌙 Night · 🟨 **+3%** · above on 5 of 10 days",
		"Usually 6s 60c · 1,216 listed",
		"`Mon` ⬜🟨⬜🟩",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "`Tue`") {
		t.Errorf("Tuesday has 1 day, under %d:\n%s", trends.MinWeekdayDays, text)
	}

	it.Timing = trends.Timing{ItemID: 2449, Days: 3}
	it.Followed = false
	text = cardText(t, itemTimingCard(it, nil))
	for _, want := range []string{"Early: 3 of the 5 days", "⬜ no data",
		"Shows once there are 2 weeks of prices by time of day: 3 days so far.",
		"so this is PvP Horde's"} {
		if !strings.Contains(text, want) {
			t.Errorf("early item: missing %q in:\n%s", want, text)
		}
	}
	it.Timing = trends.Timing{}
	if text := cardText(t, itemTimingCard(it, nil)); !strings.Contains(text, "No prices by time of day for Wildvine") {
		t.Errorf("no history:\n%s", text)
	}
}

func TestFlipsCard(t *testing.T) {
	f := trends.Flip{
		ItemID: 2449, Item: "Strong Anti-Venom", Buy: pricing.Evening, Sell: pricing.Night,
		BuyPrice: 510, SellPrice: 745, Profit: 197, Margin: 0.386, Listed: 787, Held: 9, Days: 10,
	}
	r := trends.FlipReport{Market: trends.Markets[0], Followed: true, Days: 10, Flips: []trends.Flip{f}}
	text := cardText(t, flipsCard(r, nil))
	for _, want := range []string{
		"## 💱 Flips · PvP Horde auction house", "after the 5% auction house cut",
		"⚠️ Early data: 10 days of history",
		"Buy **in the evening** ≈ 5s 10c · post **at night** ≈ 7s 45c · **+1s 97c** each (39%)",
		"Held on 9 of 10 days · about 787 listed when it's cheap",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	r.Days = trends.FlipEarlyDays
	if text := cardText(t, flipsCard(r, nil)); strings.Contains(text, "Early data") {
		t.Errorf("%d days isn't early:\n%s", r.Days, text)
	}
	r.Flips = nil
	if text := cardText(t, flipsCard(r, nil)); !strings.Contains(text, "No flips right now") {
		t.Errorf("no flips:\n%s", text)
	}

	// The most flips, with long names and icons, still fit.
	icons := map[int64]string{}
	r.Days = 1
	for i := range trends.FlipsN {
		f.ItemID, f.Item = int64(100000+i), "Waylaid Crate: Flowering Expert Herbs of the Longest Name"
		r.Flips = append(r.Flips, f)
		icons[f.ItemID] = fmt.Sprintf("<:item_%d:1234567890123456789>", f.ItemID)
	}
	cardText(t, flipsCard(r, icons))
}

func TestDigestTip(t *testing.T) {
	slot := time.Date(2026, 11, 6, 9, 0, 0, 0, digest.Location)
	// A typical digest: the longest one, plus the tip, goes past Discord's limit and drops its links.
	r := fullReport()
	r.Crafts, r.Learnable, r.Materials = r.Crafts[:2], nil, r.Materials[:2]
	r.Tip = &trends.Tip{ItemID: 2449, Item: "Wildvine", Part: pricing.Evening, Change: -0.37}
	text := DigestText(slot, testCharacters(1, 1), r)
	if !strings.HasSuffix(text, "-# ⏰ **[Wildvine](<https://www.wowhead.com/forever/item=2449>)** is usually 37% "+
		"cheaper this evening · /timing") {
		t.Errorf("digest should end with the tip:\n%s", text)
	}
	r.Tip = &trends.Tip{ItemID: 2449, Item: "Bolt of Linen Cloth", Part: pricing.Morning, Tomorrow: true, Change: 0.21}
	if text := DigestText(slot, testCharacters(1, 1), r); !strings.Contains(text, "usually sells for 21% more "+
		"tomorrow morning") {
		t.Errorf("sell tip:\n%s", text)
	}
	r.Tip = nil
	if text := DigestText(slot, testCharacters(1, 1), r); strings.Contains(text, "⏰") {
		t.Errorf("no tip, no line:\n%s", text)
	}
	if got := upcomingPart(pricing.Night, true); got != "overnight" {
		t.Errorf("upcomingPart(night) = %q", got)
	}
}

func TestUnitsSoldShow(t *testing.T) {
	if got := soldText(0.3); got != "rarely sells" {
		t.Errorf("soldText(0.3) = %q", got)
	}
	if got := soldText(1240.4); got != "about 1,240 sold a day" {
		t.Errorf("soldText(1240.4) = %q", got)
	}

	slot := time.Date(2026, 11, 6, 9, 0, 0, 0, digest.Location)
	r := fullReport()
	r.Crafts, r.Learnable, r.Materials = r.Crafts[:1], nil, r.Materials[:1]
	r.Crafts[0].SoldPerDay, r.Crafts[0].SoldOK = 40, true
	r.Materials[0].SoldPerDay, r.Materials[0].SoldOK = 300, true
	text := DigestText(slot, testCharacters(1, 1), r)
	for _, want := range []string{"making your own Bolt of Woolen Cloth and Bolt of Linen Cloth · about 40 sold a day",
		"1,234 listed · → 0% vs 30 days · about 300 sold a day"} {
		if !strings.Contains(text, want) {
			t.Errorf("digest missing %q:\n%s", want, text)
		}
	}

	w := wildvine(2449)
	w.SoldPerDay, w.SoldDays = 310, 3
	w.Parts[pricing.Evening].Sold = 120
	text = cardText(t, itemTimingCard(trends.ItemTiming{Market: trends.Markets[0], Followed: true, Timing: w,
		Name: "Wildvine"}, nil))
	for _, want := range []string{"below on 9 of 10 days · 1,700 listed, 120 sold",
		"Usually 6s 60c · 1,216 listed · about 310 sold a day."} {
		if !strings.Contains(text, want) {
			t.Errorf("/timing item missing %q:\n%s", want, text)
		}
	}
	tr := trends.TimingReport{Market: trends.Markets[0], Followed: true, Days: 10,
		Items: []trends.TimedItem{{Timing: w, Label: "Herbalism"}}}
	if text := cardText(t, timingCard(tr, nil)); !strings.Contains(text, "1,216 listed · about 310 sold a day") {
		t.Errorf("/timing missing units sold:\n%s", text)
	}
	f := trends.Flip{ItemID: 2449, Item: "Strong Anti-Venom", Buy: pricing.Evening, Sell: pricing.Night,
		BuyPrice: 510, SellPrice: 745, Profit: 197, Margin: 0.386, Listed: 787, Held: 9, Days: 10,
		SoldPerDay: 120, SoldWhenDear: 40, SalesOK: true}
	text = cardText(t, flipsCard(trends.FlipReport{Market: trends.Markets[0], Followed: true, Days: 30,
		Flips: []trends.Flip{f}}, nil))
	if !strings.Contains(text, "about 787 listed when it's cheap · about 120 sold a day, 40 of them at night") {
		t.Errorf("/flips missing units sold:\n%s", text)
	}
}

// TestDigestWithUnitsSoldFits: the longest digest, with units sold on every item, still fits Discord's limit
// once it drops what it must.
func TestDigestWithUnitsSoldFits(t *testing.T) {
	slot := time.Date(2026, 11, 6, 9, 0, 0, 0, digest.Location)
	r := fullReport()
	for _, cs := range [][]trends.Craft{r.Crafts, r.Learnable} {
		for i := range cs {
			cs[i].SoldPerDay, cs[i].SoldOK = 12345, true
		}
	}
	for i := range r.Materials {
		r.Materials[i].SoldPerDay, r.Materials[i].SoldOK = 12345, true
	}
	r.Tip = &trends.Tip{ItemID: 100000, Item: "Heavy Woolen Gloves of the Longest Name", Part: pricing.Evening,
		Change: -0.37}
	icons := map[int64]string{}
	for _, id := range reportItems(r) {
		icons[id] = fmt.Sprintf("<:item_%d:1234567890123456789>", id)
	}
	card := digestCard(slot, testCharacters(8, 7), r, icons)
	if n := cardTextLen(card); n > maxCardText {
		t.Errorf("%d characters, over Discord's %d", n, maxCardText)
	}
	t.Logf("longest digest with units sold: %d characters, %s", cardTextLen(card),
		map[bool]string{true: "kept its icons", false: "dropped its icons"}[strings.Contains(cardTexts(card)[1], "<:item_")])
}
