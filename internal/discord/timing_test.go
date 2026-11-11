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

// wildvine is an item that's cheap in the evening and dear in the morning, over 10 days.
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
		"Cheapest **in the evening**, **37% below** (9 of 10 days) · dearest **in the morning**, **21% above** " +
			"(8 of 10 days)",
		"Usually 6s 60c · 1,216 listed", "3 more of your items have no clear pattern, and 2 have under 5 days",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}

	// Only a dear side: it leads, capitalized.
	dearOnly := wildvine(2449)
	dearOnly.Parts[pricing.Evening].Below = 5
	r.Items = []trends.TimedItem{{Timing: dearOnly, Label: "Herbalism"}}
	if text := cardText(t, timingCard(r, nil)); !strings.Contains(text, "\nDearest **in the morning**") ||
		strings.Contains(text, "Cheapest") {
		t.Errorf("dear side only:\n%s", text)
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
	// Three Mondays: evenings cheap; Tuesdays only twice, so not shown.
	w.Week[time.Monday][pricing.Evening] = trends.PartStat{Change: -0.4, Below: 3, Days: 3}
	w.Week[time.Monday][pricing.Morning] = trends.PartStat{Change: 0.02, Above: 2, Below: 1, Days: 3}
	w.Week[time.Tuesday][pricing.Evening] = trends.PartStat{Change: -0.4, Below: 2, Days: 2}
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
		t.Errorf("Tuesday has 2 days, under %d:\n%s", trends.MinWeekdayDays, text)
	}

	it.Timing = trends.Timing{ItemID: 2449, Days: 3}
	it.Followed = false
	text = cardText(t, itemTimingCard(it, nil))
	for _, want := range []string{"Early: 3 of the 5 days", "⬜ no data", "Shows once there are 3 of each weekday",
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
