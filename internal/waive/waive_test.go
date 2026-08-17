package waive

import (
	"strings"
	"testing"
	"time"

	"qingdan/internal/errs"
	"qingdan/internal/model"
	"qingdan/internal/resolve"
	"qingdan/internal/ver"
)

func anchor() time.Time {
	return time.Date(2026, 8, 17, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
}

func findings() []resolve.Finding {
	return []resolve.Finding{
		{
			Advisory: model.Advisory{ID: "A-02", Component: "acme/jsonx",
				FixedIn: ver.MustParse("10.0.0"), Severity: model.SeverityCritical},
			Component: model.Component{Name: "acme/jsonx", Version: ver.MustParse("2.0.0")},
			Behind:    800,
		},
		{
			Advisory: model.Advisory{ID: "A-03", Component: "beta/cachex",
				FixedIn: ver.MustParse("0.9.5"), Severity: model.SeverityMedium},
			Component: model.Component{Name: "beta/cachex", Version: ver.MustParse("0.9.3")},
			Behind:    0,
		},
		{
			Advisory: model.Advisory{ID: "A-04", Component: "delta/crypto",
				FixedIn: ver.MustParse("0.15.0"), Severity: model.SeverityHigh},
			Component: model.Component{Name: "delta/crypto", Version: ver.MustParse("0.14.7")},
			Behind:    1,
		},
	}
}

// waivers holds one that still stands, one that has run out, and one that covers an
// advisory this bill is not exposed to.
func waivers() []model.Waiver {
	return []model.Waiver{
		{ID: "W-01", Advisory: "A-03", Component: "beta/cachex",
			Until: anchor().Add(24 * time.Hour), By: "张磊", Reason: "已加限流"},
		{ID: "W-02", Advisory: "A-04", Component: "delta/crypto",
			Until: anchor().Add(-24 * time.Hour), By: "李明", Reason: "已排期升级"},
		{ID: "W-03", Advisory: "A-09", Component: "zulu/absent",
			Until: anchor().Add(24 * time.Hour), By: "王芳", Reason: "预留"},
	}
}

func TestApplyTakesOffOnlyTheWaiversThatStillStand(t *testing.T) {
	split := Apply(findings(), waivers(), anchor())
	if len(split.Waived) != 1 {
		t.Fatalf("豁免 %d 条，应当 1 条：%v", len(split.Waived), waivedIDs(split.Waived))
	}
	if split.Waived[0].Waiver.ID != "W-01" {
		t.Fatalf("豁免的是 %s，应当是 W-01", split.Waived[0].Waiver.ID)
	}
	if split.Waived[0].Finding.Advisory.ID != "A-03" {
		t.Fatalf("豁免掉的是 %s，应当是 A-03", split.Waived[0].Finding.Advisory.ID)
	}
	want := []string{"A-02", "A-04"}
	if len(split.Live) != len(want) {
		t.Fatalf("仍计 %d 条，应当 %d 条：%v", len(split.Live), len(want), liveIDs(split.Live))
	}
	for i := range want {
		if split.Live[i].Advisory.ID != want[i] {
			t.Fatalf("仍计第 %d 条是 %s，应当是 %s", i+1, split.Live[i].Advisory.ID, want[i])
		}
	}
}

func TestApplyKeepsEveryFindingOnOneSideOrTheOther(t *testing.T) {
	all := findings()
	split := Apply(all, waivers(), anchor())
	if len(split.Live)+len(split.Waived) != len(all) {
		t.Fatalf("仍计 %d + 豁免 %d 不等于命中 %d",
			len(split.Live), len(split.Waived), len(all))
	}
}

func TestApplyNeedsBothTheAdvisoryAndTheComponentToMatch(t *testing.T) {
	wrong := []model.Waiver{
		{ID: "W-11", Advisory: "A-03", Component: "acme/jsonx", Until: anchor().Add(time.Hour)},
		{ID: "W-12", Advisory: "A-02", Component: "beta/cachex", Until: anchor().Add(time.Hour)},
	}
	split := Apply(findings(), wrong, anchor())
	if len(split.Waived) != 0 {
		t.Fatalf("对不上号的豁免竟然生效了：%v", waivedIDs(split.Waived))
	}
	if len(split.Live) != 3 {
		t.Fatalf("仍计 %d 条，应当 3 条", len(split.Live))
	}
}

func TestApplyIsTheSameWhateverOrderTheWaiversCameIn(t *testing.T) {
	long := model.Waiver{ID: "W-21", Advisory: "A-02", Component: "acme/jsonx",
		Until: anchor().Add(72 * time.Hour)}
	short := model.Waiver{ID: "W-22", Advisory: "A-02", Component: "acme/jsonx",
		Until: anchor().Add(time.Hour)}
	first := Apply(findings(), []model.Waiver{long, short}, anchor())
	second := Apply(findings(), []model.Waiver{short, long}, anchor())
	if len(first.Waived) != 1 || len(second.Waived) != 1 {
		t.Fatalf("豁免 %d 条 / %d 条，都应当是 1 条", len(first.Waived), len(second.Waived))
	}
	if first.Waived[0].Waiver.ID != "W-21" || second.Waived[0].Waiver.ID != "W-21" {
		t.Fatalf("挑中的是 %s / %s，都应当是持续最久的 W-21",
			first.Waived[0].Waiver.ID, second.Waived[0].Waiver.ID)
	}
}

func TestApplyOnTheLastInstantAWaiverHolds(t *testing.T) {
	one := model.Waiver{ID: "W-31", Advisory: "A-03", Component: "beta/cachex", Until: anchor()}
	if got := Apply(findings(), []model.Waiver{one}, anchor()); len(got.Waived) != 1 {
		t.Fatalf("截止那一刻豁免仍应当生效，却豁免了 %d 条", len(got.Waived))
	}
	later := anchor().Add(time.Nanosecond)
	if got := Apply(findings(), []model.Waiver{one}, later); len(got.Waived) != 0 {
		t.Fatalf("过了截止豁免不该再生效，却豁免了 %d 条", len(got.Waived))
	}
}

func TestApplyOnNoWaiversLeavesEverythingStanding(t *testing.T) {
	split := Apply(findings(), nil, anchor())
	if len(split.Waived) != 0 {
		t.Fatalf("没有豁免却豁免了 %d 条", len(split.Waived))
	}
	if len(split.Live) != 3 {
		t.Fatalf("仍计 %d 条，应当 3 条", len(split.Live))
	}
}

func TestApplyOrdersBothHalves(t *testing.T) {
	split := Apply(findings(), waivers(), anchor())
	for i := 1; i < len(split.Live); i++ {
		if split.Live[i-1].Advisory.Severity.Rank() < split.Live[i].Advisory.Severity.Rank() {
			t.Fatalf("仍计的次序不是重的在前：%v", liveIDs(split.Live))
		}
	}
	for i := 1; i < len(split.Waived); i++ {
		if split.Waived[i-1].Waiver.ID > split.Waived[i].Waiver.ID {
			t.Fatalf("豁免的次序不是按编号：%v", waivedIDs(split.Waived))
		}
	}
}

func TestExpiredListsTheWaiversThatHaveRunOut(t *testing.T) {
	got := Expired(waivers(), anchor())
	if len(got) != 1 || got[0].ID != "W-02" {
		t.Fatalf("过期的是 %v，应当只有 W-02", waiverIDs(got))
	}
	if got := Expired(nil, anchor()); len(got) != 0 {
		t.Fatalf("没有豁免时过期的是 %v", waiverIDs(got))
	}
}

func TestIdleListsTheWaiversThatStandButTakeNothingOff(t *testing.T) {
	got := Idle(findings(), waivers(), anchor())
	if len(got) != 1 || got[0].ID != "W-03" {
		t.Fatalf("空转的是 %v，应当只有 W-03", waiverIDs(got))
	}
}

func TestIdleDoesNotCountAnExpiredWaiver(t *testing.T) {
	for _, one := range Idle(findings(), waivers(), anchor()) {
		if one.ID == "W-02" {
			t.Fatalf("已经过期的豁免不该同时算作空转")
		}
	}
}

func TestTheThreeStatesTogetherAccountForEveryWaiver(t *testing.T) {
	all := waivers()
	split := Apply(findings(), all, anchor())
	used := len(split.Waived)
	expired := len(Expired(all, anchor()))
	idle := len(Idle(findings(), all, anchor()))
	if used+expired+idle != len(all) {
		t.Fatalf("在效 %d + 过期 %d + 空转 %d 不等于豁免总数 %d",
			used, expired, idle, len(all))
	}
}

func TestFindLooksAWaiverUpById(t *testing.T) {
	one, err := Find(waivers(), "W-02")
	if err != nil {
		t.Fatalf("找 W-02 出错：%v", err)
	}
	if one.By != "李明" {
		t.Fatalf("W-02 的批准人是 %q", one.By)
	}
	_, err = Find(waivers(), "W-99")
	if err == nil {
		t.Fatalf("没有 W-99 却找到了")
	}
	if got := errs.CodeOf(err); got != errs.CodeNotFound {
		t.Fatalf("失败代码是 %s，应当是 %s", got, errs.CodeNotFound)
	}
}

func TestLineReadsOutTheWaivedPair(t *testing.T) {
	split := Apply(findings(), waivers(), anchor())
	got := split.Waived[0].Line()
	for _, part := range []string{"W-01", "A-03", "beta/cachex", "张磊", "已加限流"} {
		if !strings.Contains(got, part) {
			t.Fatalf("印出来是 %q，里面没有 %q", got, part)
		}
	}
}

func liveIDs(all []resolve.Finding) []string {
	out := make([]string, 0, len(all))
	for _, one := range all {
		out = append(out, one.Advisory.ID)
	}
	return out
}

func waivedIDs(all []Waived) []string {
	out := make([]string, 0, len(all))
	for _, one := range all {
		out = append(out, one.Waiver.ID)
	}
	return out
}

func waiverIDs(all []model.Waiver) []string {
	out := make([]string, 0, len(all))
	for _, one := range all {
		out = append(out, one.ID)
	}
	return out
}
