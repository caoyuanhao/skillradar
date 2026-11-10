// Package seed loads the company list (CSV: name,ats,board_token[,tier]).
package seed

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"skillradar/ingestion/internal/store"
)

var validATS = map[string]bool{"greenhouse": true, "lever": true, "ashby": true}
var validTier = map[string]bool{"": true, "hot": true, "normal": true, "cold": true}

func LoadFile(path string) ([]store.CompanySeed, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f)
}

// Parse reads the CSV. A header row and lines starting with '#' are skipped.
func Parse(r io.Reader) ([]store.CompanySeed, error) {
	cr := csv.NewReader(r)
	cr.Comment = '#'
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true

	var out []store.CompanySeed
	seen := map[string]int{}
	line := 0
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		line++
		if line == 1 && strings.EqualFold(strings.TrimSpace(rec[0]), "name") {
			continue
		}
		if len(rec) < 3 {
			return nil, fmt.Errorf("line %d: want name,ats,board_token[,tier], got %d fields", line, len(rec))
		}
		s := store.CompanySeed{
			Name:       strings.TrimSpace(rec[0]),
			ATS:        strings.ToLower(strings.TrimSpace(rec[1])),
			BoardToken: strings.TrimSpace(rec[2]),
		}
		if len(rec) > 3 {
			s.Tier = strings.ToLower(strings.TrimSpace(rec[3]))
		}
		switch {
		case s.Name == "" || s.BoardToken == "":
			return nil, fmt.Errorf("line %d: name and board_token are required", line)
		case !validATS[s.ATS]:
			return nil, fmt.Errorf("line %d: unknown ats %q", line, s.ATS)
		case !validTier[s.Tier]:
			return nil, fmt.Errorf("line %d: unknown tier %q", line, s.Tier)
		}
		key := s.ATS + "/" + s.BoardToken
		if prev, dup := seen[key]; dup {
			return nil, fmt.Errorf("line %d: duplicate of line %d (%s)", line, prev, key)
		}
		seen[key] = line
		out = append(out, s)
	}
	return out, nil
}
