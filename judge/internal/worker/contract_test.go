package worker

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"
)

// Contract tests against docs/events (no database needed): the judge consumes
// judge.requested (produced by core-api) and produces judge.completed
// (consumed by core-api).

func contract(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "events", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func jsonKeys(t *testing.T, raw []byte) []string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func decodeStrict(t *testing.T, raw []byte, v any) {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		t.Fatalf("contract field unknown to the judge: %v", err)
	}
}

func TestJudgeRequestedContract(t *testing.T) {
	raw := contract(t, "judge.requested.v1.json")
	var env Envelope
	decodeStrict(t, raw, &env)
	var p RequestPayload
	decodeStrict(t, env.Payload, &p)
	if env.Type != TypeRequested || env.Version != 1 || p.SubmissionID != 7 {
		t.Fatalf("judge cannot read core-api's request: %+v %+v", env, p)
	}
}

func TestJudgeCompletedContract(t *testing.T) {
	raw := contract(t, "judge.completed.v1.json")
	var env Envelope
	decodeStrict(t, raw, &env)
	var want CompletedPayload
	decodeStrict(t, env.Payload, &want)

	payload, _ := json.Marshal(CompletedPayload{SubmissionID: 1, UserID: 2, ProblemID: 3, Verdict: "AC", Passed: 1, Total: 1})
	if got, w := jsonKeys(t, payload), jsonKeys(t, env.Payload); !reflect.DeepEqual(got, w) {
		t.Fatalf("judge.completed payload keys %v, contract %v", got, w)
	}
	value, _ := json.Marshal(Envelope{EventID: "x", Type: TypeCompleted, Version: 1, OccurredAt: time.Now(), Payload: payload})
	if got, w := jsonKeys(t, value), jsonKeys(t, raw); !reflect.DeepEqual(got, w) {
		t.Fatalf("envelope keys %v, contract %v", got, w)
	}
	if env.Type != TypeCompleted || want.UserID == 0 {
		t.Fatalf("unexpected contract: %+v", want)
	}
}
