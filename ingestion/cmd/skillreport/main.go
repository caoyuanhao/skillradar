// Command skillreport is a development tool: it runs title classification
// and skill extraction over the current version of every posting (read-only)
// and prints distributions, top skills and frequent uncovered tech-looking
// terms, which is how the taxonomy is iterated.
//
//	DATABASE_URL=... go run ./cmd/skillreport -taxonomy ../data/skills/taxonomy.yaml
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/ingestion/internal/classify"
	"skillradar/ingestion/internal/skills"
)

type row struct {
	company           int64
	title, dept, text string
}

var techToken = regexp.MustCompile(`\b(?:[A-Z][a-z]+[A-Z][A-Za-z0-9]*|[A-Za-z]+[0-9]+[A-Za-z0-9]*|[A-Z]{2,6}s?|[A-Za-z]+\.(?:js|io|py|NET))\b`)

var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`US USA UK EU AI IT PhD BS BA MS MBA CS CE EE ME HR PM EEO EOE ADA OFCCP LLC INC ID OK FAQ
		NYC SF LA DC CA NY TX WA MA IL CO GA FL NJ PA NC VA OR AZ UT MN OH MI WI MD CT DE
		CEO CTO CFO COO VP SVP EVP KPI KPIs OKR OKRs ROI SLA SLAs SaaS B2B B2C GTM API APIs SDK SDKs UI UX
		PTO HSA FSA LTD STD COVID PPE ESOP RSU RSUs DEI ESG Q1 Q2 Q3 Q4 H1 H2 401k W2 W-2 K12 24x7 NOTE TBD
		AM PM EST PST CET GMT UTC THE AND FOR YOU OUR WE IS ARE TO OF IN ON WITH AS AT BY OR AN BE IF IT'S
		LinkedIn YouTube iPhone OpenAI ChatGPT GitHub's McKinsey PwC EY KPMG JPMorgan GmbH HQ LGBTQ LGBTQIA`) {
		stop[w] = true
	}
}

func main() {
	taxPath := flag.String("taxonomy", "../data/skills/taxonomy.yaml", "taxonomy file")
	limit := flag.Int("limit", 0, "only process N postings (0 = all)")
	top := flag.Int("top", 40, "rows per table")
	noBoilerplate := flag.Bool("no-boilerplate", false, "disable company boilerplate filtering")
	flag.Parse()

	tax, err := skills.LoadTaxonomy(*taxPath)
	check(err)
	ex := skills.NewExtractor(tax)

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	check(err)
	defer pool.Close()

	q := `SELECT j.company_id, j.title, j.department, v.description_text FROM ingestion.jobs j
		JOIN ingestion.job_versions v ON v.job_id = j.id AND v.version_no = j.current_version
		WHERE j.status = 'OPEN'`
	if *limit > 0 {
		q += fmt.Sprintf(" ORDER BY random() LIMIT %d", *limit)
	}
	loadStart := time.Now()
	rows, err := pool.Query(ctx, q)
	check(err)
	var data []row
	for rows.Next() {
		var r row
		check(rows.Scan(&r.company, &r.title, &r.dept, &r.text))
		data = append(data, r)
	}
	check(rows.Err())
	fmt.Printf("loaded %d postings in %s; taxonomy %s (%d skills)\n\n", len(data), time.Since(loadStart).Round(time.Millisecond), tax.Version, len(tax.Skills))

	type out struct {
		cls     classify.Result
		res     skills.Result
		unknown map[string]bool
	}
	results := make([]out, len(data))
	start := time.Now()
	byCompany := map[int64][]string{}
	for _, d := range data {
		byCompany[d.company] = append(byCompany[d.company], d.text)
	}
	bps := map[int64]skills.Boilerplate{}
	bpLines := 0
	if !*noBoilerplate {
		for c, texts := range byCompany {
			bps[c] = skills.BuildBoilerplate(texts)
			bpLines += len(bps[c])
		}
	}
	fmt.Printf("boilerplate: %d lines across %d companies (built in %s)\n", bpLines, len(byCompany), time.Since(start).Round(time.Millisecond))
	var wg sync.WaitGroup
	idx := make(chan int)
	for range runtime.NumCPU() {
		wg.Go(func() {
			for i := range idx {
				d := data[i]
				o := out{cls: classify.Title(d.title, d.dept)}
				if o.cls.Family.Tech() {
					o.res = ex.ExtractWith(d.text, bps[d.company])
					o.unknown = uncovered(d.text, o.res)
				}
				results[i] = o
			}
		})
	}
	for i := range data {
		idx <- i
	}
	close(idx)
	wg.Wait()
	elapsed := time.Since(start)

	fam, lvl := map[string]int{}, map[string]int{}
	skillDocs, req := map[string]int{}, map[string]map[skills.Requirement]int{}
	unk := map[string]int{}
	tech, totalHits, noSkill, dropped := 0, 0, 0, 0
	years := map[int]int{}
	for _, o := range results {
		fam[string(o.cls.Family)]++
		lvl[string(o.cls.Level)]++
		if !o.cls.Family.Tech() {
			continue
		}
		tech++
		if len(o.res.Hits) == 0 {
			noSkill++
		}
		dropped += o.res.BoilerplateDropped
		for _, h := range o.res.Hits {
			skillDocs[h.SkillID]++
			if req[h.SkillID] == nil {
				req[h.SkillID] = map[skills.Requirement]int{}
			}
			req[h.SkillID][h.Requirement]++
			totalHits++
		}
		for w := range o.unknown {
			unk[w]++
		}
		if o.res.MinYears != nil {
			years[*o.res.MinYears]++
		}
	}

	fmt.Printf("extraction: %d tech postings in %s (%.0f postings/s, %d CPUs)\n", tech, elapsed.Round(time.Millisecond), float64(tech)/elapsed.Seconds(), runtime.NumCPU())
	fmt.Printf("boilerplate mentions dropped: %d\n", dropped)
	fmt.Printf("avg skills per tech posting: %.1f; tech postings with no skill: %d (%.1f%%)\n\n", float64(totalHits)/float64(max(tech, 1)), noSkill, 100*float64(noSkill)/float64(max(tech, 1)))

	printTable("role family", fam, len(results), *top)
	printTable("level", lvl, len(results), *top)

	type kv struct {
		k string
		v int
	}
	var sk []kv
	for k, v := range skillDocs {
		sk = append(sk, kv{k, v})
	}
	sort.Slice(sk, func(i, j int) bool { return sk[i].v > sk[j].v })
	fmt.Printf("top skills in tech postings (share of %d; required / preferred / mentioned)\n", tech)
	for i, s := range sk {
		if i >= *top {
			break
		}
		r := req[s.k]
		sname, _ := tax.Get(s.k)
		fmt.Printf("  %-28s %6d  %5.1f%%   %5.1f%% / %5.1f%% / %5.1f%%\n", sname.Name, s.v, 100*float64(s.v)/float64(tech),
			100*float64(r[skills.Required])/float64(s.v), 100*float64(r[skills.Preferred])/float64(s.v), 100*float64(r[skills.Mentioned])/float64(s.v))
	}
	fmt.Printf("\nskills never seen: %d of %d\n", len(tax.Skills)-len(skillDocs), len(tax.Skills))
	var never []string
	for _, s := range tax.Skills {
		if skillDocs[s.ID] == 0 {
			never = append(never, s.ID)
		}
	}
	fmt.Printf("  %s\n\n", strings.Join(never, ", "))

	var uk []kv
	for k, v := range unk {
		uk = append(uk, kv{k, v})
	}
	sort.Slice(uk, func(i, j int) bool { return uk[i].v > uk[j].v })
	fmt.Printf("most frequent uncovered tech-looking terms (postings)\n  ")
	for i, u := range uk {
		if i >= *top*2 {
			break
		}
		fmt.Printf("%s(%d)  ", u.k, u.v)
		if i%8 == 7 {
			fmt.Print("\n  ")
		}
	}
	fmt.Println()
}

// uncovered returns tech-looking tokens that no accepted mention covers.
func uncovered(text string, res skills.Result) map[string]bool {
	out := map[string]bool{}
	for _, loc := range techToken.FindAllStringIndex(text, -1) {
		w := text[loc[0]:loc[1]]
		if stop[w] || stop[strings.TrimSuffix(w, "s")] {
			continue
		}
		covered := false
		for _, m := range res.Mentions {
			if m.Start < loc[1] && m.End > loc[0] {
				covered = true
				break
			}
		}
		if !covered {
			out[w] = true
		}
	}
	return out
}

func printTable(title string, m map[string]int, total, top int) {
	type kv struct {
		k string
		v int
	}
	var xs []kv
	for k, v := range m {
		xs = append(xs, kv{k, v})
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i].v > xs[j].v })
	fmt.Println(title)
	for i, x := range xs {
		if i >= top {
			break
		}
		fmt.Printf("  %-18s %6d  %5.1f%%\n", x.k, x.v, 100*float64(x.v)/float64(total))
	}
	fmt.Println()
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
