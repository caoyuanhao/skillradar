// Command discover builds candidate rows for data/companies.csv.
//
// It reads public listings.json datasets (SimplifyJobs-style), extracts
// Greenhouse / Lever / Ashby board tokens from the apply URLs, skips boards
// and companies already in the seed file, verifies each remaining board
// against the live ATS API (politely rate-limited) and writes the boards that
// currently have postings as CSV rows.
//
//	go run ./cmd/discover -existing ../data/companies.csv -out new-companies.csv
package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"skillradar/ingestion/internal/connector"
	"skillradar/ingestion/internal/discover"
	"skillradar/ingestion/internal/seed"
)

var defaultListings = strings.Join([]string{
	"https://raw.githubusercontent.com/SimplifyJobs/Summer2026-Internships/dev/.github/scripts/listings.json",
	"https://raw.githubusercontent.com/SimplifyJobs/New-Grad-Positions/dev/.github/scripts/listings.json",
	"https://raw.githubusercontent.com/vanshb03/Summer2027-Internships/dev/.github/scripts/listings.json",
}, ",")

type result struct {
	discover.Board
	Jobs int
	Err  error
}

func main() {
	listings := flag.String("listings", defaultListings, "comma-separated listings.json URLs or file paths")
	existing := flag.String("existing", "../data/companies.csv", "current seed file (boards/companies in it are skipped)")
	out := flag.String("out", "new-companies.csv", "output CSV")
	minJobs := flag.Int("min-jobs", 1, "keep boards with at least this many open postings")
	minListings := flag.Int("min-listings", 1, "only check boards referenced by at least this many listings")
	rps := flag.Float64("rps", 1, "requests per second per ATS host")
	limit := flag.Int("limit", 0, "check at most N boards per ATS (0 = all)")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := run(ctx, log, *listings, *existing, *out, *minJobs, *minListings, *rps, *limit); err != nil {
		log.Error("discover failed", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger, listingSrc, existingPath, outPath string, minJobs, minListings int, rps float64, limit int) error {
	var all []discover.Listing
	for _, src := range strings.Split(listingSrc, ",") {
		ls, err := loadListings(ctx, strings.TrimSpace(src))
		if err != nil {
			return fmt.Errorf("load %s: %w", src, err)
		}
		log.Info("loaded listings", "source", src, "count", len(ls))
		all = append(all, ls...)
	}
	boards := discover.Aggregate(all)

	known := map[string]bool{}
	knownNames := map[string]bool{}
	if existingPath != "" {
		seeds, err := seed.LoadFile(existingPath)
		if err != nil {
			return err
		}
		for _, s := range seeds {
			known[s.ATS+"/"+strings.ToLower(s.BoardToken)] = true
			knownNames[discover.NormalizeName(s.Name)] = true
		}
	}

	// Candidates grouped by ATS so each ATS host is worked on in parallel
	// while staying within its own rate limit.
	perATS := map[string][]discover.Board{}
	skippedKnown := 0
	for _, b := range boards {
		if known[b.Key()] || knownNames[discover.NormalizeName(b.Name)] {
			skippedKnown++
			continue
		}
		if b.Listings < minListings {
			continue
		}
		if limit > 0 && len(perATS[b.ATS]) >= limit {
			continue
		}
		perATS[b.ATS] = append(perATS[b.ATS], b)
	}
	total := 0
	for _, bs := range perATS {
		total += len(bs)
	}
	log.Info("checking boards", "candidates", total, "skipped_known", skippedKnown,
		"greenhouse", len(perATS["greenhouse"]), "lever", len(perATS["lever"]), "ashby", len(perATS["ashby"]))

	cfg := connector.DefaultHTTPClientConfig()
	cfg.RequestsPerSec = rps
	cfg.MaxRetries = 2
	reg := connector.Default(connector.NewHTTPClient(cfg))

	var mu sync.Mutex
	var results []result
	done := 0
	var wg sync.WaitGroup
	for ats, bs := range perATS {
		conn, err := reg.Get(ats)
		if err != nil {
			return err
		}
		wg.Go(func() {
			for _, b := range bs {
				if ctx.Err() != nil {
					return
				}
				cctx, cancel := context.WithTimeout(ctx, 45*time.Second)
				n, err := connector.CountJobs(cctx, conn, b.Token)
				cancel()
				mu.Lock()
				results = append(results, result{Board: b, Jobs: n, Err: err})
				done++
				if done%50 == 0 || done == total {
					log.Info("progress", "checked", done, "of", total)
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		log.Warn("interrupted; writing partial results")
	}
	return write(log, outPath, results, minJobs)
}

func write(log *slog.Logger, path string, results []result, minJobs int) error {
	// Same company on several boards (moved ATS, regional boards): keep the
	// board with the most postings.
	best := map[string]result{}
	stats := map[string]int{}
	for _, r := range results {
		switch {
		case errors.Is(r.Err, connector.ErrNotFound):
			stats["not_found"]++
			continue
		case r.Err != nil:
			stats["error"]++
			continue
		case r.Jobs < minJobs:
			stats["empty"]++
			continue
		}
		k := discover.NormalizeName(r.Name)
		if cur, ok := best[k]; !ok || r.Jobs > cur.Jobs {
			if ok {
				stats["duplicate_company"]++
			}
			best[k] = r
		} else {
			stats["duplicate_company"]++
		}
	}
	keep := make([]result, 0, len(best))
	for _, r := range best {
		keep = append(keep, r)
	}
	sort.Slice(keep, func(i, j int) bool { return strings.ToLower(keep[i].Name) < strings.ToLower(keep[j].Name) })

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write([]string{"name", "ats", "board_token", "tier", "open_jobs", "listings"})
	jobs := 0
	for _, r := range keep {
		jobs += r.Jobs
		_ = w.Write([]string{r.Name, r.ATS, r.Token, "", strconv.Itoa(r.Jobs), strconv.Itoa(r.Listings)})
	}
	w.Flush()
	log.Info("done", "kept", len(keep), "open_jobs", jobs, "not_found", stats["not_found"],
		"empty", stats["empty"], "errors", stats["error"], "duplicate_company", stats["duplicate_company"], "out", path)
	return w.Error()
}

func loadListings(ctx context.Context, src string) ([]discover.Listing, error) {
	var r io.Reader
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
		if err != nil {
			return nil, err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		r = resp.Body
	} else {
		f, err := os.Open(src)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r = f
	}
	var ls []discover.Listing
	return ls, json.NewDecoder(r).Decode(&ls)
}
