package discord

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"azeroth-digest/internal/pricing"
	"azeroth-digest/internal/trends"
)

// strengthNow is the elixir at the newest prices: the steelbloom 20% under usual (a good time to buy), the
// elixir 10% over (a good time to sell).
func strengthNow() *trends.RightNow {
	return &trends.RightNow{
		At: time.Date(2026, 11, 12, 14, 22, 0, 0, time.UTC),
		Product: trends.NowPrice{ItemID: 9206, Item: "Elixir of Greater Strength", Now: 29000, Usual: 26000,
			Listed: 300, Priced: true, Good: 31000, GoodPart: pricing.Morning, GoodPartOK: true, Limit: 15200,
			LimitOK: true},
		Materials: []trends.NowPrice{
			{ItemID: 3355, Item: "Wild Steelbloom", Quantity: 1, Now: 10000, Usual: 12500, Listed: 640, Priced: true,
				Good: 10200, GoodPart: pricing.Night, GoodPartOK: true, Limit: 23000, LimitOK: true},
			{ItemID: 3371, Item: "Empty Vial", Quantity: 1, Fixed: true, Vendor: 20, Now: 20, Usual: 20, Good: 20,
				Priced: true},
		},
		Cost: 10020, UsualCost: 12520, Sell: 27550, UsualSell: 24700, BuyOK: true, SellOK: true,
	}
}

func TestNowCard(t *testing.T) {
	c := strength()
	c.Now = strengthNow()
	r := trends.NowReport{Market: trends.Markets[0], Followed: true, At: c.Now.At, Crafts: []trends.Craft{c}}
	text := cardText(t, nowCard(r, nil))
	for _, want := range []string{
		"## 🛒 Right now",
		"prices from <t:1794493320:t> (<t:1794493320:R>) against the last 3 days'",
		"· Alchemy · profit now **1g 75s 30c** a craft (usually 1g 21s 80c)",
		"🛒 Materials **20% under** usual: a good time to buy.",
		"🏷️ Selling **12% over** usual: a good time to list, at about **2g 90s**.",
		"-# Good prices: Wild Steelbloom ≤ 1g 2s at night · don't sell under 1g 52s",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}

	// The worst case fits: TimingN crafts with long names, every line.
	r.Crafts = nil
	icons := map[int64]string{}
	for i := range trends.TimingN {
		c := strength()
		c.ItemID, c.Item, c.Now = int64(100000+i), "Heavy Woolen Gloves of the Longest Name", strengthNow()
		c.Now.Materials[1].Fixed, c.Now.Materials[1].Item = false, "Another Material With a Long Name"
		r.Crafts = append(r.Crafts, c)
		icons[c.ItemID] = fmt.Sprintf("<:item_%d:1234567890123456789>", c.ItemID)
	}
	if card := nowCard(r, icons); cardTextLen(card) > maxCardText {
		t.Errorf("%d characters: over Discord's limit", cardTextLen(card))
	}

	for _, tc := range []struct {
		r    trends.NowReport
		want string
	}{
		{trends.NowReport{Market: trends.Markets[0]}, "none of your digest characters trades there"},
		{trends.NowReport{Market: trends.Markets[0], Followed: true}, "over 3 hours old"},
		{trends.NowReport{Market: trends.Markets[0], Followed: true, At: c.Now.At, Unpriced: 4},
			"4 of your crafts are waiting on that"},
		{trends.NowReport{Market: trends.Markets[0], Followed: true, At: c.Now.At},
			"None of your crafts makes a profit now or at usual prices."},
	} {
		if text := cardText(t, nowCard(tc.r, nil)); !strings.Contains(text, tc.want) {
			t.Errorf("missing %q in:\n%s", tc.want, text)
		}
	}
}

func TestNowWording(t *testing.T) {
	c := strength()
	c.Now = strengthNow()
	n := c.Now
	// Materials over usual: wait, for when the plan buys.
	n.Cost = 14000
	if got := buyNowText(c); got != "🛒 Materials **12% over** usual: wait if you can, they're usually cheapest at "+
		"night." {
		t.Errorf("buy text = %q", got)
	}
	// Cheap, but too few listed.
	n.Cost, n.Materials[0].Listed = 10020, 3
	if got := buyNowText(c); got != "🛒 Materials 20% under usual, but only 3 Wild Steelbloom listed." {
		t.Errorf("buy text = %q", got)
	}
	n.Materials[0].Priced, n.BuyOK = false, false
	if got := buyNowText(c); got != "🛒 Wild Steelbloom isn't listed right now." {
		t.Errorf("buy text = %q", got)
	}
	// Selling under usual: hold for its best part of the day.
	n.Product.Now = 23000
	if got := sellNowText(*n); got != "🏷️ Selling **12% under** usual: hold if you can, it's usually highest in "+
		"the morning." {
		t.Errorf("sell text = %q", got)
	}
	n.Product.Now = 26500
	if got := sellNowText(*n); got != "🏷️ Selling about usual (+2%): list at **3g 10s** or more, usual in the "+
		"morning." {
		t.Errorf("sell text = %q", got)
	}
	n.Product.Priced, n.SellOK = false, false
	if got := sellNowText(*n); got != "🏷️ None listed right now: list at **3g 10s** or more." {
		t.Errorf("sell text = %q", got)
	}
}

func TestDigestNowLine(t *testing.T) {
	c := strength()
	c.Now = strengthNow()
	other := strength()
	other.Now = strengthNow()
	other.Now.Cost, other.Now.Sell = other.Now.UsualCost, other.Now.UsualSell // nothing to gain now
	got := nowLine([]trends.Craft{other, c}, itemStyle{})
	if got != "-# 🛒 Right now **Elixir of Greater Strength**'s materials are 20% under usual and it sells for 12% "+
		"over · /now" {
		t.Errorf("now line = %q", got)
	}
	if got := nowLine([]trends.Craft{other, strength()}, itemStyle{}); got != "" {
		t.Errorf("now line = %q, want none with nothing to gain", got)
	}

	// The digest shows it with the tip.
	r := fullReport()
	r.Crafts = []trends.Craft{c}
	if text := DigestText(time.Date(2026, 11, 6, 9, 0, 0, 0, time.UTC), testCharacters(1, 1), r); !strings.Contains(
		text, "-# 🛒 Right now") {
		t.Errorf("digest without the now line:\n%s", text)
	}
}

func TestCraftPlanCardRightNow(t *testing.T) {
	tm := wildvine(9206)
	c := strength()
	c.Now = strengthNow()
	d := trends.CraftDetail{Market: trends.Markets[0], Followed: true, Found: true, Priced: true, Craft: c,
		Timing: &tm, Name: "Elixir of Greater Strength"}
	text := cardText(t, craftPlanCard(d, nil))
	for _, want := range []string{
		"### 🎯 Right now · prices from <t:1794493320:t>",
		"1 × **[Wild Steelbloom](<https://www.wowhead.com/forever/item=3355>)** · now **1g** (−20%) · 640 listed · " +
			"good ≤ 1g 2s at night · break-even 2g 30s",
		"1 × **[Empty Vial](<https://www.wowhead.com/forever/item=3371>)** · from a vendor, 20c each",
		"🛒 Materials **20% under** usual: a good time to buy.",
		"-# Don't sell under 1g 52s: that's break-even with materials at usual prices.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

// TestCraftPlanCardWithTheMostMaterialsFits: a craft with 8 materials of long names, each in the plan and right
// now, still fits Discord's limit.
func TestCraftPlanCardWithTheMostMaterialsFits(t *testing.T) {
	tm := wildvine(9206)
	tm.SoldPerDay, tm.SoldDays = 40, 3
	c := strength()
	c.Item, c.WeekPlan = "Waylaid Crate: Flowering Expert Herbs of the Longest Name", &trends.WeekPlan{
		Buy: time.Tuesday, Sell: time.Saturday, Profit: 123456789, Gain: 12345678, Held: 4, Weeks: 4}
	c.Now = strengthNow()
	c.PlanScore = &trends.PlanScore{Held: 12, Days: 14, Gain: -123456789}
	c.WeekPlanScore = c.PlanScore
	icons := map[int64]string{9206: "<:item_9206:1234567890123456789>"}
	c.Plan.Materials, c.Now.Materials = nil, nil
	for i := range 8 {
		id := int64(200000 + i)
		name := fmt.Sprintf("Heavy Woolen Gloves of the Longest Name %d", i)
		c.Plan.Materials = append(c.Plan.Materials, trends.PlanMaterial{ItemID: id, Item: name, Quantity: 20,
			Change: -0.18, Listed: 1234567, Share: 0.125})
		c.Now.Materials = append(c.Now.Materials, trends.NowPrice{ItemID: id, Item: name, Quantity: 20,
			Now: 123456789, Usual: 123456789, Listed: 1234567, Priced: true, Good: 123456789, GoodPartOK: true,
			Limit: 987654321, LimitOK: true})
		icons[id] = fmt.Sprintf("<:item_%d:1234567890123456789>", id)
	}
	d := trends.CraftDetail{Market: trends.Markets[0], Followed: true, Found: true, Priced: true, Craft: c,
		Timing: &tm, Name: c.Item}
	if card := craftPlanCard(d, icons); cardTextLen(card) > maxCardText {
		t.Errorf("%d characters: over Discord's limit", cardTextLen(card))
	}
}

func TestPlanScores(t *testing.T) {
	s := &trends.PlanScore{Held: 5, Days: 7, Gain: 4000, Same: true}
	if got := scoreText(s, "days"); got != "📊 Picked without the last 7 days, the plan beat usual prices on 5 of 7 "+
		"days of them, +40s a craft on median." {
		t.Errorf("score = %q", got)
	}
	s = &trends.PlanScore{Held: 0, Days: 1, Gain: -1200}
	if got := scoreText(s, "weeks"); got != "📊 Picked without the last 7 days, the plan beat usual prices on 0 of 1 "+
		"week of them, -12s a craft on median; it was a different plan from today's." {
		t.Errorf("score = %q", got)
	}
	if got := scorecardText(trends.Scorecard{Plans: 5, Beat: 4, Held: 26, Days: 33, Gain: 3800}); got != "-# 📊 "+
		"Picked without the last 7 days and run on them, 4 of 5 plans beat usual prices on most days (26 of 33 "+
		"days), +38s a craft on median." {
		t.Errorf("scorecard = %q", got)
	}
	if scorecardText(trends.Scorecard{}) != "" || scoreText(nil, "days") != "" {
		t.Error("nothing scored: no line")
	}

	// Both show on /plan item.
	tm := wildvine(9206)
	c := strength()
	c.PlanScore, c.WeekPlanScore = &trends.PlanScore{Held: 5, Days: 7, Gain: 4000, Same: true}, s
	d := trends.CraftDetail{Market: trends.Markets[0], Followed: true, Found: true, Priced: true, Craft: c,
		Timing: &tm, Name: "Elixir of Greater Strength"}
	if text := cardText(t, craftPlanCard(d, nil)); strings.Count(text, "📊 Picked without") != 2 {
		t.Errorf("want both scores:\n%s", text)
	}
}

// An item whose scrape is behind says its prices are old, not that it isn't listed.
func TestNowTextWithStalePrices(t *testing.T) {
	c := strength()
	c.Now = strengthNow()
	c.Now.SellOK, c.Now.Product.Priced, c.Now.Product.Stale = false, false, true
	if got := sellNowText(*c.Now); !strings.HasPrefix(got, "🏷️ No prices from the last 3 hours: list at **3g 10s**") {
		t.Errorf("sell: %q", got)
	}
	c.Now.BuyOK, c.Now.Materials[0].Priced, c.Now.Materials[0].Stale = false, false, true
	if got, want := buyNowText(c), "🛒 Wild Steelbloom has no prices from the last 3 hours."; got != want {
		t.Errorf("buy: %q, want %q", got, want)
	}
	c.Now.Materials = append(c.Now.Materials, trends.NowPrice{Item: "Crystal Vial"})
	if got, want := buyNowText(c), "🛒 Crystal Vial isn't listed right now; Wild Steelbloom has no prices from "+
		"the last 3 hours."; got != want {
		t.Errorf("buy: %q, want %q", got, want)
	}
}
