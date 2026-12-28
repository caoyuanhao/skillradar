package store

import (
	"context"
	"testing"

	"skillradar/ingestion/internal/classify"
	"skillradar/ingestion/internal/skills"
)

const taxV1 = `
categories: {language: Languages, cloud: Cloud}
skills:
  - {id: python, name: Python, cat: language}
  - {id: go, name: Go, cat: language, aliases: [golang]}
  - {id: aws, name: AWS, cat: cloud}
`

func extractAll(t *testing.T, s *Store, ex *skills.Extractor) int {
	t.Helper()
	ctx := context.Background()
	vs, err := s.StaleVersions(ctx, ex.Taxonomy().Version, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	var xs []Extraction
	for _, v := range vs {
		xs = append(xs, Extraction{Version: v, Class: classify.Title(v.Title, v.Department),
			Result: ex.Extract(v.Text), TaxonomyVersion: ex.Taxonomy().Version})
	}
	if err := s.SaveExtractions(ctx, xs); err != nil {
		t.Fatal(err)
	}
	return len(xs)
}

func TestSkillExtractionStorage(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	c := seedCompany(t, s)
	sync(t, s, c,
		job("a", "Software Engineer Intern", "<h3>Requirements</h3><ul><li>Python</li><li>Golang</li></ul><p>AWS is a plus</p>"),
		job("b", "Backend Engineer", "<h3>Requirements</h3><ul><li>Golang and AWS</li></ul>"),
		job("c", "Account Executive", "<p>Sell our Python product</p>"))

	tax1, err := skills.ParseTaxonomy([]byte(taxV1))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SyncTaxonomy(ctx, tax1); err != nil {
		t.Fatal(err)
	}
	ex1 := skills.NewExtractor(tax1)
	if n := extractAll(t, s, ex1); n != 3 {
		t.Fatalf("extracted %d versions, want 3", n)
	}
	if n, _ := s.CountStale(ctx, tax1.Version); n != 0 {
		t.Fatalf("stale after extraction = %d", n)
	}

	a := jobByExternal(t, s, "a")
	p, err := s.JobProfileCurrent(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Level != "intern" || p.Family != "software" || !p.IsTech || len(p.Skills) != 3 {
		t.Fatalf("profile a = %+v", p)
	}
	req := map[string]string{}
	for _, sk := range p.Skills {
		req[sk.SkillID] = sk.Requirement
	}
	if req["python"] != "required" || req["go"] != "required" || req["aws"] != "mentioned" && req["aws"] != "preferred" {
		t.Errorf("requirements = %v", req)
	}

	// idempotent: saving the same versions again must not duplicate rows
	vs, _ := s.StaleVersions(ctx, "other-version", 0, 100)
	var xs []Extraction
	for _, v := range vs {
		xs = append(xs, Extraction{Version: v, Class: classify.Title(v.Title, v.Department), Result: ex1.Extract(v.Text), TaxonomyVersion: tax1.Version})
	}
	if err := s.SaveExtractions(ctx, xs); err != nil {
		t.Fatal(err)
	}
	var rows int
	_ = s.Pool().QueryRow(ctx, `SELECT count(*) FROM skills.job_skills`).Scan(&rows)
	if rows != 6 { // a: python, go, aws; b: go, aws; c (sales): python
		t.Fatalf("job_skills rows = %d, want 6", rows)
	}

	// top skills over tech postings only (the sales posting is excluded)
	total, top, err := s.TopSkills(ctx, SkillFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(top) == 0 || top[0].Postings != 2 {
		t.Fatalf("top skills: total=%d %+v", total, top)
	}
	if _, req, _ := s.TopSkills(ctx, SkillFilter{MinReq: "required", Level: "intern"}); len(req) != 2 {
		t.Errorf("intern required skills = %+v", req)
	}

	// taxonomy change: every version becomes stale; removed skill cascades away
	tax2, _ := skills.ParseTaxonomy([]byte(taxV1 + "  - {id: kubernetes, name: Kubernetes, cat: cloud}\n"))
	if n, _ := s.CountStale(ctx, tax2.Version); n != 3 {
		t.Fatalf("after taxonomy change stale = %d, want 3", n)
	}
	tax3, _ := skills.ParseTaxonomy([]byte(`
categories: {language: Languages}
skills:
  - {id: python, name: Python, cat: language}
`))
	if err := s.SyncTaxonomy(ctx, tax3); err != nil {
		t.Fatal(err)
	}
	_ = s.Pool().QueryRow(ctx, `SELECT count(*) FROM skills.job_skills WHERE skill_id <> 'python'`).Scan(&rows)
	if rows != 0 {
		t.Fatalf("rows of removed skills remain: %d", rows)
	}
}

// The newest taxonomy_versions row is the taxonomy in use (the trends build
// waits until every profile carries it), also after switching back.
func TestCurrentTaxonomyIsTheLastLoaded(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	tax1, _ := skills.ParseTaxonomy([]byte(taxV1))
	tax2, _ := skills.ParseTaxonomy([]byte(taxV1 + "  - {id: kubernetes, name: Kubernetes, cat: cloud}\n"))
	current := func() string {
		var v string
		if err := s.Pool().QueryRow(ctx, `SELECT version FROM skills.taxonomy_versions
			ORDER BY loaded_at DESC LIMIT 1`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, tax := range []*skills.Taxonomy{tax1, tax2, tax1} {
		if err := s.SyncTaxonomy(ctx, tax); err != nil {
			t.Fatal(err)
		}
		if got := current(); got != tax.Version {
			t.Fatalf("current = %s, want %s", got, tax.Version)
		}
	}
}
