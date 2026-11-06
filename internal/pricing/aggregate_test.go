package pricing_test

import (
	"database/sql"
	"testing"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/pricing"
)

func auction(itemID int, buyout int64, quantity int) blizzard.Auction {
	return blizzard.Auction{Item: blizzard.Item{ID: itemID}, Buyout: buyout, Quantity: quantity}
}

func price(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: true} }

func TestAggregateAuctions(t *testing.T) {
	got := pricing.AggregateAuctions([]blizzard.Auction{
		// item 10: unit prices 100 (x1), 50 (x4 -> 200/4), 300 (x1), and one bid-only listing (x2)
		auction(10, 100, 1),
		auction(10, 200, 4),
		auction(10, 300, 1),
		{Item: blizzard.Item{ID: 10}, Bid: 80, Quantity: 2},
		// item 20: bid-only only
		{Item: blizzard.Item{ID: 20}, Bid: 10, Quantity: 1},
		// item 5: unit price rounds down (10 / 3 = 3)
		auction(5, 10, 3),
	})

	want := []pricing.ItemStats{
		{ItemID: 5, MinUnitBuyout: price(3), MedianUnitBuyout: price(3), Quantity: 3, Auctions: 1},
		// priced units sorted: 50,50,50,50,100,300 -> 6 units, lower median is the 3rd -> 50
		{ItemID: 10, MinUnitBuyout: price(50), MedianUnitBuyout: price(50), Quantity: 8, Auctions: 4},
		{ItemID: 20, Quantity: 1, Auctions: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d items, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("item %d:\n got %+v\nwant %+v", want[i].ItemID, got[i], want[i])
		}
	}
}

func TestAggregateCommoditiesWeightsMedianByQuantity(t *testing.T) {
	got := pricing.AggregateCommodities([]blizzard.Commodity{
		{Item: blizzard.Item{ID: 7}, Quantity: 1, UnitPrice: 10},
		{Item: blizzard.Item{ID: 7}, Quantity: 1, UnitPrice: 20},
		// The bulk of the supply sits at 500: a per-listing median would say 20, per-unit says 500.
		{Item: blizzard.Item{ID: 7}, Quantity: 98, UnitPrice: 500},
	})
	if len(got) != 1 {
		t.Fatalf("got %d items, want 1", len(got))
	}
	want := pricing.ItemStats{
		ItemID: 7, MinUnitBuyout: price(10), MedianUnitBuyout: price(500), Quantity: 100, Auctions: 3,
	}
	if got[0] != want {
		t.Errorf("got %+v, want %+v", got[0], want)
	}
}

func TestAggregateAuctionsSplitsVariants(t *testing.T) {
	withBonus := func(itemID int, buyout int64, bonus ...int) blizzard.Auction {
		a := auction(itemID, buyout, 1)
		a.Item.BonusLists = bonus
		return a
	}
	got := pricing.AggregateAuctions([]blizzard.Auction{
		withBonus(727, 300, 12718), // "of the Bear"
		withBonus(727, 500, 12718),
		withBonus(727, 1000, 12722), // a pricier suffix
		withBonus(727, 50),          // no suffix
		withBonus(9, 70, 3, 1, 2),   // unsorted multi-bonus: normalized to "1:2:3"
		withBonus(9, 90, 1, 2, 3),
	})
	// Min and median coincide for every variant here (item 9's two units, 70 and 90, have lower median 70).
	v := func(itemID int64, bonus string, unit, n int64) pricing.ItemStats {
		return pricing.ItemStats{
			ItemID: itemID, BonusLists: bonus, MinUnitBuyout: price(unit), MedianUnitBuyout: price(unit),
			Quantity: n, Auctions: n,
		}
	}
	want := []pricing.ItemStats{
		v(9, "1:2:3", 70, 2),
		v(727, "", 50, 1),
		v(727, "12718", 300, 2),
		v(727, "12722", 1000, 1),
	}
	if len(got) != len(want) {
		t.Fatalf("got %d variants, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("variant %d:\n got %+v\nwant %+v", i, got[i], want[i])
		}
	}
}

func TestAggregateEmpty(t *testing.T) {
	if got := pricing.AggregateAuctions(nil); len(got) != 0 {
		t.Errorf("AggregateAuctions(nil) = %+v, want empty", got)
	}
}
