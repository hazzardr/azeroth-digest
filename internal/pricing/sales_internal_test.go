package pricing

import (
	"maps"
	"testing"
	"time"

	"azeroth-digest/internal/blizzard"
)

func commodity(id int64, item, quantity int, price int64) blizzard.Commodity {
	return blizzard.Commodity{ID: id, Item: blizzard.Item{ID: item}, Quantity: quantity, UnitPrice: price}
}

func TestUnitsSoldSweepsCheapestFirst(t *testing.T) {
	at := time.Date(2026, 11, 11, 22, 22, 0, 0, time.UTC)
	prev := listCommodities(at, []blizzard.Commodity{
		// Item 10: the two cheapest listings went, the next lost 3 of its 20, and the most expensive went too:
		// pulled after being undercut, so not counted.
		commodity(1, 10, 5, 100), commodity(2, 10, 7, 110), commodity(3, 10, 20, 120), commodity(4, 10, 9, 900),
		// Item 20: its cheapest is still there, whole; one above it went (cancelled).
		commodity(5, 20, 4, 50), commodity(6, 20, 8, 60),
		// Item 30: sold out.
		commodity(7, 30, 2, 70), commodity(8, 30, 3, 75),
		// Item 40: a tie on price goes by listing ID, as the API keeps them.
		commodity(10, 40, 4, 80), commodity(9, 40, 6, 80),
	})
	cur := listCommodities(at.Add(time.Hour), []blizzard.Commodity{
		commodity(3, 10, 17, 120), commodity(5, 20, 4, 50), commodity(10, 40, 4, 80),
		commodity(11, 10, 50, 90), // posted since, cheaper than everything: unseen until next time
	})
	got := unitsSold(prev, cur)
	want := map[int64]int64{10: 5 + 7 + 3, 30: 5, 40: 6}
	if !maps.Equal(got, want) {
		t.Errorf("unitsSold = %v, want %v", got, want)
	}
}

func auction(id int64, item int, buyout int64, quantity int, timeLeft string, bonuses ...int) blizzard.Auction {
	return blizzard.Auction{ID: id, Item: blizzard.Item{ID: item, BonusLists: bonuses}, Buyout: buyout,
		Quantity: quantity, TimeLeft: timeLeft}
}

// TestGearSoldSkipsWhatMayHaveExpired: the gear sweep follows crafted gear's plain variant with a buyout, and
// skips auctions gone with too little time left to say they sold.
func TestGearSoldSkipsWhatMayHaveExpired(t *testing.T) {
	at := time.Date(2026, 11, 11, 22, 22, 0, 0, time.UTC)
	crafted := map[int64]bool{50: true, 70: true}
	prev := listGear(at, []blizzard.Auction{
		// Item 50: the cheapest went (a stack of 2, 50c each), the next had minutes left (skipped, not ending
		// the run), the next went, then one still listed ends the run, and one above it went (cancelled).
		auction(1, 50, 100, 2, "LONG"), auction(2, 50, 60, 1, "SHORT"), auction(3, 50, 70, 1, "VERY_LONG"),
		auction(4, 50, 80, 1, "LONG"), auction(5, 50, 90, 1, "LONG"),
		// Not followed: a random-suffix variant, a bid-only auction, and an item no recipe makes.
		auction(6, 50, 10, 1, "LONG", 1234), auction(7, 50, 0, 1, "LONG"), auction(8, 60, 10, 1, "LONG"),
		// Item 70: its only auction had under 2 hours left and went: maybe expired, so nothing counted.
		auction(9, 70, 500, 1, "MEDIUM"),
	}, crafted)
	cur := listGear(at.Add(time.Hour), []blizzard.Auction{auction(4, 50, 80, 1, "LONG")}, crafted)
	got := unitsSold(prev, cur)
	if want := map[int64]int64{50: 2 + 1}; !maps.Equal(got, want) {
		t.Errorf("unitsSold = %v, want %v", got, want)
	}
}

func TestCompareNeedsTheSnapshotBefore(t *testing.T) {
	s := &Scraper{}
	at := time.Date(2026, 11, 11, 22, 22, 0, 0, time.UTC)
	listing := []blizzard.Commodity{commodity(1, 10, 5, 100)}
	compare := func(ah int, at time.Time, kind string, commodities []blizzard.Commodity) (map[int64]int64, bool) {
		return s.compare(1, ah, kind, listCommodities(at, commodities))
	}
	if _, ok := compare(113, at, kindCommodities, listing); ok {
		t.Error("the first snapshot since starting has nothing to compare with")
	}
	if _, ok := compare(113, at.Add(time.Hour), kindAuctions, nil); ok {
		t.Error("auctions have their own previous snapshot")
	}
	if sold, ok := compare(113, at.Add(time.Hour), kindCommodities, nil); !ok || sold[10] != 5 {
		t.Errorf("an hour later = %v, %v; want 5 of item 10", sold, ok)
	}
	if _, ok := compare(115, at.Add(time.Hour), kindCommodities, listing); ok {
		t.Error("another auction house has its own previous snapshot")
	}
	if _, ok := compare(113, at.Add(time.Hour+maxSalesGap+time.Minute), kindCommodities, listing); ok {
		t.Error("past maxSalesGap since the last one: no estimate")
	}
	if _, ok := compare(113, at, kindCommodities, listing); ok {
		t.Error("out of order: no estimate")
	}
}
