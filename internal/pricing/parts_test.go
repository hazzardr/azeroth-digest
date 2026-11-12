package pricing_test

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/pricing"
)

// commodity is one item's hourly row in a commodity snapshot. Prices are min, p10, p25 and median.
type commodity struct {
	item               int64
	min, p10, p25, med int64
	quantity           int64
}

func storeCommodities(t *testing.T, sqlDB *sql.DB, kind string, published time.Time, items ...commodity) {
	t.Helper()
	q := db.New(sqlDB)
	id, err := q.InsertSnapshot(t.Context(), db.InsertSnapshotParams{
		Region: "us", RulesetID: 1, AuctionHouseID: 113, Kind: kind,
		LastModified: published, FetchedAt: published.Add(3 * time.Minute), Listings: int64(len(items)),
	})
	if err != nil {
		t.Fatal(err)
	}
	price := func(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: v > 0} }
	for _, c := range items {
		if err := q.InsertItemPrice(t.Context(), db.InsertItemPriceParams{
			SnapshotID: id, ItemID: c.item, MinUnitBuyout: price(c.min), P10UnitBuyout: price(c.p10),
			P25UnitBuyout: price(c.p25), MedianUnitBuyout: price(c.med), Quantity: c.quantity, Auctions: 1,
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPartOf(t *testing.T) {
	ny := pricing.PartLocation
	tests := []struct {
		at   time.Time
		day  string
		part pricing.Part
	}{
		{time.Date(2026, 11, 2, 4, 59, 0, 0, time.UTC), "2026-11-01", pricing.Evening}, // 23:59 EST
		{time.Date(2026, 11, 2, 5, 0, 0, 0, time.UTC), "2026-11-02", pricing.Night},    // midnight EST
		{time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC), "2026-07-01", pricing.Morning},  // 06:00 EDT
		{time.Date(2026, 7, 1, 21, 59, 0, 0, time.UTC), "2026-07-01", pricing.Afternoon},
	}
	for _, tt := range tests {
		day, part := pricing.PartOf(tt.at)
		if day.Format(time.DateOnly) != tt.day || part != tt.part || day.Location() != ny || day.Hour() != 0 {
			t.Errorf("PartOf(%v) = %v, %d; want %s, %d", tt.at, day, part, tt.day, tt.part)
		}
	}
}

// partRow is one item_prices_parts row's values.
type partRow struct {
	min, p10, p25, med sql.NullInt64
	quantity           float64
	snapshots, of      int
}

// partRowOf reads Linen Cloth's row on AH 113 for a day and part; false if there's none.
func partRowOf(t *testing.T, sqlDB *sql.DB, day string, part pricing.Part) (partRow, bool) {
	t.Helper()
	var r partRow
	err := sqlDB.QueryRowContext(t.Context(), `SELECT min_unit_buyout, p10_unit_buyout, p25_unit_buyout,
		median_unit_buyout, quantity, snapshots, part_snapshots FROM item_prices_parts
		WHERE region = 'us' AND auction_house_id = 113 AND item_id = 2589 AND day = ? AND part = ?`,
		day, int(part)).Scan(&r.min, &r.p10, &r.p25, &r.med, &r.quantity, &r.snapshots, &r.of)
	if errors.Is(err, sql.ErrNoRows) {
		return r, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return r, true
}

func TestRollUpSummarizesCommoditiesByPartOfDay(t *testing.T) {
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC) // 07:00 EST on 3 November
	s := &pricing.Scraper{
		Client: blizzard.NewClientWithHTTP(blizzard.RegionUS, "", nil), DB: sqlDB, Now: func() time.Time { return now },
	}
	utc := func(day, h, m int) time.Time { return time.Date(2026, 11, day, h, m, 0, 0, time.UTC) }
	// Linen Cloth with its cheapest unit at lowest, p10 one more, the given p25, and the median twice that.
	cloth := func(lowest, p25 int64, quantity int64) commodity {
		return commodity{2589, lowest, lowest + 1, p25, p25 * 2, quantity}
	}
	// 1 November is when daylight saving ends: 01:00-02:00 happens twice, and the New York day runs
	// 04:00 UTC 1 November to 05:00 UTC 2 November.
	storeCommodities(t, sqlDB, "commodities", utc(1, 3, 30), cloth(5, 10, 100))  // 23:30 EDT 31 Oct, evening
	storeCommodities(t, sqlDB, "commodities", utc(1, 5, 30), cloth(10, 20, 100)) // 01:30 EDT, night
	storeCommodities(t, sqlDB, "commodities", utc(1, 6, 30), cloth(30, 40, 300)) // 01:30 EST, night again
	storeCommodities(t, sqlDB, "commodities", utc(1, 23, 30), cloth(4, 8, 50))   // 18:30 EST, evening
	storeCommodities(t, sqlDB, "commodities", utc(2, 4, 30))                     // 23:30 EST, evening: none listed
	storeCommodities(t, sqlDB, "auctions", utc(1, 23, 30), cloth(1, 1, 1))       // gear no recipe makes: not summarized
	storeCommodities(t, sqlDB, "commodities", utc(2, 5, 30), cloth(6, 12, 70))   // 00:30 EST 2 Nov, night
	storeCommodities(t, sqlDB, "commodities", utc(3, 6, 0), cloth(99, 99, 1))    // 01:00 EST today: not over

	res, err := s.RollUp(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if res.PartDays != 3 {
		t.Errorf("RollUp = %+v, want 3 New York days by part (31 Oct, 1 and 2 Nov)", res)
	}

	v := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
	for _, tt := range []struct {
		name string
		day  string
		part pricing.Part
		want partRow
	}{
		// Both 01:30s; the lower median of two values is the lower one.
		{"1 Nov night", "2026-11-01", pricing.Night, partRow{v(10), v(11), v(20), v(40), 200, 2, 2}},
		// Listed in one of the evening's two snapshots: the average counts the other as none listed.
		{"1 Nov evening", "2026-11-01", pricing.Evening, partRow{v(4), v(5), v(8), v(16), 25, 1, 2}},
		{"31 Oct evening (the first, partial day)", "2026-10-31", pricing.Evening,
			partRow{v(5), v(6), v(10), v(20), 100, 1, 1}},
		{"2 Nov night", "2026-11-02", pricing.Night, partRow{v(6), v(7), v(12), v(24), 70, 1, 1}},
	} {
		if got, ok := partRowOf(t, sqlDB, tt.day, tt.part); !ok || got != tt.want {
			t.Errorf("%s = %+v, %v; want %+v", tt.name, got, ok, tt.want)
		}
	}
	if _, ok := partRowOf(t, sqlDB, "2026-11-03", pricing.Night); ok {
		t.Error("today isn't over, so it shouldn't be summarized yet")
	}
	var rows int
	if err := sqlDB.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM item_prices_parts`).Scan(&rows); err != nil ||
		rows != 4 {
		t.Errorf("%d rows by part, %v; want the 4 above (no gear)", rows, err)
	}

	// Again: nothing new. Then once 3 November is over, it's summarized.
	if res, err := s.RollUp(t.Context()); err != nil || res.PartDays != 0 {
		t.Errorf("second RollUp = %+v, %v; want no part days", res, err)
	}
	now = time.Date(2026, 11, 4, 5, 0, 0, 0, time.UTC) // midnight EST
	if res, err := s.RollUp(t.Context()); err != nil || res.PartDays != 1 {
		t.Errorf("RollUp after 3 Nov = %+v, %v; want 1 part day", res, err)
	}
	if r, ok := partRowOf(t, sqlDB, "2026-11-03", pricing.Night); !ok || r.p25 != v(99) {
		t.Errorf("3 Nov night = %+v, %v; want p25 99", r, ok)
	}
}

// TestRollUpDailyPercentiles: the daily summary gets the percentiles too, as the median over the day.
func TestRollUpDailyPercentiles(t *testing.T) {
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	s := &pricing.Scraper{
		Client: blizzard.NewClientWithHTTP(blizzard.RegionUS, "", nil), DB: sqlDB,
		Now: func() time.Time { return time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC) },
	}
	for i, p := range []int64{20, 40, 8, 10} {
		storeCommodities(t, sqlDB, "commodities", time.Date(2026, 11, 1, 3*i, 0, 0, 0, time.UTC),
			commodity{2589, p - 1, p - 1, p, p * 2, 10})
	}
	if _, err := s.RollUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	var p10, p25 sql.NullInt64
	if err := sqlDB.QueryRowContext(t.Context(), `SELECT p10_unit_buyout, p25_unit_buyout FROM item_prices_daily
		WHERE item_id = 2589 AND day = '2026-11-01' AND kind = 'commodities'`).Scan(&p10, &p25); err != nil ||
		p25.Int64 != 10 || p10.Int64 != 9 {
		t.Errorf("daily p10, p25 = %v, %v, %v; want the lower medians 9 and 10", p10, p25, err)
	}
}

// TestRollUpPrunesEachKindByItsRetention: gear (auctions) goes after HourlyRetention, materials and
// consumables (commodities) after CommodityRetention.
func TestRollUpPrunesEachKindByItsRetention(t *testing.T) {
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	s := &pricing.Scraper{
		Client: blizzard.NewClientWithHTTP(blizzard.RegionUS, "", nil), DB: sqlDB, Now: func() time.Time { return now },
	}
	ago := func(days int) time.Time { return now.AddDate(0, 0, -days) }
	cloth := commodity{2589, 10, 11, 12, 13, 5}
	for _, kind := range []string{"auctions", "commodities"} {
		for _, days := range []int{2, 20, 50} {
			storeCommodities(t, sqlDB, kind, ago(days), cloth)
		}
	}
	res, err := s.RollUp(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := sqlDB.QueryContext(t.Context(), `SELECT kind, last_modified FROM snapshots ORDER BY kind, last_modified`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var left []string
	for rows.Next() {
		var kind string
		var at time.Time
		if err := rows.Scan(&kind, &at); err != nil {
			t.Fatal(err)
		}
		left = append(left, fmt.Sprintf("%s %d days ago", kind, int(now.Sub(at).Hours()/24)))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{"auctions 2 days ago", "commodities 20 days ago", "commodities 2 days ago"}
	slices.Sort(left)
	slices.Sort(want)
	if res.Pruned != 3 || !slices.Equal(left, want) {
		t.Errorf("pruned %d, left %v; want 3 pruned, leaving %v", res.Pruned, left, want)
	}
}
