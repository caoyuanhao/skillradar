package alerts

import (
	"fmt"
	"strings"
	"time"
)

// words writes the title and detail of each alert in one language.
type words interface {
	collection(s State, now time.Time) Alert
	platform(p Platform) Alert
	extraction(s State) Alert
	trends(s State, now time.Time) Alert
	deactivated(d DeactivatedDay) Alert
}

// in returns the words of a language: "zh" is Chinese, anything else English.
func in(lang string) words {
	if lang == "zh" {
		return chinese{}
	}
	return english{}
}

type english struct{}

func (e english) collection(s State, now time.Time) Alert {
	a := Alert{Title: "Collection has stopped", Detail: fmt.Sprintf("%d companies are waiting, but no sync has succeeded for %s.",
		s.Overdue, e.rough(now.Sub(s.LastSuccess)))}
	if s.LastSuccess.IsZero() {
		a.Detail = fmt.Sprintf("%d companies are waiting and no sync has ever succeeded.", s.Overdue)
	}
	if s.NetworkDownSince.IsZero() {
		a.Detail += " The reason is in the ingestion container's log."
	} else {
		a.Detail += fmt.Sprintf(" This computer has not reached any job board for %s (DNS or connection failures).",
			e.rough(now.Sub(s.NetworkDownSince)))
	}
	return a
}

func (english) platform(p Platform) Alert {
	return Alert{Title: p.name() + " syncs keep failing",
		Detail: fmt.Sprintf("%d of %d companies have failed %d or more times in a row. Latest error: %s",
			p.Failing, p.Active, FailingAfter, p.LastError)}
}

func (e english) extraction(s State) Alert {
	return Alert{Title: "Skill extraction is behind",
		Detail: fmt.Sprintf("%d posting versions have waited more than %s for it, so trends are missing them."+
			" The reason is in the skill-extractor container's log.", s.Unextracted, e.rough(ExtractWithin))}
}

func (e english) trends(s State, now time.Time) Alert {
	last := "They were never built"
	if !s.LastBuild.IsZero() {
		last = "The last build was " + e.rough(now.Sub(s.LastBuild)) + " ago"
	}
	return Alert{Title: "Trends are out of date",
		Detail: last + "; one is due every 6 hours while the stack is up. The reason is in the trends-builder container's log."}
}

func (english) deactivated(d DeactivatedDay) Alert {
	what, whose := fmt.Sprintf("%d companies", len(d.Names)), "Their job boards are"
	if len(d.Names) == 1 {
		what, whose = "1 company", "Its job board is"
	}
	names := strings.Join(d.Names[:min(len(d.Names), maxNames)], ", ")
	if more := len(d.Names) - maxNames; more > 0 {
		names += fmt.Sprintf(" and %d more", more)
	}
	return Alert{Title: what + " deactivated on " + d.Day.Format("2 January"),
		Detail: whose + " gone (404), so syncing stopped and the open jobs were closed: " + names + ". No action needed."}
}

func (english) rough(d time.Duration) string { return rough(d, "minutes", "hours", "days") }

type chinese struct{}

func (c chinese) collection(s State, now time.Time) Alert {
	a := Alert{Title: "岗位抓取已停止", Detail: fmt.Sprintf("有 %d 家公司在等待抓取，但已经 %s没有成功过一次。",
		s.Overdue, c.rough(now.Sub(s.LastSuccess)))}
	if s.LastSuccess.IsZero() {
		a.Detail = fmt.Sprintf("有 %d 家公司在等待抓取，但还从来没有成功过。", s.Overdue)
	}
	if s.NetworkDownSince.IsZero() {
		a.Detail += "原因见 ingestion 容器的日志。"
	} else {
		a.Detail += fmt.Sprintf("这台电脑已经 %s连不上任何招聘网站（DNS 或连接失败），请检查网络。", c.rough(now.Sub(s.NetworkDownSince)))
	}
	return a
}

func (chinese) platform(p Platform) Alert {
	return Alert{Title: p.name() + " 的抓取大面积失败",
		Detail: fmt.Sprintf("%d 家公司中有 %d 家连续失败了至少 %d 次。最近的错误：%s", p.Active, p.Failing, FailingAfter, p.LastError)}
}

func (c chinese) extraction(s State) Alert {
	return Alert{Title: "技能抽取没有跟上",
		Detail: fmt.Sprintf("有 %d 个岗位版本等了超过 %s还没有抽取技能，趋势里缺少它们的数据。原因见 skill-extractor 容器的日志。",
			s.Unextracted, c.rough(ExtractWithin))}
}

func (c chinese) trends(s State, now time.Time) Alert {
	last := "还从来没有生成过"
	if !s.LastBuild.IsZero() {
		last = "上次更新是 " + c.rough(now.Sub(s.LastBuild)) + "前"
	}
	return Alert{Title: "趋势数据没有按时更新", Detail: last + "，而服务运行时应该每 6 小时更新一次。原因见 trends-builder 容器的日志。"}
}

func (chinese) deactivated(d DeactivatedDay) Alert {
	names := strings.Join(d.Names[:min(len(d.Names), maxNames)], "、") + " "
	if len(d.Names) > maxNames {
		names += fmt.Sprintf("等 %d 家公司", len(d.Names))
	}
	return Alert{Title: fmt.Sprintf("%s停用了 %d 家公司", d.Day.Format("1 月 2 日"), len(d.Names)),
		Detail: names + "的招聘页已经不存在（404），系统停止了抓取，并把在招岗位标记为已关闭。不用处理。"}
}

func (chinese) rough(d time.Duration) string { return rough(d, "分钟", "小时", "天") }

func (p Platform) name() string { return strings.ToUpper(p.ATS[:1]) + p.ATS[1:] }

// rough renders a duration the way a person would say it.
func rough(d time.Duration, minutes, hours, days string) string {
	switch {
	case d < 2*time.Hour:
		return fmt.Sprintf("%d %s", int(d.Minutes()), minutes)
	case d < 48*time.Hour:
		return fmt.Sprintf("%d %s", int(d.Hours()), hours)
	default:
		return fmt.Sprintf("%d %s", int(d.Hours()/24), days)
	}
}
