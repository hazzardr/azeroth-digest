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

func TestReminderCard(t *testing.T) {
	planned := strength()
	planned.Now = strengthNow()
	week := strength()
	week.ItemID, week.Item, week.Plan, week.WeekPlan = 2, "Mithril Spurs", nil, weekPlan()
	sell := strength()
	sell.ItemID, sell.Item, sell.Now = 3, "Thorium Belt", strengthNow()
	partAt := time.Date(2026, 11, 12, 11, 0, 0, 0, time.UTC) // 6 AM New York
	r := trends.ReminderReport{Part: pricing.Morning, Day: time.Thursday,
		Buy: []trends.RemindItem{{Craft: planned, Reason: trends.RemindPlan},
			{Craft: week, Reason: trends.RemindWeekPlan}},
		Sell: []trends.RemindItem{{Craft: sell, Reason: trends.RemindNow}}}
	text := cardText(t, reminderCard(r, partAt, nil))
	for _, want := range []string{
		"## ⏰ Time to buy and sell · Morning\n-# Thursday morning · <t:1794481200:t>",
		"### 🛒 Buy materials for",
		"** · ⏰ its plan sells in the morning · materials **20% under** usual",
		"[Mithril Spurs](<https://www.wowhead.com/forever/item=2>)** · 📅 its plan sells on Saturdays",
		"### 🏷️ Sell",
		"[Thorium Belt](<https://www.wowhead.com/forever/item=3>)** · 🎯 right now · selling **12% over** usual",
		"`/remind when:Off` stops these.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}

	// The worst case fits: RemindN of each with long names and icons.
	icons := map[int64]string{}
	r.Buy, r.Sell = nil, nil
	for i := range trends.RemindN {
		c := strength()
		c.ItemID, c.Item, c.Now = int64(100000+i), "Waylaid Crate: Flowering Expert Herbs of the Longest Name",
			strengthNow()
		r.Buy = append(r.Buy, trends.RemindItem{Craft: c, Reason: trends.RemindPlan})
		r.Sell = append(r.Sell, trends.RemindItem{Craft: c, Reason: trends.RemindPlan})
		icons[c.ItemID] = fmt.Sprintf("<:item_%d:1234567890123456789>", c.ItemID)
	}
	if card := reminderCard(r, partAt, icons); cardTextLen(card) > maxCardText {
		t.Errorf("%d characters: over Discord's limit", cardTextLen(card))
	}
}

func TestRemindStatus(t *testing.T) {
	for _, tc := range []struct {
		r        digest.Reminders
		followed bool
		want     string
	}{
		{digest.Reminders{}, true, "🔕 Reminders are off."},
		{digest.Reminders{On: true}, true, "in the daytime: at 6 AM, noon and 6 PM Eastern"},
		{digest.Reminders{On: true, Night: true}, true, "day and night: at midnight, 6 AM, noon and 6 PM Eastern"},
		{digest.Reminders{On: true}, false, "They start once you choose your digest's professions with /link"},
	} {
		got := remindStatus(tc.r, tc.followed)
		if !strings.Contains(got, tc.want) {
			t.Errorf("remindStatus(%+v, %v) = %q, want %q", tc.r, tc.followed, got, tc.want)
		}
		if tc.followed && strings.Contains(got, "They start once") {
			t.Errorf("remindStatus(%+v) = %q: professions are chosen", tc.r, got)
		}
	}
}

func TestBatchText(t *testing.T) {
	for _, tc := range []struct {
		b     trends.Batch
		makes float64
		want  string
	}{
		{trends.Batch{Crafts: 34, Units: 34, ListAt: 130, Ahead: 250, Days: 6.1}, 1,
			"📦 Make **34** for a week of selling. About 250 are listed under 1s 30c now, so they'd take about " +
				"**6 days** to sell."},
		{trends.Batch{Crafts: 4, Units: 20, ListAt: 130, Ahead: 900, AheadMore: true, Days: 9.4}, 5,
			"📦 Make **4** for a week of selling (20 items). Over 900 are listed under 1s 30c now, so they'd take " +
				"at least **9 days** to sell."},
		{trends.Batch{Crafts: 1, Units: 1, ListAt: 130, Days: 0.2}, 1,
			"📦 Make **1** for a week of selling. None are listed under 1s 30c now, so they'd take **under a day** " +
				"to sell."},
		{trends.Batch{Crafts: 1, Units: 1, ListAt: 130, AheadMore: true, Days: 0.2}, 1,
			"📦 Make **1** for a week of selling. Some are listed under 1s 30c now, so they'd take at least **1 day** " +
				"to sell."},
	} {
		if got := batchText(tc.b, tc.makes); got != tc.want {
			t.Errorf("batchText(%+v) =\n%q, want\n%q", tc.b, got, tc.want)
		}
	}
}
