package extractor

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"skillradar/ingestion/internal/skills"
)

func testExtractor(t *testing.T) *skills.Extractor {
	t.Helper()
	tax, err := skills.ParseTaxonomy([]byte(`
categories: {language: Languages, container: Containers}
skills:
  - {id: python, name: Python, cat: language, aliases: [python3]}
  - {id: go, name: Go, cat: language, aliases: [golang], ctx: [Go]}
  - {id: kubernetes, name: Kubernetes, cat: container, aliases: [k8s]}
`))
	if err != nil {
		t.Fatal(err)
	}
	return skills.NewExtractor(tax)
}

func post(t *testing.T, h http.HandlerFunc, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/v1/extract", strings.NewReader(body)))
	return rec
}

func TestTextHandler(t *testing.T) {
	h := TextHandler(testExtractor(t))
	rec := post(t, h, `{"text": "Built services in Python and python3 on k8s.\nAlso Kubernetes operators."}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var got textResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.TaxonomyVersion == "" || len(got.Skills) != 2 {
		t.Fatalf("got %+v", got)
	}
	for _, s := range got.Skills {
		if s.Mentions != 2 || len(s.Terms) != 2 {
			t.Errorf("%s: mentions %d terms %v", s.ID, s.Mentions, s.Terms)
		}
	}
}

func TestTextHandlerAmbiguousNeedsContext(t *testing.T) {
	h := TextHandler(testExtractor(t))
	var got textResponse
	_ = json.Unmarshal(post(t, h, `{"text": "Go team!"}`).Body.Bytes(), &got)
	if len(got.Skills) != 0 {
		t.Fatalf("bare 'Go' should not count: %+v", got.Skills)
	}
	_ = json.Unmarshal(post(t, h, `{"text": "Go and Python"}`).Body.Bytes(), &got)
	if len(got.Skills) != 2 {
		t.Fatalf("'Go' next to Python should count: %+v", got.Skills)
	}
}

func TestTextHandlerRejectsBadInput(t *testing.T) {
	h := TextHandler(testExtractor(t))
	if rec := post(t, h, `{not json`); rec.Code != http.StatusBadRequest {
		t.Errorf("bad JSON: %d", rec.Code)
	}
	big := `{"text": "` + strings.Repeat("a", MaxTextBytes+10) + `"}`
	if rec := post(t, h, big); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("too large: %d", rec.Code)
	}
	if rec := post(t, h, `{}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"skills":[]`) {
		t.Errorf("empty: %d %s", rec.Code, rec.Body)
	}
}
