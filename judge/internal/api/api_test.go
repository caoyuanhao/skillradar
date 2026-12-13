package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"skillradar/judge/internal/sandbox"
)

type fakeRunner struct{ err error }

func (f fakeRunner) Run(_ context.Context, req sandbox.Request) (sandbox.Result, error) {
	if f.err != nil {
		return sandbox.Result{}, f.err
	}
	if err := req.Validate(); err != nil {
		return sandbox.Result{}, err
	}
	return sandbox.Result{Verdict: sandbox.AC, Language: req.Language}, nil
}

func post(t *testing.T, r Runner, body string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Register(mux, r)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/run", strings.NewReader(body)))
	return rec
}

func TestRun(t *testing.T) {
	ok := `{"language":"python","source":"print(1)","tests":[{"input":"","expected":"1"}]}`
	if rec := post(t, fakeRunner{}, ok); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"verdict":"AC"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if rec := post(t, fakeRunner{}, `{"language":`); rec.Code != 400 {
		t.Fatalf("bad JSON: %d", rec.Code)
	}
	if rec := post(t, fakeRunner{}, `{"language":"python","source":"x","tests":[],"sneaky":1}`); rec.Code != 400 {
		t.Fatalf("unknown field: %d", rec.Code)
	}
	if rec := post(t, fakeRunner{}, `{"language":"cobol","source":"x","tests":[{"input":"","expected":""}]}`); rec.Code != 422 {
		t.Fatalf("invalid request: %d", rec.Code)
	}
	if rec := post(t, fakeRunner{err: context.DeadlineExceeded}, ok); rec.Code != 503 {
		t.Fatalf("busy: %d", rec.Code)
	}
}

func TestLanguages(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, fakeRunner{})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/languages", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"id":"cpp"`) || !strings.Contains(rec.Body.String(), `"id":"python"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
