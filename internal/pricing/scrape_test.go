package pricing_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/pricing"
)

// fakeAPI serves an index with two AHs: 113 has listings, 115 is empty. lastModified is read on every
// request, so a test can simulate Blizzard republishing.
func newScraper(t *testing.T, lastModified *string) *pricing.Scraper {
	t.Helper()
	mux := http.NewServeMux()
	serve := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Last-Modified", *lastModified)
			_, _ = w.Write([]byte(body))
		})
	}
	serve("/data/wow/ruleset/1/auctions/index", `{"auctions":[{"id":113,"name":"Horde"},{"id":115,"name":"Horde"}]}`)
	serve("/data/wow/ruleset/1/auctions/113", `{"auctions":[
		{"id":1,"item":{"id":2},"buyout":10,"quantity":1,"time_left":"LONG"},
		{"id":2,"item":{"id":2},"buyout":30,"quantity":1,"time_left":"LONG"}]}`)
	serve("/data/wow/ruleset/1/auctions/113/commodities",
		`{"auctions":[{"id":3,"item":{"id":4},"quantity":5,"unit_price":6,"time_left":"LONG"}]}`)
	serve("/data/wow/ruleset/1/auctions/115", `{"id":115}`)
	serve("/data/wow/ruleset/1/auctions/115/commodities", `{}`)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })

	return &pricing.Scraper{
		Client: blizzard.NewClientWithHTTP(blizzard.RegionUS, srv.URL, srv.Client()),
		DB:     sqlDB,
		Now:    func() time.Time { return time.Date(2026, 11, 5, 21, 20, 0, 0, time.UTC) },
	}
}

func count(t *testing.T, sqlDB *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := sqlDB.QueryRowContext(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestScrapeStoresOncePerPublication(t *testing.T) {
	lm := "Thu, 5 Nov 2026 21:17:20 GMT"
	s := newScraper(t, &lm)

	results, err := s.Scrape(t.Context(), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2 (one per AH in the index)", len(results))
	}
	if r := results[0]; r.AuctionHouse != 113 || r.Stored != 2 || r.Listings != 3 || r.Items != 2 {
		t.Errorf("AH 113 = %+v, want 2 snapshots stored, 3 listings, 2 items", r)
	}
	// The empty AH still gets its snapshots, as a record that it was empty.
	if r := results[1]; r.AuctionHouse != 115 || r.Stored != 2 || r.Listings != 0 {
		t.Errorf("AH 115 = %+v, want 2 empty snapshots stored", r)
	}
	if n := count(t, s.DB, "SELECT COUNT(*) FROM snapshots"); n != 4 {
		t.Errorf("snapshots = %d, want 4", n)
	}
	if n := count(t, s.DB, "SELECT COUNT(*) FROM item_prices"); n != 2 {
		t.Errorf("item_prices = %d, want 2", n)
	}

	// Same Last-Modified: nothing new.
	results, err = s.Scrape(t.Context(), 1, []int{113})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Stored != 0 {
		t.Errorf("second scrape stored %d snapshots, want 0", results[0].Stored)
	}
	if n := count(t, s.DB, "SELECT COUNT(*) FROM snapshots"); n != 4 {
		t.Errorf("snapshots after re-scrape = %d, want still 4", n)
	}

	// Blizzard republished: a new pair of snapshots.
	lm = "Thu, 5 Nov 2026 22:17:20 GMT"
	results, err = s.Scrape(t.Context(), 1, []int{113})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Stored != 2 {
		t.Errorf("refreshed scrape stored %d snapshots, want 2", results[0].Stored)
	}
}

func TestLatestItemPrices(t *testing.T) {
	lm := "Thu, 5 Nov 2026 21:17:20 GMT"
	s := newScraper(t, &lm)
	if _, err := s.Scrape(t.Context(), 1, []int{113}); err != nil {
		t.Fatal(err)
	}
	lm = "Thu, 5 Nov 2026 22:17:20 GMT"
	if _, err := s.Scrape(t.Context(), 1, []int{113}); err != nil {
		t.Fatal(err)
	}

	rows, err := db.New(s.DB).LatestItemPrices(t.Context(), db.LatestItemPricesParams{ItemID: 2, Region: "us"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1 (newest auctions snapshot of AH 113 only): %+v", len(rows), rows)
	}
	r := rows[0]
	if want := time.Date(2026, 11, 5, 22, 17, 20, 0, time.UTC); !r.LastModified.Equal(want) {
		t.Errorf("LastModified = %v, want %v", r.LastModified, want)
	}
	if r.AuctionHouseID != 113 || r.Kind != "auctions" || r.MinUnitBuyout.Int64 != 10 ||
		r.MedianUnitBuyout.Int64 != 10 || r.Quantity != 2 || r.Auctions != 2 {
		t.Errorf("row = %+v", r)
	}
}
