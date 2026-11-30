package discord

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"azeroth-digest/internal/gamedata"
	"azeroth-digest/internal/trends"
)

func cratesReport() trends.CratesReport {
	herbs, ingots := gamedata.Crates[0], gamedata.Crates[5]
	return trends.CratesReport{
		LevelMarket: trends.LevelMarket{Market: trends.Markets[0], Followed: true, Level: 27},
		At:          time.Date(2026, 11, 12, 14, 22, 0, 0, time.UTC),
		Offers: []trends.CrateOffer{
			{Crate: herbs, Price: 379, Listed: 169, Option: herbs.Options[0], OptionCost: 860},
			{Crate: ingots, Price: 567, Listed: 1, Option: ingots.Options[0], OptionCost: 2960, Made: true},
		},
	}
}

func TestCratesCard(t *testing.T) {
	text := cardText(t, cratesCard(cratesReport(), nil))
	for _, want := range []string{
		"## 📦 Cheapest Merchant's Favor",
		"PvP Horde auction house · prices from <t:1794493320:t> (<t:1794493320:R>) · crates up to level 27",
		"**1. [Apprentice Herbs crate](<https://www.wowhead.com/forever/item=248682>)** + **20 × " +
			"[Peacebloom](<https://www.wowhead.com/forever/item=2447>)** · **1s 98c** a Favor",
		"-# 5 Favor for 9s 89c: the crate at 3s 79c (169 listed) and 8s 60c of Peacebloom, less 2s 50c paid back",
		"**2. [Apprentice Ingots crate](<https://www.wowhead.com/forever/item=248703>)** + **20 × " +
			"[Copper Bar](<https://www.wowhead.com/forever/item=2840>)** 🔨 · **3s 3c** a Favor",
		"the Pack Kodo's 6,000 Favor is about **118g 68s**, though only 169 of those crates are listed.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}

	for _, tt := range []struct {
		name, want string
		change     func(*trends.CratesReport)
	}{
		{"unfollowed", "none of your characters trades there", func(r *trends.CratesReport) {
			*r = trends.CratesReport{LevelMarket: trends.LevelMarket{Unfollowed: []string{"Normal Alliance"}}}
		}},
		{"too low", "need a level 10 character to fill, and your highest on PvP Horde is level 8",
			func(r *trends.CratesReport) { r.Level, r.Offers = 8, nil }},
		{"stale", "over 3 hours old", func(r *trends.CratesReport) { r.At, r.Offers = time.Time{}, nil }},
		{"none", "None of the crates you can fill is listed", func(r *trends.CratesReport) { r.Offers = nil }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := cratesReport()
			tt.change(&r)
			if text := cardText(t, cratesCard(r, nil)); !strings.Contains(text, tt.want) ||
				strings.Contains(text, "Pack Kodo") {
				t.Errorf("want %q and no Pack Kodo line in:\n%s", tt.want, text)
			}
		})
	}

	// The worst case fits: CratesN of the longest names, with icons.
	r := cratesReport()
	r.Offers = nil
	icons := map[int64]string{}
	for i := range trends.CratesN {
		o := cratesReport().Offers[1]
		o.Crate.ID, o.Crate.Name = int64(300000+i), "Waylaid Crate: Flowering Expert Herbs"
		o.Option = gamedata.CrateOption{ItemID: int64(400000 + i), Name: "Handful of Copper Bolts", Count: 45}
		o.Price, o.OptionCost = 123456789, 123456789
		r.Offers = append(r.Offers, o)
		for _, id := range []int64{o.Crate.ID, o.Option.ItemID} {
			icons[id] = fmt.Sprintf("<:item_%d:1234567890123456789>", id)
		}
	}
	if card := cratesCard(r, icons); cardTextLen(card) > maxCardText {
		t.Errorf("%d characters: over Discord's limit", cardTextLen(card))
	}
}
