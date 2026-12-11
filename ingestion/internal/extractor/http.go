package extractor

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"

	"skillradar/ingestion/internal/skills"
)

// MaxTextBytes caps the text accepted by TextHandler (a long résumé is
// ~20 KB of text).
const MaxTextBytes = 256 << 10

type textRequest struct {
	Text string `json:"text"`
}

// TextSkill is one skill found in free text, with the exact terms that
// matched (for showing the user why it was detected).
type TextSkill struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Category string   `json:"category"`
	Mentions int      `json:"mentions"`
	Terms    []string `json:"terms"`
}

type textResponse struct {
	TaxonomyVersion string      `json:"taxonomy_version"`
	Skills          []TextSkill `json:"skills"`
}

// TextHandler serves POST {"text": "..."} and returns the taxonomy skills
// the dictionary engine finds in it. Requirement levels are not reported:
// they describe job postings, not other documents such as résumés.
func TextHandler(ex *skills.Extractor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, MaxTextBytes+1024)
		var req textRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				http.Error(w, "text too large", http.StatusRequestEntityTooLarge)
				return
			}
			if !errors.Is(err, io.EOF) {
				http.Error(w, "invalid JSON", http.StatusBadRequest)
				return
			}
		}
		if len(req.Text) > MaxTextBytes {
			http.Error(w, "text too large", http.StatusRequestEntityTooLarge)
			return
		}
		res := ex.Extract(req.Text)
		tax := ex.Taxonomy()
		terms := map[string]map[string]bool{}
		for _, m := range res.Mentions {
			if terms[m.SkillID] == nil {
				terms[m.SkillID] = map[string]bool{}
			}
			terms[m.SkillID][m.Term] = true
		}
		out := textResponse{TaxonomyVersion: tax.Version, Skills: []TextSkill{}}
		for _, h := range res.Hits {
			s, ok := tax.Get(h.SkillID)
			if !ok {
				continue
			}
			ts := TextSkill{ID: s.ID, Name: s.Name, Category: s.Category, Mentions: h.Mentions}
			for t := range terms[h.SkillID] {
				ts.Terms = append(ts.Terms, t)
			}
			sort.Strings(ts.Terms)
			out.Skills = append(out.Skills, ts)
		}
		sort.Slice(out.Skills, func(i, j int) bool {
			if out.Skills[i].Mentions != out.Skills[j].Mentions {
				return out.Skills[i].Mentions > out.Skills[j].Mentions
			}
			return out.Skills[i].ID < out.Skills[j].ID
		})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	}
}
