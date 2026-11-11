package ahocorasick

import (
	"bytes"
	"math/rand/v2"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func sorted(ms []Match) []Match {
	out := append([]Match(nil), ms...)
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		if a.End != b.End {
			return a.End < b.End
		}
		return a.Pattern < b.Pattern
	})
	return out
}

// naive is the reference implementation: check every pattern at every offset.
func naive(patterns []string, text string) []Match {
	first := map[string]int{}
	for i, p := range patterns {
		if _, ok := first[p]; !ok {
			first[p] = i
		}
	}
	var out []Match
	for p, idx := range first {
		if p == "" {
			continue
		}
		for i := 0; i+len(p) <= len(text); i++ {
			if text[i:i+len(p)] == p {
				out = append(out, Match{Pattern: idx, Start: i, End: i + len(p)})
			}
		}
	}
	return out
}

func TestClassicExample(t *testing.T) {
	// The textbook example from Aho & Corasick (1975).
	pats := []string{"he", "she", "his", "hers"}
	got := sorted(Build(pats).FindAll([]byte("ushers")))
	want := []Match{{Pattern: 1, Start: 1, End: 4}, {Pattern: 0, Start: 2, End: 4}, {Pattern: 3, Start: 2, End: 6}}
	if !reflect.DeepEqual(got, sorted(want)) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestEdgeCases(t *testing.T) {
	m := Build([]string{"", "a", "a", "aa"})
	got := sorted(m.FindAll([]byte("aaa")))
	want := sorted([]Match{
		{Pattern: 1, Start: 0, End: 1}, {Pattern: 1, Start: 1, End: 2}, {Pattern: 1, Start: 2, End: 3},
		{Pattern: 3, Start: 0, End: 2}, {Pattern: 3, Start: 1, End: 3},
	})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if len(Build(nil).FindAll([]byte("anything"))) != 0 {
		t.Fatal("empty automaton matched")
	}
	if len(m.FindAll(nil)) != 0 {
		t.Fatal("empty text matched")
	}
}

func TestBytesBeyondASCII(t *testing.T) {
	m := Build([]string{"café", "c++", ".net"})
	got := m.FindAll([]byte("cafe café, c++ and .net"))
	if len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
}

// Property test: on random small alphabets (lots of overlaps and failure
// transitions) the automaton must agree exactly with brute force.
func TestAgainstNaive(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	randStr := func(alpha string, maxLen int) string {
		n := r.IntN(maxLen + 1)
		var b strings.Builder
		for range n {
			b.WriteByte(alpha[r.IntN(len(alpha))])
		}
		return b.String()
	}
	for iter := range 2000 {
		alpha := "abc"
		if iter%3 == 0 {
			alpha = "ab"
		}
		pats := make([]string, 1+r.IntN(12))
		for i := range pats {
			pats[i] = randStr(alpha, 5)
		}
		text := randStr(alpha, 60)
		got := sorted(Build(pats).FindAll([]byte(text)))
		want := sorted(naive(pats, text))
		if len(got) == 0 && len(want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("iter %d: pats=%q text=%q\n got %+v\nwant %+v", iter, pats, text, got, want)
		}
	}
}

func TestLeftmostLongest(t *testing.T) {
	pats := []string{"react", "react native", "native", "c", "c++"}
	text := "react native, c++ and react"
	got := LeftmostLongest(Build(pats).FindAll([]byte(text)))
	var words []string
	for _, m := range got {
		words = append(words, text[m.Start:m.End])
	}
	if strings.Join(words, "|") != "react native|c++|react" {
		t.Fatalf("got %q", words)
	}
}

func BenchmarkFindAll(b *testing.B) {
	r := rand.New(rand.NewPCG(3, 4))
	words := make([]string, 1500)
	for i := range words {
		var sb strings.Builder
		for range 3 + r.IntN(10) {
			sb.WriteByte(byte('a' + r.IntN(26)))
		}
		words[i] = sb.String()
	}
	m := Build(words)
	text := bytes.Repeat([]byte("experience with distributed systems, kubernetes and go; "), 110) // ~6 KB, a typical JD
	b.SetBytes(int64(len(text)))
	b.ResetTimer()
	for range b.N {
		_ = m.FindAll(text)
	}
}
