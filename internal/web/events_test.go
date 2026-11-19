package web_test

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"azeroth-digest/internal/web"
)

const (
	userInstallEvent = `{"version":1,"application_id":"1234560123453231555","type":1,"event":{` +
		`"type":"APPLICATION_AUTHORIZED","timestamp":"2024-10-18T14:42:53.064834","data":{` +
		`"integration_type":1,"scopes":["applications.commands"],"user":{"id":"98765432123456789"}}}}`
	serverInstallEvent = `{"version":1,"application_id":"1","type":1,"event":{"type":"APPLICATION_AUTHORIZED",` +
		`"timestamp":"2024-10-18T14:42:53","data":{"integration_type":0,"scopes":["bot"],` +
		`"user":{"id":"98765432123456789"},"guild":{"id":"5"}}}}`
	removedEvent = `{"version":1,"application_id":"1","type":1,"event":{"type":"APPLICATION_DEAUTHORIZED",` +
		`"timestamp":"2024-10-18T14:42:53","data":{"user":{"id":"98765432123456789"}}}}`
	pingEvent = `{"version":1,"application_id":"1","type":0}`
)

func TestDiscordEvents(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	_, otherKey, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(key ed25519.PrivateKey, timestamp, body string) string {
		return hex.EncodeToString(ed25519.Sign(key, []byte(timestamp+body)))
	}

	tests := []struct {
		name        string
		body        string
		signature   func(body string) string // nil sends no signature header
		wantStatus  int
		wantWelcome bool
	}{
		{"ping", pingEvent, func(b string) string { return sign(priv, "1700000000", b) }, http.StatusNoContent, false},
		{"user install welcomes", userInstallEvent, func(b string) string { return sign(priv, "1700000000", b) },
			http.StatusNoContent, true},
		{"server install is ignored", serverInstallEvent,
			func(b string) string { return sign(priv, "1700000000", b) }, http.StatusNoContent, false},
		{"removal is only logged", removedEvent, func(b string) string { return sign(priv, "1700000000", b) },
			http.StatusNoContent, false},
		{"unsigned", userInstallEvent, nil, http.StatusUnauthorized, false},
		{"signed by someone else", userInstallEvent,
			func(b string) string { return sign(otherKey, "1700000000", b) }, http.StatusUnauthorized, false},
		{"signature over another body", userInstallEvent,
			func(string) string { return sign(priv, "1700000000", pingEvent) }, http.StatusUnauthorized, false},
		{"signature over another timestamp", userInstallEvent,
			func(b string) string { return sign(priv, "1700000001", b) }, http.StatusUnauthorized, false},
		{"not hex", userInstallEvent, func(string) string { return "zz" }, http.StatusUnauthorized, false},
		{"signed but malformed", `{"type":`, func(b string) string { return sign(priv, "1700000000", b) },
			http.StatusBadRequest, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			welcomed := make(chan int64, 1)
			routes := (&web.Server{
				DiscordKey: pub,
				OnInstalled: func(ctx context.Context, discordUserID int64) {
					if _, ok := ctx.Deadline(); !ok {
						t.Error("OnInstalled's context has no deadline")
					}
					welcomed <- discordUserID
				},
			}).Routes()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, web.EventsPath,
				strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Signature-Timestamp", "1700000000")
			if tt.signature != nil {
				req.Header.Set("X-Signature-Ed25519", tt.signature(tt.body))
			}
			rr := httptest.NewRecorder()
			routes.ServeHTTP(rr, req)

			if rr.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d (%s)", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if rr.Code == http.StatusNoContent && rr.Body.Len() != 0 {
				t.Errorf("204 with a body: %q", rr.Body.String())
			}
			// The welcome runs after the response, so give it a moment.
			select {
			case id := <-welcomed:
				if !tt.wantWelcome {
					t.Errorf("welcomed %d, want no welcome", id)
				} else if id != 98765432123456789 {
					t.Errorf("welcomed %d, want 98765432123456789", id)
				}
			case <-time.After(200 * time.Millisecond):
				if tt.wantWelcome {
					t.Error("no welcome sent")
				}
			}
		})
	}
}

// Without the application's key there's nothing to check signatures with, so the endpoint isn't served.
func TestDiscordEventsNeedKey(t *testing.T) {
	routes := (&web.Server{}).Routes()
	rr := httptest.NewRecorder()
	routes.ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), http.MethodPost, web.EventsPath,
		strings.NewReader(pingEvent)))
	if rr.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rr.Code)
	}
}
