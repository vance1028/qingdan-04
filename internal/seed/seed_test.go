package seed

import (
	"testing"

	"qingdan/internal/errs"
	"qingdan/internal/model"
	"qingdan/internal/policy"
	"qingdan/internal/resolve"
	"qingdan/internal/ver"
	"qingdan/internal/waive"
)

func TestLibraryHoldsTwoCataloguesAndBothRead(t *testing.T) {
	all, err := Library()
	if err != nil {
		t.Fatalf("内置目录读不出来：%v", err)
	}
	if len(all) != Count() || Count() != 2 {
		t.Fatalf("目录 %d 份，Count 说 %d 份，应当都是 2 份", len(all), Count())
	}
	want := []string{IDMain, IDClean}
	got := IDs()
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 份是 %q，应当是 %q", i+1, got[i], want[i])
		}
		if all[i].Bill.ID != want[i] {
			t.Fatalf("第 %d 份目录的编号是 %q", i+1, all[i].Bill.ID)
		}
	}
}

func TestFindLooksACatalogueUpById(t *testing.T) {
	one, err := Find(IDMain)
	if err != nil {
		t.Fatalf("找 %s 出错：%v", IDMain, err)
	}
	if one.Bill.Product != "结算网关 settle-gateway" {
		t.Fatalf("产品是 %q", one.Bill.Product)
	}
	_, err = Find("说不清")
	if err == nil {
		t.Fatalf("没有这份目录却找到了")
	}
	if got := errs.CodeOf(err); got != errs.CodeNotFound {
		t.Fatalf("失败代码是 %s，应当是 %s", got, errs.CodeNotFound)
	}
}

func TestMainCatalogueIsTheShapeTheBoardsReportOn(t *testing.T) {
	set, err := Find(IDMain)
	if err != nil {
		t.Fatalf("找 %s 出错：%v", IDMain, err)
	}
	if got := set.Bill.Len(); got != 12 {
		t.Fatalf("组件 %d 个，应当 12 个", got)
	}
	if got := set.Bill.Direct(); got != 6 {
		t.Fatalf("直接依赖 %d 个，应当 6 个", got)
	}
	if got := len(set.Advisories); got != 8 {
		t.Fatalf("公告 %d 条，应当 8 条", got)
	}
	if got := len(set.Waivers); got != 3 {
		t.Fatalf("豁免 %d 条，应当 3 条", got)
	}
	if got := len(set.Bill.Licenses()); got != 5 {
		t.Fatalf("许可证 %d 种，应当 5 种", got)
	}
	if set.Mirror.Cold != 1 {
		t.Fatalf("镜像预热 %d 次，应当 1 次", set.Mirror.Cold)
	}
	if got := set.Bill.AnchorText(); got != "2026-08-17 09:00:00 +08:00" {
		t.Fatalf("生成时刻是 %q", got)
	}
	if set.Policy.WorstAllowed != model.SeverityHigh {
		t.Fatalf("允许的最高严重度是 %q", set.Policy.WorstAllowed)
	}
	if set.Policy.StaleMinor != 3 {
		t.Fatalf("允许落后 %d 档，应当 3 档", set.Policy.StaleMinor)
	}
}

func TestMainCatalogueBreaksThePolicyInFourWays(t *testing.T) {
	set, err := Find(IDMain)
	if err != nil {
		t.Fatalf("找 %s 出错：%v", IDMain, err)
	}
	findings := resolve.Run(set.Bill, set.Advisories)
	if len(findings) != 5 {
		t.Fatalf("命中 %d 条，应当 5 条", len(findings))
	}
	split := waive.Apply(findings, set.Waivers, set.Bill.Anchor)
	if len(split.Waived) != 1 {
		t.Fatalf("豁免 %d 条，应当 1 条", len(split.Waived))
	}
	if len(split.Live) != 4 {
		t.Fatalf("仍计 %d 条，应当 4 条", len(split.Live))
	}
	breaches := policy.Check(set.Bill, split.Live, set.Policy)
	if len(breaches) != 6 {
		t.Fatalf("不合规 %d 处，应当 6 处", len(breaches))
	}
	counts := policy.Tally(breaches)
	want := map[policy.Rule]int{
		policy.RuleLicense:  1,
		policy.RuleSeverity: 2,
		policy.RuleStale:    2,
		policy.RuleSupplier: 1,
	}
	for rule, n := range want {
		if got := counts[rule]; got != n {
			t.Fatalf("%s 有 %d 处，应当 %d 处", rule, got, n)
		}
	}
	if err := policy.Refuse(set.Bill, breaches); err == nil {
		t.Fatalf("有 6 处不合规却没有拒收")
	} else if got := errs.ExitOf(err); got != 5 {
		t.Fatalf("退出状态是 %d，应当是 5", got)
	}
}

func TestMainCatalogueCarriesBothDecisiveVersionPairs(t *testing.T) {
	set, err := Find(IDMain)
	if err != nil {
		t.Fatalf("找 %s 出错：%v", IDMain, err)
	}
	cases := []struct {
		advisory  string
		component string
		shipped   string
		fixed     string
		affected  bool
	}{
		{"A-2601", "acme/httpx", "1.10.0", "1.9.0", false},
		{"A-2602", "acme/jsonx", "2.0.0", "10.0.0", true},
		{"A-2606", "foxa/logx", "2.11.4", "2.11.0", false},
		{"A-2608", "iota/tlsx", "4.0.2", "4.0.3", true},
	}
	for _, one := range cases {
		component, ok := set.Bill.Find(one.component)
		if !ok {
			t.Fatalf("清单上没有 %s", one.component)
		}
		if got := component.Version.String(); got != one.shipped {
			t.Fatalf("%s 现用 %s，应当是 %s", one.component, got, one.shipped)
		}
		var advisory model.Advisory
		found := false
		for _, candidate := range set.Advisories {
			if candidate.ID == one.advisory {
				advisory, found = candidate, true
				break
			}
		}
		if !found {
			t.Fatalf("没有公告 %s", one.advisory)
		}
		if got := advisory.FixedIn.String(); got != one.fixed {
			t.Fatalf("%s 修复于 %s，应当是 %s", one.advisory, got, one.fixed)
		}
		if got := advisory.Affects(component.Version); got != one.affected {
			t.Fatalf("%s 对 %s（现用 %s 修复于 %s）是否受影响为 %v，应当是 %v",
				one.advisory, one.component, one.shipped, one.fixed, got, one.affected)
		}
	}
}

func TestCleanCatalogueSatisfiesThePolicyAndItsMirrorIsWarm(t *testing.T) {
	set, err := Find(IDClean)
	if err != nil {
		t.Fatalf("找 %s 出错：%v", IDClean, err)
	}
	if got := set.Bill.Len(); got != 7 {
		t.Fatalf("组件 %d 个，应当 7 个", got)
	}
	if set.Mirror.Cold != 0 {
		t.Fatalf("镜像预热 %d 次，应当 0 次", set.Mirror.Cold)
	}
	if got := len(set.Waivers); got != 0 {
		t.Fatalf("豁免 %d 条，应当 0 条", got)
	}
	findings := resolve.Run(set.Bill, set.Advisories)
	if len(findings) != 0 {
		t.Fatalf("命中 %d 条，应当一条也不命中", len(findings))
	}
	if got := len(resolve.Fixed(set.Bill, set.Advisories)); got != 4 {
		t.Fatalf("已修复 %d 条，应当 4 条", got)
	}
	breaches := policy.Check(set.Bill, findings, set.Policy)
	if len(breaches) != 0 {
		t.Fatalf("不合规 %d 处，应当 0 处", len(breaches))
	}
	if err := policy.Refuse(set.Bill, breaches); err != nil {
		t.Fatalf("合规基线不该被拒收：%v", err)
	}
}

func TestBothCataloguesShareTheSameAnchorAndPolicy(t *testing.T) {
	main, err := Find(IDMain)
	if err != nil {
		t.Fatalf("找 %s 出错：%v", IDMain, err)
	}
	clean, err := Find(IDClean)
	if err != nil {
		t.Fatalf("找 %s 出错：%v", IDClean, err)
	}
	if !main.Bill.Anchor.Equal(clean.Bill.Anchor) {
		t.Fatalf("两份目录的生成时刻不同：%s 与 %s",
			main.Bill.AnchorText(), clean.Bill.AnchorText())
	}
	if main.Policy.WorstAllowed != clean.Policy.WorstAllowed {
		t.Fatalf("两份目录允许的最高严重度不同")
	}
	if main.Policy.StaleMinor != clean.Policy.StaleMinor {
		t.Fatalf("两份目录允许的落后档数不同")
	}
}

func TestEveryComponentVersionReadsAsThreeNumbers(t *testing.T) {
	all, err := Library()
	if err != nil {
		t.Fatalf("内置目录读不出来：%v", err)
	}
	for _, set := range all {
		for _, one := range set.Bill.Components {
			if _, err := ver.Parse(one.Version.Raw); err != nil {
				t.Fatalf("%s 的 %s 版本号读不了：%v", set.Bill.ID, one.Name, err)
			}
		}
		for _, one := range set.Advisories {
			if ver.Below(one.FixedIn, one.Introduced) {
				t.Fatalf("%s 的公告 %s 修复版本 %s 低于引入版本 %s",
					set.Bill.ID, one.ID, one.FixedIn, one.Introduced)
			}
		}
	}
}

func TestLibraryIsBuiltFreshEachTime(t *testing.T) {
	first, err := Library()
	if err != nil {
		t.Fatalf("内置目录读不出来：%v", err)
	}
	first[0].Bill.Components[0].Name = "改过了"
	second, err := Library()
	if err != nil {
		t.Fatalf("内置目录读不出来：%v", err)
	}
	if second[0].Bill.Components[0].Name != "acme/httpx" {
		t.Fatalf("改了一次拿到的目录影响了下一次：%q", second[0].Bill.Components[0].Name)
	}
}
