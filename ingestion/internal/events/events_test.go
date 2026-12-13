package events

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

// keys returns the sorted field names of a JSON object.
func keys(t *testing.T, raw []byte) []string {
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

func strict(t *testing.T, raw []byte, v any) {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		t.Fatalf("contract has a field the producer does not know: %v", err)
	}
}

// The published shape of jobs.changed matches docs/events, field for field:
// core-api's NotificationFlowTest consumes the same file.
func TestJobsChangedMatchesContract(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "events", "jobs.changed.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var env Envelope
	strict(t, raw, &env)
	var p JobPayload
	strict(t, env.Payload, &p)
	if env.Type != JobUpdated || env.Version != 1 || p.JobID == 0 || p.ContentHash == "" {
		t.Fatalf("unexpected contract content: %+v %+v", env, p)
	}

	// Marshalling a fully populated payload yields exactly the contract's keys.
	full, _ := json.Marshal(JobPayload{JobID: 1, CompanyID: 1, Company: "c", ATS: "a", ExternalID: "e", Title: "t",
		Location: "l", URL: "u", Status: "OPEN", Version: 1, ContentHash: "h", ContentChanged: true})
	if got, want := keys(t, full), keys(t, env.Payload); !reflect.DeepEqual(got, want) {
		t.Fatalf("payload keys %v, contract %v", got, want)
	}
	envJSON, _ := json.Marshal(Envelope{EventID: "x", Type: JobCreated, Version: 1, OccurredAt: time.Now(), Payload: full})
	if got, want := keys(t, envJSON), keys(t, raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("envelope keys %v, contract %v", got, want)
	}
}
