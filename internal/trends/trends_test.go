package trends

import (
	"database/sql"
	"slices"
	"testing"
)

func price(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: true} }

func TestSummarize(t *testing.T) {
	listed := []point{{price(30), 4}, {price(10), 2}, {price(20), 6}, {sql.NullInt64{}, 8}} // one hour bid-only
	tests := []struct {
		name          string
		points        []point
		expected, min int
		want          Stat
	}{
		{"median of the hours priced, supply over every hour", listed, 6, 6,
			Stat{Price: 20, Mean: 20, Supply: 20.0 / 6, OK: true}},
		{"mean apart from the median", []point{{price(10), 1}, {price(20), 1}, {price(61), 1}}, 3, 3,
			Stat{Price: 20, Mean: 30, Supply: 1, OK: true}},
		{"too few hours recorded", listed, 5, 6, Stat{}},
		{"priced in under half the hours", listed, 8, 6, Stat{Supply: 20.0 / 8}},
		{"nothing recorded", nil, 0, 0, Stat{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := summarize(tt.points, tt.expected, tt.min); got != tt.want {
				t.Errorf("summarize = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// Item IDs in the crafting fixture.
const (
	vest, bolt, linen, leather, thread, robe, cloak = 2578, 2996, 2589, 2318, 2321, 4303, 2570
)

// stats builds a series with the same price in every window but Yesterday, which is given separately.
func stats(now, yesterday int64) Series {
	s := Series{}
	for w := Now; w <= Month; w++ {
		s[w] = Stat{Price: now, Supply: 100, OK: true}
	}
	s[Yesterday] = Stat{Price: yesterday, Supply: 100, OK: yesterday > 0}
	return s
}

func craftingFixture() *pricer {
	recipes := []recipe{
		// 4 Bolt + 1 Light Leather + 1 Fine Thread. Bolts are cheaper to make than buy; the thread is cheaper
		// from a vendor.
		{id: 1, name: "Barbaric Linen Vest", product: vest, makes: 1, profession: "Tailoring", selected: true,
			reagents: []reagent{{bolt, 4}, {leather, 1}, {thread, 1}}},
		{id: 2, name: "Bolt of Linen Cloth", product: bolt, makes: 1, profession: "Tailoring", selected: true,
			reagents: []reagent{{linen, 2}}},
		// Soulbound when made: never listed, however profitable.
		{id: 3, name: "White Linen Robe", product: robe, makes: 1, profession: "Tailoring", selected: true,
			reagents: []reagent{{linen, 1}}},
		// From a profession not in the digest: it can supply materials but isn't listed.
		{id: 4, name: "Linen Cloak", product: cloak, makes: 1, profession: "Other", reagents: []reagent{{linen, 1}}},
	}
	items := map[int64]item{
		vest: {name: "Barbaric Linen Vest", binding: "ON_EQUIP"}, bolt: {name: "Bolt of Linen Cloth"},
		linen: {name: "Linen Cloth"}, leather: {name: "Light Leather"}, thread: {name: "Fine Thread", vendor: 100},
		robe: {name: "White Linen Robe", binding: "ON_ACQUIRE"}, cloak: {name: "Linen Cloak"},
	}
	series := map[int64]Series{
		vest: stats(400, 300), bolt: stats(60, 60), linen: stats(20, 20), leather: stats(30, 30),
		thread: stats(150, 150), robe: stats(10000, 0), cloak: stats(10000, 0),
	}
	return newPricer(recipes, items, series)
}

func TestCraftFromScratch(t *testing.T) {
	p := craftingFixture()
	c, ok := p.craft(&p.recipes[0])
	if !ok {
		t.Fatal("the vest should be priced")
	}
	// Sell 400 less the 5% cut = 380. Materials: 4 bolts made at 2 x 20c = 160, leather 30, thread from the
	// vendor 100: 290.
	if c.Sell != 380 || c.Cost != 290 || c.Profit[Now] != 90 {
		t.Errorf("sell %d, cost %d, profit %d; want 380, 290, 90", c.Sell, c.Cost, c.Profit[Now])
	}
	if !slices.Equal(c.Made, []string{"Bolt of Linen Cloth"}) {
		t.Errorf("Made = %v, want the bolts", c.Made)
	}
	// Yesterday the vest sold for 300: 285 - 290 = -5, so profit is up 95.
	if d, ok := c.ProfitChange(Yesterday); !ok || d != 95 {
		t.Errorf("ProfitChange(Yesterday) = %d, %v; want 95", d, ok)
	}

	top := p.topCrafts()
	var names []string
	for _, c := range top {
		names = append(names, c.Item)
	}
	// Bolt: 57 - 40 = 17. The robe is soulbound; the cloak's profession isn't in the digest.
	if !slices.Equal(names, []string{"Barbaric Linen Vest", "Bolt of Linen Cloth"}) {
		t.Errorf("topCrafts = %v, want the vest then the bolt", names)
	}
}

func TestCraftNeedsEveryMaterialPriced(t *testing.T) {
	p := craftingFixture()
	delete(p.series, leather) // not listed, no vendor, no recipe
	if _, ok := p.craft(&p.recipes[0]); ok {
		t.Error("a craft with an unpriceable material shouldn't be priced")
	}
}

func TestRecipeCyclesStop(t *testing.T) {
	// Two recipes that make each other, with neither listed: no price, and no endless loop.
	p := newPricer([]recipe{
		{id: 1, product: 10, makes: 1, selected: true, reagents: []reagent{{11, 1}}},
		{id: 2, product: 11, makes: 1, selected: true, reagents: []reagent{{10, 1}}},
	}, map[int64]item{}, map[int64]Series{})
	if _, _, ok := p.unitCost(11, Now, 0, map[int64]bool{}); ok {
		t.Error("an item only made from itself has no cost")
	}
}

func TestTopMaterials(t *testing.T) {
	rising := stats(100, 50) // price doubled since yesterday
	rising[Week], rising[Month] = Stat{}, Stat{}
	thin := stats(5000, 5000)
	thin[Now].Supply = 2
	gathered := []gatheredItem{{1, "Skinning"}, {2, "Skinning"}, {3, "Skinning"}, {4, "Skinning"}}
	series := map[int64]Series{1: stats(120, 120), 2: rising, 3: thin} // 4 isn't listed
	got := topMaterials(gathered, map[int64]item{1: {name: "Steady"}, 2: {name: "Rising"}}, series)
	if len(got) != 2 || got[0].Item != "Rising" || got[1].Item != "Steady" {
		t.Errorf("topMaterials = %+v; want Rising (100c, price up) above Steady (120c, flat), the thin and "+
			"unlisted ones left out", got)
	}
}

func TestMarketFor(t *testing.T) {
	if m, ok := MarketFor(1, "Horde"); !ok || m.AuctionHouse != 113 {
		t.Errorf("PvP Horde = %+v, %v", m, ok)
	}
	if _, ok := MarketFor(2, "Alliance"); ok {
		t.Error("Normal Alliance isn't followed yet")
	}
	if got := marketName(15, "Alliance"); got != "Roleplay PvP Alliance" {
		t.Errorf("marketName = %q", got)
	}
}

func TestMoney(t *testing.T) {
	for copper, want := range map[int64]string{0: "0c", 35: "35c", 400: "4s", 10520: "1g 5s 20c", -95: "-95c"} {
		if got := Money(copper); got != want {
			t.Errorf("Money(%d) = %q, want %q", copper, got, want)
		}
	}
}
