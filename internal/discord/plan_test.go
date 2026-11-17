package discord

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"azeroth-digest/internal/digest"
	"azeroth-digest/internal/pricing"
	"azeroth-digest/internal/trends"
)

func strengthPlan() *trends.CraftPlan {
	return &trends.CraftPlan{
		Buy: pricing.Night, Sell: pricing.Morning, Profit: 16900, Usual: 10600, Gain: 6200, Held: 9, Days: 10,
		SoldWhenSelling: 15, SalesOK: true,
		Materials: []trends.PlanMaterial{
			{ItemID: 3355, Item: "Wild Steelbloom", Quantity: 1, Change: -0.18, Listed: 640, Share: 0.6},
			{ItemID: 3371, Item: "Empty Vial", Quantity: 1, Vendor: 20, Share: 0.4},
		},
	}
}

// strength is a craft with every detail: sales, stock, consistency and a plan.
func strength() trends.Craft {
	c := trends.Craft{Recipe: "Elixir of Greater Strength", Profession: "Alchemy", ItemID: 9206,
		Item: "Elixir of Greater Strength", Makes: 1, Sell: 25000, Cost: 14400, SoldPerDay: 40, SoldOK: true,
		Listed: 1800, ProfitableDays: 12, PricedDays: 14, Plan: strengthPlan()}
	c.Profit[trends.Now], c.ProfitOK[trends.Now] = 10600, true
	return c
}

func TestDigestCraftDetails(t *testing.T) {
	slot := time.Date(2026, 11, 6, 9, 0, 0, 0, digest.Location)
	r := fullReport()
	// The learnable recipe makes another item: one made by both is listed once in Details
	// (TestDetailsRowListsEachItemOnce).
	learn := strength()
	learn.ItemID = 9187
	r.Crafts, r.Learnable, r.Materials = []trends.Craft{strength()}, []trends.Craft{learn}, r.Materials[:1]
	r.Materials[0].SoldPerDay, r.Materials[0].SoldOK = 2468, true
	text := DigestText(slot, testCharacters(1, 1), r)
	for _, want := range []string{
		// A tenth of 40 sold a day is 4 crafts at 1g 06s.
		"Profit **1g 6s** each · ≈ **4g 24s a day**",
		"about 40 sold a day · 🐢 45 days of stock · profitable 12 of 14 days",
		"-# ⏰ Buy materials **at night**, sell **in the morning**: **+62s** a craft (9 of 10 days) · /plan",
		"1,234 listed · → 0% vs 30 days · about 2,468 sold a day · 🐇 under a day of stock",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("digest missing %q:\n%s", want, text)
		}
	}
	if n := strings.Count(text, "⏰ Buy materials"); n != 1 {
		t.Errorf("%d plan lines, want 1: recipes worth learning don't get one\n%s", n, text)
	}

	// The Details dropdown lists every item, crafts opening their plan, with the item's icon.
	card := digestCard(slot, testCharacters(1, 1), r, map[int64]string{9206: "<:item_9206:1234567890123456789>"})
	raw, err := json.Marshal(card)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"custom_id":"/digest/details"`, `"value":"plan:9206"`,
		`"description":"Recipe worth learning · Alchemy"`, `"value":"item:`, `"name":"item_9206"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("digest components missing %s:\n%s", want, raw)
		}
	}
}

// TestDigestWithEverythingFits: the longest digest, with every detail on every item, a plan on every craft and
// the tip, still fits Discord's limits once it drops what it must, and says so.
func TestDigestWithEverythingFits(t *testing.T) {
	slot := time.Date(2026, 11, 6, 9, 0, 0, 0, digest.Location)
	r := fullReport()
	for _, cs := range [][]trends.Craft{r.Crafts, r.Learnable} {
		for i := range cs {
			cs[i].SoldPerDay, cs[i].SoldOK, cs[i].Listed = 12345, true, 1234567
			cs[i].ProfitableDays, cs[i].PricedDays, cs[i].Plan = 14, 14, strengthPlan()
			cs[i].Now = strengthNow()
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
	n, text := countComponents(t, card)
	if n > 40 || cardTextLen(card) > maxCardText {
		t.Errorf("%d components, %d characters: over Discord's limits", n, cardTextLen(card))
	}
	if !strings.Contains(text, "with item links, icons and details, so they're left out") {
		t.Errorf("the longest digest should drop its details and say so:\n%s", text)
	}
}

func TestPlansCard(t *testing.T) {
	r := trends.PlanReport{Market: trends.Markets[0], Followed: true, Days: 10, Unplanned: 3,
		Crafts: []trends.Craft{strength()}, Score: trends.Scorecard{Plans: 2, Beat: 1, Held: 9, Days: 14, Gain: 500}}
	text := cardText(t, plansCard(r, nil))
	for _, want := range []string{
		"## ⏰ Craft plans",
		"Buy materials **at night**, sell **in the morning**: **1g 69s** a craft, **+62s** over usual prices " +
			"(9 of 10 days)",
		"about 40 sold a day · 🐢 45 days of stock · ≈ 4g 24s a day at usual prices · profitable 12 of 14 days",
		"3 more of your crafts have no plan",
		"-# 📊 Picked without the last 7 days and run on them, 1 of 2 plans beat usual prices on most days",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	for name, tt := range map[string]struct {
		r    trends.PlanReport
		want string
	}{
		"young":      {trends.PlanReport{Followed: true, Days: 3}, "plans need 5 days of prices by time of day"},
		"none":       {trends.PlanReport{Followed: true, Days: 10}, "None of your crafts has a plan yet"},
		"unfollowed": {trends.PlanReport{}, "none of your digest characters trades there"},
	} {
		if text := cardText(t, plansCard(tt.r, nil)); !strings.Contains(text, tt.want) {
			t.Errorf("%s: missing %q in:\n%s", name, tt.want, text)
		}
	}

	// The most plans, each with both kinds, with long names and icons, fit.
	icons := map[int64]string{}
	r.Crafts = nil
	for i := range trends.TimingN {
		c := strength()
		c.WeekPlan = weekPlan()
		// The longest amounts: thousands of gold.
		c.Plan.Profit, c.Plan.Gain, c.WeekPlan.Profit, c.WeekPlan.Gain = 99999999, 99999999, 99999999, 99999999
		c.ItemID, c.Item = int64(100000+i), "Waylaid Crate: Flowering Expert Herbs of the Longest Name"
		r.Crafts = append(r.Crafts, c)
		icons[c.ItemID] = fmt.Sprintf("<:item_%d:1234567890123456789>", c.ItemID)
	}
	r.Score = trends.Scorecard{Plans: 1234, Beat: 1234, Held: 12345, Days: 12345, Gain: -99999999}
	card := plansCard(r, icons)
	cardText(t, card)
	if cardTextLen(card) > maxCardText {
		t.Errorf("%d characters: over Discord's limit", cardTextLen(card))
	}
	t.Logf("longest /plan: %d characters", cardTextLen(card))
}

func TestCraftPlanCard(t *testing.T) {
	tm := wildvine(9206)
	tm.SoldPerDay, tm.SoldDays = 40, 3
	tm.Parts[pricing.Morning].Sold = 15
	d := trends.CraftDetail{Market: trends.Markets[0], Followed: true, Found: true, Priced: true,
		Craft: strength(), Timing: &tm, Name: "Elixir of Greater Strength"}
	text := cardText(t, craftPlanCard(d, nil))
	for _, want := range []string{
		"## ⏰ Plan: [Elixir of Greater Strength](<https://www.wowhead.com/forever/item=9206>) · Alchemy",
		"At usual prices: sells for 2g 50s after the cut, materials 1g 44s, profit **1g 6s** a craft.",
		"**Plan:** buy materials **at night**, sell **in the morning**: profit **1g 69s** a craft, **+62s** over " +
			"usual prices, on 9 of the last 10 days.",
		"### 🧺 Materials, bought **at night**",
		"1 × **[Wild Steelbloom](<https://www.wowhead.com/forever/item=3355>)** · −18% then · 640 listed · 60% of the cost",
		"1 × **[Empty Vial](<https://www.wowhead.com/forever/item=3371>)** · from a vendor, 20c each · 40% of the cost",
		"🌅 Morning 🟥 **+21%** · 15 sold",
		"Profit a day assumes you sell 10% of the market's daily sales, at most 20.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}

	d.Craft.Plan, d.Learnable = nil, true
	if text := cardText(t, craftPlanCard(d, nil)); !strings.Contains(text, "No plan: no time to buy") ||
		!strings.Contains(text, "📜 A recipe you don't know yet.") {
		t.Errorf("no plan, learnable:\n%s", text)
	}
	d.Timing = nil
	if text := cardText(t, craftPlanCard(d, nil)); !strings.Contains(text,
		"No plan: it isn't listed often enough to have prices by time of day.") || strings.Contains(text, "📅") {
		t.Errorf("hardly listed:\n%s", text)
	}
	if text := cardText(t, craftPlanCard(trends.CraftDetail{Followed: true, Name: "Linen Cloth"}, nil)); !strings.
		Contains(text, "None of your recipes in your digest professions makes Linen Cloth") {
		t.Errorf("not a craft:\n%s", text)
	}
}

func TestPlanWording(t *testing.T) {
	for _, tt := range []struct {
		p       pricing.Part
		nextDay bool
		want    string
	}{
		{pricing.Morning, false, "**in the morning**"},
		{pricing.Morning, true, "**the next morning**"},
		{pricing.Night, true, "**that night**"},
	} {
		if got := sellWhen(tt.p, tt.nextDay); got != tt.want {
			t.Errorf("sellWhen(%d, %v) = %q, want %q", tt.p, tt.nextDay, got, tt.want)
		}
	}
	for days, want := range map[float64]string{0.4: "🐇 under a day of stock", 1: "1 day of stock",
		4.2: "4 days of stock", 45: "🐢 45 days of stock"} {
		if got := stockText(days); got != want {
			t.Errorf("stockText(%v) = %q, want %q", days, got, want)
		}
	}
	e, ok := emojiOf("<:item_2589:1234567890123456789>")
	if !ok || e.Name != "item_2589" || e.ID.String() != "1234567890123456789" {
		t.Errorf("emojiOf = %+v, %v", e, ok)
	}
	same := trends.CraftPlan{Buy: pricing.Evening, Sell: pricing.Evening}
	if got := planTiming(same); got != "Buy materials and sell **in the evening**" {
		t.Errorf("planTiming(same part) = %q", got)
	}
	if _, ok := emojiOf(""); ok {
		t.Error("emojiOf(\"\") should be no emoji")
	}
}

func weekPlan() *trends.WeekPlan {
	return &trends.WeekPlan{Buy: time.Tuesday, Sell: time.Saturday, Profit: 5350, Usual: -1500, Gain: 6850, Held: 3,
		Weeks: 3}
}

func TestWeekPlans(t *testing.T) {
	slot := time.Date(2026, 11, 6, 9, 0, 0, 0, digest.Location)
	week := "📅 Buy materials on **Tuesdays**, sell on **Saturdays**: **+" + trends.Money(6850) + "** a craft (3 of 3 " +
		"weeks) · /plan"

	// The digest's plan line is by part of the day when there's one, else by day of the week.
	r := fullReport()
	c := strength()
	c.WeekPlan = weekPlan()
	r.Crafts, r.Learnable = []trends.Craft{c}, nil
	if text := DigestText(slot, testCharacters(1, 1), r); strings.Contains(text, "📅") {
		t.Errorf("a plan by part of the day goes first:\n%s", text)
	}
	r.Crafts[0].Plan = nil
	if text := DigestText(slot, testCharacters(1, 1), r); !strings.Contains(text, "-# "+week) {
		t.Errorf("digest missing %q:\n%s", week, text)
	}

	// /plan lists both, and says how long plans by day of the week wait.
	pr := trends.PlanReport{Market: trends.Markets[0], Followed: true, Days: 9, Crafts: []trends.Craft{c}}
	text := cardText(t, plansCard(pr, nil))
	for _, want := range []string{
		"⏰ Buy materials **at night**, sell **in the morning**",
		"📅 Buy materials on **Tuesdays**, sell on **Saturdays**: **" + trends.Money(5350) + "** a craft, **+" +
			trends.Money(6850) + "** over the week's usual prices (3 of 3 weeks)",
		"Plans by day of the week need 2 weeks of prices by time of day; your crafts have 9 days so far (5 to go).",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("/plan missing %q:\n%s", want, text)
		}
	}
	pr.Days = 14
	if text := cardText(t, plansCard(pr, nil)); strings.Contains(text, "to go") {
		t.Errorf("2 weeks in, nothing to wait for:\n%s", text)
	}

	// One craft: its plan by day of the week, or why there's none.
	tm := wildvine(9206)
	d := trends.CraftDetail{Market: trends.Markets[0], Followed: true, Found: true, Priced: true, Craft: c,
		Timing: &tm, Name: "Elixir of Greater Strength"}
	tm.Days = 21
	for _, tt := range []struct {
		week *trends.WeekPlan
		days int
		want string
	}{
		{weekPlan(), 21, "📅 **By day of the week:** buy materials on **Tuesdays**, sell on **Saturdays**: profit **" +
			trends.Money(5350) + "** a craft, **+" + trends.Money(6850) + "** over the week's usual prices, in 3 " +
			"of the last 3 weeks."},
		{&trends.WeekPlan{Buy: time.Sunday, Sell: time.Sunday, Gain: 100, Held: 2, Weeks: 2}, 21,
			"buy materials and sell on **Sundays**"},
		{nil, 21, "📅 No plan by day of the week: no day to buy its materials and day to sell beats the week's " +
			"usual prices most weeks"},
		{nil, 9, "📅 Plans by day of the week need 2 weeks of prices by time of day; it has 9 days so far (5 to go)."},
	} {
		d.Craft.WeekPlan, d.Timing.Days = tt.week, tt.days
		if text := cardText(t, craftPlanCard(d, nil)); !strings.Contains(text, tt.want) {
			t.Errorf("missing %q in:\n%s", tt.want, text)
		}
	}
}
