// Command evaluate scores skill extraction against the human-labeled set.
//
//	DATABASE_URL=... go run ./cmd/evaluate \
//	    -gold ../data/eval/gold.jsonl \
//	    -annotator ../data/eval/labels_claude.jsonl \
//	    -out ../docs/eval/skill-extraction-eval.md
//
// Systems compared against the gold labels:
//   - the dictionary extractor (current code + taxonomy, with company
//     boilerplate filtering, run fresh on each posting's text)
//   - optionally a second annotator (e.g. Claude), i.e. inter-annotator agreement
//
// Gold skills marked unsure count neither as misses nor as false positives.
// The report holds skill names and counts only, never posting text;
// -examples prints error contexts to stdout for local debugging.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/ingestion/internal/skills"
	"skillradar/ingestion/internal/store"
)

type labeledSkill struct {
	ID     string `json:"id"`
	Req    string `json:"req"`
	Unsure bool   `json:"unsure"`
}

type label struct {
	VersionID int64          `json:"version_id"`
	Status    string         `json:"status"`
	Skills    []labeledSkill `json:"skills"`
	Missing   []string       `json:"missing"`
}

func readLabels(path string) (map[int64]label, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[int64]label{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		var l label
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out[l.VersionID] = l
	}
	return out, sc.Err()
}

// pred is one system's skills for a posting: id -> requirement.
type pred map[string]string

type counts struct{ tp, fp, fn int }

func (c counts) p() float64 { return ratio(c.tp, c.tp+c.fp) }
func (c counts) r() float64 { return ratio(c.tp, c.tp+c.fn) }
func (c counts) f1() float64 {
	p, r := c.p(), c.r()
	if p+r == 0 {
		return 0
	}
	return 2 * p * r / (p + r)
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

type result struct {
	name      string
	strict    counts
	lenient   counts
	reqTotal  int
	reqSame   int
	reqMatrix map[[2]string]int
	byCat     map[string]*counts
	fnSkills  map[string]int
	fpSkills  map[string]int
	unsureHit int // gold-unsure skills the system also produced (ignored in scoring)
}

// related: same skill, or one is the other's ancestor (Next.js ~ React).
func related(tax *skills.Taxonomy, a, b string) bool {
	if a == b {
		return true
	}
	isAncestor := func(x, y string) bool { // x ancestor of y
		for s, ok := tax.Get(y); ok && s.Parent != ""; s, ok = tax.Get(s.Parent) {
			if s.Parent == x {
				return true
			}
		}
		return false
	}
	return isAncestor(a, b) || isAncestor(b, a)
}

func score(name string, tax *skills.Taxonomy, gold map[int64]label, preds map[int64]pred) *result {
	r := &result{name: name, reqMatrix: map[[2]string]int{}, byCat: map[string]*counts{},
		fnSkills: map[string]int{}, fpSkills: map[string]int{}}
	cat := func(id string) *counts {
		c := "unknown"
		if s, ok := tax.Get(id); ok {
			c = s.Category
		}
		if r.byCat[c] == nil {
			r.byCat[c] = &counts{}
		}
		return r.byCat[c]
	}
	for v, g := range gold {
		p := preds[v]
		sure, unsure := map[string]string{}, map[string]bool{}
		for _, s := range g.Skills {
			if s.Unsure {
				unsure[s.ID] = true
			} else {
				sure[s.ID] = s.Req
			}
		}
		// strict
		for id, req := range sure {
			if preq, ok := p[id]; ok {
				r.strict.tp++
				cat(id).tp++
				r.reqTotal++
				r.reqMatrix[[2]string{req, preq}]++
				if req == preq {
					r.reqSame++
				}
			} else {
				r.strict.fn++
				cat(id).fn++
				r.fnSkills[id]++
			}
		}
		for id := range p {
			if _, ok := sure[id]; ok {
				continue
			}
			if unsure[id] {
				r.unsureHit++
				continue
			}
			r.strict.fp++
			cat(id).fp++
			r.fpSkills[id]++
		}
		// lenient: parent/child counts as a match (each side matched at most once)
		usedPred := map[string]bool{}
		for id := range sure {
			hit := ""
			for pid := range p {
				if !usedPred[pid] && related(tax, id, pid) {
					hit = pid
					if pid == id {
						break
					}
				}
			}
			if hit != "" {
				usedPred[hit] = true
				r.lenient.tp++
			} else {
				r.lenient.fn++
			}
		}
		for pid := range p {
			if usedPred[pid] || unsure[pid] {
				continue
			}
			ok := false
			for id := range unsure {
				ok = ok || related(tax, id, pid)
			}
			if !ok {
				r.lenient.fp++
			}
		}
	}
	return r
}

func main() {
	goldPath := flag.String("gold", "../data/eval/labels.jsonl", "gold labels (human)")
	annotPath := flag.String("annotator", "", "optional second annotator to compare (e.g. ../data/eval/labels_claude.jsonl)")
	taxPath := flag.String("taxonomy", "../data/skills/taxonomy.yaml", "taxonomy")
	outPath := flag.String("out", "", "write a Markdown report here")
	examples := flag.Int("examples", 0, "print up to N error contexts per system to stdout")
	levels := flag.Bool("levels", false, "print every requirement-level mismatch with its section and heading (local debugging)")
	labelTaxPath := flag.String("label-taxonomy", "", "taxonomy the gold set was labeled with; skills added later are not scored (reported separately)")
	flag.Parse()

	ctx := context.Background()
	tax, err := skills.LoadTaxonomy(*taxPath)
	must(err)
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	must(err)
	defer pool.Close()
	st := store.New(pool)

	all, err := readLabels(*goldPath)
	must(err)
	gold := map[int64]label{}
	skipped := 0
	for v, l := range all {
		if l.Status == "done" {
			gold[v] = l
		} else {
			skipped++
		}
	}
	if len(gold) == 0 {
		log.Fatal("no gold labels with status done")
	}

	// Extractor predictions, run fresh with company boilerplate.
	ex := skills.NewExtractor(tax)
	texts := map[int64]string{}
	extPreds := map[int64]pred{}
	extMentions := map[int64][]skills.Mention{}
	bpCache := map[int64]skills.Boilerplate{}
	for v := range gold {
		var text string
		var company int64
		must(pool.QueryRow(ctx, `SELECT v.description_text, j.company_id FROM ingestion.job_versions v
			JOIN ingestion.jobs j ON j.id = v.job_id WHERE v.id = $1`, v).Scan(&text, &company))
		texts[v] = text
		bp, ok := bpCache[company]
		if !ok {
			ts, err := st.CompanyCurrentTexts(ctx, company)
			must(err)
			bp = skills.BuildBoilerplate(ts)
			bpCache[company] = bp
		}
		p := pred{}
		res := ex.ExtractWith(text, bp)
		extMentions[v] = res.Mentions
		for _, h := range res.Hits {
			p[h.SkillID] = string(h.Requirement)
		}
		extPreds[v] = p
	}
	newSkills := ""
	if *labelTaxPath != "" {
		labelTax, err := skills.LoadTaxonomy(*labelTaxPath)
		must(err)
		newSkills = dropNewSkills(tax, labelTax, gold, extPreds)
	}
	results := []*result{score("Dictionary extractor", tax, gold, extPreds)}

	var annot map[int64]label
	if *annotPath != "" {
		annot, err = readLabels(*annotPath)
		must(err)
		ap := map[int64]pred{}
		for v := range gold {
			p := pred{}
			if l, ok := annot[v]; ok && l.Status == "done" {
				for _, s := range l.Skills {
					p[s.ID] = s.Req
				}
			}
			ap[v] = p
		}
		results = append(results, score("Second annotator (Claude)", tax, gold, ap))
	}

	// taxonomy coverage: share of gold skills that exist in the taxonomy
	inTax, outTax, unsureN := 0, 0, 0
	missingTerms := map[string]int{}
	for _, l := range gold {
		for _, s := range l.Skills {
			if s.Unsure {
				unsureN++
			} else {
				inTax++
			}
		}
		for _, m := range splitMissing(l.Missing) {
			outTax++
			missingTerms[strings.ToLower(m)]++
		}
	}

	report := render(results, tax, len(gold), skipped, inTax, outTax, unsureN, missingTerms, annot, all) + newSkills
	fmt.Print(report)
	if *outPath != "" {
		must(os.WriteFile(*outPath, []byte(report), 0o644))
		fmt.Printf("\nreport written to %s\n", *outPath)
	}
	if *levels {
		printLevels(gold, extPreds, extMentions, texts)
	}
	if *examples > 0 {
		printExamples(tax, gold, extPreds, texts, *examples)
	}
}

func top(m map[string]int, n int, tax *skills.Taxonomy) string {
	type kv struct {
		k string
		v int
	}
	var xs []kv
	for k, v := range m {
		xs = append(xs, kv{k, v})
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i].v > xs[j].v || xs[i].v == xs[j].v && xs[i].k < xs[j].k })
	var parts []string
	for i, x := range xs {
		if i >= n {
			break
		}
		name := x.k
		if s, ok := tax.Get(x.k); ok {
			name = s.Name
		}
		parts = append(parts, fmt.Sprintf("%s (%d)", name, x.v))
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, ", ")
}

func render(rs []*result, tax *skills.Taxonomy, n, skipped, inTax, outTax, unsureN int, missing map[string]int,
	annot map[int64]label, all map[int64]label) string {
	var b strings.Builder
	pct := func(x float64) string { return fmt.Sprintf("%.1f%%", 100*x) }
	fmt.Fprintf(&b, "# Skill extraction evaluation\n\nGenerated %s. Taxonomy `%s` (%d skills).\n\n",
		time.Now().Format("2006-01-02"), tax.Version, len(tax.Skills))
	fmt.Fprintf(&b, "Gold set: **%d postings** labeled by a human (%d skipped as non-technical/unreadable), "+
		"%d confident skill labels, %d marked unsure (excluded from scoring). "+
		"Guidelines: [labeling-guidelines.md](labeling-guidelines.md).\n\n", n, skipped, inTax, unsureN)

	b.WriteString("## Results\n\n| System | Precision | Recall | F1 | Lenient F1 ¹ | Requirement level accuracy ² |\n|---|---|---|---|---|---|\n")
	for _, r := range rs {
		fmt.Fprintf(&b, "| %s | %s | %s | **%s** | %s | %s |\n", r.name, pct(r.strict.p()), pct(r.strict.r()),
			pct(r.strict.f1()), pct(r.lenient.f1()), pct(ratio(r.reqSame, r.reqTotal)))
	}
	b.WriteString("\n¹ A parent/child skill counts as a match (gold Next.js, predicted React).  \n" +
		"² Among skills both found: same required / preferred / mentioned.\n\n")

	for _, r := range rs {
		fmt.Fprintf(&b, "## %s\n\n", r.name)
		fmt.Fprintf(&b, "TP %d · FP %d · FN %d.\n\n", r.strict.tp, r.strict.fp, r.strict.fn)
		b.WriteString("Requirement level confusion (rows = gold, columns = predicted):\n\n| | required | preferred | mentioned |\n|---|---|---|---|\n")
		for _, g := range []string{"required", "preferred", "mentioned"} {
			fmt.Fprintf(&b, "| **%s** | %d | %d | %d |\n", g, r.reqMatrix[[2]string{g, "required"}],
				r.reqMatrix[[2]string{g, "preferred"}], r.reqMatrix[[2]string{g, "mentioned"}])
		}
		b.WriteString("\nBy category:\n\n| Category | P | R | F1 | TP/FP/FN |\n|---|---|---|---|---|\n")
		cats := make([]string, 0, len(r.byCat))
		for c := range r.byCat {
			cats = append(cats, c)
		}
		sort.Slice(cats, func(i, j int) bool {
			ci, cj := r.byCat[cats[i]], r.byCat[cats[j]]
			return ci.tp+ci.fn > cj.tp+cj.fn
		})
		for _, c := range cats {
			x := r.byCat[c]
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %d/%d/%d |\n", tax.Categories[c], pct(x.p()), pct(x.r()), pct(x.f1()), x.tp, x.fp, x.fn)
		}
		fmt.Fprintf(&b, "\nMost frequent misses (FN): %s\n\n", top(r.fnSkills, 15, tax))
		fmt.Fprintf(&b, "Most frequent false positives (FP): %s\n\n", top(r.fpSkills, 15, tax))
	}

	b.WriteString("## Taxonomy coverage\n\n")
	fmt.Fprintf(&b, "Of the technical skills the human found, %d map to the taxonomy and %d do not (%s coverage). "+
		"Most frequent missing terms: %s.\n", inTax+unsureN, outTax, pct(ratio(inTax+unsureN, inTax+unsureN+outTax)), top(missing, 20, tax))

	if annot != nil {
		agreeSkip, both := 0, 0
		for v, h := range all {
			if a, ok := annot[v]; ok {
				both++
				if (h.Status == "skipped") == (a.Status == "skipped") {
					agreeSkip++
				}
			}
		}
		fmt.Fprintf(&b, "\n## Annotator agreement\n\nHuman vs. Claude agree on skip/keep for %d of %d postings. "+
			"Skill-level agreement is the second annotator's F1 above.\n", agreeSkip, both)
	}
	return b.String()
}

func printExamples(tax *skills.Taxonomy, gold map[int64]label, preds map[int64]pred, texts map[int64]string, n int) {
	fmt.Println("\n--- extractor errors (local debugging only) ---")
	shown := 0
	for v, g := range gold {
		p := preds[v]
		goldSet := map[string]bool{}
		for _, s := range g.Skills {
			goldSet[s.ID] = true
			if _, ok := p[s.ID]; !ok && !s.Unsure && shown < n {
				fmt.Printf("FN v%d %s\n", v, s.ID)
				shown++
			}
		}
		for id := range p {
			if !goldSet[id] && shown < n {
				s, _ := tax.Get(id)
				ctx := snippet(texts[v], s)
				fmt.Printf("FP v%d %s  …%s…\n", v, id, ctx)
				shown++
			}
		}
	}
}

func snippet(text string, s *skills.Skill) string {
	low := strings.ToLower(text)
	for _, t := range append([]string{s.Name}, append(append(s.Aliases, s.Case...), s.Ctx...)...) {
		if i := strings.Index(low, strings.ToLower(t)); i >= 0 {
			lo, hi := max(0, i-50), min(len(text), i+len(t)+50)
			return strings.ReplaceAll(text[lo:hi], "\n", " ")
		}
	}
	if loc := s.FindPattern(text); loc != nil {
		lo, hi := max(0, loc[0]-50), min(len(text), loc[1]+50)
		return strings.ReplaceAll(text[lo:hi], "\n", " ")
	}
	return ""
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

// splitMissing splits free-text entries that hold several terms separated by
// ASCII or full-width commas / semicolons.
func splitMissing(in []string) []string {
	var out []string
	for _, m := range in {
		for _, t := range strings.FieldsFunc(m, func(r rune) bool { return strings.ContainsRune(",，;；、", r) }) {
			if t = strings.TrimSpace(t); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

// printLevels lists requirement-level mismatches between gold and extractor:
// for each mention, the section it was assigned and the heading governing it.
func printLevels(gold map[int64]label, preds map[int64]pred, mentions map[int64][]skills.Mention, texts map[int64]string) {
	fmt.Println("\n--- requirement-level mismatches (local debugging only) ---")
	for v, g := range gold {
		text := texts[v]
		lines := strings.Split(text, "\n")
		secs := skills.LineSections(text)
		lineOf := func(off int) int { return strings.Count(text[:off], "\n") }
		heading := func(li int) string {
			for i := li; i >= 0; i-- {
				if i < len(secs) && skills.IsHeading(lines[i]) {
					return strings.TrimSpace(lines[i])
				}
			}
			return "(none)"
		}
		for _, s := range g.Skills {
			pr, ok := preds[v][s.ID]
			if !ok || s.Unsure || pr == s.Req {
				continue
			}
			fmt.Printf("v%d %-22s gold=%-9s ext=%s\n", v, s.ID, s.Req, pr)
			for _, m := range mentions[v] {
				if m.SkillID != s.ID {
					continue
				}
				li := lineOf(m.Start)
				l := strings.TrimSpace(lines[li])
				if len(l) > 110 {
					l = l[:110] + "…"
				}
				fmt.Printf("    [%s] under %q: %s\n", m.Section, heading(li), l)
			}
		}
	}
}

// dropNewSkills removes predictions of skills that did not exist when the gold
// set was labeled: annotators could not label them, so scoring them would
// count correct hits as false positives. It returns a report section listing
// them, with how many match the annotators' "not in taxonomy" notes.
func dropNewSkills(tax, labelTax *skills.Taxonomy, gold map[int64]label, preds map[int64]pred) string {
	type hit struct {
		id        string
		confirmed bool
	}
	var hits []hit
	for v, p := range preds {
		notes := strings.ToLower(strings.Join(gold[v].Missing, " | "))
		for id := range p {
			if _, ok := labelTax.Get(id); ok {
				continue
			}
			delete(p, id)
			s, _ := tax.Get(id)
			confirmed := false
			for _, t := range append([]string{s.Name}, append(s.Aliases, s.Case...)...) {
				confirmed = confirmed || (t != "" && strings.Contains(notes, strings.ToLower(t)))
			}
			hits = append(hits, hit{id, confirmed})
		}
	}
	if len(hits) == 0 {
		return ""
	}
	byID := map[string][2]int{} // id -> [found, confirmed]
	confirmed := 0
	for _, h := range hits {
		c := byID[h.id]
		c[0]++
		if h.confirmed {
			c[1]++
			confirmed++
		}
		byID[h.id] = c
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return byID[ids[i]][0] > byID[ids[j]][0] || (byID[ids[i]][0] == byID[ids[j]][0] && ids[i] < ids[j])
	})
	var b strings.Builder
	fmt.Fprintf(&b, "\n## Skills added after labeling\n\n%d skills were added to the taxonomy after the gold set was labeled (`%s`), so their %d hits are not scored above. "+
		"%d of the hits match a term the annotators wrote under \"not in taxonomy\" for that posting.\n\n| Skill | Hits | Matching an annotator note |\n|---|---|---|\n",
		len(tax.Skills)-len(labelTax.Skills), labelTax.Version, len(hits), confirmed)
	for _, id := range ids {
		s, _ := tax.Get(id)
		fmt.Fprintf(&b, "| %s | %d | %d |\n", s.Name, byID[id][0], byID[id][1])
	}
	return b.String()
}
