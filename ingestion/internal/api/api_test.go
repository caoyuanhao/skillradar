package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"skillradar/ingestion/internal/alerts"
	"skillradar/ingestion/internal/store"
)

// Bad ids are rejected before any database access (Store is nil here).
func TestInvalidIDs(t *testing.T) {
	mux := http.NewServeMux()
	(&API{Log: slog.New(slog.NewTextHandler(io.Discard, nil))}).Register(mux)
	for _, path := range []string{"/v1/jobs/0", "/v1/jobs/-3", "/v1/jobs/abc", "/v1/jobs/99999999999999999999",
		"/v1/jobs/1.5/versions", "/v1/jobs/x/skills"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", path, rec.Code)
		}
	}
	for _, path := range []string{"/v1/companies/0/sync", "/v1/jobs/abc/refresh"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("POST %s = %d, want 400", path, rec.Code)
		}
	}
	// Write endpoints only accept POST.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/jobs/1/refresh", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET refresh = %d, want 405", rec.Code)
	}
}

func TestReplyMapsErrors(t *testing.T) {
	a := &API{Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	cases := []struct {
		err  error
		code int
	}{
		{nil, 200},
		{store.ErrNotFound, 404},
		{fmt.Errorf("get job 5: %w", store.ErrNotFound), 404}, // wrapped still maps
		{errors.New("connection refused"), 500},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		a.reply(rec, map[string]int{"ok": 1}, c.err)
		if rec.Code != c.code || rec.Header().Get("Content-Type") != "application/json" {
			t.Errorf("%v: %d %q", c.err, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
}

// scripts/watchdog.ps1 reads these field names (scripts/tests/watchdog.test.ps1
// has the same example).
func TestAlertsReplyFormat(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		st   alerts.State
		want string
	}{
		{alerts.State{}, `{"checked_at":"2026-12-28T12:00:00Z","last_success_at":null,"alerts":[]}`},
		{alerts.State{LastSuccess: now.Add(-time.Hour).In(time.FixedZone("EST", -5*3600)),
			Deactivated: []alerts.DeactivatedDay{{Day: now.Add(-24 * time.Hour), Names: []string{"Zürich AG"}}}},
			`{"checked_at":"2026-12-28T12:00:00Z","last_success_at":"2026-12-28T11:00:00Z","alerts":[{"key":"deactivated:2026-12-27",` +
				`"title":"1 company deactivated on 27 December","detail":"Its job board is gone (404), so syncing stopped and the open jobs were closed: Zürich AG. No action needed.","once":true}]}`},
	} {
		got, err := json.Marshal(newAlertsReply(tc.st, now, ""))
		if err != nil || string(got) != tc.want {
			t.Errorf("%v\n got %s\nwant %s", err, got, tc.want)
		}
	}
}
