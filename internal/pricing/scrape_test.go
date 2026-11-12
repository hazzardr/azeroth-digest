package pricing_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/pricing"
)

// fakeAPI serves an index with two AHs: 113 has listings (item 2 in two variants, plus a commodity), 115 is
// empty. Like Blizzard, it answers If-Modified-Since with 304 when nothing has been published since.
type fakeAPI struct {
	lastModified string // read on every request, so a test can simulate a republish
	// commodities and auctions, when set, replace AH 113's commodity and auction listings, so a test can change
	// them between publications.
	commodities, auctions atomic.Pointer[string]
	full, notMod          atomic.Int32
}

func newScraper(t *testing.T, api *fakeAPI) *pricing.Scraper {
	t.Helper()
	mux := http.NewServeMux()
	serve := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if c := api.commodities.Load(); c != nil && path == "/data/wow/ruleset/1/auctions/113/commodities" {
				body = *c
			}
			if a := api.auctions.Load(); a != nil && path == "/data/wow/ruleset/1/auctions/113" {
				body = *a
			}
			published, err := time.Parse("Mon, 2 Jan 2006 15:04:05 GMT", api.lastModified)
			if err != nil {
				t.Errorf("bad fixture Last-Modified %q: %v", api.lastModified, err)
			}
			if since, err := http.ParseTime(r.Header.Get("If-Modified-Since")); err == nil && !published.After(since) {
				api.notMod.Add(1)
				w.WriteHeader(http.StatusNotModified)
				return
			}
			api.full.Add(1)
			w.Header().Set("Last-Modified", api.lastModified)
			_, _ = w.Write([]byte(body))
		})
	}
	serve("/data/wow/ruleset/1/auctions/index", `{"auctions":[{"id":113,"name":"Horde"},{"id":115,"name":"Horde"}]}`)
	serve("/data/wow/ruleset/1/auctions/113", `{"auctions":[
		{"id":1,"item":{"id":2},"buyout":10,"quantity":1,"time_left":"LONG"},
		{"id":2,"item":{"id":2},"buyout":30,"quantity":1,"time_left":"LONG"},
		{"id":3,"item":{"id":2,"bonus_lists":[12718]},"buyout":500,"quantity":1,"time_left":"LONG"}]}`)
	serve("/data/wow/ruleset/1/auctions/113/commodities",
		`{"auctions":[{"id":4,"item":{"id":4},"quantity":5,"unit_price":6,"time_left":"LONG"}]}`)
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

func TestScrapeStoresEachPublicationOnce(t *testing.T) {
	api := &fakeAPI{lastModified: "Thu, 5 Nov 2026 21:17:20 GMT"}
	s := newScraper(t, api)

	results, err := s.Scrape(t.Context(), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2 (one per AH in the index)", len(results))
	}
	if r := results[0]; r.AuctionHouse != 113 || r.Stored != 2 || r.NotModified != 0 || r.Listings != 4 || r.Items != 2 {
		t.Errorf("AH 113 = %+v, want 2 stored, 4 listings, 2 distinct items", r)
	}
	// The empty AH still gets its snapshots, as a record that it was empty.
	if r := results[1]; r.AuctionHouse != 115 || r.Stored != 2 || r.Listings != 0 {
		t.Errorf("AH 115 = %+v, want 2 empty snapshots stored", r)
	}
	if n := count(t, s.DB, "SELECT COUNT(*) FROM snapshots"); n != 4 {
		t.Errorf("snapshots = %d, want 4", n)
	}
	// Item 2 plain, item 2 with bonus 12718, commodity 4.
	if n := count(t, s.DB, "SELECT COUNT(*) FROM item_prices"); n != 3 {
		t.Errorf("item_prices = %d, want 3", n)
	}
	fullBefore := api.full.Load()

	// Nothing republished: every AH request is conditional and gets a 304, nothing is downloaded or stored.
	results, err = s.Scrape(t.Context(), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if r.Stored != 0 || r.NotModified != 2 || r.Listings != 0 {
			t.Errorf("unchanged AH %d = %+v, want 0 stored, 2 not modified", r.AuctionHouse, r)
		}
	}
	if got := api.notMod.Load(); got != 4 {
		t.Errorf("server sent %d 304s, want 4 (2 AHs x 2 kinds)", got)
	}
	if got := api.full.Load() - fullBefore; got != 1 {
		t.Errorf("server sent %d full responses on the re-scrape, want 1 (the unconditional AH index)", got)
	}
	if n := count(t, s.DB, "SELECT COUNT(*) FROM snapshots"); n != 4 {
		t.Errorf("snapshots after re-scrape = %d, want still 4", n)
	}

	// Blizzard republished: a new pair of snapshots.
	api.lastModified = "Thu, 5 Nov 2026 22:17:20 GMT"
	results, err = s.Scrape(t.Context(), 1, []int{113})
	if err != nil {
		t.Fatal(err)
	}
	if r := results[0]; r.Stored != 2 || r.NotModified != 0 {
		t.Errorf("republished AH 113 = %+v, want 2 stored", r)
	}
}

func TestLatestItemPrices(t *testing.T) {
	api := &fakeAPI{lastModified: "Thu, 5 Nov 2026 21:17:20 GMT"}
	s := newScraper(t, api)
	if _, err := s.Scrape(t.Context(), 1, []int{113}); err != nil {
		t.Fatal(err)
	}
	api.lastModified = "Thu, 5 Nov 2026 22:17:20 GMT"
	if _, err := s.Scrape(t.Context(), 1, []int{113}); err != nil {
		t.Fatal(err)
	}

	rows, err := db.New(s.DB).LatestItemPrices(t.Context(), db.LatestItemPricesParams{ItemID: 2, Region: "us"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2 (both variants, newest snapshot only): %+v", len(rows), rows)
	}
	newest := time.Date(2026, 11, 5, 22, 17, 20, 0, time.UTC)
	for _, r := range rows {
		if !r.LastModified.Equal(newest) || r.AuctionHouseID != 113 || r.Kind != "auctions" {
			t.Errorf("row %+v: want AH 113 auctions at %v", r, newest)
		}
	}
	plain, suffixed := rows[0], rows[1] // ordered by bonus_lists: "" first
	if plain.BonusLists != "" || plain.MinUnitBuyout.Int64 != 10 || plain.MedianUnitBuyout.Int64 != 10 ||
		plain.Quantity != 2 || plain.Auctions != 2 {
		t.Errorf("plain variant = %+v", plain)
	}
	if suffixed.BonusLists != "12718" || suffixed.MinUnitBuyout.Int64 != 500 || suffixed.Quantity != 1 {
		t.Errorf("suffixed variant = %+v", suffixed)
	}
}
