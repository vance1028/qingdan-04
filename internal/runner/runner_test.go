package runner

import (
	"path/filepath"
	"strings"
	"testing"

	"qingdan/internal/errs"
	"qingdan/internal/parse"
	"qingdan/internal/seed"
	"qingdan/internal/steps"
)

// catalogue finds one of the catalogues the pipeline ships with.
func catalogue(t *testing.T, id string) parse.Set {
	t.Helper()
	set, err := seed.Find(id)
	if err != nil {
		t.Fatalf("找目录 %s 出错：%v", id, err)
	}
	return set
}

// run executes the plan with the watchdog watching.
func run(t *testing.T, id string, opt Options) *Run {
	t.Helper()
	set := catalogue(t, id)
	return took(t, "跑目录 "+id, func() *Run { return Do(set, opt) })
}

// outcome picks one step's outcome off a run.
func outcome(t *testing.T, r *Run, id string) Outcome {
	t.Helper()
	for _, one := range r.Outcomes {
		if one.Step.ID == id {
			return one
		}
	}
	t.Fatalf("运行结果里没有 %s 这一步：%v", id, stepStates(r))
	return Outcome{}
}

func stepStates(r *Run) []string {
	out := make([]string, 0, len(r.Outcomes))
	for _, one := range r.Outcomes {
		out = append(out, one.Step.ID+"="+string(one.State))
	}
	return out
}

func TestStateNames(t *testing.T) {
	names := map[State]string{
		StateOk: "完成", StateSkipped: "跳过", StateFailed: "失败", StateNotRun: "未执行",
	}
	for one, want := range names {
		if got := one.Name(); got != want {
			t.Fatalf("%s 印作 %q，应当是 %q", one, got, want)
		}
	}
	if got := State("nope").Name(); got != "未知" {
		t.Fatalf("不认识的状态印作 %q", got)
	}
}

func TestDoWalksTheWholePlanOverTheCleanCatalogue(t *testing.T) {
	r := run(t, seed.IDClean, Options{})
	if len(r.Outcomes) != steps.Count() {
		t.Fatalf("运行结果 %d 步，流水线共 %d 步", len(r.Outcomes), steps.Count())
	}
	if r.Err != nil {
		t.Fatalf("合规基线不该停在半路：%v", r.Err)
	}
	if !r.Ok() {
		t.Fatalf("合规基线应当跑到底")
	}
	if err := r.Refusal(); err != nil {
		t.Fatalf("合规基线不该被拒收：%v", err)
	}
	if got := len(r.Findings); got != 0 {
		t.Fatalf("命中 %d 条，应当 0 条", got)
	}
	if got := len(r.Breaches); got != 0 {
		t.Fatalf("不合规 %d 处，应当 0 处", got)
	}
	if got := r.Done(); got != 8 {
		t.Fatalf("完成 %d 步，应当 8 步（落盘那一步未启用）", got)
	}
	if got := r.Retried(); got != 0 {
		t.Fatalf("重试 %d 次，应当 0 次（本地镜像不必预热）", got)
	}
	if !r.Board.Balanced() {
		t.Fatalf("作业板应当收支平衡：开工 %d 收工 %d", r.Board.Begun(), r.Board.Closed())
	}
	if got := r.Board.Begun(); got != 5 {
		t.Fatalf("开工 %d 件，应当 5 件", got)
	}
}

func TestDoOverTheMainCatalogueRetriesTheColdMirror(t *testing.T) {
	r := run(t, seed.IDMain, Options{})
	intake := outcome(t, r, steps.IDIntake)
	if intake.State != StateOk {
		t.Fatalf("接入公告源的状态是 %s，应当是 %s：%v", intake.State, StateOk, intake.Err)
	}
	if intake.Tries != 2 {
		t.Fatalf("接入公告源尝试 %d 次，应当 2 次（镜像要预热一次）", intake.Tries)
	}
	if got := r.Retried(); got != 1 {
		t.Fatalf("重试 %d 次，应当 1 次", got)
	}
	if r.Err != nil {
		t.Fatalf("重试成功之后不该停在半路：%v", r.Err)
	}
	if got := r.Board.Begun(); got != 6 {
		t.Fatalf("开工 %d 件，应当 6 件（接入占两件）", got)
	}
}

func TestDoOverTheMainCatalogueFindsTheSixBreaches(t *testing.T) {
	r := run(t, seed.IDMain, Options{})
	if got := len(r.Findings); got != 5 {
		t.Fatalf("命中 %d 条，应当 5 条", got)
	}
	if got := len(r.Waived); got != 1 {
		t.Fatalf("豁免 %d 条，应当 1 条", got)
	}
	if got := len(r.Live); got != 4 {
		t.Fatalf("仍计 %d 条，应当 4 条", got)
	}
	if got := len(r.Breaches); got != 6 {
		t.Fatalf("不合规 %d 处，应当 6 处", got)
	}
	err := r.Refusal()
	if err == nil {
		t.Fatalf("有 6 处不合规却没有拒收")
	}
	if got := errs.CodeOf(err); got != errs.CodePolicy {
		t.Fatalf("拒收的代码是 %s，应当是 %s", got, errs.CodePolicy)
	}
	if got := errs.ExitOf(err); got != 5 {
		t.Fatalf("退出状态是 %d，应当是 5", got)
	}
}

func TestDoFoldsTheFourRuleSlotsInRuleOrder(t *testing.T) {
	r := run(t, seed.IDMain, Options{})
	if len(r.Breaches) != 6 {
		t.Fatalf("不合规 %d 处，应当 6 处", len(r.Breaches))
	}
	want := []string{"R-LICENSE", "R-SEVERITY", "R-SEVERITY", "R-STALE", "R-STALE", "R-SUPPLIER"}
	for i := range want {
		if got := string(r.Breaches[i].Rule); got != want[i] {
			t.Fatalf("第 %d 处是 %s，应当是 %s", i+1, got, want[i])
		}
	}
}

func TestDoStopsAtTheFirstFailureAndMarksTheRestNotRun(t *testing.T) {
	// 只给一次机会，冷镜像必定失败，后面的步骤一步也不该跑。
	r := run(t, seed.IDMain, Options{Tries: 1})
	intake := outcome(t, r, steps.IDIntake)
	if intake.State != StateFailed {
		t.Fatalf("接入公告源的状态是 %s，应当是 %s", intake.State, StateFailed)
	}
	if intake.Tries != 1 {
		t.Fatalf("接入公告源尝试 %d 次，应当 1 次", intake.Tries)
	}
	if r.Err == nil {
		t.Fatalf("接入失败之后运行应当带着原因停下")
	}
	if got := errs.CodeOf(r.Err); got != errs.CodeIO {
		t.Fatalf("停下的代码是 %s，应当是 %s", got, errs.CodeIO)
	}
	if got := errs.ExitOf(r.Refusal()); got != 6 {
		t.Fatalf("退出状态是 %d，应当是 6", got)
	}
	for _, one := range r.Outcomes[1:] {
		if one.State != StateNotRun {
			t.Fatalf("%s 的状态是 %s，应当是 %s", one.Step.ID, one.State, StateNotRun)
		}
		if one.Tries != 0 {
			t.Fatalf("%s 尝试了 %d 次，应当 0 次", one.Step.ID, one.Tries)
		}
	}
	if counts := r.Counts(); counts[StateNotRun] != steps.Count()-1 {
		t.Fatalf("未执行 %d 步，应当 %d 步", counts[StateNotRun], steps.Count()-1)
	}
}

func TestDoKeepsTryingWhileTheFailureIsWorthIt(t *testing.T) {
	for _, tries := range []int{2, 3, 4} {
		r := run(t, seed.IDMain, Options{Tries: tries})
		intake := outcome(t, r, steps.IDIntake)
		if intake.State != StateOk {
			t.Fatalf("给 %d 次机会时接入的状态是 %s，应当是 %s", tries, intake.State, StateOk)
		}
		if intake.Tries != 2 {
			t.Fatalf("给 %d 次机会时接入尝试 %d 次，应当 2 次", tries, intake.Tries)
		}
	}
}

func TestDoRunsOutOfBudgetPartWayThrough(t *testing.T) {
	r := run(t, seed.IDMain, Options{Budget: 3})
	waive := outcome(t, r, steps.IDWaive)
	if waive.State != StateFailed {
		t.Fatalf("应用豁免的状态是 %s，应当是 %s", waive.State, StateFailed)
	}
	if got := errs.CodeOf(waive.Err); got != errs.CodeBudget {
		t.Fatalf("失败代码是 %s，应当是 %s", got, errs.CodeBudget)
	}
	if got := errs.ExitOf(r.Refusal()); got != 7 {
		t.Fatalf("退出状态是 %d，应当是 7", got)
	}
	if got := r.Board.Begun(); got != 3 {
		t.Fatalf("开工 %d 件，应当正好是预算的 3 件", got)
	}
	if got := r.Board.Left(); got != 0 {
		t.Fatalf("余额 %d 件，应当是 0 件", got)
	}
	if !r.Board.Balanced() {
		t.Fatalf("预算用尽时作业板仍应当收支平衡")
	}
}

func TestDoWritesTheReportWhereItWasAsked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "报告.txt")
	set := catalogue(t, seed.IDClean)
	r := took(t, "落盘一次", func() *Run { return Do(set, Options{Sink: path}) })
	step := outcome(t, r, steps.IDPublish)
	if step.State != StateOk {
		t.Fatalf("落盘的状态是 %s，应当是 %s：%v", step.State, StateOk, step.Err)
	}
	if r.Written.Name != "报告.txt" {
		t.Fatalf("写出来的文件名是 %q", r.Written.Name)
	}
	if r.Written.Bytes <= 0 || r.Written.Lines <= 0 {
		t.Fatalf("写出来是 %d 字节 %d 行", r.Written.Bytes, r.Written.Lines)
	}
	if got := r.Done(); got != steps.Count() {
		t.Fatalf("完成 %d 步，应当全部 %d 步", got, steps.Count())
	}
	if got := r.Board.Begun(); got != 6 {
		t.Fatalf("开工 %d 件，应当 6 件", got)
	}
}

func TestDoReportsAReadWriteFailureWhereItCannotWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "没这个目录", "报告.txt")
	set := catalogue(t, seed.IDClean)
	r := took(t, "写不进去", func() *Run { return Do(set, Options{Sink: path, Tries: 2}) })
	step := outcome(t, r, steps.IDPublish)
	if step.State != StateFailed {
		t.Fatalf("落盘的状态是 %s，应当是 %s", step.State, StateFailed)
	}
	if step.Tries != 2 {
		t.Fatalf("落盘尝试 %d 次，应当 2 次（读写失败值得重试）", step.Tries)
	}
	if got := errs.CodeOf(r.Err); got != errs.CodeIO {
		t.Fatalf("停下的代码是 %s，应当是 %s", got, errs.CodeIO)
	}
}

func TestReportReadsOutTheWholeRun(t *testing.T) {
	r := run(t, seed.IDMain, Options{})
	lines := Report(r)
	if len(lines) < len(r.Outcomes)+4 {
		t.Fatalf("报告只有 %d 行", len(lines))
	}
	want := []string{
		"清单 main 产品 结算网关 settle-gateway 生成于 2026-08-17 09:00:00 +08:00",
		"组件 12 个 其中直接依赖 6 个",
		"公告命中 5 条 豁免 1 条 仍计 4 条",
		"不合规 6 处",
		"按规则 R-LICENSE 1 R-SEVERITY 2 R-STALE 2 R-SUPPLIER 1",
		"最严重 严重",
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("报告第 %d 行是 %q，应当是 %q", i+1, lines[i], want[i])
		}
	}
	if lines[len(lines)-1] != "运行完成" {
		t.Fatalf("报告最后一行是 %q，应当是 %q", lines[len(lines)-1], "运行完成")
	}
	for _, one := range r.Outcomes {
		found := false
		for _, line := range lines {
			if strings.HasPrefix(line, "步骤 "+one.Step.ID) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("报告里没有 %s 这一步", one.Step.ID)
		}
	}
}

func TestReportSaysWhereARunStopped(t *testing.T) {
	r := run(t, seed.IDMain, Options{Tries: 1})
	lines := Report(r)
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "停在 IO：") {
		t.Fatalf("报告最后一行是 %q，应当说明停在哪里", last)
	}
	if strings.Contains(strings.Join(lines, "\n"), "按规则") {
		t.Fatalf("一处不合规也没查出来时不该印按规则那一行")
	}
	if !strings.Contains(strings.Join(lines, "\n"), "最严重 无") {
		t.Fatalf("没有仍计的公告时应当印最严重 无")
	}
}

func TestOutcomeLineReadsOutOneStep(t *testing.T) {
	r := run(t, seed.IDMain, Options{})
	intake := outcome(t, r, steps.IDIntake)
	want := "intake    完成 尝试 2 次 镜像 华东镜像 公告 8 条 组件 12 个 豁免 3 条"
	if got := intake.Line(); got != want {
		t.Fatalf("印出来是 %q，应当是 %q", got, want)
	}
	publish := outcome(t, r, steps.IDPublish)
	if got, want := publish.Line(), "publish   跳过 尝试 0 次 本次运行未启用"; got != want {
		t.Fatalf("印出来是 %q，应当是 %q", got, want)
	}
}

func TestCountsAddUpToThePlan(t *testing.T) {
	for _, id := range []string{seed.IDMain, seed.IDClean} {
		r := run(t, id, Options{})
		total := 0
		for _, n := range r.Counts() {
			total += n
		}
		if total != steps.Count() {
			t.Fatalf("目录 %s 的各状态合起来 %d 步，应当 %d 步", id, total, steps.Count())
		}
	}
}

func TestPolicyIsTheOneTheRunJudgedAgainst(t *testing.T) {
	r := run(t, seed.IDMain, Options{})
	if got := r.Policy().StaleMinor; got != 3 {
		t.Fatalf("允许落后 %d 档，应当 3 档", got)
	}
	if got := len(r.Policy().KnownSuppliers); got != 4 {
		t.Fatalf("备案供应方 %d 家，应当 4 家", got)
	}
}

func TestDefaultTriesIsUsedWhereTheCallerSaysNothing(t *testing.T) {
	if DefaultTries < 2 {
		t.Fatalf("默认尝试次数是 %d，冷镜像至少需要 2 次", DefaultTries)
	}
	for _, tries := range []int{0, -1} {
		r := run(t, seed.IDMain, Options{Tries: tries})
		if outcome(t, r, steps.IDIntake).State != StateOk {
			t.Fatalf("给 %d 次时应当落回默认的 %d 次", tries, DefaultTries)
		}
	}
}

func TestTwoRunsOverTheSameCatalogueAgreeOnEveryNumber(t *testing.T) {
	first := Report(run(t, seed.IDMain, Options{}))
	second := Report(run(t, seed.IDMain, Options{}))
	if len(first) != len(second) {
		t.Fatalf("两次运行的报告 %d 行与 %d 行", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("两次运行的报告第 %d 行不同：%q 与 %q", i+1, first[i], second[i])
		}
	}
}
