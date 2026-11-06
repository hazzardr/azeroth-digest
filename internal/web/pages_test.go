package web_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"azeroth-digest/internal/web"
)

func TestLanding(t *testing.T) {
	const install = "https://discord.com/oauth2/authorize?client_id=123&integration_type=1&scope=applications.commands"
	routes := (&web.Server{InstallURL: install}).Routes()
	get := func(path string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		return rr
	}

	rr := get("/")
	body := rr.Body.String()
	if rr.Code != http.StatusOK || !strings.Contains(body, "Add to Discord") {
		t.Fatalf("GET / = %d, want 200 with the install button", rr.Code)
	}
	// html/template escapes & in the href, which browsers decode back.
	const escaped = "https://discord.com/oauth2/authorize?client_id=123&amp;integration_type=1&amp;" +
		"scope=applications.commands"
	if !strings.Contains(body, `href="`+escaped+`"`) {
		t.Errorf("install link missing or mangled:\n%s", body)
	}
	if rr.Header().Get("Content-Security-Policy") == "" {
		t.Error("landing page has no Content-Security-Policy")
	}
	if get("/nope").Code != http.StatusNotFound {
		t.Error("GET /nope should 404, not serve the landing page")
	}
}

func TestIcons(t *testing.T) {
	routes := (&web.Server{}).Routes()
	for _, path := range []string{"/favicon.ico", "/favicon.png", "/apple-touch-icon.png"} {
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if rr.Code != http.StatusOK || rr.Header().Get("Content-Type") != "image/png" ||
			!strings.HasPrefix(rr.Body.String(), "\x89PNG") {
			t.Errorf("GET %s = %d %s, want a PNG", path, rr.Code, rr.Header().Get("Content-Type"))
		}
	}
	rr := httptest.NewRecorder()
	routes.ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	if !strings.Contains(rr.Body.String(), `<link rel="icon" type="image/png" sizes="64x64" href="/favicon.png">`) {
		t.Error("landing page doesn't link the favicon")
	}
}
