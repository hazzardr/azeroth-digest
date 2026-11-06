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

func TestLinkedSummaryExplainsProfessionlessCharacters(t *testing.T) {
	withProf := link.Character{Professions: []link.Profession{{Name: "Tailoring"}}}
	tests := []struct {
		name  string
		chars []link.Character
		want  string
	}{
		{"some", []link.Character{withProf, {}, {}}, "3 WoW: Forever characters on your Battle.net account, and 1 of"},
		{"all", []link.Character{withProf}, "1 WoW: Forever character on your Battle.net account."},
		{"none", []link.Character{{}, {}}, "none of them has a profession yet"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			linker := &fakeLinker{chars: tt.chars}
			(&web.Server{Linker: linker}).Routes().ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(),
				http.MethodGet, web.CallbackPath+"?state=s&code=c", nil))
			if !strings.Contains(rr.Body.String(), tt.want) {
				t.Errorf("page doesn't say %q:\n%s", tt.want, rr.Body.String())
			}
		})
	}
}
