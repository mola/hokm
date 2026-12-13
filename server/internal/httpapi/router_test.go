package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"hokm/server/internal/httpx"
	"hokm/server/internal/store"
)

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "test.db") + "?_pragma=busy_timeout(5000)"
	db, err := store.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(Deps{DB: db, Logger: logger, Version: "test", RateLimitPerMin: 1000})
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthAndReadiness(t *testing.T) {
	h := newTestHandler(t)
	for _, path := range []string{"/healthz", "/readyz"} {
		rec := get(t, h, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s -> %d: %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestVersionAndGames(t *testing.T) {
	h := newTestHandler(t)

	rec := get(t, h, "/v1/games")
	if rec.Code != http.StatusOK {
		t.Fatalf("games -> %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "hokm") {
		t.Fatalf("games body %q does not advertise hokm", rec.Body.String())
	}

	rec = get(t, h, "/v1/version")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "test") {
		t.Fatalf("version -> %d %q", rec.Code, rec.Body.String())
	}
}

func TestUnknownRouteReturnsProblemJSON(t *testing.T) {
	h := newTestHandler(t)
	rec := get(t, h, "/nope")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("content type %q", ct)
	}
	var p httpx.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatalf("problem body: %v", err)
	}
	if p.Code != "not_found" {
		t.Fatalf("code %q, want not_found", p.Code)
	}
	if p.RequestID == "" {
		t.Fatal("problem response must carry a requestId")
	}
}

func TestRequestIDIsPropagated(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("X-Request-Id", "abc-123")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get("X-Request-Id"); got != "abc-123" {
		t.Fatalf("request id %q was not echoed", got)
	}
}

func TestRateLimitRejectsTheBurst(t *testing.T) {
	dsn := "file:" + filepath.Join(t.TempDir(), "rl.db")
	db, err := store.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := New(Deps{DB: db, Logger: logger, RateLimitPerMin: 2})

	codes := []int{}
	for i := 0; i < 3; i++ {
		codes = append(codes, get(t, h, "/healthz").Code)
	}
	if codes[0] != http.StatusOK || codes[1] != http.StatusOK {
		t.Fatalf("first requests should pass, got %v", codes)
	}
	if codes[2] != http.StatusTooManyRequests {
		t.Fatalf("third request status %d, want 429", codes[2])
	}
}

func TestMigrateCreatesTheCoreTables(t *testing.T) {
	dsn := "file:" + filepath.Join(t.TempDir(), "schema.db")
	db, err := store.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(db); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"users", "wallets", "ledger_entries", "tables", "table_seats", "tournaments", "messages"} {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("table %q was not created", table)
		}
	}
}
