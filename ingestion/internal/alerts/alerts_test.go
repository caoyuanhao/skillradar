package alerts

import (
	"strings"
	"testing"
	"time"
	"unicode"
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
		for _, lang := range []string{"", "zh"} {
			got := Check(s, now, lang)
			if got == nil {
				t.Errorf("%s: nil would be null in JSON", tc.name)
			}
			var keys []string
			for _, a := range got {
				keys = append(keys, a.Key)
				if isChinese(a.Title) != (lang == "zh") || isChinese(a.Detail) != (lang == "zh") {
					t.Errorf("%s: not in language %q: %+v", tc.name, lang, a)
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
}

func isChinese(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) })
}

func TestTexts(t *testing.T) {
	s := healthy()
	s.Overdue, s.LastSuccess, s.NetworkDownSince = 1204, now.Add(-3*time.Hour), now.Add(-90*time.Minute)
	s.Platforms[1].Failing, s.Platforms[1].LastError = 700, "403 Forbidden"
	s.Unextracted, s.WorkedSinceBuild = 50, 10*time.Hour
	s.Deactivated = []DeactivatedDay{
		{Day: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC), Names: strings.Split("A B C D E F G H I J", " ")},
		{Day: time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC), Names: []string{"Acme"}},
	}
	for lang, want := range map[string][]string{
		"en": {
			"Collection has stopped", "1204 companies are waiting, but no sync has succeeded for 3 hours." +
				" This computer has not reached any job board for 90 minutes (DNS or connection failures).",
			"Greenhouse syncs keep failing", "700 of 772 companies have failed 3 or more times in a row. Latest error: 403 Forbidden",
			"Skill extraction is behind", "50 posting versions have waited more than 3 hours for it, so trends are missing them." +
				" The reason is in the skill-extractor container's log.",
			"Trends are out of date", "The last build was 6 hours ago; one is due every 6 hours while the stack is up." +
				" The reason is in the trends-builder container's log.",
			"10 companies deactivated on 6 December", "Their job boards are gone (404), so syncing stopped and the open jobs were closed:" +
				" A, B, C, D, E, F, G, H and 2 more. No action needed.",
			"1 company deactivated on 27 December", "Its job board is gone (404), so syncing stopped and the open jobs were closed: Acme. No action needed.",
		},
		"zh": {
			"岗位抓取已停止", "有 1204 家公司在等待抓取，但已经 3 小时没有成功过一次。这台电脑已经 90 分钟连不上任何招聘网站（DNS 或连接失败），请检查网络。",
			"Greenhouse 的抓取大面积失败", "772 家公司中有 700 家连续失败了至少 3 次。最近的错误：403 Forbidden",
			"技能抽取没有跟上", "有 50 个岗位版本等了超过 3 小时还没有抽取技能，趋势里缺少它们的数据。原因见 skill-extractor 容器的日志。",
			"趋势数据没有按时更新", "上次更新是 6 小时前，而服务运行时应该每 6 小时更新一次。原因见 trends-builder 容器的日志。",
			"12 月 6 日停用了 10 家公司", "A、B、C、D、E、F、G、H 等 10 家公司的招聘页已经不存在（404），系统停止了抓取，并把在招岗位标记为已关闭。不用处理。",
			"12 月 27 日停用了 1 家公司", "Acme 的招聘页已经不存在（404），系统停止了抓取，并把在招岗位标记为已关闭。不用处理。",
		},
	} {
		var got []string
		for _, a := range Check(s, now, lang) {
			got = append(got, a.Title, a.Detail)
		}
		if len(got) != len(want) {
			t.Fatalf("%s: %d texts, want %d: %q", lang, len(got), len(want), got)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s:\n got %s\nwant %s", lang, got[i], want[i])
			}
		}
	}
	for d, w := range map[time.Duration]string{time.Hour: "60 m", 2 * time.Hour: "2 h", 47 * time.Hour: "47 h", 49 * time.Hour: "2 d"} {
		if g := rough(d, "m", "h", "d"); g != w {
			t.Errorf("rough(%v) = %q, want %q", d, g, w)
		}
	}
}
