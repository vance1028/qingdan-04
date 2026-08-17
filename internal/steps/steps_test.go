package steps

import (
	"strings"
	"testing"

	"qingdan/internal/errs"
	"qingdan/internal/model"
)

func full() model.Policy {
	return model.Policy{
		StaleMinor:     3,
		KnownSuppliers: []string{"铜雀科技"},
	}
}

func TestPlanIsTheNineStepsInOrder(t *testing.T) {
	want := []string{
		IDIntake, IDResolve, IDWaive, IDLicense, IDSeverity,
		IDStale, IDSupplier, IDReport, IDPublish,
	}
	if got := Count(); got != len(want) {
		t.Fatalf("流水线 %d 步，应当 %d 步", got, len(want))
	}
	got := IDs()
	if len(got) != len(want) {
		t.Fatalf("步骤 %d 个，应当 %d 个：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 步是 %q，应当是 %q（整列 %v）", i+1, got[i], want[i], got)
		}
	}
}

func TestPlanHandsBackACopy(t *testing.T) {
	first := Plan()
	first[0].ID = "改过了"
	if Plan()[0].ID != IDIntake {
		t.Fatalf("改动拿到的切片影响了流水线定义")
	}
}

func TestStagesRunInOrderAndEveryStepBelongsToOne(t *testing.T) {
	want := []int{1, 2, 3, 4, 5, 6}
	got := Stages()
	if len(got) != len(want) {
		t.Fatalf("阶段 %d 个，应当 %d 个：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 个阶段是 %d，应当是 %d", i+1, got[i], want[i])
		}
	}
	seen := 0
	for _, stage := range got {
		group := OfStage(stage)
		if len(group) == 0 {
			t.Fatalf("第 %d 阶段一步也没有", stage)
		}
		seen += len(group)
	}
	if seen != Count() {
		t.Fatalf("各阶段合起来 %d 步，流水线共 %d 步", seen, Count())
	}
	if got := OfStage(99); len(got) != 0 {
		t.Fatalf("没有第 99 阶段，却有 %d 步", len(got))
	}
}

func TestOnlyOneStageHasStepsThatRunTogether(t *testing.T) {
	for _, stage := range Stages() {
		group := OfStage(stage)
		together := 0
		for _, one := range group {
			if one.Concurrent {
				together++
			}
		}
		if together != 0 && together != len(group) {
			t.Fatalf("第 %d 阶段里 %d 步可并行、%d 步不可，同一阶段应当一致",
				stage, together, len(group)-together)
		}
		if len(group) > 1 && together == 0 {
			t.Fatalf("第 %d 阶段有 %d 步却都不可并行", stage, len(group))
		}
	}
	if got := len(OfStage(4)); got != 4 {
		t.Fatalf("第 4 阶段有 %d 步，应当是 4 步（四条规则）", got)
	}
}

func TestFindLooksAStepUpById(t *testing.T) {
	one, err := Find(IDReport)
	if err != nil {
		t.Fatalf("找 %s 出错：%v", IDReport, err)
	}
	if one.Stage != 5 {
		t.Fatalf("%s 在第 %d 阶段", IDReport, one.Stage)
	}
	_, err = Find("说不清")
	if err == nil {
		t.Fatalf("没有这一步却找到了")
	}
	if got := errs.CodeOf(err); got != errs.CodeNotFound {
		t.Fatalf("失败代码是 %s，应当是 %s", got, errs.CodeNotFound)
	}
	if !strings.Contains(err.Error(), IDIntake) {
		t.Fatalf("失败里没有列出可用的步骤：%v", err)
	}
}

func TestOnSwitchesTheThreeConditionalStepsOnAndOff(t *testing.T) {
	p := full()
	for _, id := range IDs() {
		if !On(id, p, "报告.txt") {
			t.Fatalf("策略齐全又指定了落盘位置时，%s 应当启用", id)
		}
	}
	bare := model.Policy{}
	off := map[string]bool{IDStale: true, IDSupplier: true, IDPublish: true}
	for _, id := range IDs() {
		if got := On(id, bare, ""); got == off[id] {
			t.Fatalf("空策略且不落盘时 %s 是否启用为 %v", id, got)
		}
	}
}

func TestStaleNeedsALimitAndSupplierNeedsAList(t *testing.T) {
	p := model.Policy{StaleMinor: 1}
	if !On(IDStale, p, "") {
		t.Fatalf("有落后档数上限时落后档数规则应当启用")
	}
	if On(IDSupplier, p, "") {
		t.Fatalf("没有备案名单时供应方规则不应当启用")
	}
	p = model.Policy{KnownSuppliers: []string{"铜雀科技"}}
	if On(IDStale, p, "") {
		t.Fatalf("没有落后档数上限时落后档数规则不应当启用")
	}
	if !On(IDSupplier, p, "") {
		t.Fatalf("有备案名单时供应方规则应当启用")
	}
}

func TestPublishNeedsSomewhereToWrite(t *testing.T) {
	if On(IDPublish, full(), "") {
		t.Fatalf("没有落盘位置时落盘步骤不应当启用")
	}
	if !On(IDPublish, full(), "报告.txt") {
		t.Fatalf("有落盘位置时落盘步骤应当启用")
	}
}

func TestEnabledAndSkippedTogetherAreThePlan(t *testing.T) {
	cases := []struct {
		p    model.Policy
		sink string
		on   int
	}{
		{full(), "报告.txt", 9},
		{full(), "", 8},
		{model.Policy{}, "", 6},
		{model.Policy{}, "报告.txt", 7},
		{model.Policy{StaleMinor: 3}, "", 7},
	}
	for _, one := range cases {
		on := Enabled(one.p, one.sink)
		off := Skipped(one.p, one.sink)
		if len(on) != one.on {
			t.Fatalf("启用 %d 步，应当 %d 步：%v", len(on), one.on, stepIDs(on))
		}
		if len(on)+len(off) != Count() {
			t.Fatalf("启用 %d + 跳过 %d 不等于 %d", len(on), len(off), Count())
		}
		seen := map[string]bool{}
		for _, step := range append(append([]Step{}, on...), off...) {
			if seen[step.ID] {
				t.Fatalf("%s 同时算作启用和跳过", step.ID)
			}
			seen[step.ID] = true
		}
	}
}

func TestEnabledKeepsPlanOrder(t *testing.T) {
	order := map[string]int{}
	for i, id := range IDs() {
		order[id] = i
	}
	on := Enabled(model.Policy{}, "")
	for i := 1; i < len(on); i++ {
		if order[on[i-1].ID] > order[on[i].ID] {
			t.Fatalf("启用的步骤没有按流水线次序：%v", stepIDs(on))
		}
	}
}

func TestLineSaysWhetherTheStepIsOn(t *testing.T) {
	one, err := Find(IDLicense)
	if err != nil {
		t.Fatalf("找 %s 出错：%v", IDLicense, err)
	}
	on := one.Line(true)
	off := one.Line(false)
	if !strings.Contains(on, "启用") || strings.Contains(on, "跳过") {
		t.Fatalf("启用时印作 %q", on)
	}
	if !strings.Contains(off, "跳过") {
		t.Fatalf("跳过时印作 %q", off)
	}
	if !strings.Contains(on, "可并行") {
		t.Fatalf("许可证规则可并行，却印作 %q", on)
	}
	if !strings.Contains(on, "总是执行") {
		t.Fatalf("许可证规则总是执行，却印作 %q", on)
	}
	report, err := Find(IDReport)
	if err != nil {
		t.Fatalf("找 %s 出错：%v", IDReport, err)
	}
	if !strings.Contains(report.Line(true), "独占") {
		t.Fatalf("汇总一步独占，却印作 %q", report.Line(true))
	}
}

func TestEveryConditionalStepSaysWhatSwitchesItOn(t *testing.T) {
	bare := model.Policy{}
	for _, one := range Plan() {
		conditional := !On(one.ID, bare, "") || !On(one.ID, full(), "")
		if conditional && one.Why == "" {
			t.Fatalf("%s 是有条件的，却没有说明什么时候启用", one.ID)
		}
		if !conditional && one.Why != "" {
			t.Fatalf("%s 总是执行，却带着条件说明 %q", one.ID, one.Why)
		}
	}
}

func stepIDs(all []Step) []string {
	out := make([]string, 0, len(all))
	for _, one := range all {
		out = append(out, one.ID)
	}
	return out
}
