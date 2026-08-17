package errs

import (
	"errors"
	"fmt"
	"testing"
)

// 一种失败在整个程序里只能由一个值代表。标准匹配问的是「链子上有没有这个值」，
// 所以每次索取同一种失败都必须拿到同一个值；每次新造一个，那么无论失败是怎么
// 构造出来的，任何关于它属于哪一种的提问都只会答否。

func TestKindIsOneValueForTheWholeProgram(t *testing.T) {
	for _, code := range Codes() {
		first := Sentinel(code)
		second := Sentinel(code)
		if first != second {
			t.Fatalf("%s 两次索取拿到两个不同的值：%p 与 %p（%v / %v）",
				code, first, second, first, second)
		}
		if !errors.Is(first, second) {
			t.Fatalf("%s 两次索取拿到的值互不匹配", code)
		}
	}
}

func TestKindIsTheSameValueThePackageDeclares(t *testing.T) {
	cases := map[Code]error{
		CodeUsage:    ErrUsage,
		CodeNotFound: ErrNotFound,
		CodeParse:    ErrParse,
		CodePolicy:   ErrPolicy,
		CodeIO:       ErrIO,
		CodeBudget:   ErrBudget,
		CodeInternal: ErrInternal,
	}
	if len(cases) != len(Codes()) {
		t.Fatalf("这里列了 %d 种，代码表里有 %d 种", len(cases), len(Codes()))
	}
	for code, want := range cases {
		if got := Sentinel(code); got != want {
			t.Fatalf("%s 代表的值是 %v，应当就是包里声明的 %v", code, got, want)
		}
	}
	if got := Sentinel(Code("NOPE")); got != ErrInternal {
		t.Fatalf("不认识的代码代表的值是 %v，应当落回 %v", got, ErrInternal)
	}
}

func TestKindOfAMarkedFailureIsReadBack(t *testing.T) {
	for _, code := range Codes() {
		err := Mark(code, "第 %s 种失败", code)
		if !errors.Is(err, Sentinel(code)) {
			t.Fatalf("以 %s 标记的失败匹配不上 %s 的值：%v", code, code, err)
		}
		if got := CodeOf(err); got != code {
			t.Fatalf("以 %s 标记的失败读回来是 %s", code, got)
		}
		for _, other := range Codes() {
			if other == code {
				continue
			}
			if errors.Is(err, Sentinel(other)) {
				t.Fatalf("以 %s 标记的失败竟然也匹配 %s", code, other)
			}
		}
	}
}

func TestKindSurvivesAnOuterLayer(t *testing.T) {
	inner := Mark(CodeIO, "镜像还没预热")
	outer := fmt.Errorf("接入公告源时：%w", inner)
	twice := fmt.Errorf("跑流水线时：%w", outer)
	if !errors.Is(twice, Sentinel(CodeIO)) {
		t.Fatalf("包了两层之后匹配不上 %s 的值：%v", CodeIO, twice)
	}
	if got := CodeOf(twice); got != CodeIO {
		t.Fatalf("包了两层之后代码是 %s，应当是 %s", got, CodeIO)
	}
}

func TestKindDecidesWhatIsWorthTryingAgain(t *testing.T) {
	mirror := Mark(CodeIO, "镜像 %s 尚未预热，第 %d 次读取失败", "华东镜像", 1)
	if !Transient(mirror) {
		t.Fatalf("镜像预热失败是读写失败，应当值得重试：%v", mirror)
	}
	refusal := Mark(CodePolicy, "清单 main 有 6 处不合规")
	if Transient(refusal) {
		t.Fatalf("不合规不是读写失败，不应当值得重试：%v", refusal)
	}
	if !Transient(Wrap(CodeIO, errors.New("磁盘满了"), "写不进报告")) {
		t.Fatalf("以 %s 构造的失败也应当值得重试", CodeIO)
	}
}

func TestKindDecidesTheExitStatus(t *testing.T) {
	// 这正是 codes 板上印的那一列：拿一种失败代表的值去问它的退出状态。
	want := map[Code]int{
		CodeUsage:    2,
		CodeNotFound: 3,
		CodeParse:    4,
		CodePolicy:   5,
		CodeIO:       6,
		CodeBudget:   7,
		CodeInternal: 1,
	}
	for _, code := range Codes() {
		if got := ExitOf(Sentinel(code)); got != want[code] {
			t.Fatalf("%s 代表的值的退出状态是 %d，应当是 %d", code, got, want[code])
		}
		if got := CodeOf(Sentinel(code)); got != code {
			t.Fatalf("%s 代表的值读回来是 %s", code, got)
		}
	}
}

// 这一条在两边都过：两个 Fault 之间是按代码比的，走的不是代表某一种失败的那个值。
// 它是对照，用来说明坏掉的只是「一种失败由一个值代表」这件事。
func TestKindOfTwoFaultsStillComparesTheirCodes(t *testing.T) {
	a := New(CodeBudget, "预算用尽")
	b := New(CodeBudget, "另一处预算用尽")
	if !errors.Is(a, b) {
		t.Fatalf("同代码的两个 Fault 应当算作同一种")
	}
	if got := CodeOf(a); got != CodeBudget {
		t.Fatalf("Fault 自己说的代码是 %s，应当是 %s", got, CodeBudget)
	}
	if got := ExitOf(a); got != 7 {
		t.Fatalf("退出状态是 %d，应当是 7", got)
	}
}
