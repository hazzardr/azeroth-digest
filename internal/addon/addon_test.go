package addon //nolint:testpackage // sets the served file without a database

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"azeroth-digest/internal/metrics"
)

const (
	brianToken = "brian-token-0123456789abcdef"
	alexToken  = "alex-token-0123456789abcdefg"
)

func TestParseTokens(t *testing.T) {
	clients, err := ParseTokens(" brian=" + brianToken + " , alex=" + alexToken + ",")
	if err != nil {
		t.Fatal(err)
	}
	if len(clients) != 2 || clients[0].Name != "brian" || clients[1].Name != "alex" {
		t.Errorf("clients = %+v", clients)
	}
	if clients, err := ParseTokens(""); err != nil || len(clients) != 0 {
		t.Errorf("empty = %v, %v: want none, which turns downloads off", clients, err)
	}
	for _, bad := range []string{
		"brian",               // no token
		"Brian=" + brianToken, // not lowercase
		"brian=short",         // too short
		"brian=" + brianToken + ",brian=" + alexToken, // name twice
		"brian=" + brianToken + ",alex=" + brianToken, // token twice
	} {
		if _, err := ParseTokens(bad); err == nil {
			t.Errorf("ParseTokens(%q) passed", bad)
		}
	}
}

func testServer(t *testing.T) *Server {
	t.Helper()
	clients, err := ParseTokens("brian=" + brianToken + ",alex=" + alexToken)
	if err != nil {
		t.Fatal(err)
	}
	return &Server{Clients: clients}
}

func (s *Server) set(body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = &build{plain: &file{parts: [][]byte{[]byte(body)}, etag: `"abc"`, built: time.Unix(1763820000, 0)}}
}

func get(t *testing.T, h http.Handler, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, DataPath, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestServeHTTP(t *testing.T) {
	s := testServer(t)
	count := func(client, result string) float64 {
		return testutil.ToFloat64(metrics.AddonDownloads.WithLabelValues(client, result))
	}
	before := map[string]float64{
		"unknown/unauthorized": count("unknown", metrics.AddonUnauthorized),
		"brian/unavailable":    count("brian", metrics.AddonUnavailable),
		"brian/ok":             count("brian", metrics.AddonOK),
		"alex/not_modified":    count("alex", metrics.AddonNotModified),
	}

	if rec := get(t, s); rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") == "" {
		t.Errorf("no token: %d", rec.Code)
	}
	if rec := get(t, s, "Authorization", "Bearer not-a-token-0123456789abc"); rec.Code != http.StatusUnauthorized {
		t.Errorf("unknown token: %d", rec.Code)
	}
	if rec := get(t, s, "Authorization", "Bearer "+brianToken); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("before the first build: %d, want 503", rec.Code)
	}

	s.set("-- Azeroth Digest price history.\nAzerothDigestData = {}\n")
	rec := get(t, s, "Authorization", "Bearer "+brianToken)
	if rec.Code != http.StatusOK || rec.Header().Get("ETag") != `"abc"` ||
		!strings.HasPrefix(rec.Header().Get("Content-Type"), "text/x-lua") ||
		!strings.Contains(rec.Body.String(), "AzerothDigestData") {
		t.Errorf("brian: %d %v %q", rec.Code, rec.Header(), rec.Body.String())
	}
	rec = get(t, s, "Authorization", "Bearer "+alexToken, "If-None-Match", `"abc"`)
	if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Errorf("alex with the current ETag: %d, want 304", rec.Code)
	}

	for key, want := range map[string]float64{
		"unknown/unauthorized": 2, "brian/unavailable": 1, "brian/ok": 1, "alex/not_modified": 1,
	} {
		client, result, _ := strings.Cut(key, "/")
		if got := count(client, result) - before[key]; got != want {
			t.Errorf("%s counted %v, want %v", key, got, want)
		}
	}
	for _, client := range []string{"brian", "alex"} {
		last := time.Unix(int64(testutil.ToFloat64(metrics.AddonLastPull.WithLabelValues(client))), 0)
		if time.Since(last) > time.Minute {
			t.Errorf("%s's last pull = %v, want just now", client, last)
		}
	}
}

func TestSync(t *testing.T) {
	s := testServer(t)
	s.set("-- Azeroth Digest price history.\nAzerothDigestData = { format = 1 }\n")
	srv := httptest.NewServer(s)
	defer srv.Close()

	addons := t.TempDir()
	sy := &Syncer{URL: srv.URL + "/", Token: brianToken, AddOns: addons, Client: srv.Client()}
	if _, err := sy.Sync(t.Context()); err == nil || !strings.Contains(err.Error(), "install the addon") {
		t.Fatalf("without the data addon's folder: %v", err)
	}
	dir := filepath.Join(addons, DataAddon)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := sy.Sync(t.Context())
	if err != nil || !res.Changed {
		t.Fatalf("first sync = %+v, %v", res, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, DataFile)); !strings.Contains(string(got), "format = 1") {
		t.Errorf("Data.lua = %q", got)
	}
	if res, err := sy.Sync(t.Context()); err != nil || res.Changed {
		t.Errorf("second sync = %+v, %v: want unchanged (304)", res, err)
	}
	// Data.lua deleted by hand: the saved ETag mustn't keep it from coming back.
	os.Remove(filepath.Join(dir, DataFile))
	if res, err := sy.Sync(t.Context()); err != nil || !res.Changed {
		t.Errorf("after deleting Data.lua = %+v, %v: want downloaded again", res, err)
	}

	sy.Token = "wrong-token-0123456789abcdef"
	if _, err := sy.Sync(t.Context()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("wrong token: %v", err)
	}

	// Something that isn't a data file (a login page, say) never replaces the good one.
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>sign in</html>"))
	}))
	defer page.Close()
	sy = &Syncer{URL: page.URL, Token: brianToken, AddOns: addons, Client: page.Client()}
	if _, err := sy.Sync(t.Context()); err == nil {
		t.Error("an HTML page was accepted")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, DataFile)); !strings.Contains(string(got), "format = 1") {
		t.Errorf("Data.lua after a bad answer = %q, want the last good one", got)
	}
}
