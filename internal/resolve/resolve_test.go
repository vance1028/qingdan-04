package resolve

import (
	"strings"
	"testing"
	"time"

	"qingdan/internal/model"
	"qingdan/internal/ver"
)

func anchor() time.Time {
	return time.Date(2026, 8, 17, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
}

// bill holds the two pairs whose judgement only comes out right when versions are
// ordered as numbers, plus one component no advisory names.
func bill() model.Bill {
	return model.Bill{
		ID:     "t",
		Anchor: anchor(),
		Components: []model.Component{
			{Name: "acme/httpx", Version: ver.MustParse("1.10.0"), Kind: model.KindDirect},
			{Name: "acme/jsonx", Version: ver.MustParse("2.0.0"), Kind: model.KindDirect},
			{Name: "helix/sqlx", Version: ver.MustParse("1.7.9"), Kind: model.KindDirect},
			{Name: "ceph/objs", Version: ver.MustParse("3.2.1"), Kind: model.KindIndirect},
		},
	}
}

func advisories() []model.Advisory {
	return []model.Advisory{
		{ID: "A-01", Component: "acme/httpx", Introduced: ver.MustParse("1.0.0"),
			FixedIn: ver.MustParse("1.9.0"), Severity: model.SeverityHigh, Title: "请求头解析越界"},
		{ID: "A-02", Component: "acme/jsonx", Introduced: ver.MustParse("1.0.0"),
			FixedIn: ver.MustParse("10.0.0"), Severity: model.SeverityCritical, Title: "反序列化可远程执行"},
		{ID: "A-03", Component: "helix/sqlx", Introduced: ver.MustParse("1.0.0"),
			FixedIn: ver.MustParse("1.12.0"), Severity: model.SeverityMedium, Title: "拼接查询可注入"},
		{ID: "A-04", Component: "zulu/absent", Introduced: ver.MustParse("1.0.0"),
			FixedIn: ver.MustParse("2.0.0"), Severity: model.SeverityHigh, Title: "本清单未使用"},
	}
}

func TestRunFindsTheAdvisoriesThatApply(t *testing.T) {
	got := Run(bill(), advisories())
	want := []string{"A-02", "A-03"}
	if len(got) != len(want) {
		t.Fatalf("命中 %d 条，应当 %d 条：%v", len(got), len(want), ids(got))
	}
	for i := range want {
		if got[i].Advisory.ID != want[i] {
			t.Fatalf("第 %d 条是 %s，应当是 %s（整列 %v）", i+1, got[i].Advisory.ID, want[i], ids(got))
		}
	}
}

func TestRunLeavesOutTheOneAlreadyPastItsFix(t *testing.T) {
	for _, one := range Run(bill(), advisories()) {
		if one.Advisory.ID == "A-01" {
			t.Fatalf("acme/httpx 现用 1.10.0 已经越过修复版本 1.9.0，不该命中")
		}
	}
}

func TestRunOrdersWorstFirst(t *testing.T) {
	all := Run(bill(), advisories())
	for i := 1; i < len(all); i++ {
		left := all[i-1].Advisory.Severity.Rank()
		right := all[i].Advisory.Severity.Rank()
		if left < right {
			t.Fatalf("第 %d 条比第 %d 条轻，次序不对：%v", i, i+1, ids(all))
		}
	}
}

func TestFixedListsTheAdvisoriesTheBillHasAlreadyPassed(t *testing.T) {
	got := Fixed(bill(), advisories())
	if len(got) != 1 || got[0].ID != "A-01" {
		t.Fatalf("已修复的是 %v，应当只有 A-01", advisoryIDs(got))
	}
}

func TestAbsentListsTheAdvisoriesAboutComponentsTheBillDoesNotShip(t *testing.T) {
	got := Absent(bill(), advisories())
	if len(got) != 1 || got[0].ID != "A-04" {
		t.Fatalf("不涉及的是 %v，应当只有 A-04", advisoryIDs(got))
	}
}

func TestTheThreeListsTogetherAccountForEveryAdvisory(t *testing.T) {
	b, all := bill(), advisories()
	live := len(Run(b, all))
	fixed := len(Fixed(b, all))
	absent := len(Absent(b, all))
	if live+fixed+absent != len(all) {
		t.Fatalf("命中 %d + 已修复 %d + 不涉及 %d 不等于公告总数 %d",
			live, fixed, absent, len(all))
	}
}

func TestFixedLeavesOutWhatWasNeverAffected(t *testing.T) {
	b := bill()
	b.Components = append(b.Components, model.Component{
		Name: "foxa/logx", Version: ver.MustParse("1.0.0"), Kind: model.KindIndirect,
	})
	all := append(advisories(), model.Advisory{
		ID: "A-05", Component: "foxa/logx",
		Introduced: ver.MustParse("2.0.0"), FixedIn: ver.MustParse("2.11.0"),
		Severity: model.SeverityLow, Title: "还没引入",
	})
	for _, one := range Fixed(b, all) {
		if one.ID == "A-05" {
			t.Fatalf("从来没受影响的公告不该算作已修复")
		}
	}
	for _, one := range Run(b, all) {
		if one.Advisory.ID == "A-05" {
			t.Fatalf("从来没受影响的公告不该命中")
		}
	}
}

func TestBehindCountsHowFarShortOfTheFixTheBillSits(t *testing.T) {
	want := map[string]int{"A-02": 800, "A-03": 5}
	for _, one := range Run(bill(), advisories()) {
		if got := one.Behind; got != want[one.Advisory.ID] {
			t.Fatalf("%s 落后 %d 档，应当是 %d 档", one.Advisory.ID, got, want[one.Advisory.ID])
		}
	}
}

func TestKeyIsTheAdvisoryAndTheComponent(t *testing.T) {
	one := Run(bill(), advisories())[0]
	if got, want := one.Key(), "A-02/acme/jsonx"; got != want {
		t.Fatalf("键是 %q，应当是 %q", got, want)
	}
}

func TestLineReadsOutTheFinding(t *testing.T) {
	one := Run(bill(), advisories())[0]
	want := "A-02 严重 acme/jsonx 现用 2.0.0 修复于 10.0.0 落后 800 档 反序列化可远程执行"
	if got := one.Line(); got != want {
		t.Fatalf("印出来是 %q，应当是 %q", got, want)
	}
}

func TestWorstIsTheWorstSeverityAmongTheFindings(t *testing.T) {
	if got := Worst(Run(bill(), advisories())); got != model.SeverityCritical {
		t.Fatalf("最严重是 %q，应当是 %q", got, model.SeverityCritical)
	}
	if got := Worst(nil); got != model.Severity("") {
		t.Fatalf("一条也没有时最严重是 %q，应当是空", got)
	}
}

func TestTallyCountsBySeverity(t *testing.T) {
	counts := Tally(Run(bill(), advisories()))
	if got := counts[model.SeverityCritical]; got != 1 {
		t.Fatalf("严重 %d 条，应当 1 条", got)
	}
	if got := counts[model.SeverityMedium]; got != 1 {
		t.Fatalf("中 %d 条，应当 1 条", got)
	}
	if got := counts[model.SeverityLow]; got != 0 {
		t.Fatalf("低 %d 条，应当 0 条", got)
	}
	want := []string{"严重 1", "中 1"}
	lines := TallyLines(Run(bill(), advisories()))
	if strings.Join(lines, " ") != strings.Join(want, " ") {
		t.Fatalf("账面是 %v，应当是 %v", lines, want)
	}
	if got := TallyLines(nil); len(got) != 0 {
		t.Fatalf("一条也没有时账面是 %v，应当是空", got)
	}
}

func TestComponentsListsEachAffectedComponentOnce(t *testing.T) {
	all := Run(bill(), advisories())
	all = append(all, all[0])
	got := Components(all)
	want := []string{"acme/jsonx", "helix/sqlx"}
	if len(got) != len(want) {
		t.Fatalf("受影响的组件是 %v，应当是 %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 个是 %q，应当是 %q", i+1, got[i], want[i])
		}
	}
}

func TestDeepestIsTheFindingFurthestBehindItsFix(t *testing.T) {
	one, most := Deepest(Run(bill(), advisories()))
	if one.Advisory.ID != "A-02" {
		t.Fatalf("落后最多的是 %s，应当是 A-02", one.Advisory.ID)
	}
	if most != 800 {
		t.Fatalf("落后 %d 档，应当是 800 档", most)
	}
	if _, most := Deepest(nil); most != 0 {
		t.Fatalf("一条也没有时落后 %d 档，应当是 0 档", most)
	}
}

func TestSortFallsBackToTheAdvisoryIdThenTheComponentName(t *testing.T) {
	all := []Finding{
		{Advisory: model.Advisory{ID: "A-01", Severity: model.SeverityHigh},
			Component: model.Component{Name: "beta/queue"}},
		{Advisory: model.Advisory{ID: "A-01", Severity: model.SeverityHigh},
			Component: model.Component{Name: "acme/httpx"}},
		{Advisory: model.Advisory{ID: "A-02", Severity: model.SeverityCritical},
			Component: model.Component{Name: "zulu/last"}},
		{Advisory: model.Advisory{ID: "A-00", Severity: model.SeverityHigh},
			Component: model.Component{Name: "zulu/last"}},
	}
	Sort(all)
	want := []string{"zulu/last", "zulu/last", "acme/httpx", "beta/queue"}
	for i := range want {
		if all[i].Component.Name != want[i] {
			t.Fatalf("排完第 %d 条是 %q，应当是 %q", i+1, all[i].Component.Name, want[i])
		}
	}
	if all[0].Advisory.ID != "A-02" {
		t.Fatalf("最重的一条应当排在最前，却是 %s", all[0].Advisory.ID)
	}
	if all[1].Advisory.ID != "A-00" {
		t.Fatalf("同为高时应当按编号，第 2 条却是 %s", all[1].Advisory.ID)
	}
}

func TestSortKeepsTheGivenOrderWhereEveryKeyIsTheSame(t *testing.T) {
	same := model.Advisory{ID: "A-01", Severity: model.SeverityHigh}
	all := []Finding{
		{Advisory: same, Component: model.Component{Name: "acme/httpx"}, Behind: 3},
		{Advisory: same, Component: model.Component{Name: "acme/httpx"}, Behind: 2},
		{Advisory: same, Component: model.Component{Name: "acme/httpx"}, Behind: 1},
	}
	Sort(all)
	for i, want := range []int{3, 2, 1} {
		if all[i].Behind != want {
			t.Fatalf("三条的排序键完全相同时应当保持原次序，第 %d 条却是落后 %d 档",
				i+1, all[i].Behind)
		}
	}
}

func ids(all []Finding) []string {
	out := make([]string, 0, len(all))
	for _, one := range all {
		out = append(out, one.Advisory.ID)
	}
	return out
}

func advisoryIDs(all []model.Advisory) []string {
	out := make([]string, 0, len(all))
	for _, one := range all {
		out = append(out, one.ID)
	}
	return out
}
