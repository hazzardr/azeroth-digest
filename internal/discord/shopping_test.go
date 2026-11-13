package discord

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"azeroth-digest/internal/pricing"
	"azeroth-digest/internal/trends"
)

func shoppingReport() trends.ShoppingReport {
	c := trends.ShoppingCraft{Craft: strength(), Crafts: 28, Estimated: true,
		Sell: trends.BestTime{Part: pricing.Morning, PartChange: 0.21, PartOK: true, Day: time.Saturday,
			DayChange: 0.08, DayOK: true}}
	return trends.ShoppingReport{
		Market: trends.Markets[0], Followed: true, At: time.Date(2026, 11, 12, 14, 22, 0, 0, time.UTC), Days: 21,
		Crafts: []trends.ShoppingCraft{c},
		Items: []trends.ShoppingItem{
			{ItemID: 3355, Item: "Wild Steelbloom", Quantity: 28, For: []string{"Elixir of Greater Strength"},
				Usual: 12500, Now: 10000, Good: 10200, NowOK: true, Saving: 63000,
				Buy: trends.BestTime{Part: pricing.Night, PartChange: -0.18, PartOK: true, Day: time.Tuesday,
					DayChange: -0.06, DayOK: true}},
			{ItemID: 3356, Item: "Kingsblood", Quantity: 1234, For: []string{"Elixir of Greater Strength", "Other"},
				Usual: 5000, Now: 6000, Good: 5000, NowOK: true},
		},
		Vendor: []trends.ShoppingItem{{ItemID: 3371, Item: "Empty Vial", Quantity: 28, Vendor: 20}},
		More:   2,
	}
}

func TestShoppingCard(t *testing.T) {
	text := cardText(t, shoppingCard(shoppingReport(), nil))
	for _, want := range []string{
		"## 🧺 Shopping list",
		"a week of selling your top crafts · prices from <t:1794493320:t>",
		"**28 × [Elixir of Greater Strength](<https://www.wowhead.com/forever/item=9206>)** · 1g 6s a craft · " +
			"sells best **in the morning** (+21%) and on **Saturdays** (+8%)",
		"**28 × [Wild Steelbloom](<https://www.wowhead.com/forever/item=3355>)** · for Elixir of Greater Strength",
		"-# Cheapest **at night** (−18%) and on **Tuesdays** (−6%) · ✅ now 1g (good ≤ 1g 2s)",
		"**1,234 × [Kingsblood](<https://www.wowhead.com/forever/item=3356>)** · for Elixir of Greater Strength, Other",
		"-# No cheapest time · now 60s (good ≤ 50s)",
		"-# …and 2 more materials.",
		"-# From vendors: 28 × Empty Vial (20c)",
		"saves about **6g 30s** over usual prices.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "cheapest days of the week need") {
		t.Errorf("21 days: no wait for weekdays\n%s", text)
	}

	// The worst case fits: TopN crafts and ShoppingN materials with long names, used by every craft.
	r := shoppingReport()
	r.Crafts, r.Items, r.Days = nil, nil, 3
	icons := map[int64]string{}
	var names []string
	for i := range trends.TopN {
		c := shoppingReport().Crafts[0]
		c.ItemID, c.Item = int64(100000+i), fmt.Sprintf("Heavy Woolen Gloves of the Longest Name %d", i)
		r.Crafts = append(r.Crafts, c)
		names = append(names, c.Item)
		icons[c.ItemID] = fmt.Sprintf("<:item_%d:1234567890123456789>", c.ItemID)
	}
	for i := range trends.ShoppingN {
		it := shoppingReport().Items[0]
		it.ItemID, it.Item, it.For, it.Quantity = int64(200000+i), "Waylaid Crate: Flowering Expert Herbs", names, 123456
		it.Now, it.Good = 123456789, 123456789
		r.Items = append(r.Items, it)
		icons[it.ItemID] = fmt.Sprintf("<:item_%d:1234567890123456789>", it.ItemID)
	}
	for range 6 {
		r.Vendor = append(r.Vendor, trends.ShoppingItem{Item: "Another Vendor Material", Quantity: 1234, Vendor: 12345})
	}
	if card := shoppingCard(r, icons); cardTextLen(card) > maxCardText {
		t.Errorf("%d characters: over Discord's limit", cardTextLen(card))
	}

	for _, tc := range []struct {
		r    trends.ShoppingReport
		want string
	}{
		{trends.ShoppingReport{Market: trends.Markets[0]}, "none of your digest characters trades there"},
		{trends.ShoppingReport{Market: trends.Markets[0], Followed: true}, "nothing to shop for"},
	} {
		if text := cardText(t, shoppingCard(tc.r, nil)); !strings.Contains(text, tc.want) {
			t.Errorf("missing %q in:\n%s", tc.want, text)
		}
	}
}
