// Package web is the HTTP side of the serve process: health checks now, the Battle.net link callback later.
package web

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// CheckTimeout bounds each health check, so a stuck dependency fails its check instead of hanging it.
const CheckTimeout = 5 * time.Second

// Check is one dependency the app needs, such as the database or an upstream API.
type Check struct {
	Name string
	Run  func(context.Context) error
}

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
func CheckAll(ctx context.Context, checks []Check) error {
	var failed []error
	for i, err := range RunChecks(ctx, checks) {
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", checks[i].Name, err))
		}
	}
	return errors.Join(failed...)
}

// Routes is the whole route table.
func Routes(checks []Check) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(checks))
	return mux
}

// healthz runs every check and answers one "name: ok" or "name: failed" line per check: 200 when all pass,
// 503 otherwise. Error details go to the log, not the response, which needs no sign-in.
func healthz(checks []Check) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body strings.Builder
		status := http.StatusOK
		for i, err := range RunChecks(r.Context(), checks) {
			result := "ok"
			if err != nil {
				result = "failed"
				status = http.StatusServiceUnavailable
				slog.ErrorContext(r.Context(), "health check failed",
					slog.String("check", checks[i].Name), slog.Any("err", err))
			}
			fmt.Fprintf(&body, "%s: %s\n", checks[i].Name, result)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body.String()))
	}
}
