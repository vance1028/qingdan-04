package main

import (
	"bytes"
	"strings"
	"testing"
)

// shot is what one run of the command line left behind.
type shot struct {
	code int
	out  []string
	err  []string
}

// cut splits a stream into its lines, dropping the empty tail.
func cut(text string) []string {
	trimmed := strings.TrimRight(text, "\n")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}

// invoke runs the command line with the watchdog watching.
func invoke(t *testing.T, args ...string) shot {
	t.Helper()
	return took(t, "qingdan "+strings.Join(args, " "), func() shot {
		var out, errOut bytes.Buffer
		code := Run(args, &out, &errOut)
		return shot{code: code, out: cut(out.String()), err: cut(errOut.String())}
	})
}

// only checks that a run left with a status and said nothing on the error stream.
func (s shot) only(t *testing.T, what string, code int) shot {
	t.Helper()
	if s.code != code {
		t.Fatalf("%s 的退出状态是 %d，应当是 %d（%v）", what, s.code, code, s.err)
	}
	if code == 0 && len(s.err) != 0 {
		t.Fatalf("%s 一切正常却在错误流上说了话：%v", what, s.err)
	}
	return s
}

func TestNoSubcommandIsAUsageFailure(t *testing.T) {
	got := invoke(t).only(t, "不给子命令", 2)
	if len(got.out) != 0 {
		t.Fatalf("不给子命令时印了 %v", got.out)
	}
	if len(got.err) == 0 || !strings.Contains(got.err[0], "USAGE") {
		t.Fatalf("错误流上是 %v", got.err)
	}
	for _, name := range names() {
		if !strings.Contains(got.err[0], name) {
			t.Fatalf("失败里没有列出 %s：%q", name, got.err[0])
		}
	}
}

func TestAnUnknownSubcommandIsAUsageFailure(t *testing.T) {
	got := invoke(t, "说不清").only(t, "不认识的子命令", 2)
	if len(got.err) == 0 || !strings.Contains(got.err[0], "说不清") {
		t.Fatalf("错误流上是 %v", got.err)
	}
}

func TestVersionAndHelp(t *testing.T) {
	got := invoke(t, "version").only(t, "version", 0)
	if len(got.out) != 1 || got.out[0] != Version {
		t.Fatalf("version 印的是 %v，应当只有 %q", got.out, Version)
	}
	got = invoke(t, "help").only(t, "help", 0)
	if len(got.out) != len(usage) {
		t.Fatalf("help 印了 %d 行，应当 %d 行", len(got.out), len(usage))
	}
	joined := strings.Join(got.out, "\n")
	for _, name := range names() {
		if !strings.Contains(joined, name) {
			t.Fatalf("说明里没有 %s", name)
		}
	}
}

func TestSubcommandsThatTakeNoOptionsRefuseThem(t *testing.T) {
	for _, name := range []string{"version", "help", "codes", "steps", "catalogues"} {
		got := invoke(t, name, "-bill", "main").only(t, name+" 带选项", 2)
		if len(got.err) == 0 || !strings.Contains(got.err[0], name) {
			t.Fatalf("%s 带选项时错误流上是 %v", name, got.err)
		}
	}
}

func TestCodesPrintsEveryExitStatus(t *testing.T) {
	got := invoke(t, "codes").only(t, "codes", 0)
	want := []string{
		"退出状态", "USAGE      2", "NOT_FOUND  3", "PARSE      4",
		"POLICY     5", "IO         6", "BUDGET     7", "INTERNAL   1",
	}
	if len(got.out) != len(want) {
		t.Fatalf("codes 印了 %d 行，应当 %d 行：%v", len(got.out), len(want), got.out)
	}
	for i := range want {
		if got.out[i] != want[i] {
			t.Fatalf("第 %d 行是 %q，应当是 %q", i+1, got.out[i], want[i])
		}
	}
}

func TestCataloguesListsBothCatalogues(t *testing.T) {
	got := invoke(t, "catalogues").only(t, "catalogues", 0)
	if len(got.out) != 3 {
		t.Fatalf("印了 %d 行，应当 3 行：%v", len(got.out), got.out)
	}
	if got.out[0] != "目录 2 份" {
		t.Fatalf("头一行是 %q", got.out[0])
	}
}

func TestEveryBoardTakesABillAndDefaultsToMain(t *testing.T) {
	boards := []string{
		"overview", "components", "advisories", "versions",
		"findings", "waivers", "policy",
	}
	for _, name := range boards {
		bare := invoke(t, name).only(t, name, 0)
		named := invoke(t, name, "-bill", "main").only(t, name+" -bill main", 0)
		if strings.Join(bare.out, "\n") != strings.Join(named.out, "\n") {
			t.Fatalf("%s 不给 -bill 时应当就是 -bill main", name)
		}
		if len(bare.out) < 2 {
			t.Fatalf("%s 只印了 %v", name, bare.out)
		}
		clean := invoke(t, name, "-bill", "clean").only(t, name+" -bill clean", 0)
		if strings.Join(clean.out, "\n") == strings.Join(bare.out, "\n") {
			t.Fatalf("%s 两份目录印出来一模一样", name)
		}
	}
}

func TestAnUnknownBillIsANotFoundFailure(t *testing.T) {
	for _, name := range []string{"overview", "components", "versions", "plan", "run"} {
		got := invoke(t, name, "-bill", "说不清").only(t, name+" -bill 说不清", 3)
		if len(got.err) == 0 || !strings.Contains(got.err[0], "NOT_FOUND") {
			t.Fatalf("%s 的错误流上是 %v", name, got.err)
		}
		if len(got.out) != 0 {
			t.Fatalf("%s 找不到目录时还印了 %v", name, got.out)
		}
	}
}

func TestAnUnknownOptionIsAUsageFailure(t *testing.T) {
	for _, name := range []string{"overview", "plan", "run"} {
		invoke(t, name, "-说不清").only(t, name+" -说不清", 2)
		invoke(t, name, "多余的参数").only(t, name+" 多余的参数", 2)
	}
}

func TestVersionsBoardShowsBothDecisivePairs(t *testing.T) {
	got := invoke(t, "versions").only(t, "versions", 0)
	joined := strings.Join(got.out, "\n")
	if !strings.Contains(joined, "A-2601 acme/httpx") {
		t.Fatalf("板上没有 A-2601：%v", got.out)
	}
	for _, one := range got.out {
		if strings.HasPrefix(one, "A-2601") && !strings.Contains(one, "现用是否已达修复 是") {
			t.Fatalf("现用 1.10.0 已经越过修复版本 1.9.0，那一行却是 %q", one)
		}
		if strings.HasPrefix(one, "A-2602") && !strings.Contains(one, "现用是否已达修复 否") {
			t.Fatalf("现用 2.0.0 还没到修复版本 10.0.0，那一行却是 %q", one)
		}
	}
}

func TestPlanSaysWhichStepsThisRunWouldDo(t *testing.T) {
	got := invoke(t, "plan").only(t, "plan", 0)
	if got.out[0] != "main 计划 9 步 启用 8 步 跳过 1 步" {
		t.Fatalf("头一行是 %q", got.out[0])
	}
	got = invoke(t, "plan", "-publish").only(t, "plan -publish", 0)
	if got.out[0] != "main 计划 9 步 启用 9 步 跳过 0 步" {
		t.Fatalf("要落盘时头一行是 %q", got.out[0])
	}
	if got.out[1] != "落盘位置 "+ReportName {
		t.Fatalf("第二行是 %q", got.out[1])
	}
}

func TestRunOverMainIsRefusedForPolicy(t *testing.T) {
	got := invoke(t, "run")
	if got.code != 5 {
		t.Fatalf("run 的退出状态是 %d，应当是 5（不满足策略）：%v", got.code, got.err)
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
		if got.out[i] != want[i] {
			t.Fatalf("第 %d 行是 %q，应当是 %q", i+1, got.out[i], want[i])
		}
	}
	if got.out[len(got.out)-1] != "运行完成" {
		t.Fatalf("最后一行是 %q", got.out[len(got.out)-1])
	}
	if len(got.err) == 0 || !strings.Contains(got.err[0], "6 处不合规") {
		t.Fatalf("错误流上是 %v", got.err)
	}
}

func TestRunReportsEveryStepOfThePlan(t *testing.T) {
	got := invoke(t, "run")
	steps := 0
	for _, one := range got.out {
		if strings.HasPrefix(one, "步骤 ") {
			steps++
		}
	}
	if steps != 9 {
		t.Fatalf("印了 %d 步，应当 9 步：%v", steps, got.out)
	}
	joined := strings.Join(got.out, "\n")
	for _, one := range []string{
		"步骤 intake    完成 尝试 2 次",
		"步骤 publish   跳过 尝试 0 次 本次运行未启用",
		"开工 6 件 收工 6 件 在办 0 件",
		"预算 64 件 余额 58 件 收支平衡 是",
	} {
		if !strings.Contains(joined, one) {
			t.Fatalf("板上没有 %q：%v", one, got.out)
		}
	}
}

func TestRunOverTheCleanCatalogueLeavesWithNothingWrong(t *testing.T) {
	got := invoke(t, "run", "-bill", "clean").only(t, "run -bill clean", 0)
	joined := strings.Join(got.out, "\n")
	for _, one := range []string{
		"不合规 0 处",
		"最严重 无",
		"步骤 intake    完成 尝试 1 次",
		"开工 5 件 收工 5 件 在办 0 件",
		"运行完成",
	} {
		if !strings.Contains(joined, one) {
			t.Fatalf("板上没有 %q：%v", one, got.out)
		}
	}
}

func TestRunWithPublishWritesTheReportAndSaysItsCounts(t *testing.T) {
	got := invoke(t, "run", "-bill", "clean", "-publish").only(t, "run -bill clean -publish", 0)
	found := ""
	for _, one := range got.out {
		if strings.HasPrefix(one, "步骤 publish") {
			found = one
		}
	}
	if found == "" {
		t.Fatalf("板上没有落盘那一步：%v", got.out)
	}
	if !strings.Contains(found, "完成") {
		t.Fatalf("落盘那一行是 %q，应当写着完成", found)
	}
	if !strings.Contains(found, ReportName) {
		t.Fatalf("落盘那一行没有报告的文件名：%q", found)
	}
	if !strings.Contains(found, "字节") || !strings.Contains(found, "行") {
		t.Fatalf("落盘那一行没有报告的大小：%q", found)
	}
	// 落盘位置是为本次运行新建的目录，跑完就该收走，所以板上不该出现路径分隔符。
	if strings.ContainsAny(found, "\\/") {
		t.Fatalf("落盘那一行印出了路径：%q", found)
	}
}

func TestRunOutOfBudgetLeavesWithTheBudgetStatus(t *testing.T) {
	got := invoke(t, "run", "-budget", "3")
	if got.code != 7 {
		t.Fatalf("退出状态是 %d，应当是 7（预算用尽）：%v", got.code, got.err)
	}
	joined := strings.Join(got.out, "\n")
	for _, one := range []string{
		"步骤 waive     失败 尝试 1 次",
		"预算 3 件 余额 0 件 收支平衡 是",
		"停在 BUDGET：",
	} {
		if !strings.Contains(joined, one) {
			t.Fatalf("板上没有 %q：%v", one, got.out)
		}
	}
	notRun := 0
	for _, one := range got.out {
		if strings.Contains(one, "未执行") {
			notRun++
		}
	}
	if notRun != 6 {
		t.Fatalf("未执行 %d 步，应当 6 步：%v", notRun, got.out)
	}
}

func TestRunWithOneTryLeavesWithTheReadWriteStatus(t *testing.T) {
	got := invoke(t, "run", "-tries", "1")
	if got.code != 6 {
		t.Fatalf("退出状态是 %d，应当是 6（读写失败）：%v", got.code, got.err)
	}
	joined := strings.Join(got.out, "\n")
	if !strings.Contains(joined, "步骤 intake    失败 尝试 1 次") {
		t.Fatalf("板上没有接入失败那一行：%v", got.out)
	}
	if !strings.Contains(joined, "停在 IO：") {
		t.Fatalf("板上没有说停在哪里：%v", got.out)
	}
}

func TestRunRefusesNegativeNumbers(t *testing.T) {
	for _, flag := range []string{"-budget", "-tries"} {
		got := invoke(t, "run", flag, "-1").only(t, "run "+flag+" -1", 2)
		if len(got.err) == 0 || !strings.Contains(got.err[0], flag) {
			t.Fatalf("%s -1 的错误流上是 %v", flag, got.err)
		}
	}
}

func TestRunWithAGenerousBudgetIsTheSameAsTheDefault(t *testing.T) {
	first := invoke(t, "run", "-budget", "64")
	second := invoke(t, "run")
	if first.code != second.code {
		t.Fatalf("退出状态 %d 与 %d 不同", first.code, second.code)
	}
	if strings.Join(first.out, "\n") != strings.Join(second.out, "\n") {
		t.Fatalf("给足预算和用默认值印出来不同")
	}
}

func TestTwoIdenticalInvocationsPrintTheSameThing(t *testing.T) {
	for _, args := range [][]string{
		{"overview"}, {"versions"}, {"findings"}, {"run"}, {"run", "-bill", "clean"},
	} {
		first := invoke(t, args...)
		second := invoke(t, args...)
		if first.code != second.code {
			t.Fatalf("%v 两次退出状态 %d 与 %d", args, first.code, second.code)
		}
		if strings.Join(first.out, "\n") != strings.Join(second.out, "\n") {
			t.Fatalf("%v 两次印出来不同", args)
		}
	}
}
