package pricing_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"azeroth-digest/internal/pricing"
)

func TestNextRun(t *testing.T) {
	at := func(h, m, s int) time.Time { return time.Date(2026, 11, 6, h, m, s, 0, time.UTC) }
	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"before the minute", at(10, 5, 0), at(10, 20, 0)},
		{"exactly on the minute runs next hour", at(10, 20, 0), at(11, 20, 0)},
		{"just after the minute", at(10, 20, 1), at(11, 20, 0)},
		{"across midnight", at(23, 59, 59), time.Date(2026, 11, 7, 0, 20, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pricing.NextRun(tt.now, 20); !got.Equal(tt.want) {
				t.Errorf("NextRun(%v, 20) = %v, want %v", tt.now, got, tt.want)
			}
		})
	}
}

// Hourly runs once at startup, then waits; cancelling the context while it waits returns promptly.
func TestHourlyRunsAtStartAndStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	var runs atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		pricing.Hourly(ctx, 20, func(context.Context) {
			if runs.Add(1) == 1 {
				cancel()
			}
		})
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Hourly did not return after cancel")
	}
	if got := runs.Load(); got != 1 {
		t.Errorf("runs = %d, want 1", got)
	}
}

func TestScrapeRulesetsReportsFailure(t *testing.T) {
	s := newScraper(t, &fakeAPI{lastModified: "Thu, 5 Nov 2026 21:17:20 GMT"})
	if err := s.ScrapeRulesets(t.Context(), []int{1}, nil); err != nil {
		t.Fatalf("ruleset 1: %v", err)
	}
	// The fake API has no ruleset 2, so listing its AHs fails.
	if err := s.ScrapeRulesets(t.Context(), []int{1, 2}, nil); err == nil {
		t.Error("ruleset 2 should fail")
	}
}

func TestScrapeRulesetsStopsQuietlyOnCancel(t *testing.T) {
	s := newScraper(t, &fakeAPI{lastModified: "Thu, 5 Nov 2026 21:17:20 GMT"})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.ScrapeRulesets(ctx, []int{1, 2}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}
