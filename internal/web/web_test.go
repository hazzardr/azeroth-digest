package web_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"azeroth-digest/internal/web"
)

func TestHealthz(t *testing.T) {
	var dbErr, discordErr error
	checks := []web.Check{
		{Name: "database", Critical: true, Run: func(context.Context) error { return dbErr }},
		{Name: "discord", Run: func(context.Context) error { return discordErr }},
	}
	get := func(t *testing.T) (int, web.Health, string) {
		t.Helper()
		routes := (&web.Server{Checks: checks}).Routes() // a fresh one: /healthz reuses its last result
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

// TestHealthzReusesResult: anyone can call /healthz and its battlenet check spends API quota, so the checks run
// at most once per HealthTTL, and requests that arrive while they run share that run.
func TestHealthzReusesResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var runs atomic.Int32
		var down atomic.Bool
		checks := []web.Check{{Name: "battlenet", Run: func(context.Context) error {
			runs.Add(1)
			time.Sleep(time.Second) // a slow upstream, so other requests arrive while it runs
			if down.Load() {
				return errors.New("battle.net down")
			}
			return nil
		}}}
		routes := (&web.Server{Checks: checks}).Routes()
		status := func() string {
			rr := httptest.NewRecorder()
			routes.ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil))
			var h web.Health
			if err := json.Unmarshal(rr.Body.Bytes(), &h); err != nil {
				t.Fatalf("decode %q: %v", rr.Body.String(), err)
			}
			return h.Status
		}

		var wg sync.WaitGroup
		for range 5 {
			wg.Go(func() {
				if got := status(); got != web.StatusPass {
					t.Errorf("status = %s, want pass", got)
				}
			})
		}
		wg.Wait()
		if n := runs.Load(); n != 1 {
			t.Fatalf("5 requests at once ran the checks %d times, want 1", n)
		}

		down.Store(true)
		time.Sleep(web.HealthTTL - 2*time.Second) // 1s after the run finished: still fresh
		if got := status(); got != web.StatusPass || runs.Load() != 1 {
			t.Errorf("within HealthTTL: status %s after %d runs, want the cached pass after 1", got, runs.Load())
		}
		time.Sleep(2 * time.Second)
		if got := status(); got != web.StatusWarn || runs.Load() != 2 {
			t.Errorf("after HealthTTL: status %s after %d runs, want a fresh warn after 2", got, runs.Load())
		}
	})
}

// TestHealthzCallerGivesUp: a request waiting while another runs the checks leaves when its caller hangs up,
// instead of waiting for that run to finish.
func TestHealthzCallerGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		checks := []web.Check{{Name: "battlenet", Run: func(context.Context) error {
			time.Sleep(5 * time.Second) // a slow upstream
			return nil
		}}}
		routes := (&web.Server{Checks: checks}).Routes()
		first := make(chan struct{})
		go func() {
			routes.ServeHTTP(httptest.NewRecorder(),
				httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil))
			close(first)
		}()
		synctest.Wait() // the first request is running the checks

		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		start := time.Now()
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, httptest.NewRequestWithContext(ctx, http.MethodGet, "/healthz", nil))
		if waited := time.Since(start); waited != 0 || rr.Body.Len() != 0 {
			t.Errorf("a hung-up caller waited %v and got %q; want it gone at once with nothing", waited, rr.Body)
		}
		<-first
	})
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
