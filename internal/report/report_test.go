package report

import (
	"strings"
	"testing"

	"qingdan/internal/errs"
	"qingdan/internal/parse"
	"qingdan/internal/runner"
	"qingdan/internal/seed"
	"qingdan/internal/steps"
)

func catalogue(t *testing.T, id string) parse.Set {
	t.Helper()
	set, err := seed.Find(id)
	if err != nil {
		t.Fatalf("找目录 %s 出错：%v", id, err)
	}
	return set
}

// line finds the one board line beginning with a prefix.
func line(t *testing.T, lines []string, prefix string) string {
	t.Helper()
	for _, one := range lines {
		if strings.HasPrefix(one, prefix) {
			return one
		}
	}
	t.Fatalf("板上没有以 %q 开头的一行：%v", prefix, lines)
	return ""
}

func TestCataloguesListsTheLibrary(t *testing.T) {
	all, err := seed.Library()
	if err != nil {
		t.Fatalf("内置目录读不出来：%v", err)
	}
	lines := Catalogues(all)
	if len(lines) != len(all)+1 {
		t.Fatalf("板上 %d 行，应当 %d 行", len(lines), len(all)+1)
	}
	if lines[0] != "目录 2 份" {
		t.Fatalf("头一行是 %q", lines[0])
	}
	for i, set := range all {
		if !strings.HasPrefix(lines[i+1], set.Bill.ID) {
			t.Fatalf("第 %d 行是 %q，应当从 %q 开始", i+2, lines[i+1], set.Bill.ID)
		}
		if !strings.Contains(lines[i+1], set.Bill.AnchorText()) {
			t.Fatalf("第 %d 行没有生成时刻：%q", i+2, lines[i+1])
		}
	}
}

func TestOverviewIsTheHeadlineBoard(t *testing.T) {
	lines := Overview(catalogue(t, seed.IDMain))
	want := []string{
		"main 结算网关 settle-gateway",
		"生成于 2026-08-17 09:00:00 +08:00 镜像 华东镜像 预热 1 次",
		"组件 12 个 直接依赖 6 个 许可证 5 种",
		"公告 8 条 命中 5 条 已修复 2 条 不涉及 1 条",
		"豁免 1 条 仍计 4 条 过期 1 条 空转 1 条",
		"按严重度 严重 2 高 1 中 1",
		"不合规 6 处",
		"按规则 R-LICENSE 1 R-SEVERITY 2 R-STALE 2 R-SUPPLIER 1",
		"最严重 严重",
	}
	if len(lines) != len(want) {
		t.Fatalf("板上 %d 行，应当 %d 行：%v", len(lines), len(want), lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("第 %d 行是 %q，应当是 %q", i+1, lines[i], want[i])
		}
	}
}

func TestOverviewOfTheCleanCatalogueFindsNothingWrong(t *testing.T) {
	lines := Overview(catalogue(t, seed.IDClean))
	want := []string{
		"公告 4 条 命中 0 条 已修复 4 条 不涉及 0 条",
		"豁免 0 条 仍计 0 条 过期 0 条 空转 0 条",
		"按严重度 （无）",
		"不合规 0 处",
		"按规则 （无）",
		"最严重 无",
	}
	joined := strings.Join(lines, "\n")
	for _, one := range want {
		if !strings.Contains(joined, one) {
			t.Fatalf("板上没有 %q：%v", one, lines)
		}
	}
}

func TestComponentsListsEveryComponentDirectFirst(t *testing.T) {
	lines := Components(catalogue(t, seed.IDMain))
	if len(lines) != 13 {
		t.Fatalf("板上 %d 行，应当 13 行", len(lines))
	}
	if lines[0] != "main 组件 12 个 其中直接依赖 6 个" {
		t.Fatalf("头一行是 %q", lines[0])
	}
	for i := 1; i <= 6; i++ {
		if !strings.Contains(lines[i], "直接依赖") {
			t.Fatalf("第 %d 行本该是直接依赖：%q", i+1, lines[i])
		}
	}
	for i := 7; i <= 12; i++ {
		if !strings.Contains(lines[i], "间接依赖") {
			t.Fatalf("第 %d 行本该是间接依赖：%q", i+1, lines[i])
		}
	}
}

func TestAdvisoriesSaysWhatEachOneMeansForTheBill(t *testing.T) {
	lines := Advisories(catalogue(t, seed.IDMain))
	if len(lines) != 9 {
		t.Fatalf("板上 %d 行，应当 9 行", len(lines))
	}
	cases := map[string]string{
		"A-2601": "已修复",
		"A-2602": "受影响",
		"A-2606": "已修复",
		"A-2607": "不涉及",
		"A-2608": "受影响",
	}
	for id, verdict := range cases {
		got := line(t, lines, id)
		if !strings.Contains(got, verdict) {
			t.Fatalf("%s 的判定应当是 %q：%q", id, verdict, got)
		}
	}
}

func TestVersionsPairsWhatIsShippedAgainstTheFix(t *testing.T) {
	lines := Versions(catalogue(t, seed.IDMain))
	if lines[0] != "main 版本比对 8 条" {
		t.Fatalf("头一行是 %q", lines[0])
	}
	// 两处判定方向相反，而且只有把版本当数字比才对。
	httpx := line(t, lines, "A-2601")
	if !strings.Contains(httpx, "现用 1.10.0") || !strings.Contains(httpx, "修复于 1.9.0") {
		t.Fatalf("A-2601 那一行是 %q", httpx)
	}
	if !strings.Contains(httpx, "现用是否已达修复 是") {
		t.Fatalf("现用 1.10.0 已经越过 1.9.0，那一行却是 %q", httpx)
	}
	jsonx := line(t, lines, "A-2602")
	if !strings.Contains(jsonx, "现用 2.0.0") || !strings.Contains(jsonx, "修复于 10.0.0") {
		t.Fatalf("A-2602 那一行是 %q", jsonx)
	}
	if !strings.Contains(jsonx, "现用是否已达修复 否") {
		t.Fatalf("现用 2.0.0 还没到 10.0.0，那一行却是 %q", jsonx)
	}
	absent := line(t, lines, "A-2607")
	if !strings.Contains(absent, "清单未使用") {
		t.Fatalf("A-2607 那一行是 %q", absent)
	}
}

func TestVersionsOfTheCleanCatalogueSaysEverythingIsPast(t *testing.T) {
	lines := Versions(catalogue(t, seed.IDClean))
	for _, one := range lines[1:] {
		if !strings.Contains(one, "现用是否已达修复 是") {
			t.Fatalf("合规基线上每一条都该已达修复：%q", one)
		}
	}
}

func TestFindingsSplitsWhatStandsFromWhatIsWaived(t *testing.T) {
	lines := Findings(catalogue(t, seed.IDMain))
	if lines[0] != "main 命中 5 条 豁免 1 条 仍计 4 条" {
		t.Fatalf("头一行是 %q", lines[0])
	}
	if lines[1] != "按严重度 严重 2 高 1 中 1" {
		t.Fatalf("第二行是 %q", lines[1])
	}
	standing, waived := 0, 0
	for _, one := range lines[2:] {
		switch {
		case strings.HasPrefix(one, "仍计 "):
			standing++
		case strings.HasPrefix(one, "豁免 "):
			waived++
		default:
			t.Fatalf("看不懂这一行：%q", one)
		}
	}
	if standing != 4 || waived != 1 {
		t.Fatalf("仍计 %d 行 豁免 %d 行，应当是 4 与 1", standing, waived)
	}
}

func TestFindingsSaysSoWhereNothingWasHit(t *testing.T) {
	lines := Findings(catalogue(t, seed.IDClean))
	if !strings.Contains(strings.Join(lines, "\n"), "没有命中任何公告") {
		t.Fatalf("一条也没命中时应当说出来：%v", lines)
	}
}

func TestWaiversSaysWhereEachOneStands(t *testing.T) {
	lines := Waivers(catalogue(t, seed.IDMain))
	if lines[0] != "main 豁免 3 条 过期 1 条 空转 1 条" {
		t.Fatalf("头一行是 %q", lines[0])
	}
	states := map[string]string{"W-01": "在效", "W-02": "过期", "W-03": "空转"}
	for id, state := range states {
		got := line(t, lines, id)
		if !strings.Contains(got, state) {
			t.Fatalf("%s 应当是 %q：%q", id, state, got)
		}
	}
}

func TestWaiversSaysSoWhereThereAreNone(t *testing.T) {
	lines := Waivers(catalogue(t, seed.IDClean))
	if !strings.Contains(strings.Join(lines, "\n"), "没有豁免") {
		t.Fatalf("一条豁免也没有时应当说出来：%v", lines)
	}
}

func TestPolicyPrintsWhatIsInForce(t *testing.T) {
	lines := Policy(catalogue(t, seed.IDMain))
	want := []string{
		"main 策略",
		"禁用许可证 GPL-3.0",
		"允许的最高严重度 高",
		"允许落后 3 档",
		"备案供应方 铜雀科技、白露开源、青云仓储、长风密码",
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("第 %d 行是 %q，应当是 %q", i+1, lines[i], want[i])
		}
	}
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "规则 4 条 ") {
		t.Fatalf("最后一行是 %q", last)
	}
	for _, id := range []string{"R-LICENSE", "R-SEVERITY", "R-STALE", "R-SUPPLIER"} {
		if !strings.Contains(last, id) {
			t.Fatalf("最后一行没有提到 %s：%q", id, last)
		}
	}
}

func TestPolicySaysWhenARuleIsOff(t *testing.T) {
	set := catalogue(t, seed.IDMain)
	set.Policy.StaleMinor = 0
	set.Policy.BannedLicenses = nil
	set.Policy.KnownSuppliers = nil
	lines := Policy(set)
	joined := strings.Join(lines, "\n")
	for _, one := range []string{"禁用许可证 （无）", "落后档数 不检查", "备案供应方 （无）"} {
		if !strings.Contains(joined, one) {
			t.Fatalf("板上没有 %q：%v", one, lines)
		}
	}
}

func TestStepsListsThePipelineDefinition(t *testing.T) {
	lines := Steps()
	if len(lines) != steps.Count()+1 {
		t.Fatalf("板上 %d 行，应当 %d 行", len(lines), steps.Count()+1)
	}
	if lines[0] != "流水线 9 步 分 6 个阶段" {
		t.Fatalf("头一行是 %q", lines[0])
	}
	for i, id := range steps.IDs() {
		if !strings.HasPrefix(lines[i+1], id) {
			t.Fatalf("第 %d 行是 %q，应当从 %q 开始", i+2, lines[i+1], id)
		}
	}
}

func TestPlanSaysWhatARunWouldActuallyDo(t *testing.T) {
	set := catalogue(t, seed.IDMain)
	lines := Plan(set, "")
	if lines[0] != "main 计划 9 步 启用 8 步 跳过 1 步" {
		t.Fatalf("头一行是 %q", lines[0])
	}
	if lines[1] != "落盘位置 （未指定，落盘步骤跳过）" {
		t.Fatalf("第二行是 %q", lines[1])
	}
	if got := line(t, lines, steps.IDPublish); !strings.Contains(got, "跳过") {
		t.Fatalf("落盘那一行是 %q，应当写着跳过", got)
	}

	lines = Plan(set, "qingdan-report.txt")
	if lines[0] != "main 计划 9 步 启用 9 步 跳过 0 步" {
		t.Fatalf("指定落盘之后头一行是 %q", lines[0])
	}
	if lines[1] != "落盘位置 qingdan-report.txt" {
		t.Fatalf("第二行是 %q", lines[1])
	}
	if got := line(t, lines, steps.IDPublish); !strings.Contains(got, "启用") {
		t.Fatalf("落盘那一行是 %q，应当写着启用", got)
	}
}

func TestRunExecutesThePlanAndHandsBackTheRefusal(t *testing.T) {
	set := catalogue(t, seed.IDMain)
	lines := took(t, "跑 main", func() []string {
		out, runErr := Run(set, runner.Options{})
		if runErr != nil {
			return append(out, "REFUSED "+runErr.Error())
		}
		return out
	})
	if lines[0] != "清单 main 产品 结算网关 settle-gateway 生成于 2026-08-17 09:00:00 +08:00" {
		t.Fatalf("头一行是 %q", lines[0])
	}
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "REFUSED ") {
		t.Fatalf("main 有 6 处不合规，应当被拒收，最后一行却是 %q", last)
	}
	if !strings.Contains(last, "6 处不合规") {
		t.Fatalf("拒收的说法是 %q", last)
	}
}

func TestRunOverTheCleanCatalogueIsNotRefused(t *testing.T) {
	set := catalogue(t, seed.IDClean)
	lines := took(t, "跑 clean", func() []string {
		out, err := Run(set, runner.Options{})
		if err != nil {
			return append(out, "REFUSED "+err.Error())
		}
		return out
	})
	if strings.Contains(strings.Join(lines, "\n"), "REFUSED") {
		t.Fatalf("合规基线不该被拒收：%v", lines)
	}
	if lines[len(lines)-1] != "运行完成" {
		t.Fatalf("最后一行是 %q", lines[len(lines)-1])
	}
}

func TestCodesListsTheExitStatuses(t *testing.T) {
	lines := Codes()
	if len(lines) != len(errs.Codes())+1 {
		t.Fatalf("板上 %d 行，应当 %d 行", len(lines), len(errs.Codes())+1)
	}
	if lines[0] != "退出状态" {
		t.Fatalf("头一行是 %q", lines[0])
	}
	want := []string{
		"USAGE      2", "NOT_FOUND  3", "PARSE      4", "POLICY     5",
		"IO         6", "BUDGET     7", "INTERNAL   1",
	}
	for i := range want {
		if lines[i+1] != want[i] {
			t.Fatalf("第 %d 行是 %q，应当是 %q", i+2, lines[i+1], want[i])
		}
	}
}

func TestEveryBoardIsTheSameOnASecondReading(t *testing.T) {
	set := catalogue(t, seed.IDMain)
	boards := map[string]func(parse.Set) []string{
		"overview":   Overview,
		"components": Components,
		"advisories": Advisories,
		"versions":   Versions,
		"findings":   Findings,
		"waivers":    Waivers,
		"policy":     Policy,
	}
	for name, board := range boards {
		first := board(set)
		second := board(set)
		if len(first) != len(second) {
			t.Fatalf("%s 两次读出 %d 行与 %d 行", name, len(first), len(second))
		}
		for i := range first {
			if first[i] != second[i] {
				t.Fatalf("%s 第 %d 行两次不同：%q 与 %q", name, i+1, first[i], second[i])
			}
		}
	}
}

func TestNoBoardChangesTheCatalogueItReads(t *testing.T) {
	set := catalogue(t, seed.IDMain)
	before := make([]string, 0, set.Bill.Len())
	for _, one := range set.Bill.Components {
		before = append(before, one.Key())
	}
	Components(set)
	Overview(set)
	Findings(set)
	Versions(set)
	for i, one := range set.Bill.Components {
		if one.Key() != before[i] {
			t.Fatalf("读过板子之后第 %d 个组件变成了 %s，本来是 %s", i+1, one.Key(), before[i])
		}
	}
}
