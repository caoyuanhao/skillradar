// Command labeler is a local web tool for building the skill-extraction
// evaluation set by hand.
//
// On first run it draws a stratified, reproducible sample of tech postings
// and writes data/eval/sample.json. The UI shows only the job text (never the
// extractor's output, so labels are not anchored on it); the labeler picks
// taxonomy skills, sets required / preferred / mentioned, and notes skills the
// taxonomy lacks. Labels go to data/eval/labels.jsonl (committed). Job text is
// read from the database and never written to the repo.
//
//	DATABASE_URL=... go run ./cmd/labeler            # then open http://localhost:8090
//
// Adjudication mode merges two independent label sets (and the extractor's
// output) into a final gold set: rows where the annotators agree are accepted,
// everything else is decided by hand. Output goes to -out (gold.jsonl).
//
//	go run ./cmd/labeler -human ../data/eval/labels.jsonl -prelabels ../data/eval/labels_claude.jsonl
package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/ingestion/internal/skills"
)

//go:embed index.html
var indexHTML []byte

type SampleItem struct {
	VersionID   int64  `json:"version_id"`
	JobID       int64  `json:"job_id"`
	Company     string `json:"company"`
	Title       string `json:"title"`
	Family      string `json:"family"`
	Level       string `json:"level"`
	ContentHash string `json:"content_hash"`
}

type Sample struct {
	CreatedAt string       `json:"created_at"`
	Seed      string       `json:"seed"`
	Items     []SampleItem `json:"items"`
}

type LabeledSkill struct {
	ID     string `json:"id"`
	Req    string `json:"req"` // required | preferred | mentioned
	Unsure bool   `json:"unsure,omitempty"`
}

// ReviewStats records how adjudication changed the model pre-labels.
type ReviewStats struct {
	Disagreements int `json:"disagreements"`  // rows where model and extractor differed
	ChangedSkills int `json:"changed_skills"` // final label differs from the model's
	ModelSkills   int `json:"model_skills"`   // baseline labels (the human's when adjudicating)
}

type Label struct {
	VersionID   int64          `json:"version_id"`
	ContentHash string         `json:"content_hash"`
	Status      string         `json:"status"` // done | skipped
	Skills      []LabeledSkill `json:"skills"`
	Missing     []string       `json:"missing"` // skills the taxonomy lacks
	Notes       string         `json:"notes"`
	LabeledAt   string         `json:"labeled_at"`
	Taxonomy    string         `json:"taxonomy_version"`
	Annotator   string         `json:"annotator,omitempty"` // human | claude | claude+human | adjudicated
	Review      *ReviewStats   `json:"review,omitempty"`
}

type app struct {
	pool       *pgxpool.Pool
	tax        *skills.Taxonomy
	sample     Sample
	labelsPath string
	mu         sync.Mutex
	labels     map[int64]Label
	// review mode: independent model pre-labels to adjudicate against the extractor
	prelabels map[int64]Label
	// adjudication mode: the human's independent labels (with prelabels as the second annotator)
	human map[int64]Label
	// hideExtractor leaves the extractor out of adjudication entirely
	hideExtractor bool
}

type exclusions struct {
	versions  map[int64]bool
	companies map[string]bool
}

// loadExclusions collects postings and companies a new draw must avoid, so a
// held-out set shares neither postings nor company writing styles with the
// data the extractor was tuned on.
func loadExclusions(ctx context.Context, pool *pgxpool.Pool, samples string, llm bool) (exclusions, error) {
	ex := exclusions{versions: map[int64]bool{}, companies: map[string]bool{}}
	for _, p := range strings.Split(samples, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return ex, err
		}
		var s Sample
		if err := json.Unmarshal(data, &s); err != nil {
			return ex, fmt.Errorf("%s: %w", p, err)
		}
		for _, it := range s.Items {
			ex.versions[it.VersionID] = true
			ex.companies[it.Company] = true
		}
	}
	if llm {
		rows, err := pool.Query(ctx, `SELECT DISTINCT e.job_version_id, c.name FROM skills.llm_extractions e
			JOIN ingestion.job_versions v ON v.id = e.job_version_id
			JOIN ingestion.jobs j ON j.id = v.job_id
			JOIN ingestion.companies c ON c.id = j.company_id`)
		if err != nil {
			return ex, err
		}
		for rows.Next() {
			var v int64
			var c string
			if err := rows.Scan(&v, &c); err != nil {
				return ex, err
			}
			ex.versions[v] = true
			ex.companies[c] = true
		}
		if err := rows.Err(); err != nil {
			return ex, err
		}
	}
	return ex, nil
}

func main() {
	dir := flag.String("dir", "../data/eval", "directory for sample.json and labels.jsonl")
	taxPath := flag.String("taxonomy", "../data/skills/taxonomy.yaml", "taxonomy file")
	n := flag.Int("n", 50, "sample size (first run only)")
	seed := flag.String("seed", "skillradar-eval-v1", "sampling seed (first run only)")
	addr := flag.String("addr", "localhost:8090", "listen address (localhost only)")
	prelabelPath := flag.String("prelabels", "", "review mode: model pre-labels (jsonl) to adjudicate against the extractor")
	humanPath := flag.String("human", "", "adjudication mode: human labels (jsonl); requires -prelabels")
	outName := flag.String("out", "", "labels file name inside -dir (default labels.jsonl, gold.jsonl in adjudication mode)")
	exclude := flag.String("exclude", "", "comma-separated sample.json files whose postings and companies a new draw must avoid")
	excludeLLM := flag.Bool("exclude-llm", false, "a new draw also avoids postings (and their companies) used for LLM skill discovery")
	hideExt := flag.Bool("hide-extractor", false, "adjudication without the extractor's output (unbiased gold set)")
	flag.Parse()
	if *humanPath != "" && *prelabelPath == "" {
		log.Fatal("-human requires -prelabels (the second annotator)")
	}
	if *outName == "" {
		*outName = "labels.jsonl"
		if *humanPath != "" {
			*outName = "gold.jsonl"
		}
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	must(err)
	defer pool.Close()
	tax, err := skills.LoadTaxonomy(*taxPath)
	must(err)
	must(os.MkdirAll(*dir, 0o755))

	a := &app{pool: pool, tax: tax, labelsPath: filepath.Join(*dir, *outName), labels: map[int64]Label{}, hideExtractor: *hideExt}
	samplePath := filepath.Join(*dir, "sample.json")
	if data, err := os.ReadFile(samplePath); err == nil {
		must(json.Unmarshal(data, &a.sample))
		log.Printf("loaded existing sample: %d items", len(a.sample.Items))
	} else {
		ex, err := loadExclusions(ctx, pool, *exclude, *excludeLLM)
		must(err)
		a.sample, err = drawSample(ctx, pool, *n, *seed, ex)
		must(err)
		log.Printf("excluded %d postings and %d companies from the draw", len(ex.versions), len(ex.companies))
		data, _ := json.MarshalIndent(a.sample, "", "  ")
		must(os.WriteFile(samplePath, append(data, '\n'), 0o644))
		log.Printf("drew new sample: %d items -> %s", len(a.sample.Items), samplePath)
	}
	must(a.loadLabels())
	if *prelabelPath != "" {
		pl, err := readLabels(*prelabelPath)
		must(err)
		a.prelabels = pl
		log.Printf("review mode: %d pre-labels from %s", len(pl), *prelabelPath)
	}
	if *humanPath != "" {
		h, err := readLabels(*humanPath)
		must(err)
		a.human = h
		log.Printf("adjudication mode: %d human labels from %s -> %s", len(h), *humanPath, a.labelsPath)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(indexHTML)
	})
	mux.HandleFunc("GET /api/taxonomy", a.taxonomy)
	mux.HandleFunc("GET /api/items", a.items)
	mux.HandleFunc("GET /api/items/{i}", a.item)
	mux.HandleFunc("PUT /api/items/{i}/label", a.saveLabel)
	log.Printf("labeler on http://%s  (%d/%d labeled)", *addr, len(a.labels), len(a.sample.Items))
	must(http.ListenAndServe(*addr, mux))
}

// drawSample picks tech postings with readable length, at most 2 per
// company: 30% entry-level (intern / new grad), the rest proportional to role
// family with at least 2 per family. Ordering by md5(seed || id) makes the
// draw reproducible.
func drawSample(ctx context.Context, pool *pgxpool.Pool, n int, seed string, ex exclusions) (Sample, error) {
	rows, err := pool.Query(ctx, `SELECT v.id, j.id, c.name, v.title, p.family, p.level, v.content_hash
		FROM ingestion.jobs j
		JOIN ingestion.companies c ON c.id = j.company_id
		JOIN ingestion.job_versions v ON v.job_id = j.id AND v.version_no = j.current_version
		JOIN skills.job_profiles p ON p.job_version_id = v.id
		WHERE j.status = 'OPEN' AND p.is_tech AND length(v.description_text) BETWEEN 800 AND 12000
		ORDER BY md5($1 || v.id::text)`, seed)
	if err != nil {
		return Sample{}, err
	}
	var pool_ []SampleItem
	for rows.Next() {
		var s SampleItem
		if err := rows.Scan(&s.VersionID, &s.JobID, &s.Company, &s.Title, &s.Family, &s.Level, &s.ContentHash); err != nil {
			return Sample{}, err
		}
		pool_ = append(pool_, s)
	}
	if err := rows.Err(); err != nil {
		return Sample{}, err
	}

	perCompany := map[string]int{}
	taken := map[int64]bool{}
	var out []SampleItem
	take := func(pred func(SampleItem) bool, quota int) {
		for _, s := range pool_ {
			if quota == 0 {
				return
			}
			if taken[s.VersionID] || perCompany[s.Company] >= 2 || ex.versions[s.VersionID] || ex.companies[s.Company] || !pred(s) {
				continue
			}
			taken[s.VersionID] = true
			perCompany[s.Company]++
			out = append(out, s)
			quota--
		}
	}

	entry := int(math.Round(0.3 * float64(n)))
	take(func(s SampleItem) bool { return s.Level == "intern" || s.Level == "new_grad" }, entry)

	famCount := map[string]int{}
	for _, s := range pool_ {
		famCount[s.Family]++
	}
	fams := make([]string, 0, len(famCount))
	for f := range famCount {
		fams = append(fams, f)
	}
	sort.Strings(fams)
	rest := n - len(out)
	total := len(pool_)
	for _, f := range fams {
		q := max(2, int(math.Round(float64(rest)*float64(famCount[f])/float64(total))))
		take(func(s SampleItem) bool { return s.Family == f }, min(q, n-len(out)))
	}
	take(func(SampleItem) bool { return true }, n-len(out)) // fill rounding gaps
	return Sample{CreatedAt: time.Now().UTC().Format(time.RFC3339), Seed: seed, Items: out}, nil
}

func (a *app) loadLabels() error {
	l, err := readLabels(a.labelsPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err == nil {
		a.labels = l
	}
	return err
}

func readLabels(path string) (map[int64]Label, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := map[int64]Label{}
	for i, line := range splitLines(data) {
		var l Label
		if err := json.Unmarshal(line, &l); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", path, i+1, err)
		}
		out[l.VersionID] = l
	}
	return out, nil
}

// ReviewRow compares the model pre-label (and, when adjudicating, the human
// label) with the dictionary extractor.
type ReviewRow struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	ModelReq     string `json:"model_req"` // "" = not labeled by the model
	ModelUnsure  bool   `json:"model_unsure"`
	HumanReq     string `json:"human_req,omitempty"` // adjudication mode only
	HumanUnsure  bool   `json:"human_unsure,omitempty"`
	ExtractorReq string `json:"extractor_req"` // "" = not found by the extractor
	Agree        bool   `json:"agree"`
	// Accept is the label taken without review when Agree is true ("" = absent).
	Accept string `json:"accept"`
}

func (a *app) review(ctx context.Context, versionID int64) (Label, []ReviewRow, error) {
	pre := a.prelabels[versionID]
	query := `SELECT skill_id, requirement FROM skills.job_skills WHERE job_version_id = $1`
	if a.hideExtractor {
		query += ` AND false`
	}
	rows, err := a.pool.Query(ctx, query, versionID)
	if err != nil {
		return pre, nil, err
	}
	ext := map[string]string{}
	for rows.Next() {
		var id, req string
		if err := rows.Scan(&id, &req); err != nil {
			return pre, nil, err
		}
		ext[id] = req
	}
	if err := rows.Err(); err != nil {
		return pre, nil, err
	}
	byID := map[string]*ReviewRow{}
	get := func(id string) *ReviewRow {
		if r := byID[id]; r != nil {
			return r
		}
		name := id
		if s, ok := a.tax.Get(id); ok {
			name = s.Name
		}
		byID[id] = &ReviewRow{ID: id, Name: name}
		return byID[id]
	}
	for _, s := range pre.Skills {
		r := get(s.ID)
		r.ModelReq, r.ModelUnsure = s.Req, s.Unsure
	}
	for id, req := range ext {
		get(id).ExtractorReq = req
	}
	if a.human != nil {
		for _, s := range a.human[versionID].Skills {
			r := get(s.ID)
			r.HumanReq, r.HumanUnsure = s.Req, s.Unsure
		}
	}
	out := make([]ReviewRow, 0, len(byID))
	for _, r := range byID {
		if a.human != nil {
			// The two annotators decide; the extractor only adds candidates
			// that both of them may have overlooked, so an extractor-only row
			// is still reviewed.
			r.Agree = r.HumanReq == r.ModelReq && !r.HumanUnsure && !r.ModelUnsure && (r.HumanReq != "" || r.ExtractorReq == "")
			r.Accept = r.HumanReq
		} else {
			r.Agree = r.ModelReq == r.ExtractorReq && !r.ModelUnsure
			r.Accept = r.ModelReq
		}
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Agree != out[j].Agree {
			return !out[i].Agree
		}
		return out[i].Name < out[j].Name
	})
	return pre, out, nil
}

// writeLabels rewrites the file in sample order, atomically.
func (a *app) writeLabels() error {
	var buf []byte
	for _, it := range a.sample.Items {
		if l, ok := a.labels[it.VersionID]; ok {
			b, _ := json.Marshal(l)
			buf = append(append(buf, b...), '\n')
		}
	}
	tmp := a.labelsPath + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, a.labelsPath)
}

func (a *app) taxonomy(w http.ResponseWriter, _ *http.Request) {
	type sk struct {
		ID       string   `json:"id"`
		Name     string   `json:"name"`
		Category string   `json:"category"`
		Parent   string   `json:"parent,omitempty"`
		Terms    []string `json:"terms"`
	}
	out := make([]sk, 0, len(a.tax.Skills))
	for _, s := range a.tax.Skills {
		terms := append(append(append([]string{}, s.Aliases...), s.Case...), s.Ctx...)
		out = append(out, sk{ID: s.ID, Name: s.Name, Category: a.tax.Categories[s.Category], Parent: s.Parent, Terms: terms})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	writeJSON(w, map[string]any{"version": a.tax.Version, "skills": out})
}

func (a *app) items(w http.ResponseWriter, _ *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	type row struct {
		SampleItem
		Status string `json:"status"`
	}
	out := make([]row, len(a.sample.Items))
	for i, it := range a.sample.Items {
		out[i] = row{SampleItem: it, Status: a.labels[it.VersionID].Status}
	}
	writeJSON(w, out)
}

func (a *app) index(w http.ResponseWriter, r *http.Request) (int, bool) {
	i, err := strconv.Atoi(r.PathValue("i"))
	if err != nil || i < 0 || i >= len(a.sample.Items) {
		http.Error(w, "bad index", http.StatusBadRequest)
		return 0, false
	}
	return i, true
}

func (a *app) item(w http.ResponseWriter, r *http.Request) {
	i, ok := a.index(w, r)
	if !ok {
		return
	}
	it := a.sample.Items[i]
	var text string
	if err := a.pool.QueryRow(r.Context(), `SELECT description_text FROM ingestion.job_versions WHERE id = $1`, it.VersionID).Scan(&text); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	sum := sha256.Sum256([]byte(text))
	a.mu.Lock()
	label, has := a.labels[it.VersionID]
	a.mu.Unlock()
	resp := map[string]any{"index": i, "item": it, "text": text, "text_sha": hex.EncodeToString(sum[:8]),
		"label": label, "has_label": has, "review": a.prelabels != nil, "adjudicate": a.human != nil, "hide_extractor": a.hideExtractor}
	if a.human != nil {
		resp["human"] = a.human[it.VersionID]
	}
	if a.prelabels != nil {
		pre, rows, err := a.review(r.Context(), it.VersionID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		resp["prelabel"], resp["rows"] = pre, rows
	}
	writeJSON(w, resp)
}

func (a *app) saveLabel(w http.ResponseWriter, r *http.Request) {
	i, ok := a.index(w, r)
	if !ok {
		return
	}
	var l Label
	if err := json.NewDecoder(r.Body).Decode(&l); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if l.Status != "done" && l.Status != "skipped" {
		http.Error(w, "status must be done or skipped", http.StatusBadRequest)
		return
	}
	seen := map[string]bool{}
	for _, s := range l.Skills {
		if _, ok := a.tax.Get(s.ID); !ok || seen[s.ID] {
			http.Error(w, "unknown or duplicate skill "+s.ID, http.StatusBadRequest)
			return
		}
		if s.Req != "required" && s.Req != "preferred" && s.Req != "mentioned" {
			http.Error(w, "bad requirement for "+s.ID, http.StatusBadRequest)
			return
		}
		seen[s.ID] = true
	}
	it := a.sample.Items[i]
	l.VersionID, l.ContentHash, l.Taxonomy = it.VersionID, it.ContentHash, a.tax.Version
	l.Annotator = "human"
	if a.prelabels != nil {
		l.Annotator = "claude+human"
		if a.human != nil {
			l.Annotator = "adjudicated"
		}
		_, rows, err := a.review(r.Context(), it.VersionID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		st := &ReviewStats{}
		final := map[string]LabeledSkill{}
		for _, s := range l.Skills {
			final[s.ID] = s
		}
		for _, row := range rows {
			if !row.Agree {
				st.Disagreements++
			}
			base := row.ModelReq // adjudication: changes are counted against the human's labels
			if a.human != nil {
				base = row.HumanReq
			}
			if base != "" {
				st.ModelSkills++
			}
			f, inFinal := final[row.ID]
			if (base == "") == inFinal || (inFinal && f.Req != base) {
				st.ChangedSkills++
			}
		}
		for id := range final { // skills added that neither source had
			found := false
			for _, row := range rows {
				found = found || row.ID == id
			}
			if !found {
				st.ChangedSkills++
			}
		}
		l.Review = st
	}
	l.LabeledAt = time.Now().UTC().Format(time.RFC3339)
	a.mu.Lock()
	a.labels[it.VersionID] = l
	err := a.writeLabels()
	n := len(a.labels)
	a.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"saved": true, "labeled": n, "total": len(a.sample.Items)})
}

func splitLines(b []byte) [][]byte {
	var out [][]byte
	start := 0
	for i, c := range b {
		if c == '\n' {
			if i > start {
				out = append(out, b[start:i])
			}
			start = i + 1
		}
	}
	if start < len(b) {
		out = append(out, b[start:])
	}
	return out
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
