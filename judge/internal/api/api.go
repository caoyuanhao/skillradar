// Package api is the judge's HTTP surface for synchronous runs. It is an
// internal endpoint (other services, tests): the judge must never be
// reachable from outside the deployment, since it executes arbitrary code.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"

	"skillradar/judge/internal/sandbox"
)

const maxBodyBytes = sandbox.MaxTestDataBytes + 2*sandbox.MaxSourceBytes + 1<<20

// Runner is what the handlers need from the judge.
type Runner interface {
	Run(ctx context.Context, req sandbox.Request) (sandbox.Result, error)
}

// Register adds the run endpoints to mux.
func Register(mux *http.ServeMux, judge Runner) {
	mux.HandleFunc("POST /v1/run", func(w http.ResponseWriter, r *http.Request) {
		var req sandbox.Request
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
		res, err := judge.Run(r.Context(), req)
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			writeError(w, http.StatusServiceUnavailable, "no judge worker became free in time")
		case err != nil:
			writeError(w, http.StatusUnprocessableEntity, err.Error())
		default:
			writeJSON(w, http.StatusOK, res)
		}
	})

	mux.HandleFunc("GET /v1/languages", func(w http.ResponseWriter, _ *http.Request) {
		type lang struct {
			ID         string  `json:"id"`
			Name       string  `json:"name"`
			Version    string  `json:"version"`
			TimeFactor float64 `json:"timeFactor"`
			TimeExtra  int64   `json:"timeExtraMillis"`
		}
		out := make([]lang, 0, len(sandbox.Languages))
		for _, l := range sandbox.Languages {
			out = append(out, lang{l.ID, l.Name, l.Version, l.TimeFactor, l.TimeExtraMillis})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		writeJSON(w, http.StatusOK, out)
	})
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
