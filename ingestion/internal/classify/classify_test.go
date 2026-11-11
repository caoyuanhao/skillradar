package classify

import "testing"

func TestTitle(t *testing.T) {
	cases := []struct {
		title, dept string
		level       Level
		family      Family
	}{
		{"Software Engineer Intern (Summer 2027)", "", LevelIntern, FamilySoftware},
		{"Machine Learning Engineer, New Grad", "", LevelNewGrad, FamilyML},
		{"Software Engineer I", "", LevelNewGrad, FamilySoftware},
		{"Software Engineer II", "", LevelMid, FamilySoftware},
		{"Senior Backend Engineer", "", LevelSenior, FamilySoftware},
		{"Sr. Data Engineer", "", LevelSenior, FamilyData},
		{"Staff Site Reliability Engineer", "", LevelStaff, FamilyInfra},
		{"Principal Security Engineer", "", LevelStaff, FamilySecurity},
		{"Engineering Manager, Payments", "", LevelManager, FamilySoftware},
		{"Senior Product Manager", "", LevelManager, FamilyProduct},
		{"Account Executive, Enterprise", "", LevelMid, FamilySales},
		{"Senior Account Manager", "", LevelManager, FamilySales},
		{"Solutions Engineer", "", LevelMid, FamilySales},
		{"Product Designer", "", LevelMid, FamilyDesign},
		{"Research Scientist, LLM Post-Training", "", LevelMid, FamilyML},
		{"Data Scientist", "", LevelMid, FamilyML},
		{"Data Analyst", "", LevelMid, FamilyData},
		{"FPGA Design Engineer", "", LevelMid, FamilyHardware},
		{"Embedded Software Engineer", "", LevelMid, FamilyHardware},
		{"QA Automation Engineer", "", LevelMid, FamilyQA},
		{"iOS Engineer", "", LevelMid, FamilySoftware},
		{"Member of Technical Staff", "", LevelStaff, FamilySoftware},
		{"Forward Deployed Engineer", "", LevelMid, FamilySoftware},
		{"Recruiter, Technical", "", LevelMid, FamilyBusiness},
		{"Senior Accountant", "", LevelSenior, FamilyBusiness},
		{"Legal Counsel", "", LevelMid, FamilyBusiness},
		{"Customer Support Specialist", "", LevelMid, FamilyBusiness},
		{"Associate Software Engineer", "", LevelNewGrad, FamilySoftware},
		{"Tech Lead, Infrastructure", "", LevelSenior, FamilyInfra},
		{"Platform Engineer", "", LevelMid, FamilyInfra},
		{"Mechanical Engineer", "", LevelMid, FamilyHardware},
		{"Generalist", "Engineering", LevelMid, FamilySoftware},
		{"Specialist", "", LevelMid, FamilyOther},
	}
	for _, c := range cases {
		got := Title(c.title, c.dept)
		if got.Level != c.level || got.Family != c.family {
			t.Errorf("%q: got %s/%s (rules %q/%q), want %s/%s",
				c.title, got.Level, got.Family, got.LevelRule, got.FamilyRule, c.level, c.family)
		}
	}
}

func TestTech(t *testing.T) {
	if !FamilyML.Tech() || !FamilyHardware.Tech() || FamilySales.Tech() || FamilyProduct.Tech() {
		t.Error("Tech() classification wrong")
	}
}
