package web_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"azeroth-digest/internal/link"
	"azeroth-digest/internal/web"
)

type fakeLinker struct {
	err          error
	state, code  string
	calls        int
	discordUser  int64
	numCharacter int
	chars        []link.Character // returned when set, instead of numCharacter blank ones
}

func (f *fakeLinker) Complete(_ context.Context, state, code string) (link.Linked, error) {
	f.calls++
	f.state, f.code = state, code
	if f.err != nil {
		return link.Linked{}, f.err
	}
	chars := f.chars
	if chars == nil {
		chars = make([]link.Character, f.numCharacter)
	}
	return link.Linked{DiscordUserID: f.discordUser, Characters: chars}, nil
}

func TestBattlenetCallback(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		err        error
		wantStatus int
		wantText   string
		wantCalled bool
		wantNotify bool
	}{
		{"success", "?state=s1&code=c1", nil, http.StatusOK, "Account successfully linked!", true, true},
		{"player cancelled", "?error=access_denied&state=s1", nil, http.StatusOK, "cancelled", false, false},
		{"missing code", "?state=s1", nil, http.StatusBadRequest, "incomplete", false, false},
		{"reused link", "?state=s1&code=c1", link.ErrUnknownState, http.StatusBadRequest, "already used", true, false},
		{"expired link", "?state=s1&code=c1", link.ErrExpiredState, http.StatusBadRequest, "expired", true, false},
		{"no characters", "?state=s1&code=c1", link.ErrNoCharacters, http.StatusOK, "log in to the game", true, false},
		{"battle.net error", "?state=s1&code=c1", errors.New("502"), http.StatusBadGateway, "went wrong", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			linker := &fakeLinker{err: tt.err, discordUser: 1001, numCharacter: 2}
			var notified *link.Linked
			srv := &web.Server{Linker: linker, OnLinked: func(_ context.Context, l link.Linked) { notified = &l }}

			rr := httptest.NewRecorder()
			srv.Routes().ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet,
				web.CallbackPath+tt.query, nil))

			if rr.Code != tt.wantStatus || !strings.Contains(rr.Body.String(), tt.wantText) {
				t.Errorf("got %d, body %q; want %d containing %q", rr.Code, rr.Body.String(), tt.wantStatus, tt.wantText)
			}
			if (linker.calls == 1) != tt.wantCalled {
				t.Errorf("Complete called %d times, want called=%v", linker.calls, tt.wantCalled)
			}
			if tt.wantCalled && (linker.state != "s1" || linker.code != "c1") {
				t.Errorf("Complete got state %q code %q", linker.state, linker.code)
			}
			if (notified != nil) != tt.wantNotify {
				t.Errorf("OnLinked called = %v, want %v", notified != nil, tt.wantNotify)
			}
			if notified != nil && notified.DiscordUserID != 1001 {
				t.Errorf("OnLinked got Discord user %d", notified.DiscordUserID)
			}
			for _, h := range []string{"Content-Security-Policy", "Referrer-Policy", "Cache-Control"} {
				if rr.Header().Get(h) == "" {
					t.Errorf("missing %s header", h)
				}
			}
			if strings.Contains(rr.Body.String(), "c1") || strings.Contains(rr.Body.String(), "s1") {
				t.Error("page echoes the request's state or code")
			}
		})
	}
}

func TestLinkedPageShowsCharacters(t *testing.T) {
	shuggie := link.Character{
		Name: "Shuggie", Surname: "Nite", Level: 16, Class: "Mage",
		ImageURL:    "https://render.worldofwarcraft.com/forever-us/character/18/5341202-avatar.jpg",
		Professions: []link.Profession{{Name: "Tailoring"}},
	}
	davina := link.Character{Name: "Davina", Surname: "Asaria", Level: 20, Class: "Priest",
		ImageURL: "https://evil.example/tracker.png"} // not a Blizzard render: shown as an initial
	tests := []struct {
		name  string
		chars []link.Character
		want  []string
	}{
		{"some without professions", []link.Character{davina, shuggie}, []string{
			"We found 2 WoW: Forever characters", "Shuggie Nite", "Level 16 Mage", shuggie.ImageURL,
			`class="waiting"`, "No professions yet", "join once they&#39;ve learned one",
		}},
		{"all with professions", []link.Character{shuggie}, []string{"1 WoW: Forever character on", "you&#39;re all set"}},
		{"none with professions", []link.Character{davina}, []string{"None of these characters has a profession"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			(&web.Server{Linker: &fakeLinker{chars: tt.chars}}).Routes().ServeHTTP(rr,
				httptest.NewRequestWithContext(t.Context(), http.MethodGet, web.CallbackPath+"?state=s&code=c", nil))
			body := rr.Body.String()
			for _, want := range tt.want {
				if !strings.Contains(body, want) {
					t.Errorf("page doesn't contain %q:\n%s", want, body)
				}
			}
			if strings.Contains(body, "evil.example") {
				t.Error("page loads an image from outside Blizzard's render host")
			}
			if csp := rr.Header().Get("Content-Security-Policy"); !strings.Contains(csp,
				"img-src 'self' https://render.worldofwarcraft.com;") {
				t.Errorf("CSP %q should allow only Blizzard's render host for images", csp)
			}
		})
	}
	// Characters with professions come first, so the choosable ones lead the list.
	rr := httptest.NewRecorder()
	(&web.Server{Linker: &fakeLinker{chars: []link.Character{davina, shuggie}}}).Routes().ServeHTTP(rr,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, web.CallbackPath+"?state=s&code=c", nil))
	if body := rr.Body.String(); strings.Index(body, "Shuggie") > strings.Index(body, "Davina") {
		t.Error("Shuggie (has professions) should be listed before Davina (none)")
	}
}
