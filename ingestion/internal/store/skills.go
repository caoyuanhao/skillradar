package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"skillradar/ingestion/internal/classify"
	"skillradar/ingestion/internal/skills"
)

// SyncTaxonomy makes skills.categories / skills.skills mirror the taxonomy
// file. Skills removed from the file are deleted, which cascades to their
// job_skills rows (those versions are re-extracted anyway because the
// taxonomy version changed).
func (s *Store) SyncTaxonomy(ctx context.Context, tax *skills.Taxonomy) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	b := &pgx.Batch{}
	catIDs := make([]string, 0, len(tax.Categories))
	for id, name := range tax.Categories {
		catIDs = append(catIDs, id)
		b.Queue(`INSERT INTO skills.categories (id, name) VALUES ($1, $2)
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name`, id, name)
	}
	ids := make([]string, 0, len(tax.Skills))
	for _, sk := range tax.Skills {
		ids = append(ids, sk.ID)
		var parent *string
		if sk.Parent != "" {
			p := sk.Parent
			parent = &p
		}
		b.Queue(`INSERT INTO skills.skills (id, name, category, parent_id) VALUES ($1, $2, $3, $4)
			ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name, category = EXCLUDED.category,
			parent_id = EXCLUDED.parent_id`, sk.ID, sk.Name, sk.Category, parent)
	}
	b.Queue(`DELETE FROM skills.skills WHERE NOT (id = ANY($1))`, ids)
	b.Queue(`DELETE FROM skills.categories WHERE NOT (id = ANY($1))`, catIDs)
	// loaded_at is refreshed on every load: the newest row is the taxonomy in
	// use, which the trends build compares the corpus against (switching back
	// to an earlier taxonomy makes that one current again).
	b.Queue(`INSERT INTO skills.taxonomy_versions (version, skill_count, loaded_at) VALUES ($1, $2, now())
		ON CONFLICT (version) DO UPDATE SET loaded_at = now()`, tax.Version, len(tax.Skills))
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return fmt.Errorf("sync taxonomy: %w", err)
	}
	return tx.Commit(ctx)
}

// VersionText is a job version to extract.
type VersionText struct {
	VersionID  int64
	JobID      int64
	CompanyID  int64
	Title      string
	Department string
	Text       string
}

const versionTextCols = `v.id, v.job_id, j.company_id, v.title, j.department, v.description_text`

// StaleVersions pages (keyset on version id) through versions that were
// never extracted or were extracted with another taxonomy version.
func (s *Store) StaleVersions(ctx context.Context, taxonomyVersion string, afterID int64, limit int) ([]VersionText, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+versionTextCols+`
		FROM ingestion.job_versions v
		JOIN ingestion.jobs j ON j.id = v.job_id
		LEFT JOIN skills.job_profiles p ON p.job_version_id = v.id
		WHERE v.id > $2 AND (p.job_version_id IS NULL OR p.taxonomy_version <> $1)
		ORDER BY v.id LIMIT $3`, taxonomyVersion, afterID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (VersionText, error) { return scanVersionText(r) })
}

func (s *Store) CountStale(ctx context.Context, taxonomyVersion string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM ingestion.job_versions v
		LEFT JOIN skills.job_profiles p ON p.job_version_id = v.id
		WHERE p.job_version_id IS NULL OR p.taxonomy_version <> $1`, taxonomyVersion).Scan(&n)
	return n, err
}

// VersionByNumber loads one version (used by the event consumer).
func (s *Store) VersionByNumber(ctx context.Context, jobID int64, versionNo int) (VersionText, error) {
	v, err := scanVersionText(s.pool.QueryRow(ctx, `SELECT `+versionTextCols+`
		FROM ingestion.job_versions v JOIN ingestion.jobs j ON j.id = v.job_id
		WHERE v.job_id = $1 AND v.version_no = $2`, jobID, versionNo))
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrNotFound
	}
	return v, err
}

func scanVersionText(r pgx.Row) (VersionText, error) {
	var v VersionText
	err := r.Scan(&v.VersionID, &v.JobID, &v.CompanyID, &v.Title, &v.Department, &v.Text)
	return v, err
}

// CompanyCurrentTexts returns the current description of each open job of a
// company: the corpus boilerplate detection runs on.
func (s *Store) CompanyCurrentTexts(ctx context.Context, companyID int64) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT v.description_text FROM ingestion.jobs j
		JOIN ingestion.job_versions v ON v.job_id = j.id AND v.version_no = j.current_version
		WHERE j.company_id = $1 AND j.status = 'OPEN'`, companyID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// Extraction is the outcome for one version.
type Extraction struct {
	Version         VersionText
	Class           classify.Result
	Result          skills.Result
	TaxonomyVersion string
}

// SaveExtractions replaces the profile and skill rows of each version in
// one transaction (idempotent: safe to re-run for the same versions).
func (s *Store) SaveExtractions(ctx context.Context, xs []Extraction) error {
	if len(xs) == 0 {
		return nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	ids := make([]int64, len(xs))
	for i, x := range xs {
		ids[i] = x.Version.VersionID
	}
	if _, err := tx.Exec(ctx, `DELETE FROM skills.job_skills WHERE job_version_id = ANY($1)`, ids); err != nil {
		return err
	}

	now := time.Now().UTC()
	b := &pgx.Batch{}
	var skillRows [][]any
	for _, x := range xs {
		b.Queue(`INSERT INTO skills.job_profiles (job_version_id, job_id, company_id, level, family, is_tech,
			level_rule, family_rule, min_years, skill_count, boilerplate_dropped, taxonomy_version, extracted_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
			ON CONFLICT (job_version_id) DO UPDATE SET level = EXCLUDED.level, family = EXCLUDED.family,
			is_tech = EXCLUDED.is_tech, level_rule = EXCLUDED.level_rule, family_rule = EXCLUDED.family_rule,
			min_years = EXCLUDED.min_years, skill_count = EXCLUDED.skill_count,
			boilerplate_dropped = EXCLUDED.boilerplate_dropped, taxonomy_version = EXCLUDED.taxonomy_version,
			extracted_at = EXCLUDED.extracted_at`,
			x.Version.VersionID, x.Version.JobID, x.Version.CompanyID, string(x.Class.Level), string(x.Class.Family),
			x.Class.Family.Tech(), x.Class.LevelRule, x.Class.FamilyRule, x.Result.MinYears, len(x.Result.Hits),
			x.Result.BoilerplateDropped, x.TaxonomyVersion, now)
		for _, h := range x.Result.Hits {
			skillRows = append(skillRows, []any{x.Version.VersionID, h.SkillID, string(h.Requirement), h.Mentions, h.FirstOffset})
		}
	}
	if err := tx.SendBatch(ctx, b).Close(); err != nil {
		return fmt.Errorf("save profiles: %w", err)
	}
	if len(skillRows) > 0 {
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"skills", "job_skills"},
			[]string{"job_version_id", "skill_id", "requirement", "mentions", "first_offset"},
			pgx.CopyFromRows(skillRows)); err != nil {
			return fmt.Errorf("copy job_skills: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// JobSkill is a skill of a job's current version (API view).
type JobSkill struct {
	SkillID     string `json:"skill_id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Requirement string `json:"requirement"`
	Mentions    int    `json:"mentions"`
}

type JobProfile struct {
	JobID           int64      `json:"job_id"`
	Version         int        `json:"version"`
	Level           string     `json:"level"`
	Family          string     `json:"family"`
	IsTech          bool       `json:"is_tech"`
	MinYears        *int       `json:"min_years"`
	TaxonomyVersion string     `json:"taxonomy_version"`
	ExtractedAt     time.Time  `json:"extracted_at"`
	Skills          []JobSkill `json:"skills"`
}

// JobProfileCurrent returns the extraction for a job's current version.
func (s *Store) JobProfileCurrent(ctx context.Context, jobID int64) (JobProfile, error) {
	var p JobProfile
	var versionID int64
	err := s.pool.QueryRow(ctx, `SELECT j.id, j.current_version, v.id, p.level, p.family, p.is_tech,
		p.min_years, p.taxonomy_version, p.extracted_at
		FROM ingestion.jobs j
		JOIN ingestion.job_versions v ON v.job_id = j.id AND v.version_no = j.current_version
		JOIN skills.job_profiles p ON p.job_version_id = v.id WHERE j.id = $1`, jobID).
		Scan(&p.JobID, &p.Version, &versionID, &p.Level, &p.Family, &p.IsTech, &p.MinYears, &p.TaxonomyVersion, &p.ExtractedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	rows, err := s.pool.Query(ctx, `SELECT js.skill_id, sk.name, sk.category, js.requirement, js.mentions
		FROM skills.job_skills js JOIN skills.skills sk ON sk.id = js.skill_id
		WHERE js.job_version_id = $1
		ORDER BY CASE js.requirement WHEN 'required' THEN 0 WHEN 'preferred' THEN 1 ELSE 2 END, js.first_offset`, versionID)
	if err != nil {
		return p, err
	}
	p.Skills, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (JobSkill, error) {
		var js JobSkill
		err := r.Scan(&js.SkillID, &js.Name, &js.Category, &js.Requirement, &js.Mentions)
		return js, err
	})
	return p, err
}

// SkillCount is one row of the top-skills view.
type SkillCount struct {
	SkillID   string  `json:"skill_id"`
	Name      string  `json:"name"`
	Category  string  `json:"category"`
	Postings  int     `json:"postings"`
	Share     float64 `json:"share"`
	Required  int     `json:"required"`
	Preferred int     `json:"preferred"`
}

type SkillFilter struct {
	Family   string // "" = all tech families
	Level    string
	Category string
	MinReq   string // "required" -> only required; "preferred" -> required+preferred; "" -> any
	Limit    int
}

// TopSkills counts skills over the current versions of open postings.
func (s *Store) TopSkills(ctx context.Context, f SkillFilter) (total int, out []SkillCount, err error) {
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 50
	}
	reqs := []string{"required", "preferred", "mentioned"}
	switch f.MinReq {
	case "required":
		reqs = reqs[:1]
	case "preferred":
		reqs = reqs[:2]
	}
	const base = `FROM ingestion.jobs j
		JOIN ingestion.job_versions v ON v.job_id = j.id AND v.version_no = j.current_version
		JOIN skills.job_profiles p ON p.job_version_id = v.id
		WHERE j.status = 'OPEN' AND (($1 = '' AND p.is_tech) OR p.family = $1) AND ($2 = '' OR p.level = $2)`
	if err = s.pool.QueryRow(ctx, `SELECT count(*) `+base, f.Family, f.Level).Scan(&total); err != nil {
		return 0, nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT js.skill_id, sk.name, sk.category, count(*) AS n,
		count(*) FILTER (WHERE js.requirement = 'required'),
		count(*) FILTER (WHERE js.requirement = 'preferred')
		FROM ingestion.jobs j
		JOIN ingestion.job_versions v ON v.job_id = j.id AND v.version_no = j.current_version
		JOIN skills.job_profiles p ON p.job_version_id = v.id
		JOIN skills.job_skills js ON js.job_version_id = v.id
		JOIN skills.skills sk ON sk.id = js.skill_id
		WHERE j.status = 'OPEN' AND (($1 = '' AND p.is_tech) OR p.family = $1) AND ($2 = '' OR p.level = $2)
		  AND ($3 = '' OR sk.category = $3) AND js.requirement = ANY($4)
		GROUP BY js.skill_id, sk.name, sk.category ORDER BY n DESC, js.skill_id LIMIT $5`,
		f.Family, f.Level, f.Category, reqs, f.Limit)
	if err != nil {
		return 0, nil, err
	}
	out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (SkillCount, error) {
		var c SkillCount
		err := r.Scan(&c.SkillID, &c.Name, &c.Category, &c.Postings, &c.Required, &c.Preferred)
		if total > 0 {
			c.Share = float64(c.Postings) / float64(total)
		}
		return c, err
	})
	return total, out, err
}
