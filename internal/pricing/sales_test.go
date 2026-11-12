package pricing_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"azeroth-digest/internal/metrics"
)

// TestScrapeEstimatesSalesAndRollsThemUp: three publications of AH 113's commodities, an hour apart, then the
// day's rollups. 21:17 and 22:17 UTC are the afternoon in New York, 23:17 the evening.
func TestScrapeEstimatesSalesAndRollsThemUp(t *testing.T) {
	api := &fakeAPI{}
	s := newScraper(t, api)
	estimated := testutil.ToFloat64(metrics.CommoditySnapshots.WithLabelValues(metrics.SalesEstimated))
	none := testutil.ToFloat64(metrics.CommoditySnapshots.WithLabelValues(metrics.SalesNone))
	units := testutil.ToFloat64(metrics.UnitsSold)
	publish := func(at, listings string) {
		t.Helper()
		api.lastModified = at
		api.commodities.Store(&listings)
		if _, err := s.Scrape(t.Context(), 1, []int{113}); err != nil {
			t.Fatal(err)
		}
	}
	publish("Thu, 5 Nov 2026 21:17:20 GMT", `{"auctions":[
		{"id":4,"item":{"id":4},"quantity":5,"unit_price":6,"time_left":"LONG"},
		{"id":5,"item":{"id":7},"quantity":3,"unit_price":9,"time_left":"LONG"},
		{"id":6,"item":{"id":8},"quantity":2,"unit_price":20,"time_left":"LONG"}]}`)
	// 3 of item 4 bought off its listing, item 7 sold out, item 8 untouched.
	publish("Thu, 5 Nov 2026 22:17:20 GMT", `{"auctions":[
		{"id":4,"item":{"id":4},"quantity":2,"unit_price":6,"time_left":"LONG"},
		{"id":6,"item":{"id":8},"quantity":2,"unit_price":20,"time_left":"LONG"}]}`)
	// Item 8 sold out in the evening, where it was never listed.
	publish("Thu, 5 Nov 2026 23:17:20 GMT", `{"auctions":[
		{"id":4,"item":{"id":4},"quantity":2,"unit_price":6,"time_left":"LONG"}]}`)

	if n := count(t, s.DB, `SELECT COUNT(*) FROM snapshots WHERE kind = 'commodities' AND sales_estimated = 1`); n != 2 {
		t.Errorf("%d commodity snapshots with a sales estimate, want 2 (not the first since starting)", n)
	}
	if n := count(t, s.DB, `SELECT COUNT(*) FROM snapshots WHERE kind = 'auctions' AND sales_estimated = 1`); n != 2 {
		t.Errorf("%d auction snapshots with a sales estimate, want 2: gear is estimated too", n)
	}
	if d := testutil.ToFloat64(metrics.CommoditySnapshots.WithLabelValues(metrics.SalesEstimated)) - estimated; d != 2 {
		t.Errorf("estimated snapshots counted %v, want 2", d)
	}
	if d := testutil.ToFloat64(metrics.CommoditySnapshots.WithLabelValues(metrics.SalesNone)) - none; d != 1 {
		t.Errorf("snapshots without an estimate counted %v, want 1", d)
	}
	if d := testutil.ToFloat64(metrics.UnitsSold) - units; d != 8 {
		t.Errorf("units sold counted %v, want 8", d)
	}
	for item, want := range map[int]int{4: 3, 7: 3, 8: 2, 2: 0} { // item 2 is gear no recipe makes
		sold := count(t, s.DB, `SELECT COALESCE(SUM(units_sold), 0) FROM item_sales WHERE item_id = `+strconv.Itoa(item))
		if sold != want {
			t.Errorf("item %d: %d sold, want %d", item, sold, want)
		}
	}

	s.Now = func() time.Time { return time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC) }
	if _, err := s.RollUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	daily := func(item int) [3]int {
		t.Helper()
		var r [3]int
		if err := s.DB.QueryRowContext(t.Context(), `SELECT units_sold, sales_snapshots, day_snapshots
			FROM item_prices_daily WHERE item_id = ? AND day = '2026-11-05' AND kind = 'commodities'`,
			item).Scan(&r[0], &r[1], &r[2]); err != nil {
			t.Fatal(err)
		}
		return r
	}
	if got := daily(4); got != [3]int{3, 2, 3} {
		t.Errorf("item 4 daily (sold, sales snapshots, snapshots) = %v, want 3 sold, 2 of 3 snapshots estimated", got)
	}
	if got := daily(8); got != [3]int{2, 2, 3} {
		t.Errorf("item 8 daily = %v, want 2 sold", got)
	}
	part := func(item, p int) [4]int {
		t.Helper()
		var r [4]int
		if err := s.DB.QueryRowContext(t.Context(), `SELECT units_sold, sales_snapshots, snapshots, part_snapshots
			FROM item_prices_parts WHERE item_id = ? AND day = '2026-11-05' AND part = ?`, item, p).
			Scan(&r[0], &r[1], &r[2], &r[3]); err != nil {
			t.Fatalf("item %d part %d: %v", item, p, err)
		}
		return r
	}
	if got := part(4, 2); got != [4]int{3, 1, 2, 2} {
		t.Errorf("item 4 afternoon (sold, sales snapshots, snapshots, of) = %v, want 3 sold, 1 of 2 estimated", got)
	}
	// Sold out in the evening without being listed there: a row with sales and no snapshots.
	if got := part(8, 3); got != [4]int{2, 1, 0, 1} {
		t.Errorf("item 8 evening = %v, want 2 sold, listed in none of its 1 snapshot", got)
	}
}

// TestScrapeEstimatesCraftedGearSales: gear a recipe makes gets sales estimates from its auctions, summed into
// the daily table (kind auctions) and the part-of-day table.
func TestScrapeEstimatesCraftedGearSales(t *testing.T) {
	api := &fakeAPI{}
	s := newScraper(t, api)
	if _, err := s.DB.ExecContext(t.Context(), `INSERT INTO recipes (recipe_id, name, crafted_item_id, fetched_at)
		VALUES (1, 'Brown Linen Vest', 2, '2026-11-05 00:00:00')`); err != nil {
		t.Fatal(err)
	}
	estimated := testutil.ToFloat64(metrics.GearSnapshots.WithLabelValues(metrics.SalesEstimated))
	sold := testutil.ToFloat64(metrics.GearSold)
	publish := func(at, auctions string) {
		t.Helper()
		api.lastModified = at
		api.auctions.Store(&auctions)
		if _, err := s.Scrape(t.Context(), 1, []int{113}); err != nil {
			t.Fatal(err)
		}
	}
	publish("Thu, 5 Nov 2026 21:17:20 GMT", `{"auctions":[
		{"id":1,"item":{"id":2},"buyout":10,"quantity":1,"time_left":"LONG"},
		{"id":2,"item":{"id":2},"buyout":30,"quantity":1,"time_left":"LONG"},
		{"id":3,"item":{"id":2,"bonus_lists":[12718]},"buyout":5,"quantity":1,"time_left":"LONG"}]}`)
	// The cheapest plain one sold; the random-suffix one went too, but isn't followed.
	publish("Thu, 5 Nov 2026 22:17:20 GMT", `{"auctions":[
		{"id":2,"item":{"id":2},"buyout":30,"quantity":1,"time_left":"LONG"}]}`)

	if got := count(t, s.DB, `SELECT COALESCE(SUM(units_sold), 0) FROM item_sales WHERE item_id = 2`); got != 1 {
		t.Errorf("%d of item 2 sold, want 1", got)
	}
	if d := testutil.ToFloat64(metrics.GearSnapshots.WithLabelValues(metrics.SalesEstimated)) - estimated; d != 1 {
		t.Errorf("estimated gear snapshots counted %v, want 1", d)
	}
	if d := testutil.ToFloat64(metrics.GearSold) - sold; d != 1 {
		t.Errorf("gear sold counted %v, want 1", d)
	}
	s.Now = func() time.Time { return time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC) }
	res, err := s.RollUp(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if res.GearPartDays != 1 {
		t.Errorf("RollUp = %+v, want 1 day of gear by part", res)
	}
	if got := count(t, s.DB, `SELECT units_sold FROM item_prices_daily
		WHERE item_id = 2 AND bonus_lists = '' AND day = '2026-11-05' AND kind = 'auctions'`); got != 1 {
		t.Errorf("daily units sold of item 2 = %d, want 1", got)
	}
	// Both publications are the New York afternoon: listed in both, priced at the lower median of 10 and 30.
	if got := count(t, s.DB, `SELECT units_sold * 1000 + snapshots * 100 + min_unit_buyout FROM item_prices_parts
		WHERE item_id = 2 AND day = '2026-11-05' AND part = 2`); got != 1000+200+10 {
		t.Errorf("item 2 afternoon (sold, snapshots, cheapest) = %d, want 1 sold, 2 snapshots, 10", got)
	}
}
