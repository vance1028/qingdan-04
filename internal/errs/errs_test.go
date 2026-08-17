package errs

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestCodesAreTheSevenThePipelineKnows(t *testing.T) {
	want := []Code{CodeUsage, CodeNotFound, CodeParse, CodePolicy, CodeIO, CodeBudget, CodeInternal}
	got := Codes()
	if len(got) != len(want) {
		t.Fatalf("代码 %d 种，应当 %d 种：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 种代码是 %s，应当是 %s", i+1, got[i], want[i])
		}
		if !Known(want[i]) {
			t.Fatalf("%s 应当是认识的代码", want[i])
		}
	}
	if Known(Code("NOPE")) {
		t.Fatalf("NOPE 不应当是认识的代码")
	}
	if Known(Code("")) {
		t.Fatalf("空代码不应当是认识的代码")
	}
}

func TestCodesHandsBackACopy(t *testing.T) {
	first := Codes()
	first[0] = Code("NOPE")
	if Codes()[0] != CodeUsage {
		t.Fatalf("改动拿到的切片影响了代码表：%v", Codes())
	}
}

func TestExitStatusOfEachCode(t *testing.T) {
	cases := map[Code]int{
		CodeUsage:    2,
		CodeNotFound: 3,
		CodeParse:    4,
		CodePolicy:   5,
		CodeIO:       6,
		CodeBudget:   7,
		CodeInternal: 1,
	}
	for code, want := range cases {
		if got := ExitOf(New(code, "出事了")); got != want {
			t.Fatalf("%s 的退出状态是 %d，应当是 %d", code, got, want)
		}
		if got := ExitOf(Mark(code, "出事了")); got != want {
			t.Fatalf("以 %s 标记的失败退出状态是 %d，应当是 %d", code, got, want)
		}
	}
	if got := ExitOf(nil); got != 0 {
		t.Fatalf("没有失败时退出状态是 %d，应当是 0", got)
	}
}

func TestUnknownCodeBecomesInternal(t *testing.T) {
	err := New(Code("NOPE"), "出事了")
	if got := CodeOf(err); got != CodeInternal {
		t.Fatalf("代码是 %s，应当落回 %s", got, CodeInternal)
	}
	wrapped := Wrap(Code("NOPE"), errors.New("底下的失败"), "外面一层")
	if got := CodeOf(wrapped); got != CodeInternal {
		t.Fatalf("包了一层之后代码是 %s，应当落回 %s", got, CodeInternal)
	}
}

func TestFaultPrintsItsCodeAndSentence(t *testing.T) {
	plain := New(CodeParse, "第 %d 行读不懂", 7)
	if got, want := plain.Error(), "PARSE: 第 7 行读不懂"; got != want {
		t.Fatalf("印出来是 %q，应当是 %q", got, want)
	}
	deep := Wrap(CodeIO, errors.New("磁盘满了"), "写不进 %s", "报告")
	if got, want := deep.Error(), "IO: 写不进 报告: 磁盘满了"; got != want {
		t.Fatalf("印出来是 %q，应当是 %q", got, want)
	}
}

func TestWrapWithoutACauseIsJustNew(t *testing.T) {
	err := Wrap(CodePolicy, nil, "不合规")
	if got, want := err.Error(), "POLICY: 不合规"; got != want {
		t.Fatalf("印出来是 %q，应当是 %q", got, want)
	}
	if got := Depth(err); got != 1 {
		t.Fatalf("链长 %d，应当是 1", got)
	}
}

func TestUnwrapWalksToTheCause(t *testing.T) {
	bottom := errors.New("底")
	middle := Wrap(CodeIO, bottom, "中")
	top := Wrap(CodeInternal, middle, "顶")
	if got := Depth(top); got != 3 {
		t.Fatalf("链长 %d，应当是 3", got)
	}
	if got := Deepest(top); got != bottom {
		t.Fatalf("最底下是 %v，应当是 %v", got, bottom)
	}
	if got := errors.Unwrap(top); got != middle {
		t.Fatalf("上一层是 %v，应当是 %v", got, middle)
	}
	if got := Depth(nil); got != 0 {
		t.Fatalf("没有失败时链长 %d，应当是 0", got)
	}
}

func TestNilFaultUnwrapsToNothing(t *testing.T) {
	var f *Fault
	if got := f.Unwrap(); got != nil {
		t.Fatalf("空指针的 Unwrap 是 %v，应当是 nil", got)
	}
	if f.Is(ErrIO) {
		t.Fatalf("空指针不应当算作任何一种失败")
	}
	if New(CodeIO, "出事了").(*Fault).Is(nil) {
		t.Fatalf("没有目标时不应当算作那一种失败")
	}
}

func TestTwoFaultsAreTheSameKindWhenTheirCodesMatch(t *testing.T) {
	a := New(CodeParse, "甲")
	b := New(CodeParse, "乙")
	c := New(CodeIO, "丙")
	if !errors.Is(a, b) {
		t.Fatalf("同代码的两处失败应当算作同一种")
	}
	if errors.Is(a, c) {
		t.Fatalf("不同代码的两处失败不应当算作同一种")
	}
	if !SameKind(a, b) {
		t.Fatalf("SameKind 应当认为 %v 与 %v 同种", a, b)
	}
	if SameKind(a, c) {
		t.Fatalf("SameKind 不应当认为 %v 与 %v 同种", a, c)
	}
	if !SameKind(nil, nil) {
		t.Fatalf("两处都没有失败应当算作同种")
	}
	if SameKind(a, nil) {
		t.Fatalf("一处有失败一处没有不应当算作同种")
	}
}

func TestCodeOfAFaultBuriedUnderAnotherLayer(t *testing.T) {
	inner := New(CodeBudget, "预算用尽")
	outer := fmt.Errorf("跑第 3 步时：%w", inner)
	if got := CodeOf(outer); got != CodeBudget {
		t.Fatalf("代码是 %s，应当是 %s", got, CodeBudget)
	}
	if got := ExitOf(outer); got != 7 {
		t.Fatalf("退出状态是 %d，应当是 7", got)
	}
}

func TestCodeOfSomethingWithNoCodeAtAll(t *testing.T) {
	if got := CodeOf(errors.New("光秃秃的失败")); got != CodeInternal {
		t.Fatalf("代码是 %s，应当落回 %s", got, CodeInternal)
	}
	if got := CodeOf(nil); got != Code("") {
		t.Fatalf("没有失败时代码是 %q，应当是空", got)
	}
}

func TestMarkCarriesTheKindWithoutBuildingAFault(t *testing.T) {
	err := Mark(CodeIO, "镜像 %s 还没预热", "华东镜像")
	var f *Fault
	if errors.As(err, &f) {
		t.Fatalf("Mark 不应当造出 Fault，却拿到了 %v", f)
	}
	if !strings.HasPrefix(err.Error(), "镜像 华东镜像 还没预热: ") {
		t.Fatalf("印出来是 %q，前半截不对", err.Error())
	}
	if got := CodeOf(err); got != CodeIO {
		t.Fatalf("代码是 %s，应当是 %s", got, CodeIO)
	}
	if got := Depth(err); got != 2 {
		t.Fatalf("链长 %d，应当是 2", got)
	}
}

func TestOnlyAReadOrWriteFailureIsWorthTryingAgain(t *testing.T) {
	for _, code := range Codes() {
		want := code == CodeIO
		if got := Transient(New(code, "出事了")); got != want {
			t.Fatalf("%s 是否值得重试为 %v，应当是 %v", code, got, want)
		}
		if got := Transient(Mark(code, "出事了")); got != want {
			t.Fatalf("以 %s 标记的失败是否值得重试为 %v，应当是 %v", code, got, want)
		}
	}
	if Transient(nil) {
		t.Fatalf("没有失败时不应当值得重试")
	}
	if !Transient(fmt.Errorf("外面一层：%w", Mark(CodeIO, "读不到"))) {
		t.Fatalf("包了一层的读写失败仍然值得重试")
	}
}

func TestTallyCountsByCode(t *testing.T) {
	tally := NewTally()
	tally.Add(nil)
	if tally.Total() != 0 || tally.Kinds() != 0 {
		t.Fatalf("空账上有 %d 处 %d 种", tally.Total(), tally.Kinds())
	}
	tally.Add(New(CodeIO, "甲"))
	tally.Add(Mark(CodeIO, "乙"))
	tally.Add(New(CodeIO, "丙"))
	tally.Add(New(CodePolicy, "丁"))
	tally.Add(New(CodeUsage, "戊"))
	if got := tally.Total(); got != 5 {
		t.Fatalf("共 %d 处，应当 5 处", got)
	}
	if got := tally.Kinds(); got != 3 {
		t.Fatalf("共 %d 种，应当 3 种", got)
	}
	if got := tally.Count(CodeIO); got != 3 {
		t.Fatalf("%s 有 %d 处，应当 3 处", CodeIO, got)
	}
	if got := tally.Count(CodeParse); got != 0 {
		t.Fatalf("%s 有 %d 处，应当 0 处", CodeParse, got)
	}
	want := []string{"IO 3", "POLICY 1", "USAGE 1"}
	got := tally.Lines()
	if len(got) != len(want) {
		t.Fatalf("账面 %d 行，应当 %d 行：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("账面第 %d 行是 %q，应当是 %q", i+1, got[i], want[i])
		}
	}
}
