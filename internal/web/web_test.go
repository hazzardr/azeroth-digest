package web_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"azeroth-digest/internal/db"
	"azeroth-digest/internal/web"
)

func TestHealthz(t *testing.T) {
	sqlDB, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	routes := web.Routes(sqlDB)
	get := func() *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		routes.ServeHTTP(rr, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", nil))
		return rr
	}

	if rr := get(); rr.Code != http.StatusOK || rr.Body.String() != "ok\n" {
		t.Errorf("healthy: %d %q, want 200 ok", rr.Code, rr.Body.String())
	}
	sqlDB.Close()
	if rr := get(); rr.Code != http.StatusServiceUnavailable {
		t.Errorf("closed database: %d, want 503", rr.Code)
	}
}
