package addon //nolint:testpackage // reads the served file's build

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/link"
	"azeroth-digest/internal/trends"
)

func tokenDB(t *testing.T) *sql.DB {
	t.Helper()
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	for _, stmt := range []string{
		`INSERT INTO linked_accounts VALUES (1001, 'us', 42, '2026-11-06 12:00:00+00:00')`,
		`INSERT INTO characters (region, character_id, discord_user_id, slug, name, level, class_name, race_name,
			faction, ruleset_id, updated_at) VALUES ('us', 7, 1001, 'shuggie-nite', 'Shuggie', 16, 'Mage', 'Orc',
			'Horde', 1, '2026-11-06 12:00:00+00:00')`,
		`INSERT INTO character_professions VALUES ('us', 7, 197, 'Tailoring', 0, 44, 75)`,
		`INSERT INTO digest_professions VALUES (1001, 'us', 7, 197)`,
	} {
		if _, err := sqlDB.ExecContext(t.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}
	return sqlDB
}

func TestClientName(t *testing.T) {
	for in, want := range map[string]string{
		"brian": "brian", "Brian.Hazz": "brian_hazz", "": "user", "a_b-c9": "a_b-c9",
		strings.Repeat("x", 40): strings.Repeat("x", 32),
	} {
		if got := ClientName(in); got != want {
			t.Errorf("ClientName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTokens(t *testing.T) {
	sqlDB := tokenDB(t)
	ctx, now := t.Context(), time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	if _, err := Issue(ctx, sqlDB, 2002, "nobody", now); !errors.Is(err, ErrNotLinked) {
		t.Errorf("unlinked user: %v, want ErrNotLinked", err)
	}
	first, err := Issue(ctx, sqlDB, 1001, "Brian.H", now)
	if err != nil || !strings.HasPrefix(first, TokenPrefix) || len(first) < 40 {
		t.Fatalf("Issue = %q, %v", first, err)
	}
	// Only the hash is kept.
	var stored []byte
	if err := sqlDB.QueryRowContext(ctx, `SELECT token_hash FROM addon_tokens`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stored), first[len(TokenPrefix):]) || len(stored) != 32 {
		t.Errorf("stored %d bytes; want the 32-byte hash, not the token", len(stored))
	}
	info, ok, err := Token(ctx, sqlDB, 1001)
	if err != nil || !ok || info.Name != "brian_h" || !info.Created.Equal(now) || !info.LastUsed.IsZero() {
		t.Errorf("Token = %+v, %v, %v", info, ok, err)
	}
	// A new one replaces it: the old one stops working.
	second, err := Issue(ctx, sqlDB, 1001, "brian", now.Add(time.Hour))
	if err != nil || second == first {
		t.Fatalf("second Issue = %q, %v", second, err)
	}
	if _, _, ok, _ := issued(ctx, sqlDB, first, now); ok {
		t.Error("the replaced token still works")
	}
	id, name, ok, err := issued(ctx, sqlDB, second, now.Add(2*time.Hour))
	if err != nil || !ok || id != 1001 || name != "brian" {
		t.Errorf("issued = %d, %q, %v, %v", id, name, ok, err)
	}
	if info, _, _ := Token(ctx, sqlDB, 1001); !info.LastUsed.Equal(now.Add(2 * time.Hour)) {
		t.Errorf("last used = %v, want the download's time", info.LastUsed)
	}
	if names, err := TokenNames(ctx, sqlDB); err != nil || len(names) != 1 || names[0] != "brian" {
		t.Errorf("TokenNames = %v, %v", names, err)
	}
	if _, _, ok, _ := issued(ctx, sqlDB, "azdg_nope", now); ok {
		t.Error("an unknown token works")
	}
	// Unlinking takes the token with it.
	if _, err := sqlDB.ExecContext(ctx, `DELETE FROM linked_accounts WHERE discord_user_id = 1001`); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, _ := issued(ctx, sqlDB, second, now); ok {
		t.Error("the token outlived the account")
	}
	if gone, err := Revoke(ctx, sqlDB, 1001); err != nil || gone {
		t.Errorf("Revoke after unlinking = %v, %v: want nothing to revoke", gone, err)
	}
}

func TestServeDigest(t *testing.T) {
	sqlDB := tokenDB(t)
	linker := &link.Linker{DB: sqlDB}
	s := &Server{
		Analyzer: &trends.Analyzer{DB: sqlDB, Region: "us"}, DB: sqlDB, Characters: linker.Characters,
		Clients: testServer(t).Clients,
	}
	if err := s.Build(t.Context(), time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	token, err := Issue(t.Context(), sqlDB, 1001, "brian", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rec := get(t, s, "Authorization", "Bearer "+token)
	body := rec.Body.String()
	// No prices yet: the digest says so, and names Shuggie's Tailoring.
	for _, want := range []string{
		"AzerothDigestData = {", "  digest = {\n", `    state = "nohistory",`, `market = "PvP Horde"`,
		`{ name = "Shuggie", professions = { "Tailoring" } },`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("brian's file lacks %q:\n%s", want, body)
		}
	}
	if !strings.HasSuffix(body, "  },\n}\n") {
		t.Errorf("the digest isn't inside AzerothDigestData:\n%s", body)
	}
	// The digest is spliced into the plain file: the same bytes as exporting them together.
	built := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	markets, err := s.Analyzer.Export(t.Context(), built)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := Digest(t.Context(), s.Analyzer, s.Characters, 1001, built)
	if err != nil {
		t.Fatal(err)
	}
	groups, err := s.Analyzer.StarterGroups(t.Context(), markets)
	if err != nil {
		t.Fatal(err)
	}
	extra := append(trends.GroupsLua(groups), digest...)
	if want := string(trends.ExportLuaWith("us", built, markets, extra)); body != want {
		t.Errorf("brian's file:\n%s\nwant:\n%s", body, want)
	}
	etag := rec.Header().Get("ETag")
	if rec := get(t, s, "Authorization", "Bearer "+token, "If-None-Match", etag); rec.Code != http.StatusNotModified {
		t.Errorf("same build again: %d, want 304", rec.Code)
	}
	// An AZDG_ADDON_TOKENS name belongs to no one: no digest.
	if rec := get(t, s, "Authorization", "Bearer "+brianToken); strings.Contains(rec.Body.String(), "digest = {") ||
		rec.Header().Get("ETag") == etag {
		t.Errorf("env token's file: %s", rec.Body.String())
	}
}

// A digest that can't be worked out is served as failed, and the next download tries again.
func TestServeDigestFailed(t *testing.T) {
	sqlDB := tokenDB(t)
	linker := &link.Linker{DB: sqlDB}
	fail := true
	s := &Server{
		Analyzer: &trends.Analyzer{DB: sqlDB, Region: "us"}, DB: sqlDB,
		Characters: func(ctx context.Context, id int64) ([]link.Character, error) {
			if fail {
				return nil, errors.New("database is locked")
			}
			return linker.Characters(ctx, id)
		},
	}
	if err := s.Build(t.Context(), time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	token, err := Issue(t.Context(), sqlDB, 1001, "brian", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rec := get(t, s, "Authorization", "Bearer "+token)
	if body := rec.Body.String(); rec.Code != http.StatusOK ||
		!strings.HasSuffix(body, "  digest = {\n    state = \"failed\",\n  },\n}\n") {
		t.Errorf("failed digest: %d\n%s", rec.Code, body)
	}
	fail = false
	if body := get(t, s, "Authorization", "Bearer "+token).Body.String(); !strings.Contains(body, `state = "nohistory"`) {
		t.Errorf("the next download didn't try again:\n%s", body)
	}
}

func TestDigestLua(t *testing.T) {
	chars := []link.Character{
		{Name: "Shuggie", Professions: []link.Profession{
			{Name: "Tailoring", Selected: true}, {Name: "Fishing"},
		}},
		{Name: "Alt", Surname: "the \"Quoted\"", Professions: []link.Profession{{Name: "Skinning", Selected: true}}},
	}
	var craft trends.Craft
	craft.Recipe, craft.Profession = "Barbaric Linen Vest", "Tailoring"
	craft.ItemID, craft.Item = 2578, "Barbaric Linen Vest"
	craft.Makes, craft.Sell, craft.Cost = 1, 400, 310
	craft.Profit[trends.Now], craft.ProfitOK[trends.Now] = 90, true
	craft.Profit[trends.Week], craft.ProfitOK[trends.Week] = 70, true
	craft.SoldPerDay, craft.SoldOK = 35, true
	craft.Made = []string{"Bolt of Linen Cloth"}
	var mat trends.Material
	mat.ItemID, mat.Item, mat.Profession = 2318, "Light Leather", "Skinning"
	mat.Series[trends.Now] = trends.Stat{Price: 30, Supply: 40, OK: true}
	mat.Series[trends.Month] = trends.Stat{Price: 25, Supply: 50, OK: true}
	r := trends.Report{
		Market: trends.Markets[0], Followed: true, History: true, Crafting: true, Gathering: true,
		Crafts: []trends.Craft{craft}, Materials: []trends.Material{mat},
		Tip: &trends.Tip{ItemID: 2318, Item: "Light Leather", Part: 3, Change: -0.4},
	}
	got := string(DigestLua(chars, r))
	for _, want := range []string{
		"  digest = {\n", `    state = "ok",`,
		`{ name = "Shuggie", professions = { "Tailoring" } },`,
		`{ name = "Alt the \"Quoted\"", professions = { "Skinning" } },`,
		"crafting = true,", "pending = false,",
		`{ item = 2578, name = "Barbaric Linen Vest", recipe = "Barbaric Linen Vest", profession = "Tailoring", ` +
			`makes = 1, profit = 90, sell = 400, cost = 310, perDay = 315, sold = 35, ` +
			`made = { "Bolt of Linen Cloth" }, vsWeek = 20 },`,
		"    learnable = {\n    },\n",
		`{ item = 2318, name = "Light Leather", profession = "Skinning", price = 30, listed = 40, vsMonth = 0.2, ` +
			`supplyVs = -0.2, supplyWindow = "30 days" },`,
		`tip = { item = 2318, name = "Light Leather", part = 3, tomorrow = false, change = -0.4 },`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("digest lacks %q:\n%s", want, got)
		}
	}
	if !strings.HasSuffix(got, "  },\n") {
		t.Errorf("digest doesn't end its table:\n%s", got)
	}
	// Not linked, or no professions: just the state.
	if got := string(DigestLua(nil, trends.Report{})); !strings.Contains(got, `state = "unlinked"`) ||
		strings.Contains(got, "crafts") {
		t.Errorf("unlinked digest:\n%s", got)
	}
	unfollowed := string(DigestLua(chars, trends.Report{Unfollowed: []string{"Normal Alliance"}}))
	if !strings.Contains(unfollowed, `state = "unfollowed"`) || !strings.Contains(unfollowed, `{ "Normal Alliance" }`) {
		t.Errorf("unfollowed digest:\n%s", unfollowed)
	}
}

func TestLuaString(t *testing.T) {
	for in, want := range map[string]string{
		`plain`: `"plain"`, `a "b" \c`: `"a \"b\" \\c"`, "line\nbreak": `"line\010break"`,
		"Café": `"Café"`, "bad\xffbyte": `"bad\255byte"`,
	} {
		if got := luaString(in); got != want {
			t.Errorf("luaString(%q) = %s, want %s", in, got, want)
		}
	}
}
