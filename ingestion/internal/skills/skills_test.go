package skills

import (
	"os"
	"sort"
	"strings"
	"testing"
)

const testTaxonomy = `
categories: {language: L, cloud: C, backend: B, frontend: F, ml: M}
skills:
  - {id: python, name: Python, cat: language}
  - {id: go, name: Go, cat: language, aliases: [golang], ctx: [Go]}
  - {id: c, name: C, cat: language, ctx: [C], exclude: ['(?i)series\s+c\b', '(?i)\bc[-\s]?suite']}
  - {id: cpp, name: C++, cat: language, aliases: [c/c++]}
  - {id: r, name: R, cat: language, ctx: [R], exclude: ['R\s*&\s*D']}
  - {id: react, name: React, cat: frontend, case: [React], aliases: [reactjs]}
  - {id: react-native, name: React Native, cat: frontend, parent: react}
  - {id: spring, name: Spring, cat: backend, ctx: [Spring], exclude: ['(?i)spring\s*(20\d\d|semester)']}
  - {id: kubernetes, name: Kubernetes, cat: cloud, aliases: [k8s]}
  - {id: aws, name: AWS, cat: cloud}
  - {id: llm, name: LLM, cat: ml, aliases: [llm]}
  - {id: dotnet, name: .NET, cat: backend}
  - {id: aspnet, name: ASP.NET, cat: backend, parent: dotnet}
  - {id: sql, name: SQL, cat: language}
`

func extractor(t *testing.T) *Extractor {
	t.Helper()
	tax, err := ParseTaxonomy([]byte(testTaxonomy))
	if err != nil {
		t.Fatal(err)
	}
	return NewExtractor(tax)
}

func ids(r Result) []string {
	var out []string
	for _, h := range r.Hits {
		out = append(out, h.SkillID)
	}
	sort.Strings(out)
	return out
}

func TestExtractMatching(t *testing.T) {
	e := extractor(t)
	cases := []struct {
		name, text string
		want       []string
	}{
		{"basic, case-insensitive", "Experience with python, KUBERNETES and aws.", []string{"aws", "kubernetes", "python"}},
		{"aliases", "We run k8s and Golang services", []string{"go", "kubernetes"}},
		{"word boundaries", "pythonic awsome k8sx", nil},
		{"plural", "Build with LLMs and SQLs", []string{"llm", "sql"}},
		{"longest wins", "React Native and C++ and ASP.NET", []string{"aspnet", "cpp", "react-native"}},
		{"case-sensitive term", "react quickly to incidents", nil},
		{"case-sensitive term ok", "Build UIs in React", []string{"react"}},
		{"ambiguous Go with context", "Languages: Go, Python", []string{"go", "python"}},
		{"ambiguous Go without context", "Go above and beyond for customers", nil},
		{"lowercase go never counts", "we go fast with Python", []string{"python"}},
		{"C with context", "Strong C and Python skills", []string{"c", "python"}},
		{"C excluded: Series C", "We raised our Series C. We use Python.", []string{"python"}},
		{"C excluded: C-suite", "Present to the C-suite about Python adoption", []string{"python"}},
		{"R&D excluded", "Join our R&D team writing Python", []string{"python"}},
		{"R with context", "Proficiency in R or Python", []string{"python", "r"}},
		{"Spring framework", "Java services built with Spring and AWS", []string{"aws", "spring"}},
		{"Spring term excluded", "Spring 2027 internship, AWS team", []string{"aws"}},
		{"c/c++ alias", "Fluent in C/C++ and Python", []string{"cpp", "python"}},
		{".NET standalone", "Backend in .NET and SQL", []string{"dotnet", "sql"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ids(e.Extract(c.text))
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("text %q\n got %v\nwant %v", c.text, got, c.want)
			}
		})
	}
}

func TestRequirementLevels(t *testing.T) {
	e := extractor(t)
	text := strings.Join([]string{
		"We build our platform on Kubernetes.",
		"What You’ll Do",
		"- Build services in Go and Python",
		"Requirements:",
		"- 3+ years of Python",
		"- Experience with SQL",
		"- AWS experience is a plus",
		"Nice to Have",
		"- React",
		"- Kubernetes",
		"Benefits",
		"- Free lunch, 401k, 10 years of history",
	}, "\n")
	r := e.Extract(text)
	got := map[string]Requirement{}
	for _, h := range r.Hits {
		got[h.SkillID] = h.Requirement
	}
	want := map[string]Requirement{
		"kubernetes": Preferred, // intro (mentioned) + nice-to-have -> strongest wins
		"go":         Mentioned,
		"python":     Required,
		"sql":        Required,
		"aws":        Preferred, // inline "is a plus" downgrades within requirements
		"react":      Preferred,
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s: got %q, want %q", id, got[id], w)
		}
	}
	if r.MinYears == nil || *r.MinYears != 3 {
		t.Errorf("MinYears = %v, want 3 (benefits line must not count)", r.MinYears)
	}
	for _, h := range r.Hits {
		if h.SkillID == "python" && h.Mentions != 2 {
			t.Errorf("python mentions = %d", h.Mentions)
		}
	}
}

func TestLineSectionCues(t *testing.T) {
	lines := []struct {
		text string
		want Section
	}{
		{"Core Responsibilities", SectionResponsibility},
		{"- Build data pipelines", SectionResponsibility},
		{"- Proficiency with Python, Java or C++", SectionRequired}, // requirement line under responsibilities
		{"- 5+ years in SRE or DevOps", SectionRequired},
		{"Requirements", SectionRequired},
		{"- Degree in statistics (graduate level preferred)", SectionRequired},   // parenthetical aside
		{"- Experience with APIs, ideally with search systems", SectionRequired}, // mid-line "ideally"
		{"- Ideally, experience with Rust", SectionPreferred},
		{"Experience with SwiftUI", SectionRequired}, // content, not a heading
		{"Experience with scripting (Python, shell). Preferred Skills:", SectionRequired},
		{"- CI/CD pipelines", SectionPreferred}, // after the glued "Preferred Skills:" heading
		{"Benefits", SectionOther},
		{"Must possess a Bachelor's degree and 5 years of experience with Java and Lucene.", SectionOther}, // only intro/responsibility lines are promoted
		{"What you'll do", SectionResponsibility},
		{"Must possess a Bachelor's degree and 5 years of experience with Java and Lucene.", SectionRequired},
		{"While not essential requirements, we would also be very interested if you have experience with any of the following:", SectionResponsibility},
		{"- ROS or other robotics middleware", SectionPreferred},
		{"About the team", SectionOther},
		{"This place moves fast, and we're looking for people who are:", SectionOther},
		{"- Hungry and driven", SectionOther}, // a culture list, not requirements
		{"The role", SectionResponsibility},
		{"Applicants will interview based on hiring needs and qualifications. Responsibilities may include:", SectionResponsibility},
		{"- Write C++ software", SectionResponsibility},
		{"If this sounds like you, we are looking for candidates who have:", SectionResponsibility},
		{"- Experience with Meta Ads", SectionRequired},
	}
	var text []string
	for _, l := range lines {
		text = append(text, l.text)
	}
	got := LineSections(strings.Join(text, "\n"))
	for i, l := range lines {
		if got[i] != l.want {
			t.Errorf("line %d %q: got %v, want %v", i, l.text, got[i], l.want)
		}
	}
}

func TestHeadings(t *testing.T) {
	cases := map[string]Section{
		"Requirements":             SectionRequired,
		"REQUIRED QUALIFICATIONS":  SectionRequired,
		"What You’ll Bring:":       SectionRequired,
		"Who you are":              SectionRequired,
		"Your Story":               SectionRequired,
		"Preferred Qualifications": SectionPreferred,
		"Nice to have":             SectionPreferred,
		"Bonus points":             SectionPreferred,
		"Key Responsibilities":     SectionResponsibility,
		"What you'll do":           SectionResponsibility,
		"About the Role":           SectionResponsibility,
		"Benefits":                 SectionOther,
		"About Us":                 SectionOther,
		"ITAR Requirements":        SectionOther,
		"Protecting Yourself from Recruitment Scams": SectionOther,
		"It's Great if you have:":                    SectionPreferred,
		"What Sets You Apart:":                       SectionPreferred,
		"What we look for":                           SectionRequired,
		"What you can bring":                         SectionRequired,
		"You will also have:":                        SectionRequired,
		"The impact you will have:":                  SectionOther,
		"What's In It For You:":                      SectionOther,
		"Why Cambridge Consultants?":                 SectionOther,
		"Pay":                                        SectionOther,
	}
	for h, want := range cases {
		got, ok := classifyHeading(h)
		if !ok || got != want {
			t.Errorf("%q: got %v (ok=%v), want %v", h, got, ok, want)
		}
	}
	for _, notHeading := range []string{
		"We are looking for someone with 5 years of experience building systems.",
		"- Requirements gathering with stakeholders",
		"Experience with SwiftUI",
		"Hands-on experience with FPGA or SoC development",
		"5+ years of experience",
		"",
	} {
		if s, ok := classifyHeading(notHeading); ok {
			t.Errorf("%q wrongly classified as heading %v", notHeading, s)
		}
	}
}

func TestMinYears(t *testing.T) {
	e := extractor(t)
	cases := map[string]int{
		"Requirements\n- 5-7 years of experience\n- 3+ years with Python": 3,
		"Requirements\n- Minimum of 2 yrs experience":                     2,
		"Qualifications\n- 10+ years":                                     10,
	}
	for text, want := range cases {
		got := e.Extract(text).MinYears
		if got == nil || *got != want {
			t.Errorf("%q: got %v, want %d", text, got, want)
		}
	}
	if got := e.Extract("Requirements\n- Founded in 2015, 2027 grads").MinYears; got != nil {
		t.Errorf("years false positive: %d", *got)
	}
}

func TestTaxonomyValidation(t *testing.T) {
	bad := map[string]string{
		"duplicate id":   "categories: {a: A}\nskills:\n  - {id: x, name: X, cat: a}\n  - {id: x, name: Y, cat: a}",
		"unknown cat":    "categories: {a: A}\nskills:\n  - {id: x, name: X, cat: b}",
		"unknown parent": "categories: {a: A}\nskills:\n  - {id: x, name: X, cat: a, parent: y}",
		"parent cycle":   "categories: {a: A}\nskills:\n  - {id: x, name: X, cat: a, parent: y}\n  - {id: y, name: Y, cat: a, parent: x}",
		"shared alias":   "categories: {a: A}\nskills:\n  - {id: x, name: X, cat: a, aliases: [foo]}\n  - {id: y, name: Y, cat: a, aliases: [FOO]}",
		"case collision": "categories: {a: A}\nskills:\n  - {id: x, name: X, cat: a, case: [Foo]}\n  - {id: y, name: Y, cat: a, aliases: [foo]}",
		"bad regex":      "categories: {a: A}\nskills:\n  - {id: x, name: X, cat: a, exclude: ['(']}",
		"bad slug":       "categories: {a: A}\nskills:\n  - {id: X Y, name: X, cat: a}",
	}
	for name, doc := range bad {
		if _, err := ParseTaxonomy([]byte(doc)); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
	a, _ := ParseTaxonomy([]byte(testTaxonomy))
	b, _ := ParseTaxonomy([]byte(testTaxonomy + "\n"))
	if a.Version == b.Version {
		t.Error("version must change when the file changes")
	}
}

// The committed taxonomy must always be valid.
func TestRepoTaxonomy(t *testing.T) {
	path := "../../../data/skills/taxonomy.yaml"
	if _, err := os.Stat(path); err != nil {
		t.Skip("taxonomy not found")
	}
	tax, err := LoadTaxonomy(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(tax.Skills) < 200 {
		t.Errorf("only %d skills", len(tax.Skills))
	}
	e := NewExtractor(tax)
	r := e.Extract("Requirements\n- 2+ years with Go, Kubernetes and PostgreSQL\n- Experience with LLMs and RAG pipelines\nNice to have\n- PyTorch")
	got := ids(r)
	for _, want := range []string{"go", "kubernetes", "postgresql", "llm", "rag", "pytorch"} {
		found := false
		for _, g := range got {
			found = found || g == want
		}
		if !found {
			t.Errorf("repo taxonomy missed %q (got %v)", want, got)
		}
	}

	// Regression cases from the adjudicated evaluation set.
	for text, want := range map[string][]string{
		"Good coding skills on C/C++ and Python.":                        {"c", "cpp", "python"},
		"Active TS/SCI clearance required. Experience with Python.":      {"python"},
		"Experience with control system modeling and Python.":            {"control-systems", "python"},
		"Run experimentation on robotics workloads with Python.":         {"python", "robotics"},
		"Familiar with Cadence Virtuoso, Spectre and HSPICE simulation.": {"circuit-simulation"},
	} {
		got := map[string]bool{}
		for _, g := range ids(e.Extract(text)) {
			got[g] = true
		}
		for _, w := range want {
			if !got[w] {
				t.Errorf("%q: missing %q (got %v)", text, w, got)
			}
		}
		if len(got) != len(want) {
			t.Errorf("%q: got %v, want exactly %v", text, got, want)
		}
	}
}

func TestBoilerplate(t *testing.T) {
	e := extractor(t)
	blurb := "Acme is committed to bringing cutting-edge Kubernetes and AWS technology to everyone."
	var texts []string
	for i := range 10 {
		texts = append(texts, blurb+"\nRequirements\n- Experience with Python and SQL for role "+string(rune('a'+i))+" at Acme today")
	}
	// the same job posted in 5 cities must not make its own lines boilerplate
	for range 5 {
		texts = append(texts, "Senior role building data platforms with Go and Kubernetes services at scale.\nRequirements\n- Go")
	}
	bp := BuildBoilerplate(texts)
	if !bp.Contains(blurb) {
		t.Fatal("blurb shared by 10/11 distinct postings not detected")
	}
	if bp.Contains("Senior role building data platforms with Go and Kubernetes services at scale.") {
		t.Fatal("duplicated posting counted more than once")
	}

	r := e.ExtractWith(texts[0], bp)
	got := ids(r)
	if strings.Join(got, ",") != "python,sql" || r.BoilerplateDropped != 2 {
		t.Fatalf("got %v, dropped %d; want python,sql and 2 dropped", got, r.BoilerplateDropped)
	}
	// boilerplate inside a requirement section is kept
	r = e.ExtractWith("Requirements\n"+blurb, bp)
	if strings.Join(ids(r), ",") != "aws,kubernetes" || r.BoilerplateDropped != 0 {
		t.Fatalf("requirement lines must never be filtered: %v", ids(r))
	}
	if BuildBoilerplate(texts[:3]) != nil {
		t.Fatal("too few postings should yield no boilerplate")
	}
}

func TestPatterns(t *testing.T) {
	tax, err := ParseTaxonomy([]byte(`
categories: {systems: Systems, practice: Practice, language: Languages}
skills:
  - {id: python, name: Python, cat: language}
  - {id: system-design, name: System Design, cat: systems, aliases: ["system design"], patterns: ['design(ing)? scalable [a-z ]{0,20}systems']}
  - {id: code-review, name: Code Review, cat: practice, patterns: ['review(ing)? (code|pull requests)']}
`))
	if err != nil {
		t.Fatal(err)
	}
	ex := NewExtractor(tax)
	cases := []struct {
		text string
		want map[string]Requirement
	}{
		{"Requirements\n- Experience designing scalable distributed systems in Python",
			map[string]Requirement{"system-design": Required, "python": Required}},
		{"What you'll do\n- Review pull requests\nRequirements\n- System design interviews",
			map[string]Requirement{"code-review": Mentioned, "system-design": Required}},
		{"Requirements\n- Design scalable\nsystems", map[string]Requirement{}}, // one line only
	}
	for _, c := range cases {
		got := map[string]Requirement{}
		for _, h := range ex.Extract(c.text).Hits {
			got[h.SkillID] = h.Requirement
		}
		if len(got) != len(c.want) {
			t.Errorf("%q: got %v, want %v", c.text, got, c.want)
			continue
		}
		for id, r := range c.want {
			if got[id] != r {
				t.Errorf("%q: %s got %v, want %v", c.text, id, got[id], r)
			}
		}
	}
}
