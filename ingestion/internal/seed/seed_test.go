package seed

import (
	"os"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	in := "name,ats,board_token,tier\n# comment\nStripe, greenhouse, stripe\nSpotify,LEVER,spotify,hot\n"
	got, err := Parse(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ATS != "greenhouse" || got[1].ATS != "lever" || got[1].Tier != "hot" {
		t.Fatalf("got %+v", got)
	}
}

func TestParseErrors(t *testing.T) {
	for name, in := range map[string]string{
		"bad ats":   "X,workday,x\n",
		"bad tier":  "X,lever,x,urgent\n",
		"too short": "X,lever\n",
		"duplicate": "A,lever,x\nB,lever,x\n",
		"no token":  "A,lever, \n",
	} {
		if _, err := Parse(strings.NewReader(in)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

// The committed seed file must always parse.
func TestRepoSeedFile(t *testing.T) {
	path := "../../../data/companies.csv"
	if _, err := os.Stat(path); err != nil {
		t.Skip("seed file not found")
	}
	got, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) < 10 {
		t.Errorf("only %d companies", len(got))
	}
}
