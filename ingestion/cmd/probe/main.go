// Command probe tests a candidate paraphrase pattern on a corpus sample
// before it goes into the taxonomy: how many postings it matches, how many
// of those it would add (the dictionary has not found the skill there yet),
// and random match contexts to read by hand.
//
//	DATABASE_URL=... go run ./cmd/probe -skill system-design 'design(ing)? scalable systems'
//
// Output contains posting text: print to the terminal, never commit it.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/ingestion/internal/skills"
)

func main() {
	skill := flag.String("skill", "", "taxonomy skill id the pattern would belong to")
	taxPath := flag.String("taxonomy", "../data/skills/taxonomy.yaml", "taxonomy")
	n := flag.Int("n", 20000, "sample size")
	show := flag.Int("show", 15, "contexts to print (new hits only)")
	flag.Parse()
	if flag.NArg() == 0 || *skill == "" {
		log.Fatal("usage: probe -skill ID PATTERN...")
	}
	tax, err := skills.LoadTaxonomy(*taxPath)
	if err != nil {
		log.Fatal(err)
	}
	if _, ok := tax.Get(*skill); !ok {
		log.Fatalf("unknown skill %q", *skill)
	}
	ex := skills.NewExtractor(tax)
	var res []*regexp.Regexp
	for _, p := range flag.Args() {
		res = append(res, regexp.MustCompile(`(?i)`+p))
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	rows, err := pool.Query(ctx, `SELECT id, description_text FROM ingestion.job_versions ORDER BY md5(id::text || 'probe') LIMIT $1`, *n)
	if err != nil {
		log.Fatal(err)
	}
	defer rows.Close()

	hits := make([]int, len(res))
	newHits := make([]int, len(res))
	var contexts []string
	total := 0
	for rows.Next() {
		var id int64
		var text string
		if err := rows.Scan(&id, &text); err != nil {
			log.Fatal(err)
		}
		total++
		has := false
		for _, h := range ex.Extract(text).Hits {
			if h.SkillID == *skill {
				has = true
			}
		}
		for i, re := range res {
			var loc []int
			for _, line := range strings.Split(text, "\n") {
				if loc = re.FindStringIndex(line); loc != nil {
					hits[i]++
					if !has {
						newHits[i]++
						lo, hi := max(0, loc[0]-70), min(len(line), loc[1]+70)
						contexts = append(contexts, fmt.Sprintf("v%-7d p%d  …%s[[%s]]%s…", id, i, line[lo:loc[0]], line[loc[0]:loc[1]], line[loc[1]:hi]))
					}
					break
				}
			}
		}
	}
	fmt.Printf("%d postings sampled; skill %s\n", total, *skill)
	for i, p := range flag.Args() {
		fmt.Printf("p%d  hits %5d  new %5d  %s\n", i, hits[i], newHits[i], p)
	}
	rand.New(rand.NewSource(7)).Shuffle(len(contexts), func(i, j int) { contexts[i], contexts[j] = contexts[j], contexts[i] })
	for i := 0; i < *show && i < len(contexts); i++ {
		fmt.Println(strings.ReplaceAll(contexts[i], "\n", " "))
	}
}
