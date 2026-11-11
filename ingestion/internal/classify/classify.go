// Package classify assigns a level and a role family to a posting from its
// title (and department as a fallback). Rule-based and explainable: each
// result carries the rule that fired, so mistakes are easy to trace.
package classify

import (
	"regexp"
	"strings"
)

type Level string

const (
	LevelIntern  Level = "intern"
	LevelNewGrad Level = "new_grad" // new grad, entry level, junior, "Engineer I"
	LevelMid     Level = "mid"      // default when nothing else matches
	LevelSenior  Level = "senior"
	LevelStaff   Level = "staff_plus" // staff, principal, distinguished, fellow
	LevelManager Level = "manager"    // people managers, directors, VPs, heads of
)

type Family string

const (
	FamilySoftware Family = "software"
	FamilyML       Family = "ml_ai"
	FamilyData     Family = "data"
	FamilyInfra    Family = "infra_devops"
	FamilySecurity Family = "security"
	FamilyQA       Family = "qa"
	FamilyHardware Family = "hardware"
	FamilyResearch Family = "research"
	FamilyProduct  Family = "product"
	FamilyDesign   Family = "design"
	FamilySales    Family = "sales_marketing"
	FamilyBusiness Family = "business_ops" // finance, legal, HR, recruiting, ops, support
	FamilyOther    Family = "other"
)

// Tech reports whether the family counts as a technical role for skill stats.
func (f Family) Tech() bool {
	switch f {
	case FamilySoftware, FamilyML, FamilyData, FamilyInfra, FamilySecurity, FamilyQA, FamilyHardware, FamilyResearch:
		return true
	}
	return false
}

type Result struct {
	Level      Level
	Family     Family
	LevelRule  string
	FamilyRule string
}

type rule[T any] struct {
	name  string
	re    *regexp.Regexp
	value T
}

func r[T any](name, pattern string, v T) rule[T] {
	return rule[T]{name: name, re: regexp.MustCompile(`(?i)` + pattern), value: v}
}

// Level rules, first match wins.
var levelRules = []rule[Level]{
	r("intern", `\bintern(ship)?s?\b|\bco-?op\b|\bapprentice`, LevelIntern),
	r("manager", `\b(engineering|software|technical|eng|development|data|ml|it|security|qa|research|program|project|product|delivery)\s+manager\b|\bmanager\b|\bhead of\b|\bdirector\b|\bvp\b|vice president|\bchief\b|\bcto\b|\bciso\b`, LevelManager),
	r("staff+", `\bstaff\b|\bprincipal\b|\bdistinguished\b|\bfellow\b|\barchitect\b`, LevelStaff),
	r("senior", `\bsenior\b|\bsr\.?\b|\blead\b|\b(iii|iv|v)\b|\b(3|4|5)\b\s*$|\blevel\s*(3|4|5)\b|\bl[4-6]\b`, LevelSenior),
	r("new grad", `new\s*grad|graduate|entry[-\s]?level|early[-\s]?career|university|campus|\bjunior\b|\bjr\.?\b|\bassociate\s+(software|data|ml|machine|engineer|developer)|\b(i|1)\b\s*($|[,(-])|\blevel\s*1\b|\bl[1-3]\b|residency|resident\b|fellowship`, LevelNewGrad),
}

// Family rules, first match wins: specific non-tech titles first (so
// "Product Manager" and "Account Manager" do not fall into tech), then tech
// families from most to least specific.
var familyRules = []rule[Family]{
	r("product manager", `product (manager|management|owner|lead|director)|\bpm\b|technical program manager|\btpm\b|program manager`, FamilyProduct),
	r("design", `\bdesigner\b|\bux\b|\bui/ux\b|user experience|user research|design (lead|manager|director)|creative director`, FamilyDesign),
	r("sales/marketing", `\bsales\b|account (executive|manager|director)|\bae\b|\bsdr\b|\bbdr\b|business development|marketing|growth|partnerships?|customer success|solutions? (consultant|architect|engineer)|sales engineer|pre-?sales|go[- ]to[- ]market|\bgtm\b|communications|\bpr\b|brand|content|social media|demand gen|revenue|community`, FamilySales),
	r("security", `security|\bsoc\b|threat|cyber|penetration|\bappsec\b|vulnerab|detection (and|&) response|\bgrc\b`, FamilySecurity),
	r("ml/ai", `machine learning|\bml\b|\bmle\b|\bai\b|artificial intelligence|deep learning|\bllm|computer vision|\bnlp\b|perception|applied scientist|research (scientist|engineer)|data scien|\bgenai\b|generative`, FamilyML),
	r("data", `\bdata\b|analytics|\banalyst\b|business intelligence|\bbi\b|\betl\b|database|\bdba\b|statistic|quantitative|\bquant\b`, FamilyData),
	r("qa", `\bqa\b|quality (assurance|engineer)|\btest(ing)?\b|\bsdet\b|automation engineer|verification engineer`, FamilyQA),
	r("hardware", `hardware|embedded|firmware|fpga|asic|silicon|\brtl\b|\brf\b|electrical|electronics|mechanical|mechatronic|avionics|propulsion|robotics|manufacturing engineer|\bpcb\b|analog|chip|semiconductor|\bdsp\b|optical|photonics|systems engineer`, FamilyHardware),
	r("infra/devops", `devops|\bsre\b|site reliability|infrastructure|platform engineer|cloud|network engineer|systems administrator|sysadmin|\bit\b engineer|reliability|release engineer|build engineer|kubernetes|production engineer`, FamilyInfra),
	r("software", `software|\bswe\b|engineering (manager|lead|director|head)|head of engineering|developer|programmer|back[- ]?end|front[- ]?end|full[- ]?stack|\bios\b|android|mobile|web|application engineer|engineer(ing)?\b.*\b(api|platform|product|growth)|forward deployed|member of technical staff|\bmts\b|\bengineer\b`, FamilySoftware),
	r("research", `research|scientist|phd`, FamilyResearch),
	r("business/ops", `recruit|talent|people|\bhr\b|human resources|finance|financial|accountant|accounting|controller|\btax\b|legal|counsel|attorney|paralegal|compliance|payroll|operations|office|executive assistant|administrative|support|customer|procurement|supply chain|logistics|facilities|workplace|analyst|strategy|consultant`, FamilyBusiness),
}

var deptRules = []rule[Family]{
	r("dept engineering", `engineering|r&d|technology|software|product development`, FamilySoftware),
	r("dept data", `\bdata\b|analytics`, FamilyData),
	r("dept sales", `sales|marketing|growth|revenue`, FamilySales),
	r("dept business", `finance|legal|people|hr|operations|recruit|g&a`, FamilyBusiness),
}

// Title classifies a posting. Engineering managers keep their technical
// family (level manager), so they can be filtered either way.
func Title(title, department string) Result {
	t := strings.TrimSpace(title)
	res := Result{Level: LevelMid, Family: FamilyOther, LevelRule: "default"}
	for _, lr := range levelRules {
		if lr.re.MatchString(t) {
			res.Level, res.LevelRule = lr.value, lr.name
			break
		}
	}
	for _, fr := range familyRules {
		if fr.re.MatchString(t) {
			res.Family, res.FamilyRule = fr.value, fr.name
			break
		}
	}
	if res.Family == FamilyOther && department != "" {
		for _, dr := range deptRules {
			if dr.re.MatchString(department) {
				res.Family, res.FamilyRule = dr.value, dr.name
				break
			}
		}
	}
	return res
}
