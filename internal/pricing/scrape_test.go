package pricing_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/pricing"
)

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
	serve("/data/wow/ruleset/1/auctions/113",
		`{"auctions":[{"id":1,"item":{"id":2},"buyout":10,"quantity":1,"time_left":"LONG"}]}`)
	serve("/data/wow/ruleset/1/auctions/113/commodities",
		`{"auctions":[{"id":3,"item":{"id":4},"quantity":5,"unit_price":6,"time_left":"LONG"}]}`)
	serve("/data/wow/ruleset/1/auctions/115", `{"id":115}`)
	serve("/data/wow/ruleset/1/auctions/115/commodities", `{}`)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &pricing.Scraper{
		Client: blizzard.NewClientWithHTTP(blizzard.RegionUS, srv.URL, srv.Client()),
		OutDir: t.TempDir(),
	}
}

func TestScrapeWritesOncePerLastModified(t *testing.T) {
	lm := "Thu, 5 Nov 2026 21:17:20 GMT"
	s := newScraper(t, &lm)

	results, err := s.Scrape(t.Context(), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want 2 (one per AH in the index)", len(results))
	}
	if !results[1].Empty || len(results[1].Files) != 0 {
		t.Errorf("AH 115 should be empty with no files, got %+v", results[1])
	}
	want := []string{
		filepath.Join(s.OutDir, "us", "ruleset-1", "ah-113", "20261105T211720Z-auctions.json"),
		filepath.Join(s.OutDir, "us", "ruleset-1", "ah-113", "20261105T211720Z-commodities.json"),
	}
	if len(results[0].Files) != 2 || results[0].Files[0] != want[0] || results[0].Files[1] != want[1] {
		t.Fatalf("files = %v, want %v", results[0].Files, want)
	}
	for _, f := range want {
		if info, err := os.Stat(f); err != nil || info.Size() == 0 {
			t.Errorf("%s not written: %v", f, err)
		}
	}

	// Same Last-Modified: nothing new.
	results, err = s.Scrape(t.Context(), 1, []int{113})
	if err != nil {
		t.Fatal(err)
	}
	if !results[0].Skipped || len(results[0].Files) != 0 {
		t.Errorf("second scrape should skip, got %+v", results[0])
	}

	// API refreshed: new snapshot.
	lm = "Thu, 5 Nov 2026 22:17:20 GMT"
	results, err = s.Scrape(t.Context(), 1, []int{113})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Skipped || len(results[0].Files) != 2 {
		t.Errorf("refreshed scrape should write 2 files, got %+v", results[0])
	}
}
