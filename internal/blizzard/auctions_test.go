package blizzard_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"azeroth-digest/internal/blizzard"
)

// Real Blizzard format: single-digit day, which http.ParseTime rejects.
const lastModified = "Thu, 5 Nov 2026 21:17:20 GMT"

func newTestServer(t *testing.T) *blizzard.Client {
	t.Helper()
	mux := http.NewServeMux()
	serve := func(path, body string) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			if got := r.URL.Query().Get("namespace"); got != "dynamic-forever-us" {
				t.Errorf("%s: namespace = %q, want dynamic-forever-us", path, got)
			}
			w.Header().Set("Last-Modified", lastModified)
			_, _ = w.Write([]byte(body))
		})
	}
	serve("/data/wow/ruleset/index", `{"rulesets":[{"id":1},{"id":15}]}`)
	serve("/data/wow/ruleset/1/auctions/index",
		`{"auctions":[{"id":110,"name":"Alliance Auction House"},{"id":113,"name":"Horde Auction House"}]}`)
	serve("/data/wow/ruleset/1/auctions/113", `{"id":113,"name":"Horde Auction House","auctions":[
		{"id":842504,"item":{"id":4562,"bonus_lists":[12726],"modifiers":[{"type":28,"value":5240}]},
		 "bid":800,"buyout":1000,"quantity":1,"time_left":"LONG"},
		{"id":1,"item":{"id":2390,"context":14},"bid":50,"quantity":1,"time_left":"SHORT"}]}`)
	serve("/data/wow/ruleset/1/auctions/113/commodities",
		`{"auctions":[{"id":1364538,"item":{"id":5342},"quantity":5,"unit_price":388,"time_left":"MEDIUM"}]}`)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return blizzard.NewClientWithHTTP(blizzard.RegionUS, srv.URL, srv.Client())
}

func TestRulesetsAndAuctionHouses(t *testing.T) {
	c := newTestServer(t)

	ids, err := c.Rulesets(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != 1 || ids[1] != 15 {
		t.Errorf("Rulesets = %v, want [1 15]", ids)
	}

	houses, err := c.AuctionHouses(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(houses) != 2 || houses[1].ID != 113 || houses[1].Name != "Horde Auction House" {
		t.Errorf("AuctionHouses = %+v", houses)
	}
}

func TestAuctions(t *testing.T) {
	snap, err := newTestServer(t).Auctions(t.Context(), 1, 113, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, time.November, 5, 21, 17, 20, 0, time.UTC)
	if !snap.LastModified.Equal(want) {
		t.Errorf("LastModified = %v, want %v", snap.LastModified, want)
	}
	if snap.Region != blizzard.RegionUS || snap.RulesetID != 1 || snap.AuctionHouse != 113 {
		t.Errorf("snapshot identity = %s/%d/%d", snap.Region, snap.RulesetID, snap.AuctionHouse)
	}
	if len(snap.Auctions) != 2 {
		t.Fatalf("got %d auctions, want 2", len(snap.Auctions))
	}
	a := snap.Auctions[0]
	if a.Item.ID != 4562 || a.Buyout != 1000 || a.Bid != 800 || a.Item.Modifiers[0].Value != 5240 {
		t.Errorf("auction[0] = %+v", a)
	}
	if snap.Auctions[1].Buyout != 0 {
		t.Errorf("bid-only auction should have zero buyout, got %d", snap.Auctions[1].Buyout)
	}
}

func TestCommodities(t *testing.T) {
	snap, err := newTestServer(t).Commodities(t.Context(), 1, 113, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Commodities) != 1 || snap.Commodities[0].UnitPrice != 388 || snap.Commodities[0].Quantity != 5 {
		t.Errorf("Commodities = %+v", snap.Commodities)
	}
}

func TestNotFoundReturnsStatusError(t *testing.T) {
	_, err := newTestServer(t).Auctions(t.Context(), 1, 999, time.Time{})
	var se *blizzard.StatusError
	if !errors.As(err, &se) || se.StatusCode != http.StatusNotFound {
		t.Errorf("err = %v, want *StatusError with 404", err)
	}
}

func TestParseRegion(t *testing.T) {
	if r, err := blizzard.ParseRegion("eu"); err != nil || r != blizzard.RegionEU {
		t.Errorf("ParseRegion(eu) = %q, %v", r, err)
	}
	if _, err := blizzard.ParseRegion("cn"); err == nil {
		t.Error("ParseRegion(cn) should fail")
	}
}

func TestConditionalRequest(t *testing.T) {
	published := time.Date(2026, 11, 5, 21, 17, 20, 0, time.UTC)
	var gotHeader string
	mux := http.NewServeMux()
	mux.HandleFunc("/data/wow/ruleset/1/auctions/113", func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("If-Modified-Since")
		if since, err := http.ParseTime(gotHeader); err == nil && !published.After(since) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Last-Modified", lastModified)
		_, _ = w.Write([]byte(`{"auctions":[]}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := blizzard.NewClientWithHTTP(blizzard.RegionUS, srv.URL, srv.Client())

	// Unconditional: no header, full response.
	if _, err := c.Auctions(t.Context(), 1, 113, time.Time{}); err != nil {
		t.Fatalf("unconditional: %v", err)
	}
	if gotHeader != "" {
		t.Errorf("unconditional request sent If-Modified-Since %q", gotHeader)
	}

	// Since the publication: 304, header in the standard two-digit-day format, converted to UTC.
	_, err := c.Auctions(t.Context(), 1, 113, published.In(time.FixedZone("EST", -5*3600)))
	if !errors.Is(err, blizzard.ErrNotModified) {
		t.Errorf("err = %v, want ErrNotModified", err)
	}
	if want := "Thu, 05 Nov 2026 21:17:20 GMT"; gotHeader != want {
		t.Errorf("If-Modified-Since = %q, want %q", gotHeader, want)
	}

	// Since an older time: the new publication.
	snap, err := c.Auctions(t.Context(), 1, 113, published.Add(-time.Hour))
	if err != nil {
		t.Fatalf("older since: %v", err)
	}
	if !snap.LastModified.Equal(published) {
		t.Errorf("LastModified = %v, want %v", snap.LastModified, published)
	}
}
