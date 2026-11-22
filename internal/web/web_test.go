package web_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"azeroth-digest/internal/web"
)

func TestHealthz(t *testing.T) {
	var dbErr, discordErr error
	checks := []web.Check{
		{Name: "database", Critical: true, Run: func(context.Context) error { return dbErr }},
		{Name: "discord", Run: func(context.Context) error { return discordErr }},
	}
	routes := (&web.Server{Checks: checks}).Routes()
	get := func(t *testing.T) (int, web.Health, string) {
		t.Helper()
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil))
		if ct := rr.Header().Get("Content-Type"); ct != "application/health+json" {
			t.Errorf("Content-Type = %q, want application/health+json", ct)
		}
		body := rr.Body.String()
		var h web.Health
		if err := json.Unmarshal([]byte(body), &h); err != nil {
			t.Fatalf("decode %q: %v", body, err)
		}
		return rr.Code, h, body
	}
	statuses := func(h web.Health) map[string]string {
		m := map[string]string{}
		for name, results := range h.Checks {
			m[name] = results[0].Status
		}
		return m
	}

	tests := []struct {
		name            string
		dbErr, discErr  error
		wantCode        int
		wantStatus      string
		wantDB, wantDis string
	}{
		{"all pass", nil, nil, http.StatusOK, "pass", "pass", "pass"},
		{"upstream down is a warning", nil, errors.New("gateway Disconnected"), http.StatusOK, "warn", "pass", "warn"},
		{"database down fails", errors.New("closed"), nil, http.StatusServiceUnavailable, "fail", "fail", "pass"},
		{"fail outranks warn", errors.New("closed"), errors.New("x"), http.StatusServiceUnavailable, "fail", "fail", "warn"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dbErr, discordErr = tt.dbErr, tt.discErr
			code, h, body := get(t)
			got := statuses(h)
			if code != tt.wantCode || h.Status != tt.wantStatus ||
				got["database"] != tt.wantDB || got["discord"] != tt.wantDis {
				t.Errorf("got %d %s, want %d status %s database %s discord %s",
					code, body, tt.wantCode, tt.wantStatus, tt.wantDB, tt.wantDis)
			}
			if strings.Contains(body, "Disconnected") || strings.Contains(body, "closed") {
				t.Error("error details should stay in the log, not the public response")
			}
		})
	}
}

func TestCheckAll(t *testing.T) {
	checks := []web.Check{
		{Name: "database", Critical: true, Run: func(context.Context) error { return nil }},
		{Name: "battlenet", Run: func(ctx context.Context) error {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("checks should run with a deadline")
			}
			return errors.New("401")
		}},
	}
	// Startup treats every check as required, critical or not.
	err := web.CheckAll(t.Context(), checks)
	if err == nil || err.Error() != "battlenet: 401" {
		t.Errorf("CheckAll = %v, want only the failed check, named", err)
	}
	if err := web.CheckAll(t.Context(), checks[:1]); err != nil {
		t.Errorf("CheckAll with passing checks = %v", err)
	}
}

func TestAddonDataRoute(t *testing.T) {
	get := func(s *web.Server) int {
		rr := httptest.NewRecorder()
		s.Routes().ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/addon/data.lua", nil))
		return rr.Code
	}
	if code := get(&web.Server{}); code != http.StatusNotFound {
		t.Errorf("downloads off: %d, want 404", code)
	}
	served := &web.Server{AddonData: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})}
	if code := get(served); code != http.StatusTeapot {
		t.Errorf("downloads on: %d, want the addon handler's answer", code)
	}
}
