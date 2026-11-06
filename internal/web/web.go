// Package web is the HTTP side of the serve process: health checks now, the Battle.net link callback later.
package web

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"time"
)

// healthTimeout bounds the database check, so a stuck database fails the health check instead of hanging it.
const healthTimeout = 2 * time.Second

// Routes is the whole route table.
func Routes(sqlDB *sql.DB) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(sqlDB))
	return mux
}

// healthz answers 200 "ok" when the database answers and 503 otherwise, for deploy checks and monitoring.
func healthz(sqlDB *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := sqlDB.PingContext(ctx); err != nil {
			slog.ErrorContext(ctx, "health check: database", slog.Any("err", err))
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("database unavailable\n"))
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	}
}
