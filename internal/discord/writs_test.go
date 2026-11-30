package discord

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"azeroth-digest/internal/gamedata"
	"azeroth-digest/internal/trends"
)

func writByID(t *testing.T, id int64) gamedata.Writ {
	t.Helper()
	for _, w := range gamedata.Writs {
		if w.ID == id {
			return w
		}
	}
	t.Fatalf("no writ %d", id)
	return gamedata.Writ{}
}

func writsReport(t *testing.T) trends.WritsReport {
	t.Helper()
	return trends.WritsReport{
		LevelMarket: trends.LevelMarket{Market: trends.Markets[0], Followed: true, Level: 27},
		At:          time.Date(2026, 11, 12, 14, 22, 0, 0, time.UTC),
		Offers: []trends.WritOffer{
			{Writ: writByID(t, 264104), Price: 10000, Listed: 1, ItemCost: 4000, Made: true}, // Mageweave Bag
			{Writ: writByID(t, 264043), Price: 5000, Listed: 3, ItemCost: 10000},             // Heavy Quiver
			{Writ: writByID(t, 264037), Price: 100, Listed: 9, ItemCost: 200},                // Crafted Solid Shot
		},
	}
}

func TestWritsCard(t *testing.T) {
	text := cardText(t, writsCard(writsReport(t), nil))
	for _, want := range []string{
		"## 📜 Cheapest Durotar Supply and Logistics reputation",
		"PvP Horde auction house · prices from <t:1794493320:t> (<t:1794493320:R>)",
		"**1. [Mageweave Bag](<https://www.wowhead.com/forever/item=10050>)** 🔨 · **1s 12c** a rep",
		"-# Expert Tailoring: 125 rep for 1g 40s, the [writ](<https://www.wowhead.com/forever/item=264104>) at " +
			"1g (1 listed) and 40s for the item · to Rigglefuzz (Badlands)",
		"**2. [Heavy Quiver](<https://www.wowhead.com/forever/item=7371>)** · **2s** a rep",
		"**3. 200 × [Crafted Solid Shot](<https://www.wowhead.com/forever/item=8069>)** · **4c** a rep",
		"75 rep for 3s,",
		"-# All 3 today: **275** reputation for 2g 93s.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}

	for _, tt := range []struct {
		name, want string
		change     func(*trends.WritsReport)
	}{
		{"unfollowed", "none of your characters trades there", func(r *trends.WritsReport) {
			*r = trends.WritsReport{LevelMarket: trends.LevelMarket{Unfollowed: []string{"Normal Alliance"}}}
		}},
		{"too low", "need a level 10 character, and your highest on PvP Horde is level 8",
			func(r *trends.WritsReport) { r.Level, r.At, r.Offers = 8, time.Time{}, nil }},
		{"stale", "over 3 hours old", func(r *trends.WritsReport) { r.At, r.Offers = time.Time{}, nil }},
		{"none", "No writ is listed", func(r *trends.WritsReport) { r.Offers = nil }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := writsReport(t)
			tt.change(&r)
			if text := cardText(t, writsCard(r, nil)); !strings.Contains(text, tt.want) ||
				strings.Contains(text, "today:") {
				t.Errorf("want %q and no total in:\n%s", tt.want, text)
			}
		})
	}

	// The worst case fits: WritsN of the longest names, with icons.
	r := writsReport(t)
	r.Offers = nil
	icons := map[int64]string{}
	for i := range trends.WritsN {
		o := writsReport(t).Offers[1]
		o.Writ.ItemID, o.Writ.ItemName = int64(400000+i), "Quartermaster Miranda Breechlock's Bracers"
		o.Writ.Count, o.Writ.Tier, o.Writ.Profession = 200, gamedata.Journeyman, "Leatherworking"
		o.Writ.To = "Quartermaster Miranda Breechlock (Eastern Plaguelands)"
		o.Price, o.ItemCost, o.Made = 123456789, 123456789, true
		r.Offers = append(r.Offers, o)
		icons[o.Writ.ItemID] = fmt.Sprintf("<:item_%d:1234567890123456789>", o.Writ.ItemID)
	}
	if card := writsCard(r, icons); cardTextLen(card) > maxCardText {
		t.Errorf("%d characters: over Discord's limit", cardTextLen(card))
	}
}
