package trends

import (
	"database/sql"
	"testing"

	"azeroth-digest/internal/db"
)

func TestCrateOffers(t *testing.T) {
	listed := func(price int64, supply float64) Series {
		var s Series
		s[Now] = Stat{Price: price, Supply: supply, OK: true}
		return s
	}
	const (
		herbsCrate, textilesCrate, ingotsCrate, expertOreCrate           = 248682, 248684, 248703, 248692
		peacebloom, copperOre, linen, lightLeather, copperBar, bronzeBar = 2447, 2770, 2589, 2318, 2840, 2841
		mithrilOre                                                       = 3858
	)
	series := map[int64]Series{
		herbsCrate: listed(400, 10), peacebloom: listed(40, 100),
		// Linen is cheaper, but too little is listed to fill the crate.
		textilesCrate: listed(100, 3), linen: listed(1, 10), lightLeather: listed(30, 100),
		// Copper Bars are cheaper smelted from ore than bought, or than Bronze Bars.
		ingotsCrate: listed(500, 2), copperBar: listed(200, 100), copperOre: listed(100, 1000),
		bronzeBar: listed(300, 100),
		// Expert Ore needs level 20.
		expertOreCrate: listed(1, 5), mithrilOre: listed(1, 100),
		// No Apprentice Ore crate is listed, so its cheap ore doesn't count.
	}
	smelt := recipe{id: 1, name: "Smelt Copper", product: copperBar, makes: 1, profession: "Mining",
		reagents: []reagent{{copperOre, 1}}}
	offers := crateOffers(15, newPricer([]recipe{smelt}, map[int64]item{}, series))

	type want struct {
		crate, option, price, cost, listed int64
		made                               bool
		perFavor                           float64
	}
	wants := []want{
		// 1s crate + 20 Light Leather at 30c − 2s 50c back = 4s 50c for 5 Favor.
		{textilesCrate, lightLeather, 100, 600, 3, false, 90},
		// 4s + 20 Peacebloom at 40c − 2s 50c = 9s 50c for 5.
		{herbsCrate, peacebloom, 400, 800, 10, false, 190},
		// 5s + 20 Copper Bars smelted at 1s − 5s = 20s for 10.
		{ingotsCrate, copperBar, 500, 2000, 2, true, 200},
	}
	if len(offers) != len(wants) {
		t.Fatalf("offers = %+v, want %d", offers, len(wants))
	}
	for i, w := range wants {
		o := offers[i]
		if o.Crate.ID != w.crate || o.Option.ItemID != w.option || o.Price != w.price || o.OptionCost != w.cost ||
			o.Listed != w.listed || o.Made != w.made || !near(o.PerFavor(), w.perFavor) {
			t.Errorf("offer %d = %+v (%.1fc a Favor), want %+v", i, o, o.PerFavor(), w)
		}
	}

	// At level 20, Expert Ore joins: 1c + 20 Mithril Ore at 1c − 7s 50c back pays for its Favor.
	if offers := crateOffers(20, newPricer(nil, map[int64]item{}, series)); len(offers) == 0 ||
		offers[0].Crate.ID != expertOreCrate {
		t.Errorf("level 20: offers = %+v, want Expert Ore first", offers)
	}
	// Below 10, nothing can be filled.
	if offers := crateOffers(9, newPricer(nil, map[int64]item{}, series)); len(offers) != 0 {
		t.Errorf("level 9: offers = %+v", offers)
	}
}

func TestLatestSeries(t *testing.T) {
	v := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
	l := &latestPrices{prices: map[int64]db.ListSnapshotItemPricesRow{
		1: {ItemID: 1, MinUnitBuyout: v(100), P25UnitBuyout: v(300), Quantity: 40},
		2: {ItemID: 2, MinUnitBuyout: v(100), Quantity: 5}, // from before the 25th percentile was recorded
		3: {ItemID: 3, Quantity: 2},                        // bid-only
	}}
	s := l.series()
	if got := s[1][Now]; got != (Stat{Price: 300, Supply: 40, OK: true}) {
		t.Errorf("item 1 = %+v, want the 25th percentile's price", got)
	}
	if got := s[2][Now]; got != (Stat{Price: 100, Supply: 5, OK: true}) {
		t.Errorf("item 2 = %+v, want the cheapest's price", got)
	}
	if s[3][Now].OK {
		t.Errorf("item 3 = %+v, want no price", s[3][Now])
	}
}
