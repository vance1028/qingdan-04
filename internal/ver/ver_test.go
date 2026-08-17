package ver

import (
	"errors"
	"testing"

	"qingdan/internal/errs"
)

func TestParseReadsThreeNumbersAndATag(t *testing.T) {
	cases := []struct {
		text  string
		major int
		minor int
		patch int
		tag   string
	}{
		{"1.10.0", 1, 10, 0, ""},
		{"1.9.0", 1, 9, 0, ""},
		{"10.0.0", 10, 0, 0, ""},
		{"2.0.0", 2, 0, 0, ""},
		{"0.14.7", 0, 14, 7, ""},
		{"v4.0.2", 4, 0, 2, ""},
		{"1.2.3-rc1", 1, 2, 3, "rc1"},
		{"  1.2.3  ", 1, 2, 3, ""},
		{"0.0.0", 0, 0, 0, ""},
	}
	for _, one := range cases {
		got, err := Parse(one.text)
		if err != nil {
			t.Fatalf("读 %q 出错：%v", one.text, err)
		}
		if got.Major != one.major || got.Minor != one.minor || got.Patch != one.patch {
			t.Fatalf("读 %q 得 %d.%d.%d，应当是 %d.%d.%d",
				one.text, got.Major, got.Minor, got.Patch, one.major, one.minor, one.patch)
		}
		if got.Tag != one.tag {
			t.Fatalf("读 %q 的预发布标记是 %q，应当是 %q", one.text, got.Tag, one.tag)
		}
		if got.Pre() != (one.tag != "") {
			t.Fatalf("读 %q 是否预发布为 %v", one.text, got.Pre())
		}
	}
}

func TestParseRefusesWhatItCannotRead(t *testing.T) {
	bad := []string{
		"", "   ", "1", "1.2", "1.2.3.4", "1.2.x", "01.2.3", "1.02.3",
		"1.2.-3", "a.b.c", "1.2.3-", "-1.2.3", "1..3",
	}
	for _, text := range bad {
		got, err := Parse(text)
		if err == nil {
			t.Fatalf("读 %q 竟然成了，得到 %s", text, got)
		}
		if code := errs.CodeOf(err); code != errs.CodeParse {
			t.Fatalf("读 %q 的失败代码是 %s，应当是解析失败", text, code)
		}
	}
}

func TestParseKeepsTheTextItWasWrittenAs(t *testing.T) {
	one, err := Parse("v1.10.0")
	if err != nil {
		t.Fatalf("读出错：%v", err)
	}
	if one.Raw != "v1.10.0" {
		t.Fatalf("原文是 %q，应当是 %q", one.Raw, "v1.10.0")
	}
	if got := one.String(); got != "1.10.0" {
		t.Fatalf("写回来是 %q，应当是 %q", got, "1.10.0")
	}
}

func TestStringWritesTheVersionBackTheWayItIsOrdered(t *testing.T) {
	cases := map[string]string{
		"1.10.0":    "1.10.0",
		"v2.0.0":    "2.0.0",
		"1.2.3-rc1": "1.2.3-rc1",
		"0.0.0":     "0.0.0",
	}
	for text, want := range cases {
		got := MustParse(text).String()
		if got != want {
			t.Fatalf("%q 写回来是 %q，应当是 %q", text, got, want)
		}
	}
}

func TestMustParseFallsBackToTheRawText(t *testing.T) {
	one := MustParse("说不清")
	if one.Raw != "说不清" {
		t.Fatalf("原文是 %q", one.Raw)
	}
	if one.Major != 0 || one.Minor != 0 || one.Patch != 0 {
		t.Fatalf("读不懂的版本号应当留在 0.0.0，却是 %d.%d.%d", one.Major, one.Minor, one.Patch)
	}
}

func TestZeroSitsBelowEverything(t *testing.T) {
	for _, text := range []string{"0.0.1", "0.1.0", "1.0.0", "10.0.0"} {
		if !Less(Zero, MustParse(text)) {
			t.Fatalf("零版本应当低于 %s", text)
		}
	}
	if !Same(Zero, MustParse("0.0.0")) {
		t.Fatalf("零版本应当与 0.0.0 相同")
	}
}

func TestSortPutsVersionsLowestFirst(t *testing.T) {
	all := []Version{
		MustParse("1.9.0"),
		MustParse("10.0.0"),
		MustParse("1.10.0"),
		MustParse("2.0.0"),
		MustParse("1.2.3-rc1"),
		MustParse("1.2.3"),
		MustParse("0.9.3"),
	}
	Sort(all)
	want := []string{"0.9.3", "1.2.3-rc1", "1.2.3", "1.9.0", "1.10.0", "2.0.0", "10.0.0"}
	if len(all) != len(want) {
		t.Fatalf("排完有 %d 个，应当 %d 个", len(all), len(want))
	}
	for i := range want {
		if got := all[i].String(); got != want[i] {
			t.Fatalf("排完第 %d 个是 %s，应当是 %s（整列 %v）", i+1, got, want[i], stringsOf(all))
		}
	}
}

func TestHighestPicksTheOneAboveAllTheOthers(t *testing.T) {
	all := []Version{MustParse("1.9.0"), MustParse("1.10.0"), MustParse("1.2.3")}
	got, ok := Highest(all)
	if !ok {
		t.Fatalf("有版本时应当挑得出最高的")
	}
	if got.String() != "1.10.0" {
		t.Fatalf("最高的是 %s，应当是 1.10.0", got)
	}
	if _, ok := Highest(nil); ok {
		t.Fatalf("一个版本也没有时不应当挑得出最高的")
	}
}

func TestBehindCountsMinorStepsAndNeverGoesNegative(t *testing.T) {
	cases := []struct {
		v     string
		floor string
		want  int
	}{
		{"1.7.9", "1.12.0", 5},
		{"0.14.7", "0.15.0", 1},
		{"4.0.2", "4.0.3", 0},
		{"1.10.0", "1.9.0", 0},
		{"2.0.0", "10.0.0", 800},
		{"1.12.0", "1.12.0", 0},
		{"10.1.0", "10.0.0", 0},
	}
	for _, one := range cases {
		got := Behind(MustParse(one.v), MustParse(one.floor))
		if got != one.want {
			t.Fatalf("%s 相对 %s 落后 %d 档，应当是 %d 档", one.v, one.floor, got, one.want)
		}
		if got < 0 {
			t.Fatalf("落后档数不应当为负")
		}
	}
}

func TestAtLeastAndBelowAreEachOthersOpposite(t *testing.T) {
	all := []string{"0.9.3", "1.2.3", "1.9.0", "1.10.0", "2.0.0", "4.0.2", "10.0.0"}
	for _, left := range all {
		for _, right := range all {
			a, b := MustParse(left), MustParse(right)
			if AtLeast(a, b) == Below(a, b) {
				t.Fatalf("%s 相对 %s：已达与低于同时为 %v", left, right, AtLeast(a, b))
			}
		}
	}
}

func TestParseFailuresCarryTheParseCode(t *testing.T) {
	_, err := Parse("1.2.x")
	if err == nil {
		t.Fatalf("读 1.2.x 竟然成了")
	}
	if !errors.Is(err, errs.Sentinel(errs.CodeParse)) {
		t.Fatalf("失败不属于解析失败：%v", err)
	}
}
