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
		// Item 10: the two cheapest listings went, the next lost 3 of its 20, and the dearest went too: pulled
		// after being undercut, so not counted.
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

func TestCompareCommoditiesNeedsTheSnapshotBefore(t *testing.T) {
	s := &Scraper{}
	at := time.Date(2026, 11, 11, 22, 22, 0, 0, time.UTC)
	listing := []blizzard.Commodity{commodity(1, 10, 5, 100)}
	if _, ok := s.compareCommodities(1, 113, at, listing); ok {
		t.Error("the first snapshot since starting has nothing to compare with")
	}
	if sold, ok := s.compareCommodities(1, 113, at.Add(time.Hour), nil); !ok || sold[10] != 5 {
		t.Errorf("an hour later = %v, %v; want 5 of item 10", sold, ok)
	}
	if _, ok := s.compareCommodities(1, 115, at.Add(time.Hour), listing); ok {
		t.Error("another auction house has its own previous snapshot")
	}
	if _, ok := s.compareCommodities(1, 113, at.Add(time.Hour+maxSalesGap+time.Minute), listing); ok {
		t.Error("past maxSalesGap since the last one: no estimate")
	}
	if _, ok := s.compareCommodities(1, 113, at, listing); ok {
		t.Error("out of order: no estimate")
	}
}
