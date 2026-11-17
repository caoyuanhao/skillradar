// Command sections prints each line of a posting with the section the skill
// engine assigns to it, for debugging section detection locally.
//
//	DATABASE_URL=... go run ./cmd/sections 28527 13509
//
// Output contains posting text: print to the terminal, never commit it.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"skillradar/ingestion/internal/skills"
)

func main() {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	for _, a := range os.Args[1:] {
		id, err := strconv.ParseInt(a, 10, 64)
		if err != nil {
			log.Fatalf("bad version id %q", a)
		}
		var text string
		if err := pool.QueryRow(ctx, `SELECT description_text FROM ingestion.job_versions WHERE id = $1`, id).Scan(&text); err != nil {
			log.Fatalf("v%d: %v", id, err)
		}
		fmt.Printf("=== v%d\n", id)
		secs := skills.LineSections(text)
		for i, l := range strings.Split(text, "\n") {
			if strings.TrimSpace(l) == "" {
				continue
			}
			mark := " "
			if skills.IsHeading(l) {
				mark = "#"
			}
			fmt.Printf("%-14s%s %s\n", secs[i], mark, l)
		}
	}
}
