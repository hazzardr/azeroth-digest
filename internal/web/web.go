// Package web is the HTTP side of the serve process: the landing page, health checks, the Battle.net link
// callback and Discord's webhook events.
package web

import (
	"context"
	"crypto/ed25519"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"azeroth-digest/internal/addon"
	"azeroth-digest/internal/link"
)

// CheckTimeout bounds each health check, so a stuck dependency fails its check instead of hanging it.
const CheckTimeout = 5 * time.Second

// Check is one dependency the app needs, such as the database or an upstream API.
type Check struct {
	Name string
	Run  func(context.Context) error
	// Critical means the app can't work without it, so /healthz reports "fail" (503). A failed non-critical
	// check, such as an upstream API that's down, reports "warn" (200): the process is fine and restarting it
	// wouldn't help.
	Critical bool
}

// Health statuses, from the IETF health check draft (draft-inadarei-api-health-check).
const (
	StatusPass = "pass"
	StatusWarn = "warn"
	StatusFail = "fail"
)

// RunChecks runs every check, each with CheckTimeout, and returns their errors (nil for a pass) in order.
func RunChecks(ctx context.Context, checks []Check) []error {
	errs := make([]error, len(checks))
	for i, c := range checks {
		checkCtx, cancel := context.WithTimeout(ctx, CheckTimeout)
		errs[i] = c.Run(checkCtx)
		cancel()
	}
	return errs
}

// CheckAll runs the checks and joins the failures into one error naming each failed check, or returns nil.
// Every check counts here, critical or not: it's for startup, where any broken dependency should stop the app.
func CheckAll(ctx context.Context, checks []Check) error {
	var failed []error
	for i, err := range RunChecks(ctx, checks) {
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", checks[i].Name, err))
		}
	}
	return errors.Join(failed...)
}

// Server holds what the HTTP handlers need.
type Server struct {
	// InstallURL adds the bot to a visitor's Discord account; the landing page's button. Optional.
	InstallURL string
	Checks     []Check
	Linker     Linker
	// OnLinked runs after a successful link, e.g. to DM the user a summary. Optional.
	OnLinked func(context.Context, link.Linked)
	// DiscordKey is the Discord application's public key, which signs its webhook events. Nil serves no
	// EventsPath.
	DiscordKey ed25519.PublicKey
	// OnInstalled runs after someone installs the app to their account, e.g. to DM them a welcome. It runs
	// after the event is answered, with a context of its own. Optional.
	OnInstalled func(ctx context.Context, discordUserID int64)
	// AddonData serves GET addon.DataPath, the addon's data file. Nil serves none (404).
	AddonData http.Handler
}

// Linker completes Battle.net links; *link.Linker implements it.
type Linker interface {
	Complete(ctx context.Context, state, code string) (link.Linked, error)
}

// Routes is the whole route table.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.landing)
	mux.HandleFunc("GET /favicon.ico", serveIcon("favicon.png"))
	mux.HandleFunc("GET /favicon.png", serveIcon("favicon.png"))
	mux.HandleFunc("GET /apple-touch-icon.png", serveIcon("apple-touch-icon.png"))
	mux.HandleFunc("GET /healthz", healthz(s.Checks))
	mux.HandleFunc("GET "+CallbackPath, s.battlenetCallback)
	if s.DiscordKey != nil {
		mux.HandleFunc("POST "+EventsPath, s.discordEvents)
	}
	if s.AddonData != nil {
		mux.Handle("GET "+addon.DataPath, s.AddonData)
	}
	return requestLog(mux)
}

// requestLog logs one line per request. It logs the path and never the query, which holds Battle.net's code
// and the link state on the callback.
func requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.InfoContext(r.Context(), "request",
			slog.String("method", r.Method), slog.String("path", r.URL.Path), slog.Int("status", rec.status),
			slog.Duration("duration", time.Since(start)))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Health is the /healthz response body, in the draft's application/health+json format.
type Health struct {
	Status string                   `json:"status"`
	Checks map[string][]CheckResult `json:"checks"`
}

// CheckResult is one check's entry in Health.Checks.
type CheckResult struct {
	Status string    `json:"status"`
	Time   time.Time `json:"time"`
}

// HealthTTL is how long /healthz reuses its last result. /healthz needs no sign-in and its battlenet check is
// a Battle.net API request, so without it every request from anyone would spend the API quota the hourly
// scrape needs. Requests that arrive while the checks run wait for that run instead of starting their own.
const HealthTTL = 10 * time.Second

// healthz runs every check, at most once per HealthTTL. The overall status is the worst one: "fail" (503) if a
// critical check failed, "warn" (200) if only non-critical ones did, "pass" (200) otherwise. Error details go
// to the log, not the response, which needs no sign-in. Each check's time is when it last ran.
func healthz(checks []Check) http.HandlerFunc {
	// turn is a lock around the result: a channel, not a sync.Mutex, so testing/synctest sees waiters as blocked.
	var (
		turn   = make(chan struct{}, 1)
		health Health
		ran    time.Time
	)
	return func(w http.ResponseWriter, r *http.Request) {
		select {
		case turn <- struct{}{}:
		case <-r.Context().Done(): // the caller gave up while another request ran the checks
			return
		}
		if ran.IsZero() || time.Since(ran) >= HealthTTL {
			// Not the request's own context: the result is shared, so one caller hanging up mustn't fail it.
			health = runHealth(context.WithoutCancel(r.Context()), checks)
			ran = time.Now()
		}
		h := health
		<-turn

		code := http.StatusOK
		if h.Status == StatusFail {
			code = http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/health+json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(code)
		if err := json.MarshalWrite(w, h, json.Deterministic(true)); err != nil {
			slog.ErrorContext(r.Context(), "write health response", slog.Any("err", err))
		}
	}
}

// runHealth runs every check once and sums them up as /healthz reports them, logging each failure.
func runHealth(ctx context.Context, checks []Check) Health {
	health := Health{Status: StatusPass, Checks: make(map[string][]CheckResult, len(checks))}
	for i, err := range RunChecks(ctx, checks) {
		result := CheckResult{Status: StatusPass, Time: time.Now().UTC()}
		if err != nil {
			result.Status = StatusWarn
			if checks[i].Critical {
				result.Status = StatusFail
			}
			slog.ErrorContext(ctx, "health check failed",
				slog.String("check", checks[i].Name), slog.String("status", result.Status), slog.Any("err", err))
		}
		health.Checks[checks[i].Name] = []CheckResult{result}
		if result.Status == StatusFail || (result.Status == StatusWarn && health.Status == StatusPass) {
			health.Status = result.Status
		}
	}
	return health
}
