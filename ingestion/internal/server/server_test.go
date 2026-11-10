package server

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeChecker struct {
	name string
	err  error
}

func (f fakeChecker) Name() string                { return f.name }
func (f fakeChecker) Check(context.Context) error { return f.err }

func get(t *testing.T, mux *http.ServeMux, path string) (*httptest.ResponseRecorder, healthResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var body healthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v (body=%q)", path, err, rec.Body.String())
	}
	return rec, body
}

func TestHealthz(t *testing.T) {
	rec, body := get(t, NewMux("svc", "test", nil), "/healthz")
	if rec.Code != http.StatusOK || body.Status != "UP" || body.Service != "svc" {
		t.Fatalf("unexpected: code=%d body=%+v", rec.Code, body)
	}
}

func TestReadyzAllUp(t *testing.T) {
	mux := NewMux("svc", "test", []Checker{fakeChecker{name: "a"}, fakeChecker{name: "b"}})
	rec, body := get(t, mux, "/readyz")
	if rec.Code != http.StatusOK || body.Status != "UP" || len(body.Checks) != 2 {
		t.Fatalf("unexpected: code=%d body=%+v", rec.Code, body)
	}
}

func TestReadyzOneDown(t *testing.T) {
	mux := NewMux("svc", "test", []Checker{fakeChecker{name: "a"}, fakeChecker{name: "b", err: errors.New("boom")}})
	rec, body := get(t, mux, "/readyz")
	if rec.Code != http.StatusServiceUnavailable || body.Status != "DOWN" {
		t.Fatalf("unexpected: code=%d body=%+v", rec.Code, body)
	}
	if got := body.Checks["b"]; got.Status != "DOWN" || got.Error != "boom" {
		t.Fatalf("check b = %+v", got)
	}
}

func TestTCPChecker(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	if err := (TCPChecker{Label: "x", Addr: addr}).Check(context.Background()); err != nil {
		t.Fatalf("expected reachable: %v", err)
	}
	ln.Close()
	if err := (TCPChecker{Label: "x", Addr: addr}).Check(context.Background()); err == nil {
		t.Fatal("expected error after listener closed")
	}
}

func TestCheckersFromEnv(t *testing.T) {
	cs, err := Checkers("postgres://u:p@db:5432/x?sslmode=disable", "redis://cache/0", "k1:9092, k2:9092")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"postgres": "db:5432", "redis": "cache:6379", "kafka": "k1:9092"}
	if len(cs) != len(want) {
		t.Fatalf("got %d checkers", len(cs))
	}
	for _, c := range cs {
		tc := c.(TCPChecker)
		if want[tc.Label] != tc.Addr {
			t.Errorf("%s: got %s want %s", tc.Label, tc.Addr, want[tc.Label])
		}
	}

	cs, err = Checkers("", "", "")
	if err != nil || len(cs) != 0 {
		t.Fatalf("empty env: %v %v", cs, err)
	}
}
