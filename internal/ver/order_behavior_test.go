package ver

import (
	"fmt"
	"testing"
)

// 版本的次序是按三段数字比出来的，不是按写出来的那串字。写出来的话，1.10.0 排在
// 1.9.0 底下，10.0.0 排在 2.0.0 底下——第二个字符就把次序定了。整条流水线里每一
// 句「这个版本到没到修复版本」都从这里过，所以这里的次序错了，处处都错。

// pairs 是次序按数字比和按字面比会分道扬镳的那些对子。
var pairs = []struct {
	low  string
	high string
	why  string
}{
	{"1.9.0", "1.10.0", "次段 9 小于 10，字面上 '9' 却大于 '1'"},
	{"1.9.9", "1.10.0", "次段决定，末段不该插话"},
	{"2.0.0", "10.0.0", "首段 2 小于 10，字面上 '2' 却大于 '1'"},
	{"9.0.0", "10.0.0", "同上，只差一位"},
	{"1.0.9", "1.0.10", "末段 9 小于 10"},
	{"1.2.9", "1.2.100", "末段差一位以上"},
	{"0.9.0", "0.10.0", "首段为零也一样"},
	{"3.9.1", "3.10.0", "次段进位时末段变小"},
}

func TestVersionOrderIsByNumberNotByText(t *testing.T) {
	for _, one := range pairs {
		low, high := MustParse(one.low), MustParse(one.high)
		if got := Compare(low, high); got != -1 {
			t.Fatalf("%s 与 %s 比得 %d，应当是 -1（%s）", one.low, one.high, got, one.why)
		}
		if got := Compare(high, low); got != 1 {
			t.Fatalf("%s 与 %s 比得 %d，应当是 1（%s）", one.high, one.low, got, one.why)
		}
		if !Less(low, high) {
			t.Fatalf("%s 应当低于 %s（%s）", one.low, one.high, one.why)
		}
		if Less(high, low) {
			t.Fatalf("%s 不应当低于 %s（%s）", one.high, one.low, one.why)
		}
		if !AtLeast(high, low) {
			t.Fatalf("%s 应当已达 %s（%s）", one.high, one.low, one.why)
		}
		if AtLeast(low, high) {
			t.Fatalf("%s 不应当已达 %s（%s）", one.low, one.high, one.why)
		}
		if !Below(low, high) {
			t.Fatalf("%s 应当低于 %s（%s）", one.low, one.high, one.why)
		}
		if Below(high, low) {
			t.Fatalf("%s 不应当低于 %s（%s）", one.high, one.low, one.why)
		}
	}
}

// 这一条是对照：次序按数字比和按字面比给出同一个答案的对子。它在两边都过，
// 所以单看它不能说明什么，恰恰因此值得摆在旁边。
func TestVersionOrderAgreesWithTextWhereItHappensTo(t *testing.T) {
	same := []struct {
		low  string
		high string
	}{
		{"1.0.0", "1.2.0"},
		{"2.11.0", "2.11.4"},
		{"4.0.2", "4.0.3"},
		{"0.14.7", "0.15.0"},
		{"1.2.3", "1.2.4"},
	}
	for _, one := range same {
		low, high := MustParse(one.low), MustParse(one.high)
		if !Less(low, high) {
			t.Fatalf("%s 应当低于 %s", one.low, one.high)
		}
		if low.String() >= high.String() {
			t.Fatalf("这一对本该在字面上也是同向的：%q 与 %q", low.String(), high.String())
		}
	}
}

func TestVersionOrderDecidesTheTwoLibraryPairs(t *testing.T) {
	// 内置目录里两处判定全靠这个次序，而且方向相反：
	// acme/httpx 现用 1.10.0，修复于 1.9.0，已经越过修复版本，不该报;
	// acme/jsonx 现用 2.0.0，修复于 10.0.0，离修复版本还远，必须报。
	httpx, httpxFix := MustParse("1.10.0"), MustParse("1.9.0")
	if !AtLeast(httpx, httpxFix) {
		t.Fatalf("现用 %s 已经越过修复版本 %s，应当判为已达", httpx, httpxFix)
	}
	if Below(httpx, httpxFix) {
		t.Fatalf("现用 %s 不应当判为低于 %s", httpx, httpxFix)
	}
	if got := Behind(httpx, httpxFix); got != 0 {
		t.Fatalf("现用 %s 相对 %s 落后 %d 档，应当是 0 档", httpx, httpxFix, got)
	}

	jsonx, jsonxFix := MustParse("2.0.0"), MustParse("10.0.0")
	if AtLeast(jsonx, jsonxFix) {
		t.Fatalf("现用 %s 还没到修复版本 %s，不应当判为已达", jsonx, jsonxFix)
	}
	if !Below(jsonx, jsonxFix) {
		t.Fatalf("现用 %s 应当判为低于 %s", jsonx, jsonxFix)
	}
	if got := Behind(jsonx, jsonxFix); got <= 0 {
		t.Fatalf("现用 %s 相对 %s 落后 %d 档，应当为正", jsonx, jsonxFix, got)
	}
}

func TestVersionOrderKeepsPreReleaseBelowItsRelease(t *testing.T) {
	cases := []struct {
		pre     string
		release string
	}{
		{"1.2.3-rc1", "1.2.3"},
		{"1.10.0-rc1", "1.10.0"},
		{"10.0.0-alpha", "10.0.0"},
		{"2.0.0-beta2", "2.0.0"},
	}
	for _, one := range cases {
		pre, release := MustParse(one.pre), MustParse(one.release)
		if !Less(pre, release) {
			t.Fatalf("预发布 %s 应当低于 %s", one.pre, one.release)
		}
		if got := Compare(release, pre); got != 1 {
			t.Fatalf("%s 与 %s 比得 %d，应当是 1", one.release, one.pre, got)
		}
		if Same(pre, release) {
			t.Fatalf("%s 与 %s 不是同一个版本", one.pre, one.release)
		}
	}
	// 两个预发布之间退回按标记的字面比。
	if !Less(MustParse("1.2.3-alpha"), MustParse("1.2.3-beta")) {
		t.Fatalf("两个预发布之间应当按标记比")
	}
}

// 次序必须是一个全序：自反、反对称、可传递。这一条不依赖任何一个具体的对子，
// 任何不一致的比较法都会在这里露出来。
func TestVersionOrderIsATotalOrder(t *testing.T) {
	texts := []string{
		"0.0.0", "0.9.0", "0.9.3", "0.10.0", "0.14.7", "0.15.0", "1.0.0",
		"1.0.9", "1.0.10", "1.2.3-alpha", "1.2.3-rc1", "1.2.3", "1.2.9",
		"1.2.100", "1.9.0", "1.9.9", "1.10.0", "1.12.0", "2.0.0", "2.11.0",
		"2.11.4", "3.9.1", "3.10.0", "4.0.2", "4.0.3", "9.0.0", "10.0.0", "10.1.0",
	}
	all := make([]Version, 0, len(texts))
	for _, text := range texts {
		all = append(all, MustParse(text))
	}
	for i, a := range all {
		if got := Compare(a, a); got != 0 {
			t.Fatalf("%s 与自己比得 %d，应当是 0", texts[i], got)
		}
		for j, b := range all {
			left, right := Compare(a, b), Compare(b, a)
			if left != -right {
				t.Fatalf("%s 与 %s 比得 %d，反过来得 %d，两者应当相反",
					texts[i], texts[j], left, right)
			}
			if (left == 0) != Same(a, b) {
				t.Fatalf("%s 与 %s：比较说 %d，Same 说 %v", texts[i], texts[j], left, Same(a, b))
			}
			for k, c := range all {
				if Less(a, b) && Less(b, c) && !Less(a, c) {
					t.Fatalf("次序不可传递：%s < %s < %s，却不认 %s < %s",
						texts[i], texts[j], texts[k], texts[i], texts[k])
				}
			}
		}
	}
}

// 排序之后每一处相邻都必须同向，而且不管给进去的次序如何，排出来都是同一列。
func TestVersionOrderSortsTheSameWhateverTheInputOrder(t *testing.T) {
	texts := []string{"1.10.0", "2.0.0", "1.9.0", "10.0.0", "1.0.10", "1.0.9"}
	want := []string{"1.0.9", "1.0.10", "1.9.0", "1.10.0", "2.0.0", "10.0.0"}
	for shift := 0; shift < len(texts); shift++ {
		all := make([]Version, 0, len(texts))
		for i := range texts {
			all = append(all, MustParse(texts[(i+shift)%len(texts)]))
		}
		Sort(all)
		got := stringsOf(all)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("从第 %d 个开始给进去，排出来是 %v，应当是 %v", shift+1, got, want)
		}
		for i := 1; i < len(all); i++ {
			if Compare(all[i-1], all[i]) > 0 {
				t.Fatalf("排完之后 %s 仍排在 %s 前面", all[i-1], all[i])
			}
		}
	}
}

// stringsOf writes a run of versions out for a failure message.
func stringsOf(all []Version) []string {
	out := make([]string, 0, len(all))
	for _, one := range all {
		out = append(out, one.String())
	}
	return out
}
