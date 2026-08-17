package model

import (
	"testing"
	"time"

	"qingdan/internal/ver"
)

// anchor is the instant every window in these tests is measured from.
func anchor() time.Time {
	return time.Date(2026, 8, 17, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
}

func bill() Bill {
	return Bill{
		ID:      "t",
		Product: "结算网关",
		Anchor:  anchor(),
		Components: []Component{
			{Name: "acme/httpx", Version: ver.MustParse("1.10.0"), Kind: KindDirect, License: "Apache-2.0", Supplier: "铜雀科技"},
			{Name: "beta/cachex", Version: ver.MustParse("0.9.3"), Kind: KindIndirect, License: "MIT", Supplier: "白露开源"},
			{Name: "beta/queue", Version: ver.MustParse("1.4.2"), Kind: KindDirect, License: "GPL-3.0", Supplier: "白露开源"},
			{Name: "delta/authn", Version: ver.MustParse("1.2.0"), Kind: KindDirect, License: "Apache-2.0", Supplier: "灰石代维"},
		},
	}
}

func TestKindAndSeverityNames(t *testing.T) {
	if got := KindDirect.Name(); got != "直接依赖" {
		t.Fatalf("直接依赖印作 %q", got)
	}
	if got := KindIndirect.Name(); got != "间接依赖" {
		t.Fatalf("间接依赖印作 %q", got)
	}
	if got := Kind("nope").Name(); got != "未知" {
		t.Fatalf("不认识的依赖类型印作 %q", got)
	}
	names := map[Severity]string{
		SeverityLow: "低", SeverityMedium: "中", SeverityHigh: "高", SeverityCritical: "严重",
	}
	for one, want := range names {
		if got := one.Name(); got != want {
			t.Fatalf("%s 印作 %q，应当是 %q", one, got, want)
		}
	}
	if got := Severity("nope").Name(); got != "未知" {
		t.Fatalf("不认识的严重度印作 %q", got)
	}
}

func TestSeveritiesRunLowestFirst(t *testing.T) {
	all := Severities()
	want := []Severity{SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical}
	if len(all) != len(want) {
		t.Fatalf("严重度 %d 档，应当 %d 档", len(all), len(want))
	}
	for i := range want {
		if all[i] != want[i] {
			t.Fatalf("第 %d 档是 %s，应当是 %s", i+1, all[i], want[i])
		}
		if got := all[i].Rank(); got != i+1 {
			t.Fatalf("%s 的档位是 %d，应当是 %d", all[i], got, i+1)
		}
		if !all[i].Known() {
			t.Fatalf("%s 应当是认识的一档", all[i])
		}
	}
	if Severity("nope").Known() || Severity("nope").Rank() != 0 {
		t.Fatalf("不认识的严重度不应当有档位")
	}
	all[0] = Severity("nope")
	if Severities()[0] != SeverityLow {
		t.Fatalf("改动拿到的切片影响了严重度表")
	}
}

func TestSeverityAtLeastComparesRanks(t *testing.T) {
	if !SeverityCritical.AtLeast(SeverityHigh) {
		t.Fatalf("严重应当不低于高")
	}
	if SeverityMedium.AtLeast(SeverityHigh) {
		t.Fatalf("中不应当不低于高")
	}
	if !SeverityHigh.AtLeast(SeverityHigh) {
		t.Fatalf("高应当不低于高")
	}
	if Severity("nope").AtLeast(SeverityLow) {
		t.Fatalf("不认识的严重度不应当算作不低于任何一档")
	}
}

func TestComponentKeyIsNameAndVersion(t *testing.T) {
	one := Component{Name: "acme/httpx", Version: ver.MustParse("v1.10.0")}
	if got, want := one.Key(), "acme/httpx@1.10.0"; got != want {
		t.Fatalf("键是 %q，应当是 %q", got, want)
	}
}

func TestBillCounts(t *testing.T) {
	b := bill()
	if got := b.Len(); got != 4 {
		t.Fatalf("组件 %d 个，应当 4 个", got)
	}
	if got := b.Direct(); got != 3 {
		t.Fatalf("直接依赖 %d 个，应当 3 个", got)
	}
	want := []string{"Apache-2.0", "GPL-3.0", "MIT"}
	got := b.Licenses()
	if len(got) != len(want) {
		t.Fatalf("许可证 %d 种，应当 %d 种：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 种许可证是 %q，应当是 %q", i+1, got[i], want[i])
		}
	}
}

func TestBillFind(t *testing.T) {
	b := bill()
	one, ok := b.Find("beta/queue")
	if !ok {
		t.Fatalf("找不到 beta/queue")
	}
	if one.License != "GPL-3.0" {
		t.Fatalf("beta/queue 的许可证是 %q", one.License)
	}
	if _, ok := b.Find("zulu/absent"); ok {
		t.Fatalf("清单上没有 zulu/absent，却找到了")
	}
}

func TestBillAnchorTextIsWrittenWithItsOffset(t *testing.T) {
	if got, want := bill().AnchorText(), "2026-08-17 09:00:00 +08:00"; got != want {
		t.Fatalf("生成时刻印作 %q，应当是 %q", got, want)
	}
}

func TestCloneDoesNotShareItsComponents(t *testing.T) {
	b := bill()
	copied := b.Clone()
	copied.Components[0].Name = "改过了"
	if b.Components[0].Name != "acme/httpx" {
		t.Fatalf("改副本影响了原件：%q", b.Components[0].Name)
	}
	if len(copied.Components) != len(b.Components) {
		t.Fatalf("副本 %d 个组件，原件 %d 个", len(copied.Components), len(b.Components))
	}
}

func TestAdvisoryAffectsIsBoundedAtBothEnds(t *testing.T) {
	one := Advisory{
		ID: "A-1", Component: "acme/httpx",
		Introduced: ver.MustParse("1.0.0"), FixedIn: ver.MustParse("1.9.0"),
		Severity: SeverityHigh,
	}
	cases := map[string]bool{
		"0.9.9":  false,
		"1.0.0":  true,
		"1.8.9":  true,
		"1.9.0":  false,
		"1.10.0": false,
		"2.0.0":  false,
	}
	for text, want := range cases {
		if got := one.Affects(ver.MustParse(text)); got != want {
			t.Fatalf("%s 是否受影响为 %v，应当是 %v", text, got, want)
		}
	}
}

func TestWaiverHoldsUpToAndIncludingItsLastInstant(t *testing.T) {
	until := anchor().Add(24 * time.Hour)
	one := Waiver{ID: "W-1", Until: until}
	if !one.Holds(anchor()) {
		t.Fatalf("截止之前应当仍在效")
	}
	if !one.Holds(until) {
		t.Fatalf("截止那一刻应当仍在效")
	}
	if one.Holds(until.Add(time.Nanosecond)) {
		t.Fatalf("过了截止就不应当在效")
	}
	if got, want := one.UntilText(), until.Format("2006-01-02 15:04:05 -07:00"); got != want {
		t.Fatalf("截止时刻印作 %q，应当是 %q", got, want)
	}
}

func TestPolicyBansAndKnowsIgnoreCase(t *testing.T) {
	p := Policy{
		BannedLicenses: []string{"GPL-3.0"},
		KnownSuppliers: []string{"铜雀科技", "白露开源"},
	}
	if !p.Bans("GPL-3.0") || !p.Bans("gpl-3.0") {
		t.Fatalf("GPL-3.0 应当在禁用清单里")
	}
	if p.Bans("MIT") {
		t.Fatalf("MIT 不应当在禁用清单里")
	}
	if !p.Knows("铜雀科技") {
		t.Fatalf("铜雀科技应当已备案")
	}
	if p.Knows("灰石代维") {
		t.Fatalf("灰石代维不应当已备案")
	}
	if !(Policy{}).Knows("随便谁") {
		t.Fatalf("没有备案名单时应当谁都允许")
	}
}

func TestSortComponentsPutsDirectFirstThenByName(t *testing.T) {
	all := bill().Clone().Components
	SortComponents(all)
	want := []string{"acme/httpx", "beta/queue", "delta/authn", "beta/cachex"}
	if len(all) != len(want) {
		t.Fatalf("排完 %d 个，应当 %d 个", len(all), len(want))
	}
	for i := range want {
		if all[i].Name != want[i] {
			t.Fatalf("排完第 %d 个是 %s，应当是 %s", i+1, all[i].Name, want[i])
		}
	}
}

func TestSortAdvisoriesPutsWorstFirstThenById(t *testing.T) {
	all := []Advisory{
		{ID: "A-3", Severity: SeverityMedium},
		{ID: "A-1", Severity: SeverityCritical},
		{ID: "A-4", Severity: SeverityCritical},
		{ID: "A-2", Severity: SeverityLow},
	}
	SortAdvisories(all)
	want := []string{"A-1", "A-4", "A-3", "A-2"}
	for i := range want {
		if all[i].ID != want[i] {
			t.Fatalf("排完第 %d 条是 %s，应当是 %s", i+1, all[i].ID, want[i])
		}
	}
}
