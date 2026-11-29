package pricing_test

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/pricing"
)

type listing struct {
	item     int64
	min, med int64 // 0: bid-only
	quantity int64
}

func storeSnapshot(t *testing.T, sqlDB *sql.DB, ah int64, published time.Time, listings ...listing) {
	t.Helper()
	q := db.New(sqlDB)
	id, err := q.InsertSnapshot(t.Context(), db.InsertSnapshotParams{
		Region: "us", RulesetID: 1, AuctionHouseID: ah, Kind: "auctions",
		LastModified: published, FetchedAt: published.Add(3 * time.Minute), Listings: int64(len(listings)),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range listings {
		price := func(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: v > 0} }
		if err := q.InsertItemPrice(t.Context(), db.InsertItemPriceParams{
			SnapshotID: id, ItemID: l.item, MinUnitBuyout: price(l.min), MedianUnitBuyout: price(l.med),
			Quantity: l.quantity, Auctions: 1,
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRollUpSummarizesFinishedDaysAndPrunes(t *testing.T) {
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	now := time.Date(2026, 11, 6, 12, 20, 0, 0, time.UTC)
	s := &pricing.Scraper{
		Client: blizzard.NewClientWithHTTP(blizzard.RegionUS, "", nil), DB: sqlDB, Now: func() time.Time { return now },
	}

	hour := func(day, h int) time.Time { return time.Date(2026, 11, day, h, 17, 20, 0, time.UTC) }
	// 5 November, three hourly snapshots of AH 113. Item 2 is listed in two of them, item 4 in all three (once
	// bid-only).
	storeSnapshot(t, sqlDB, 113, hour(5, 1), listing{2, 10, 15, 1}, listing{4, 5, 5, 10})
	storeSnapshot(t, sqlDB, 113, hour(5, 2), listing{2, 30, 40, 3}, listing{4, 7, 9, 20})
	storeSnapshot(t, sqlDB, 113, hour(5, 23), listing{4, 0, 0, 30})
	storeSnapshot(t, sqlDB, 113, hour(6, 0), listing{2, 99, 99, 1}) // today: not over yet
	// A day older than the hourly retention: summarized, then its hourly rows pruned.
	old := time.Date(2026, 10, 20, 9, 17, 20, 0, time.UTC)
	storeSnapshot(t, sqlDB, 113, old, listing{2, 50, 50, 2})

	res, err := s.RollUp(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if res.Days != 2 || res.Pruned != 1 {
		t.Errorf("RollUp = %+v, want 2 days summarized (Oct 20, Nov 5) and the Oct 20 snapshot pruned", res)
	}

	type daily struct {
		min, med  sql.NullInt64
		quantity  float64
		snapshots int
		total     int
	}
	get := func(item int64, day string) daily {
		t.Helper()
		var d daily
		err := sqlDB.QueryRowContext(t.Context(), `SELECT min_unit_buyout, median_unit_buyout, quantity, snapshots,
			day_snapshots FROM item_prices_daily WHERE auction_house_id = 113 AND item_id = ? AND day = ?`, item, day).
			Scan(&d.min, &d.med, &d.quantity, &d.snapshots, &d.total)
		if err != nil {
			t.Fatalf("item %d on %s: %v", item, day, err)
		}
		return d
	}
	if d := get(2, "2026-11-05"); d.min.Int64 != 10 || d.med.Int64 != 15 || d.quantity != 4.0/3 ||
		d.snapshots != 2 || d.total != 3 {
		t.Errorf("item 2 on Nov 5 = %+v; want lower medians 10 and 15, 4 units over 3 snapshots, listed in 2", d)
	}
	if d := get(4, "2026-11-05"); d.min.Int64 != 5 || d.med.Int64 != 5 || d.quantity != 20 || d.snapshots != 3 {
		t.Errorf("item 4 on Nov 5 = %+v; want the bid-only hour left out of the prices but not the quantity", d)
	}
	if d := get(2, "2026-10-20"); d.min.Int64 != 50 {
		t.Errorf("item 2 on Oct 20 = %+v; the summary outlives the pruned hourly rows", d)
	}
	if n := count(t, sqlDB, `SELECT COUNT(*) FROM item_prices_daily WHERE day = '2026-11-06'`); n != 0 {
		t.Errorf("today has %d daily rows; it isn't over yet", n)
	}
	if n := count(t, sqlDB, `SELECT COUNT(*) FROM snapshots`); n != 4 {
		t.Errorf("snapshots = %d, want 4 (only the old one pruned)", n)
	}

	res, err = s.RollUp(t.Context())
	if err != nil || res.Days != 0 || res.Pruned != 0 {
		t.Errorf("second RollUp = %+v, %v; want nothing to do", res, err)
	}
}

// RollUp stores a day one auction house at a time: each house's rows count only its own snapshots.
func TestRollUpSummarizesEachAuctionHouse(t *testing.T) {
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	now := time.Date(2026, 11, 6, 12, 20, 0, 0, time.UTC)
	s := &pricing.Scraper{
		Client: blizzard.NewClientWithHTTP(blizzard.RegionUS, "", nil), DB: sqlDB, Now: func() time.Time { return now },
	}

	hour := func(h int) time.Time { return time.Date(2026, 11, 5, h, 17, 20, 0, time.UTC) }
	// Stored out of house order, to show the grouping doesn't depend on insert order.
	storeSnapshot(t, sqlDB, 114, hour(1), listing{2, 70, 70, 1})
	storeSnapshot(t, sqlDB, 113, hour(1), listing{2, 10, 10, 1})
	storeSnapshot(t, sqlDB, 113, hour(2), listing{2, 30, 30, 1})
	storeSnapshot(t, sqlDB, 114, hour(2), listing{3, 5, 5, 4})
	storeSnapshot(t, sqlDB, 114, hour(3), listing{2, 90, 90, 1})

	res, err := s.RollUp(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if res.Days != 1 {
		t.Fatalf("RollUp = %+v, want 1 day summarized", res)
	}
	for _, want := range []struct {
		ah, item         int64
		min              int64
		snapshots, total int
	}{
		{113, 2, 10, 2, 2},
		{114, 2, 70, 2, 3},
		{114, 3, 5, 1, 3},
	} {
		var lowest sql.NullInt64
		var snapshots, total int
		err := sqlDB.QueryRowContext(t.Context(), `SELECT min_unit_buyout, snapshots, day_snapshots
			FROM item_prices_daily WHERE auction_house_id = ? AND item_id = ? AND day = '2026-11-05'`,
			want.ah, want.item).Scan(&lowest, &snapshots, &total)
		if err != nil {
			t.Fatalf("AH %d item %d: %v", want.ah, want.item, err)
		}
		if lowest.Int64 != want.min || snapshots != want.snapshots || total != want.total {
			t.Errorf("AH %d item %d = min %v, listed in %d of %d snapshots; want min %d, %d of %d",
				want.ah, want.item, lowest, snapshots, total, want.min, want.snapshots, want.total)
		}
	}
	if n := count(t, sqlDB, `SELECT COUNT(*) FROM item_prices_daily`); n != 3 {
		t.Errorf("daily rows = %d, want 3", n)
	}
	if n := count(t, sqlDB, `SELECT COUNT(*) FROM price_rollups WHERE day = '2026-11-05'`); n != 1 {
		t.Errorf("Nov 5 marked rolled up %d times, want once", n)
	}
}
