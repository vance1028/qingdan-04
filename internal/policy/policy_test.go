package policy

import (
	"errors"
	"strings"
	"testing"

	"qingdan/internal/errs"
	"qingdan/internal/model"
	"qingdan/internal/resolve"
	"qingdan/internal/ver"
)

func bill() model.Bill {
	return model.Bill{
		ID: "t",
		Components: []model.Component{
			{Name: "acme/httpx", Version: ver.MustParse("1.10.0"), Kind: model.KindDirect,
				License: "Apache-2.0", Supplier: "铜雀科技"},
			{Name: "beta/queue", Version: ver.MustParse("1.4.2"), Kind: model.KindDirect,
				License: "GPL-3.0", Supplier: "白露开源"},
			{Name: "delta/authn", Version: ver.MustParse("1.2.0"), Kind: model.KindDirect,
				License: "Apache-2.0", Supplier: "灰石代维"},
		},
	}
}

func inForce() model.Policy {
	return model.Policy{
		ID:             "t",
		BannedLicenses: []string{"GPL-3.0"},
		WorstAllowed:   model.SeverityHigh,
		StaleMinor:     3,
		KnownSuppliers: []string{"铜雀科技", "白露开源"},
	}
}

func live() []resolve.Finding {
	return []resolve.Finding{
		{
			Advisory: model.Advisory{ID: "A-02", Component: "acme/jsonx",
				FixedIn: ver.MustParse("10.0.0"), Severity: model.SeverityCritical},
			Component: model.Component{Name: "acme/jsonx", Version: ver.MustParse("2.0.0")},
			Behind:    800,
		},
		{
			Advisory: model.Advisory{ID: "A-03", Component: "helix/sqlx",
				FixedIn: ver.MustParse("1.12.0"), Severity: model.SeverityMedium},
			Component: model.Component{Name: "helix/sqlx", Version: ver.MustParse("1.7.9")},
			Behind:    5,
		},
		{
			Advisory: model.Advisory{ID: "A-04", Component: "iota/tlsx",
				FixedIn: ver.MustParse("4.0.3"), Severity: model.SeverityHigh},
			Component: model.Component{Name: "iota/tlsx", Version: ver.MustParse("4.0.2")},
			Behind:    0,
		},
	}
}

func TestRulesAreTheFourTheBoardsList(t *testing.T) {
	want := []Rule{RuleLicense, RuleSeverity, RuleStale, RuleSupplier}
	got := Rules()
	if len(got) != len(want) {
		t.Fatalf("规则 %d 条，应当 %d 条：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 条是 %s，应当是 %s", i+1, got[i], want[i])
		}
		if got[i].Name() == "未知规则" {
			t.Fatalf("%s 应当有名字", got[i])
		}
	}
	if got := Rule("R-NOPE").Name(); got != "未知规则" {
		t.Fatalf("不认识的规则叫作 %q", got)
	}
	got[0] = Rule("R-NOPE")
	if Rules()[0] != RuleLicense {
		t.Fatalf("改动拿到的切片影响了规则表")
	}
}

func TestLicensesCatchesTheBannedOne(t *testing.T) {
	got := Licenses(bill(), inForce())
	if len(got) != 1 {
		t.Fatalf("禁用许可证 %d 处，应当 1 处：%v", len(got), got)
	}
	if got[0].Component != "beta/queue" || got[0].Rule != RuleLicense {
		t.Fatalf("抓到的是 %s / %s", got[0].Rule, got[0].Component)
	}
	if !strings.Contains(got[0].Detail, "GPL-3.0") {
		t.Fatalf("说法里没有提到许可证：%q", got[0].Detail)
	}
}

func TestSuppliersCatchesTheOneNotOnTheList(t *testing.T) {
	got := Suppliers(bill(), inForce())
	if len(got) != 1 {
		t.Fatalf("供应方未备案 %d 处，应当 1 处：%v", len(got), got)
	}
	if got[0].Component != "delta/authn" || got[0].Rule != RuleSupplier {
		t.Fatalf("抓到的是 %s / %s", got[0].Rule, got[0].Component)
	}
}

func TestSuppliersChecksNothingWhereThereIsNoList(t *testing.T) {
	p := inForce()
	p.KnownSuppliers = nil
	if got := Suppliers(bill(), p); len(got) != 0 {
		t.Fatalf("没有备案名单时抓到了 %d 处", len(got))
	}
}

func TestSeveritiesCatchesOnlyWhatIsWorseThanAllowed(t *testing.T) {
	got := Severities(live(), inForce())
	if len(got) != 1 {
		t.Fatalf("严重度超限 %d 处，应当 1 处：%v", len(got), got)
	}
	if got[0].Component != "acme/jsonx" {
		t.Fatalf("抓到的是 %s", got[0].Component)
	}
	if !strings.Contains(got[0].Detail, "A-02") {
		t.Fatalf("说法里没有提到公告：%q", got[0].Detail)
	}
}

func TestSeveritiesLetsTheBoundaryThrough(t *testing.T) {
	// 允许的最高严重度是「高」，所以正好是高的那一条不算超限。
	for _, one := range Severities(live(), inForce()) {
		if one.Component == "iota/tlsx" {
			t.Fatalf("正好等于允许上限的一条不该算超限")
		}
	}
}

func TestSeveritiesChecksNothingWhereTheLimitIsUnset(t *testing.T) {
	p := inForce()
	p.WorstAllowed = model.Severity("")
	if got := Severities(live(), p); len(got) != 0 {
		t.Fatalf("没有上限时抓到了 %d 处", len(got))
	}
}

func TestStaleCatchesOnlyWhatIsFurtherBehindThanAllowed(t *testing.T) {
	got := Stale(live(), inForce())
	want := []string{"acme/jsonx", "helix/sqlx"}
	if len(got) != len(want) {
		t.Fatalf("落后过多 %d 处，应当 %d 处：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Component != want[i] {
			t.Fatalf("第 %d 处是 %s，应当是 %s", i+1, got[i].Component, want[i])
		}
	}
}

func TestStaleLetsTheBoundaryThrough(t *testing.T) {
	all := live()
	all[1].Behind = 3
	for _, one := range Stale(all, inForce()) {
		if one.Component == "helix/sqlx" {
			t.Fatalf("正好落后 3 档、等于允许的档数，不该算超限")
		}
	}
}

func TestStaleChecksNothingWhereTheRuleIsOff(t *testing.T) {
	p := inForce()
	p.StaleMinor = 0
	if got := Stale(live(), p); len(got) != 0 {
		t.Fatalf("规则关掉时抓到了 %d 处", len(got))
	}
}

func TestCheckFoldsAllFourRulesInRuleOrder(t *testing.T) {
	got := Check(bill(), live(), inForce())
	if len(got) != 5 {
		t.Fatalf("不合规 %d 处，应当 5 处：%v", len(got), lines(got))
	}
	want := []Rule{RuleLicense, RuleSeverity, RuleStale, RuleStale, RuleSupplier}
	for i := range want {
		if got[i].Rule != want[i] {
			t.Fatalf("第 %d 处是 %s，应当是 %s（整列 %v）", i+1, got[i].Rule, want[i], lines(got))
		}
	}
}

func TestCheckFindsNothingWrongWithACleanBill(t *testing.T) {
	b := bill()
	b.Components = b.Components[:1]
	if got := Check(b, nil, inForce()); len(got) != 0 {
		t.Fatalf("干净的清单上抓到了 %d 处：%v", len(got), lines(got))
	}
}

func TestTallyAndTallyLinesCountByRule(t *testing.T) {
	all := Check(bill(), live(), inForce())
	counts := Tally(all)
	if got := counts[RuleStale]; got != 2 {
		t.Fatalf("%s 有 %d 处，应当 2 处", RuleStale, got)
	}
	want := []string{"R-LICENSE 1", "R-SEVERITY 1", "R-STALE 2", "R-SUPPLIER 1"}
	got := TallyLines(all)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("账面是 %v，应当是 %v", got, want)
	}
	if got := TallyLines(nil); len(got) != 0 {
		t.Fatalf("一处也没有时账面是 %v，应当是空", got)
	}
}

func TestBrokeListsEachComponentOnce(t *testing.T) {
	got := Broke(Check(bill(), live(), inForce()))
	want := []string{"beta/queue", "acme/jsonx", "helix/sqlx", "delta/authn"}
	if len(got) != len(want) {
		t.Fatalf("出问题的组件是 %v，应当是 %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 个是 %q，应当是 %q（整列 %v）", i+1, got[i], want[i], got)
		}
	}
}

func TestRefuseCarriesThePolicyKind(t *testing.T) {
	all := Check(bill(), live(), inForce())
	err := Refuse(bill(), all)
	if err == nil {
		t.Fatalf("有 %d 处不合规却没有拒收", len(all))
	}
	if got := errs.CodeOf(err); got != errs.CodePolicy {
		t.Fatalf("失败代码是 %s，应当是 %s", got, errs.CodePolicy)
	}
	if !errors.Is(err, errs.Sentinel(errs.CodePolicy)) {
		t.Fatalf("拒收不属于不合规这一种：%v", err)
	}
	if errs.Transient(err) {
		t.Fatalf("不合规不值得重试")
	}
	if got := errs.ExitOf(err); got != 5 {
		t.Fatalf("退出状态是 %d，应当是 5", got)
	}
	if !strings.Contains(err.Error(), "5 处不合规") {
		t.Fatalf("说法里没有处数：%q", err.Error())
	}
	if !strings.Contains(err.Error(), string(all[0].Rule)) {
		t.Fatalf("说法里没有首条规则：%q", err.Error())
	}
}

func TestRefuseSaysNothingWhereTheBillIsClean(t *testing.T) {
	if err := Refuse(bill(), nil); err != nil {
		t.Fatalf("干净的清单不该被拒收：%v", err)
	}
}

func TestLineReadsOutTheBreach(t *testing.T) {
	one := Breach{Rule: RuleLicense, Component: "beta/queue", Detail: "许可证 GPL-3.0 在禁用清单里"}
	want := "R-LICENSE 禁用许可证 beta/queue 许可证 GPL-3.0 在禁用清单里"
	if got := one.Line(); got != want {
		t.Fatalf("印出来是 %q，应当是 %q", got, want)
	}
}

func TestSortIsByRuleThenComponentThenDetail(t *testing.T) {
	all := []Breach{
		{Rule: RuleSupplier, Component: "乙"},
		{Rule: RuleLicense, Component: "丙"},
		{Rule: RuleStale, Component: "甲", Detail: "乙说法"},
		{Rule: RuleStale, Component: "甲", Detail: "甲说法"},
		{Rule: RuleSeverity, Component: "丁"},
	}
	Sort(all)
	if all[0].Rule != RuleLicense || all[1].Rule != RuleSeverity {
		t.Fatalf("规则次序不对：%v", lines(all))
	}
	if all[2].Detail != "乙说法" || all[3].Detail != "甲说法" {
		t.Fatalf("同规则同组件时应当按说法排：%v", lines(all))
	}
	if all[4].Rule != RuleSupplier {
		t.Fatalf("最后一处是 %s", all[4].Rule)
	}
}

func lines(all []Breach) []string {
	out := make([]string, 0, len(all))
	for _, one := range all {
		out = append(out, one.Line())
	}
	return out
}
