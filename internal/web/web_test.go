package web_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"azeroth-digest/internal/web"
)

func TestHealthz(t *testing.T) {
	var discordErr error
	checks := []web.Check{
		{Name: "database", Run: func(context.Context) error { return nil }},
		{Name: "discord", Run: func(context.Context) error { return discordErr }},
	}
	routes := web.Routes(checks)
	get := func() *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil))
		return rr
	}

	if rr := get(); rr.Code != http.StatusOK || rr.Body.String() != "database: ok\ndiscord: ok\n" {
		t.Errorf("healthy: %d %q, want 200 with every check ok", rr.Code, rr.Body.String())
	}

	discordErr = errors.New("gateway Disconnected")
	rr := get()
	if rr.Code != http.StatusServiceUnavailable || rr.Body.String() != "database: ok\ndiscord: failed\n" {
		t.Errorf("discord down: %d %q, want 503 naming the failed check", rr.Code, rr.Body.String())
	}
	if strings.Contains(rr.Body.String(), "Disconnected") {
		t.Error("error details should stay in the log, not the public response")
	}
}

func TestCheckAll(t *testing.T) {
	checks := []web.Check{
		{Name: "database", Run: func(context.Context) error { return nil }},
		{Name: "battlenet", Run: func(ctx context.Context) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("checks should run with a deadline")
			}
			return errors.New("401")
		}},
	}
	err := web.CheckAll(t.Context(), checks)
	if err == nil || err.Error() != "battlenet: 401" {
		t.Errorf("CheckAll = %v, want only the failed check, named", err)
	}
	if err := web.CheckAll(t.Context(), checks[:1]); err != nil {
		t.Errorf("CheckAll with passing checks = %v", err)
	}
}
