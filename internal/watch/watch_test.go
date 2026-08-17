package watch

import (
	"errors"
	"testing"

	"qingdan/internal/errs"
)

func TestNewFallsBackToTheDefaultBudget(t *testing.T) {
	for _, budget := range []int{0, -1, -64} {
		if got := New(budget).Budget(); got != DefaultBudget {
			t.Fatalf("预算 %d 建出来的板子预算是 %d，应当落回 %d", budget, got, DefaultBudget)
		}
	}
	if got := New(3).Budget(); got != 3 {
		t.Fatalf("预算是 %d，应当是 3", got)
	}
}

func TestAnEmptyBoardIsBalancedAndSpendsNothing(t *testing.T) {
	b := New(4)
	if !b.Balanced() {
		t.Fatalf("空板子应当收支平衡")
	}
	if b.Begun() != 0 || b.Closed() != 0 || b.InFlight() != 0 {
		t.Fatalf("空板子上却有 开工 %d 收工 %d 在办 %d", b.Begun(), b.Closed(), b.InFlight())
	}
	if got := b.Left(); got != 4 {
		t.Fatalf("余额 %d，应当是 4", got)
	}
	if got := b.Ticks(); got != 0 {
		t.Fatalf("拍数 %d，应当是 0", got)
	}
	if name, most := b.Longest(); name != "" || most != 0 {
		t.Fatalf("空板子上最久的是 %q %d 拍", name, most)
	}
}

func TestBeginAndDoneMoveTheCounts(t *testing.T) {
	b := New(4)
	span, err := b.Begin("甲")
	if err != nil {
		t.Fatalf("开工出错：%v", err)
	}
	if got := span.Name(); got != "甲" {
		t.Fatalf("作业名是 %q，应当是 %q", got, "甲")
	}
	if b.Begun() != 1 || b.InFlight() != 1 || b.Closed() != 0 {
		t.Fatalf("开工后 开工 %d 在办 %d 收工 %d", b.Begun(), b.InFlight(), b.Closed())
	}
	if b.Balanced() {
		t.Fatalf("还有在办的时候不应当收支平衡")
	}
	if got := b.Open(); len(got) != 1 || got[0] != "甲" {
		t.Fatalf("在办的是 %v，应当只有 甲", got)
	}
	span.Done()
	if b.Begun() != 1 || b.InFlight() != 0 || b.Closed() != 1 {
		t.Fatalf("收工后 开工 %d 在办 %d 收工 %d", b.Begun(), b.InFlight(), b.Closed())
	}
	if !b.Balanced() {
		t.Fatalf("都收工了应当收支平衡")
	}
	if got := b.Took("甲"); got != 1 {
		t.Fatalf("甲 花了 %d 拍，应当是 1 拍", got)
	}
	if got := b.Left(); got != 3 {
		t.Fatalf("余额 %d，应当是 3", got)
	}
}

func TestClosingTwiceChangesNothing(t *testing.T) {
	b := New(4)
	span, err := b.Begin("甲")
	if err != nil {
		t.Fatalf("开工出错：%v", err)
	}
	span.Done()
	span.Done()
	span.Done()
	if b.Closed() != 1 {
		t.Fatalf("收工 %d 件，应当只有 1 件", b.Closed())
	}
	if !b.Balanced() {
		t.Fatalf("应当收支平衡")
	}
}

func TestBeginRefusesAnEmptyName(t *testing.T) {
	b := New(4)
	span, err := b.Begin("")
	if err == nil {
		t.Fatalf("空作业名竟然开得了工")
	}
	if span != nil {
		t.Fatalf("开工失败时不应当交出作业单：%v", span)
	}
	if got := errs.CodeOf(err); got != errs.CodeUsage {
		t.Fatalf("失败代码是 %s，应当是 %s", got, errs.CodeUsage)
	}
	if b.Begun() != 0 {
		t.Fatalf("开工失败却记了 %d 件", b.Begun())
	}
}

func TestBeginRefusesTheSameNameTwiceAtOnce(t *testing.T) {
	b := New(4)
	if _, err := b.Begin("甲"); err != nil {
		t.Fatalf("第一次开工出错：%v", err)
	}
	span, err := b.Begin("甲")
	if err == nil {
		t.Fatalf("同名作业竟然重复开了工")
	}
	if span != nil {
		t.Fatalf("开工失败时不应当交出作业单")
	}
	if got := errs.CodeOf(err); got != errs.CodeBudget {
		t.Fatalf("失败代码是 %s，应当是 %s", got, errs.CodeBudget)
	}
	if b.Begun() != 1 {
		t.Fatalf("开工 %d 件，应当只有 1 件", b.Begun())
	}
}

func TestOrderIsTheOrderWorkBegan(t *testing.T) {
	b := New(8)
	for _, name := range []string{"丙", "甲", "乙"} {
		span, err := b.Begin(name)
		if err != nil {
			t.Fatalf("%s 开工出错：%v", name, err)
		}
		span.Done()
	}
	want := []string{"丙", "甲", "乙"}
	got := b.Order()
	if len(got) != len(want) {
		t.Fatalf("开工次序 %d 件，应当 %d 件：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 件是 %q，应当是 %q", i+1, got[i], want[i])
		}
	}
	got[0] = "改过了"
	if b.Order()[0] != "丙" {
		t.Fatalf("改动拿到的切片影响了板子")
	}
}

func TestLongestIsTheWorkThatTookTheMostTicks(t *testing.T) {
	b := New(8)
	short, err := b.Begin("短")
	if err != nil {
		t.Fatalf("开工出错：%v", err)
	}
	short.Done()
	long, err := b.Begin("长")
	if err != nil {
		t.Fatalf("开工出错：%v", err)
	}
	inner, err := b.Begin("里面")
	if err != nil {
		t.Fatalf("开工出错：%v", err)
	}
	inner.Done()
	long.Done()
	name, most := b.Longest()
	if name != "长" {
		t.Fatalf("最久的是 %q，应当是 长", name)
	}
	if most < b.Took("短") {
		t.Fatalf("最久 %d 拍，短 花了 %d 拍", most, b.Took("短"))
	}
	if got := b.Took("没这件"); got != 0 {
		t.Fatalf("没开过工的作业花了 %d 拍，应当是 0", got)
	}
}

func TestRunDoesTheWorkAndClosesTheSpan(t *testing.T) {
	b := New(4)
	done := false
	if err := b.Run("甲", func() error {
		if b.InFlight() != 1 {
			t.Fatalf("做活的时候在办 %d 件，应当是 1 件", b.InFlight())
		}
		done = true
		return nil
	}); err != nil {
		t.Fatalf("跑出错：%v", err)
	}
	if !done {
		t.Fatalf("活没有做")
	}
	if !b.Balanced() {
		t.Fatalf("跑完应当收支平衡")
	}
}

func TestRunHandsBackWhatTheWorkFailedWith(t *testing.T) {
	b := New(4)
	boom := errors.New("活没干成")
	err := b.Run("甲", func() error { return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("拿回来的失败是 %v，应当是 %v", err, boom)
	}
	if !b.Balanced() {
		t.Fatalf("活失败了板子仍应当收支平衡")
	}
	if b.Closed() != 1 {
		t.Fatalf("收工 %d 件，应当是 1 件", b.Closed())
	}
}

func TestLinesReadOutTheBoard(t *testing.T) {
	b := New(4)
	if err := b.Run("甲", func() error { return nil }); err != nil {
		t.Fatalf("跑出错：%v", err)
	}
	if _, err := b.Begin("乙"); err != nil {
		t.Fatalf("开工出错：%v", err)
	}
	lines := b.Lines()
	want := []string{
		"开工 2 件 收工 1 件 在办 1 件",
		"预算 4 件 余额 2 件 收支平衡 否",
		"最久 甲，1 拍",
		"未收工 乙",
	}
	if len(lines) != len(want) {
		t.Fatalf("板面 %d 行，应当 %d 行：%v", len(lines), len(want), lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("板面第 %d 行是 %q，应当是 %q", i+1, lines[i], want[i])
		}
	}
}

func TestLinesSayNoneWhereNothingHasClosed(t *testing.T) {
	lines := New(4).Lines()
	if len(lines) != 3 {
		t.Fatalf("板面 %d 行，应当 3 行：%v", len(lines), lines)
	}
	if lines[2] != "最久 无" {
		t.Fatalf("第 3 行是 %q，应当是 %q", lines[2], "最久 无")
	}
}

func TestNilSpanHasNoName(t *testing.T) {
	var span *Span
	if got := span.Name(); got != "" {
		t.Fatalf("空作业单的名字是 %q，应当是空", got)
	}
}
