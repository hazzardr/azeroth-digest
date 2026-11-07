package link_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"azeroth-digest/internal/blizzard"
	"azeroth-digest/internal/db"
	"azeroth-digest/internal/link"
)

// fakeBattlenet is the OAuth token endpoint plus the profile API. Like Blizzard, the account profile answers 404
// for an account with no Forever characters, and needs the user token.
type fakeBattlenet struct {
	mu      sync.Mutex
	profile string // account profile body; "" means 404
	codes   []string
	// tailoringSkill is Shuggie's Tailoring skill, so a test can level it between refreshes; 0 means 40.
	tailoringSkill int
	// professionsDown makes Shuggie's professions come back empty, like a profile the API stopped publishing.
	professionsDown bool
	// davinaPublished makes Davina's profile appear (a portrait and Cooking), as if she'd levelled in game.
	davinaPublished bool
}

const userToken = "user-token-123"

func (f *fakeBattlenet) handler(t *testing.T) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		if id, secret, ok := r.BasicAuth(); !ok || id != "client-id" || secret != "client-secret" {
			t.Errorf("token request: client auth %q/%q, want the app's credentials", id, secret)
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		f.mu.Lock()
		f.codes = append(f.codes, r.PostForm.Get("code"))
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"` + userToken + `","token_type":"bearer","expires_in":86399}`))
	})
	mux.HandleFunc("GET /profile/user/wow", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+userToken {
			t.Errorf("account profile: Authorization %q, want the user token", got)
		}
		f.mu.Lock()
		body := f.profile
		f.mu.Unlock()
		if body == "" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	})
	const shuggieMedia = "GET /profile/wow/character/shuggie-nite/character-media"
	mux.HandleFunc(shuggieMedia, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"assets":[{"key":"avatar","value":"https://render.example/shuggie-avatar.jpg"},
			{"key":"main-raw","value":"https://render.example/shuggie-main.png"}]}`))
	})
	davina := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			published := f.davinaPublished
			f.mu.Unlock()
			if !published {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(body))
		}
	}
	mux.HandleFunc("GET /profile/wow/character/shuggie-nite", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"name":"Shuggie","ruleset":{"name":"PvP","id":1}}`))
	})
	mux.HandleFunc("GET /profile/wow/character/davina-asaria", davina(
		`{"name":"Davina","ruleset":{"name":"Normal","id":2}}`))
	mux.HandleFunc("GET /profile/wow/character/davina-asaria/professions", davina(`{"secondaries":[
		{"profession":{"name":"Cooking","id":185},"tiers":[{"skill_points":5,"max_skill_points":75}]}]}`))
	mux.HandleFunc("GET /profile/wow/character/davina-asaria/character-media", davina(
		`{"assets":[{"key":"avatar","value":"https://render.example/davina-avatar.jpg"}]}`))
	// Until then Davina has no render (404), so she falls back to the Priest icon.
	mux.HandleFunc("GET /data/wow/media/playable-class/5", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"assets":[{"key":"icon","value":"https://render.example/priest.jpg"}]}`))
	})
	mux.HandleFunc("GET /profile/wow/character/shuggie-nite/professions", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		skill, down := f.tailoringSkill, f.professionsDown
		f.mu.Unlock()
		if down {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		if skill == 0 {
			skill = 40
		}
		_, _ = w.Write([]byte(`{
			"primaries":[{"profession":{"name":"Tailoring","id":197},"tiers":[{"skill_points":` + strconv.Itoa(skill) +
			`,"max_skill_points":75,
				"tier":{"name":"Tailoring","id":2948},
				"known_recipes":[{"name":"Brown Linen Vest","id":2386},{"name":"Linen Cloak","id":2387}]}]}],
			"secondaries":[{"profession":{"name":"Cooking","id":185},"tiers":[{"skill_points":1,"max_skill_points":75,
				"tier":{"name":"Cooking","id":2939},"known_recipes":[{"name":"Charred Wolf Meat","id":1535}]}]}]}`))
	})
	// davina-asaria's professions aren't published: 404, so she links with none.
	return mux
}

const profileURL = "https://us.api.blizzard.com/profile/wow/character/"

// profileWith builds an account profile body listing the given character slugs.
func profileWith(accountID string, slugs ...string) string {
	chars := map[string]string{
		"shuggie-nite": `{"character":{"href":"` + profileURL + `shuggie-nite?namespace=profile-forever-us"},
			"name":"Shuggie","surname":"Nite","id":5341202,"level":15,
			"playable_class":{"name":"Mage","id":8},"playable_race":{"name":"Orc","id":2},
			"faction":{"type":"HORDE","name":"Horde"}}`,
		"davina-asaria": `{"character":{"href":"` + profileURL + `davina-asaria?namespace=profile-forever-us"},
			"name":"Davina","surname":"Asaria","id":716333,"level":1,
			"playable_class":{"name":"Priest","id":5},"playable_race":{"name":"Troll","id":8},
			"faction":{"type":"HORDE","name":"Horde"}}`,
	}
	var list []string
	for _, s := range slugs {
		list = append(list, chars[s])
	}
	return `{"id":` + accountID + `,"wow_accounts":[{"id":1,"characters":[` + strings.Join(list, ",") + `]}]}`
}

type harness struct {
	linker *link.Linker
	bnet   *fakeBattlenet
	now    time.Time
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{
		bnet: &fakeBattlenet{profile: profileWith("42", "shuggie-nite", "davina-asaria")},
		now:  time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC),
	}
	srv := httptest.NewServer(h.bnet.handler(t))
	t.Cleanup(srv.Close)

	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })

	oauth := blizzard.OAuthConfig("client-id", "client-secret", "https://azdg.example/auth/battlenet/callback")
	oauth.Endpoint.TokenURL = srv.URL + "/token"
	h.linker = &link.Linker{
		DB:         sqlDB,
		OAuth:      oauth,
		Region:     blizzard.RegionUS,
		App:        blizzard.NewClientWithHTTP(blizzard.RegionUS, srv.URL, srv.Client()),
		APIBaseURL: srv.URL,
		HTTP:       srv.Client(),
		Now:        func() time.Time { return h.now },
	}
	return h
}

// start runs /link for a Discord user and returns the state from the login URL.
func (h *harness) start(t *testing.T, discordUserID int64) string {
	t.Helper()
	authURL, err := h.linker.Start(t.Context(), discordUserID)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("state")
}

func (h *harness) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := h.linker.DB.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStartBuildsLoginURL(t *testing.T) {
	h := newHarness(t)
	authURL, err := h.linker.Start(t.Context(), 1001)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Host != "oauth.battle.net" || u.Path != "/authorize" {
		t.Errorf("login URL %s, want oauth.battle.net/authorize", authURL)
	}
	if q.Get("client_id") != "client-id" || q.Get("scope") != "wow.profile" || q.Get("response_type") != "code" ||
		q.Get("redirect_uri") != "https://azdg.example/auth/battlenet/callback" {
		t.Errorf("login URL query %v", q)
	}
	if len(q.Get("state")) < 40 {
		t.Errorf("state %q is too short to be unguessable", q.Get("state"))
	}
	// Only a hash of the state is stored.
	var stored []byte
	if err := h.linker.DB.QueryRowContext(t.Context(), "SELECT state_hash FROM link_states").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stored), q.Get("state")) {
		t.Error("link_states holds the raw state")
	}
}

func TestCompleteStoresCharactersAndProfessions(t *testing.T) {
	h := newHarness(t)
	state := h.start(t, 1001)

	linked, err := h.linker.Complete(t.Context(), state, "code-1")
	if err != nil {
		t.Fatal(err)
	}
	if linked.DiscordUserID != 1001 || len(linked.Characters) != 2 {
		t.Fatalf("Complete = %+v, want 2 characters for Discord user 1001", linked)
	}
	if h.bnet.codes[0] != "code-1" {
		t.Errorf("token endpoint got code %q", h.bnet.codes[0])
	}

	chars, err := h.linker.Characters(t.Context(), 1001)
	if err != nil {
		t.Fatal(err)
	}
	if len(chars) != 2 {
		t.Fatalf("Characters = %+v", chars)
	}
	shuggie, davina := chars[0], chars[1] // highest level first
	if shuggie.Name != "Shuggie" || shuggie.Surname != "Nite" || shuggie.Level != 15 || shuggie.Class != "Mage" ||
		shuggie.Faction != "Horde" {
		t.Errorf("Shuggie = %+v", shuggie)
	}
	want := []link.Profession{
		{ID: 197, Name: "Tailoring", Skill: 40, MaxSkill: 75},
		{ID: 185, Name: "Cooking", Skill: 1, MaxSkill: 75, Secondary: true},
	}
	if len(shuggie.Professions) != 2 || shuggie.Professions[0] != want[0] || shuggie.Professions[1] != want[1] {
		t.Errorf("Shuggie's professions = %+v, want %+v", shuggie.Professions, want)
	}
	if davina.Name != "Davina" || len(davina.Professions) != 0 {
		t.Errorf("Davina (professions not published) = %+v, want linked with none", davina)
	}
	if shuggie.ImageURL != "https://render.example/shuggie-avatar.jpg" {
		t.Errorf("Shuggie's image = %q, want the avatar render", shuggie.ImageURL)
	}
	if shuggie.Ruleset != 1 || davina.Ruleset != 0 {
		t.Errorf("rulesets = %d, %d; want 1 (PvP) and 0 (Davina's profile isn't published)",
			shuggie.Ruleset, davina.Ruleset)
	}
	if davina.ImageURL != "https://render.example/priest.jpg" {
		t.Errorf("Davina's image = %q, want the Priest icon (no render)", davina.ImageURL)
	}
	if n := h.count(t, "character_recipes"); n != 3 {
		t.Errorf("character_recipes = %d, want 3", n)
	}
	if n := h.count(t, "link_states"); n != 0 {
		t.Errorf("link_states = %d after the callback, want 0", n)
	}
}

func TestCompleteRejectsBadStates(t *testing.T) {
	h := newHarness(t)

	if _, err := h.linker.Complete(t.Context(), "never-issued", "code"); !errors.Is(err, link.ErrUnknownState) {
		t.Errorf("unknown state: %v, want ErrUnknownState", err)
	}

	state := h.start(t, 1001)
	if _, err := h.linker.Complete(t.Context(), state, "code-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.linker.Complete(t.Context(), state, "code-2"); !errors.Is(err, link.ErrUnknownState) {
		t.Errorf("reused state: %v, want ErrUnknownState", err)
	}

	state = h.start(t, 1001)
	h.now = h.now.Add(link.StateTTL)
	if _, err := h.linker.Complete(t.Context(), state, "code-3"); !errors.Is(err, link.ErrExpiredState) {
		t.Errorf("expired state: %v, want ErrExpiredState", err)
	}
	// A rejected state never reaches Battle.net.
	if len(h.bnet.codes) != 1 {
		t.Errorf("token endpoint called %d times, want 1 (only the valid callback)", len(h.bnet.codes))
	}
}

func TestRelinkReplacesCharacters(t *testing.T) {
	h := newHarness(t)
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-1"); err != nil {
		t.Fatal(err)
	}
	h.bnet.profile = profileWith("42", "shuggie-nite") // Davina was deleted in game
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-2"); err != nil {
		t.Fatal(err)
	}
	chars, err := h.linker.Characters(t.Context(), 1001)
	if err != nil {
		t.Fatal(err)
	}
	if len(chars) != 1 || chars[0].Name != "Shuggie" {
		t.Errorf("after re-link: %+v, want only Shuggie", chars)
	}
}

// Logging in to the same Battle.net account from a second Discord user moves the account: they proved they own it.
func TestLinkingFromAnotherDiscordUserMovesTheAccount(t *testing.T) {
	h := newHarness(t)
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.linker.Complete(t.Context(), h.start(t, 2002), "code-2"); err != nil {
		t.Fatal(err)
	}
	first, err := h.linker.Characters(t.Context(), 1001)
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.linker.Characters(t.Context(), 2002)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 0 || len(second) != 2 {
		t.Errorf("first user has %d characters, second %d; want 0 and 2", len(first), len(second))
	}
	if n := h.count(t, "linked_accounts"); n != 1 {
		t.Errorf("linked_accounts = %d, want 1", n)
	}
}

func TestNoForeverCharactersStoresNothing(t *testing.T) {
	h := newHarness(t)
	h.bnet.profile = "" // 404
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-1"); !errors.Is(err, link.ErrNoCharacters) {
		t.Errorf("Complete = %v, want ErrNoCharacters", err)
	}
	if n := h.count(t, "linked_accounts"); n != 0 {
		t.Errorf("linked_accounts = %d, want 0", n)
	}
}

func TestUnlinkDeletesEverything(t *testing.T) {
	h := newHarness(t)
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-1"); err != nil {
		t.Fatal(err)
	}
	ok, err := h.linker.Unlink(t.Context(), 1001)
	if err != nil || !ok {
		t.Fatalf("Unlink = %v, %v; want true", ok, err)
	}
	for _, table := range []string{"linked_accounts", "characters", "character_professions", "character_recipes"} {
		if n := h.count(t, table); n != 0 {
			t.Errorf("%s = %d after unlink, want 0", table, n)
		}
	}
	if ok, err := h.linker.Unlink(t.Context(), 1001); err != nil || ok {
		t.Errorf("second Unlink = %v, %v; want false", ok, err)
	}
}

func (h *harness) characters(t *testing.T, discordUserID int64) []link.Character {
	t.Helper()
	chars, err := h.linker.Characters(t.Context(), discordUserID)
	if err != nil {
		t.Fatal(err)
	}
	return chars
}

// selected lists "Character: Profession" for every chosen profession.
func selected(chars []link.Character) []string {
	var out []string
	for _, c := range chars {
		for _, p := range c.Professions {
			if p.Selected {
				out = append(out, c.Name+": "+p.Name)
			}
		}
	}
	return out
}

const (
	shuggieID = 5341202
	davinaID  = 716333
	tailoring = 197
	cooking   = 185
)

func TestSaveChoicesSurvivesRelink(t *testing.T) {
	h := newHarness(t)
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.linker.SaveChoices(t.Context(), 1001, map[int64][]int{shuggieID: {tailoring}}); err != nil {
		t.Fatal(err)
	}
	if got := selected(h.characters(t, 1001)); len(got) != 1 || got[0] != "Shuggie: Tailoring" {
		t.Fatalf("selected = %v, want Shuggie: Tailoring", got)
	}

	// Saving a character again replaces its choices; an empty list clears them.
	if err := h.linker.SaveChoices(t.Context(), 1001, map[int64][]int{shuggieID: {tailoring, cooking}}); err != nil {
		t.Fatal(err)
	}
	if got := selected(h.characters(t, 1001)); len(got) != 2 {
		t.Fatalf("selected = %v, want Tailoring and Cooking", got)
	}

	// Linking again rewrites the character rows but keeps the choices.
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-2"); err != nil {
		t.Fatal(err)
	}
	if got := selected(h.characters(t, 1001)); len(got) != 2 {
		t.Errorf("after re-link, selected = %v, want both choices kept", got)
	}

	if err := h.linker.SaveChoices(t.Context(), 1001, map[int64][]int{shuggieID: {}}); err != nil {
		t.Fatal(err)
	}
	if got := selected(h.characters(t, 1001)); len(got) != 0 {
		t.Errorf("after clearing, selected = %v, want none", got)
	}
}

func TestSaveChoicesIgnoresOtherPeoplesCharacters(t *testing.T) {
	h := newHarness(t)
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-1"); err != nil {
		t.Fatal(err)
	}
	// User 2002 has no characters; a forged modal naming 1001's character stores nothing.
	if err := h.linker.SaveChoices(t.Context(), 2002, map[int64][]int{shuggieID: {tailoring}}); err != nil {
		t.Fatal(err)
	}
	// Nor can 1001 choose a profession their character doesn't have.
	if err := h.linker.SaveChoices(t.Context(), 1001, map[int64][]int{davinaID: {tailoring}}); err != nil {
		t.Fatal(err)
	}
	if n := h.count(t, "digest_professions"); n != 0 {
		t.Errorf("digest_professions = %d, want 0", n)
	}
}

func TestRelinkDropsChoicesForMissingCharacters(t *testing.T) {
	h := newHarness(t)
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.linker.SaveChoices(t.Context(), 1001, map[int64][]int{shuggieID: {tailoring}}); err != nil {
		t.Fatal(err)
	}
	h.bnet.profile = profileWith("42", "davina-asaria") // Shuggie deleted in game
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-2"); err != nil {
		t.Fatal(err)
	}
	if n := h.count(t, "digest_professions"); n != 0 {
		t.Errorf("digest_professions = %d after Shuggie left the account, want 0", n)
	}
}

func TestRefreshSelectedUpdatesSkills(t *testing.T) {
	h := newHarness(t)
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.linker.SaveChoices(t.Context(), 1001, map[int64][]int{shuggieID: {tailoring}}); err != nil {
		t.Fatal(err)
	}

	h.bnet.tailoringSkill = 61 // levelled up in game
	if err := h.linker.RefreshCharacters(t.Context()); err != nil {
		t.Fatal(err)
	}
	shuggie := h.characters(t, 1001)[0]
	if p := shuggie.Professions[0]; p.Name != "Tailoring" || p.Skill != 61 || !p.Selected {
		t.Errorf("after refresh, Tailoring = %+v, want skill 61 and still selected", p)
	}

	// A blank professions response changes nothing, rather than wiping the character.
	h.bnet.professionsDown = true
	if err := h.linker.RefreshCharacters(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := h.count(t, "character_professions"); n != 2 {
		t.Errorf("character_professions = %d after a blank refresh, want 2 kept", n)
	}
}

func TestRefreshSkipsUnselectedCharacters(t *testing.T) {
	h := newHarness(t)
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-1"); err != nil {
		t.Fatal(err)
	}
	h.bnet.tailoringSkill = 61
	if err := h.linker.RefreshCharacters(t.Context()); err != nil {
		t.Fatal(err)
	}
	if p := h.characters(t, 1001)[0].Professions[0]; p.Skill != 40 {
		t.Errorf("unselected character refreshed: Tailoring skill %d, want 40", p.Skill)
	}
}

func TestRefreshFindsNewlyPublishedCharacters(t *testing.T) {
	h := newHarness(t)
	if _, err := h.linker.Complete(t.Context(), h.start(t, 1001), "code-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.linker.RefreshCharacters(t.Context()); err != nil { // still unpublished: nothing changes
		t.Fatal(err)
	}
	if davina := h.characters(t, 1001)[1]; len(davina.Professions) != 0 {
		t.Fatalf("unpublished Davina has professions %+v", davina.Professions)
	}

	h.bnet.davinaPublished = true
	if err := h.linker.RefreshCharacters(t.Context()); err != nil {
		t.Fatal(err)
	}
	davina := h.characters(t, 1001)[1]
	if len(davina.Professions) != 1 || davina.Professions[0].Name != "Cooking" || davina.Professions[0].Skill != 5 {
		t.Errorf("after Blizzard published her, Davina's professions = %+v, want Cooking 5", davina.Professions)
	}
	if davina.ImageURL != "https://render.example/davina-avatar.jpg" {
		t.Errorf("Davina's image = %q, want her new portrait instead of the class icon", davina.ImageURL)
	}
	if davina.Ruleset != 2 {
		t.Errorf("Davina's ruleset = %d, want 2 (Normal) once her profile is published", davina.Ruleset)
	}
}
