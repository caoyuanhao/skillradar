// Package ahocorasick implements the Aho-Corasick multi-pattern string
// matching automaton over bytes.
//
// Building is O(total pattern length); FindAll is O(len(text) + matches),
// independent of how many patterns there are. That is what makes matching
// a ~1,000-term skill dictionary against ~90k job descriptions cheap.
//
// The automaton is byte-based and case-sensitive; callers that want
// case-insensitive matching lower-case both patterns and text (ASCII-only
// lower-casing keeps byte offsets aligned with the original text).
package ahocorasick

import "sort"

// Match is one occurrence of pattern Pattern at text[Start:End].
type Match struct {
	Pattern int
	Start   int
	End     int
}

type edge struct {
	b    byte
	next int32
}

type node struct {
	edges  []edge // sorted by b; small fan-out except near the root
	fail   int32  // longest proper suffix of this node's string that is in the trie
	output int32  // nearest node on the fail chain that ends a pattern (-1 if none)
	pat    int32  // pattern ending exactly here (-1 if none)
	depth  int32
}

// Matcher is immutable after Build and safe for concurrent use.
type Matcher struct {
	nodes []node
	root  [256]int32 // dense transitions from the root (used while building)
	lens  []int
	// delta is the completed transition function (a DFA): delta[s][b] is the
	// next state, with failure transitions folded in. Matching is then one
	// table lookup per byte. Cost: 1 KiB per state (~10k states for a
	// 1,000-term dictionary).
	delta [][256]int32
}

// Build compiles the patterns. Pattern i is reported as Match.Pattern == i.
// Empty patterns are ignored; duplicate patterns report the first index.
func Build(patterns []string) *Matcher {
	m := &Matcher{nodes: []node{{fail: 0, output: -1, pat: -1}}, lens: make([]int, len(patterns))}

	// 1. trie
	for i, p := range patterns {
		m.lens[i] = len(p)
		if p == "" {
			continue
		}
		cur := int32(0)
		for j := 0; j < len(p); j++ {
			nxt, ok := m.child(cur, p[j])
			if !ok {
				nxt = int32(len(m.nodes))
				m.nodes = append(m.nodes, node{output: -1, pat: -1, depth: m.nodes[cur].depth + 1})
				m.addEdge(cur, p[j], nxt)
			}
			cur = nxt
		}
		if m.nodes[cur].pat == -1 {
			m.nodes[cur].pat = int32(i)
		}
	}

	// 2. failure and output links, breadth-first so parents are done first
	for b := 0; b < 256; b++ {
		m.root[b] = 0
	}
	queue := make([]int32, 0, len(m.nodes))
	for _, e := range m.nodes[0].edges {
		m.root[e.b] = e.next
		m.nodes[e.next].fail = 0
		queue = append(queue, e.next)
	}
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		f := m.nodes[u].fail
		if m.nodes[f].pat >= 0 {
			m.nodes[u].output = f
		} else {
			m.nodes[u].output = m.nodes[f].output
		}
		for _, e := range m.nodes[u].edges {
			v := e.next
			m.nodes[v].fail = m.step(m.nodes[u].fail, e.b)
			queue = append(queue, v)
		}
	}

	// 3. complete the transition function in BFS order: a missing edge from
	// u behaves like the same byte from fail(u), which is already complete.
	m.delta = make([][256]int32, len(m.nodes))
	m.delta[0] = m.root
	order := make([]int32, 0, len(m.nodes))
	for _, e := range m.nodes[0].edges {
		order = append(order, e.next)
	}
	for i := 0; i < len(order); i++ {
		u := order[i]
		m.delta[u] = m.delta[m.nodes[u].fail]
		for _, e := range m.nodes[u].edges {
			m.delta[u][e.b] = e.next
			order = append(order, e.next)
		}
	}
	return m
}

func (m *Matcher) child(n int32, b byte) (int32, bool) {
	es := m.nodes[n].edges
	i := sort.Search(len(es), func(i int) bool { return es[i].b >= b })
	if i < len(es) && es[i].b == b {
		return es[i].next, true
	}
	return 0, false
}

func (m *Matcher) addEdge(n int32, b byte, next int32) {
	es := m.nodes[n].edges
	i := sort.Search(len(es), func(i int) bool { return es[i].b >= b })
	es = append(es, edge{})
	copy(es[i+1:], es[i:])
	es[i] = edge{b: b, next: next}
	m.nodes[n].edges = es
}

// step follows goto/fail transitions from state s on byte b.
func (m *Matcher) step(s int32, b byte) int32 {
	for {
		if s == 0 {
			return m.root[b]
		}
		if nxt, ok := m.child(s, b); ok {
			return nxt
		}
		s = m.nodes[s].fail
	}
}

// FindAll returns every occurrence of every pattern, including overlapping
// and nested ones, ordered by end offset (then by shorter-first).
func (m *Matcher) FindAll(text []byte) []Match {
	var out []Match
	s := int32(0)
	for i := 0; i < len(text); i++ {
		s = m.delta[s][text[i]]
		for t := s; t > 0; {
			if p := m.nodes[t].pat; p >= 0 {
				out = append(out, Match{Pattern: int(p), Start: i + 1 - m.lens[p], End: i + 1})
			}
			t = m.nodes[t].output
			if t < 0 {
				break
			}
		}
	}
	return out
}

// LeftmostLongest keeps a non-overlapping subset of matches: scanning left
// to right, at each position the longest match wins ("React Native" beats
// "React", "C++" beats "C"). Input order does not matter.
func LeftmostLongest(ms []Match) []Match {
	sorted := append([]Match(nil), ms...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Start != sorted[j].Start {
			return sorted[i].Start < sorted[j].Start
		}
		return sorted[i].End > sorted[j].End
	})
	out := sorted[:0]
	end := -1
	for _, mt := range sorted {
		if mt.Start >= end {
			out = append(out, mt)
			end = mt.End
		}
	}
	return out
}

// Size reports the number of trie states (for diagnostics).
func (m *Matcher) Size() int { return len(m.nodes) }
