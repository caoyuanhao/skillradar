// Package api exposes ingestion's internal HTTP API (consumed by core-api
// and used for operations). It is not meant to be public-facing.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"skillradar/ingestion/internal/alerts"
	"skillradar/ingestion/internal/store"
	"skillradar/ingestion/internal/syncer"
)

// Trigger runs an immediate company sync (implemented by the scheduler).
type Trigger interface {
	SyncNow(ctx context.Context, c store.Company) (store.SyncStats, bool, error)
}

type API struct {
	Store   *store.Store
	Syncer  *syncer.Syncer
	Trigger Trigger
	// NetworkDown reports whether syncing is paused because nothing is
	// reachable, and since when. Optional.
	NetworkDown func() (since time.Time, down bool)
	Log         *slog.Logger
}

func (a *API) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/stats", a.stats)
	mux.HandleFunc("GET /v1/alerts", a.alerts)
	mux.HandleFunc("GET /v1/companies", a.listCompanies)
	mux.HandleFunc("POST /v1/companies/{id}/sync", a.syncCompany)
	mux.HandleFunc("GET /v1/jobs", a.listJobs)
	mux.HandleFunc("GET /v1/jobs/{id}", a.getJob)
	mux.HandleFunc("GET /v1/jobs/{id}/versions", a.listVersions)
	mux.HandleFunc("POST /v1/jobs/{id}/refresh", a.refreshJob)
	mux.HandleFunc("GET /v1/jobs/{id}/skills", a.jobSkills)
	mux.HandleFunc("GET /v1/skills/top", a.topSkills)
}

func (a *API) jobSkills(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		p, err := a.Store.JobProfileCurrent(r.Context(), id)
		a.reply(w, p, err)
	}
}

// topSkills: ?family=software&level=intern&category=language&min_requirement=preferred&limit=30
func (a *API) topSkills(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.SkillFilter{Family: q.Get("family"), Level: q.Get("level"), Category: q.Get("category"),
		MinReq: q.Get("min_requirement")}
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	total, rows, err := a.Store.TopSkills(r.Context(), f)
	a.reply(w, map[string]any{"postings": total, "skills": rows}, err)
}

func (a *API) stats(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.Stats(r.Context())
	a.reply(w, st, err)
}

// alertsReply is read by scripts/watchdog.ps1.
type alertsReply struct {
	CheckedAt     time.Time      `json:"checked_at"`
	LastSuccessAt *time.Time     `json:"last_success_at"` // null before the first sync
	Alerts        []alerts.Alert `json:"alerts"`          // empty when all is well
}

func newAlertsReply(st alerts.State, now time.Time, lang string) alertsReply {
	r := alertsReply{CheckedAt: now.UTC(), Alerts: alerts.Check(st, now, lang)}
	if !st.LastSuccess.IsZero() {
		t := st.LastSuccess.UTC()
		r.LastSuccessAt = &t
	}
	return r
}

// alerts answers in English, or in Chinese with ?lang=zh.
func (a *API) alerts(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	st, err := a.Store.PipelineState(r.Context(), now)
	if a.NetworkDown != nil {
		st.NetworkDownSince, _ = a.NetworkDown()
	}
	a.reply(w, newAlertsReply(st, now, r.URL.Query().Get("lang")), err)
}

func (a *API) listCompanies(w http.ResponseWriter, r *http.Request) {
	cs, err := a.Store.ListCompanies(r.Context())
	a.reply(w, map[string]any{"companies": cs, "count": len(cs)}, err)
}

func (a *API) syncCompany(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	c, err := a.Store.GetCompany(r.Context(), id)
	if err != nil {
		a.reply(w, nil, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	stats, ran, err := a.Trigger.SyncNow(ctx, c)
	if err == nil && !ran {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "sync already running for this company"})
		return
	}
	a.reply(w, stats, err)
}

func (a *API) listJobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.JobFilter{Status: q.Get("status"), Query: q.Get("q")}
	f.CompanyID, _ = strconv.ParseInt(q.Get("company_id"), 10, 64)
	f.Limit, _ = strconv.Atoi(q.Get("limit"))
	f.Offset, _ = strconv.Atoi(q.Get("offset"))
	jobs, total, err := a.Store.ListJobs(r.Context(), f)
	a.reply(w, map[string]any{"jobs": jobs, "total": total}, err)
}

func (a *API) getJob(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		j, err := a.Store.GetJob(r.Context(), id)
		a.reply(w, j, err)
	}
}

func (a *API) listVersions(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		vs, err := a.Store.ListVersions(r.Context(), id)
		if err == nil && len(vs) == 0 {
			err = store.ErrNotFound
		}
		a.reply(w, map[string]any{"versions": vs}, err)
	}
}

func (a *API) refreshJob(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		stats, err := a.Syncer.RefreshJob(r.Context(), id)
		a.reply(w, stats, err)
	}
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return 0, false
	}
	return id, true
}

func (a *API) reply(w http.ResponseWriter, v any, err error) {
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, v)
	case errors.Is(err, store.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	default:
		a.Log.Error("api error", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
