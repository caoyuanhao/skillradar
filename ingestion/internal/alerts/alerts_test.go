package alerts

import (
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

// healthy is an ordinary evening: syncs running, a few boards gone.
func healthy() State {
	return State{
		LastSuccess: now.Add(-time.Minute),
		Platforms: []Platform{{ATS: "ashby", Active: 673, Failing: 5}, {ATS: "greenhouse", Active: 772, Failing: 5},
			{ATS: "lever", Active: 295}},
		LastBuild:        now.Add(-6 * time.Hour),
		WorkedSinceBuild: 6 * time.Hour,
	}
}

func TestCheck(t *testing.T) {
	const day = 24 * time.Hour
	for _, tc := range []struct {
		name   string
		change func(*State)
		want   string // keys, space separated
	}{
		{"healthy", func(*State) {}, ""},
		{"quiet hours: nothing is due", func(s *State) { s.LastSuccess = now.Add(-9 * time.Hour) }, ""},
		{"catching up after a night's sleep", func(s *State) { s.Overdue = 1700 }, ""},
		{"a few stragglers", func(s *State) { s.Overdue, s.LastSuccess = MinOverdue-1, now.Add(-9*time.Hour) }, ""},
		{"stopped", func(s *State) { s.Overdue, s.LastSuccess = MinOverdue, now.Add(-StalledAfter) }, "collection"},
		{"stopped for just under an hour", func(s *State) { s.Overdue, s.LastSuccess = 1700, now.Add(time.Second-StalledAfter) }, ""},
		{"never synced", func(s *State) { s.Overdue, s.LastSuccess = 45, time.Time{} }, "collection"},

		{"Ashby below 5%", func(s *State) { s.Platforms[0].Failing = 33 }, ""},
		{"Ashby at 5%", func(s *State) { s.Platforms[0].Failing = 34 }, "platform:ashby"},
		{"Lever below the minimum", func(s *State) { s.Platforms[2].Failing = MinFailing - 1 }, ""},
		{"Lever at the minimum", func(s *State) { s.Platforms[2].Failing = MinFailing }, "platform:lever"},

		{"one version the extractor cannot handle", func(s *State) { s.Unextracted = 1 }, ""},
		{"extractor down", func(s *State) { s.Unextracted = 300 }, "extraction"},

		// The builder only runs while the stack is up.
		{"old build, computer was off", func(s *State) { s.LastBuild, s.WorkedSinceBuild = now.Add(-5*day), 2*time.Hour }, ""},
		{"builder stuck", func(s *State) { s.LastBuild, s.WorkedSinceBuild = now.Add(-2*day), BuildWithin }, "trends"},
		{"never built", func(s *State) { s.LastBuild, s.WorkedSinceBuild = time.Time{}, BuildWithin }, "trends"},

		{"everything at once", func(s *State) {
			s.Overdue, s.LastSuccess = 1700, now.Add(-3*time.Hour)
			s.Platforms[1].Failing = 700
			s.Unextracted, s.WorkedSinceBuild = 50, 10*time.Hour
			s.Deactivated = []DeactivatedDay{{Day: now.Add(-day), Names: []string{"Acme"}}}
		}, "collection platform:greenhouse extraction trends deactivated:2026-12-27"},
	} {
		s := healthy()
		tc.change(&s)
		got := Check(s, now)
		if got == nil {
			t.Errorf("%s: nil would be null in JSON", tc.name)
		}
		var keys []string
		for _, a := range got {
			keys = append(keys, a.Key)
			if a.Title == "" || a.Detail == "" {
				t.Errorf("%s: empty text in %+v", tc.name, a)
			}
			if a.Once != strings.HasPrefix(a.Key, "deactivated:") {
				t.Errorf("%s: once = %v for %s", tc.name, a.Once, a.Key)
			}
		}
		if k := strings.Join(keys, " "); k != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, k, tc.want)
		}
	}
}

func TestTexts(t *testing.T) {
	s := healthy()
	s.Overdue, s.LastSuccess, s.NetworkDownSince = 1204, now.Add(-3*time.Hour), now.Add(-90*time.Minute)
	s.Deactivated = []DeactivatedDay{
		{Day: time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC), Names: strings.Split("A B C D E F G H I J", " ")},
		{Day: time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC), Names: []string{"Acme"}},
	}
	got := Check(s, now)
	want := []Alert{
		{Key: "collection", Title: "Collection has stopped", Detail: "1204 companies are waiting, but no sync has succeeded for 3 hours." +
			" This computer has not reached any job board for 90 minutes (DNS or connection failures)."},
		{Key: "deactivated:2026-12-26", Once: true, Title: "10 companies deactivated on 26 December",
			Detail: "Their job boards are gone (404), so syncing stopped and the open jobs were closed: A, B, C, D, E, F, G, H and 2 more."},
		{Key: "deactivated:2026-12-27", Once: true, Title: "1 company deactivated on 27 December",
			Detail: "Its job board is gone (404), so syncing stopped and the open jobs were closed: Acme."},
	}
	if len(got) != len(want) {
		t.Fatalf("%d alerts, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("alert %d:\n got %+v\nwant %+v", i, got[i], want[i])
		}
	}
	for d, w := range map[time.Duration]string{time.Hour: "60 minutes", 2 * time.Hour: "2 hours", 47 * time.Hour: "47 hours", 49 * time.Hour: "2 days"} {
		if g := rough(d); g != w {
			t.Errorf("rough(%v) = %q, want %q", d, g, w)
		}
	}
}
