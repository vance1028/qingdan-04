package watch

import (
	"fmt"
	"testing"

	"qingdan/internal/errs"
)

// 开工要么成功并交出一张作业单，要么因为预算用尽而失败——这是两种结果，所以失败
// 必须先处理掉，才谈得上拿作业单做什么。作业单是「开工成功了」的凭据；在这件事
// 还没定下来之前就安排把它收工，安排的不是一次无害的空操作，而是去读一张从来没
// 交出来过的作业单。

// caught runs work and hands back the panic it died of, or nil.
func caught(work func()) (err error) {
	defer func() {
		if it := recover(); it != nil {
			err = fmt.Errorf("%v", it)
		}
	}()
	work()
	return nil
}

// spend fills a board's budget so that the next beginning must fail.
func spend(t *testing.T, b *Board) {
	t.Helper()
	for i := 0; i < b.Budget(); i++ {
		if err := b.Run(fmt.Sprintf("填满#%d", i+1), func() error { return nil }); err != nil {
			t.Fatalf("填满预算时第 %d 件出错：%v", i+1, err)
		}
	}
	if got := b.Left(); got != 0 {
		t.Fatalf("填满之后余额是 %d，应当是 0", got)
	}
}

func TestBudgetRefusalIsHandedBackNotActedOn(t *testing.T) {
	b := New(3)
	spend(t, b)

	var err error
	worked := false
	if died := caught(func() {
		err = b.Run("装不下的这件", func() error {
			worked = true
			return nil
		})
	}); died != nil {
		t.Fatalf("预算用尽时开工失败，却去动了那张没交出来的作业单：%v", died)
	}
	if err == nil {
		t.Fatalf("预算用尽时竟然开得了工")
	}
	if got := errs.CodeOf(err); got != errs.CodeBudget {
		t.Fatalf("失败代码是 %s，应当是 %s：%v", got, errs.CodeBudget, err)
	}
	if worked {
		t.Fatalf("开不了工，活不应当做")
	}
}

func TestBudgetRefusalLeavesTheBoardBalanced(t *testing.T) {
	b := New(3)
	spend(t, b)
	begun, closed := b.Begun(), b.Closed()

	for i := 0; i < 4; i++ {
		if died := caught(func() { _ = b.Run("装不下的这件", func() error { return nil }) }); died != nil {
			t.Fatalf("第 %d 次开工失败时去动了那张没交出来的作业单：%v", i+1, died)
		}
	}
	if b.Begun() != begun {
		t.Fatalf("开工 %d 件，应当仍是 %d 件", b.Begun(), begun)
	}
	if b.Closed() != closed {
		t.Fatalf("收工 %d 件，应当仍是 %d 件", b.Closed(), closed)
	}
	if b.InFlight() != 0 {
		t.Fatalf("在办 %d 件，应当是 0 件", b.InFlight())
	}
	if !b.Balanced() {
		t.Fatalf("开工失败不应当把账做歪")
	}
	if got := b.Open(); len(got) != 0 {
		t.Fatalf("未收工的有 %v，应当一件也没有", got)
	}
}

func TestBudgetAllowsExactlyItsCount(t *testing.T) {
	for budget := 1; budget <= 6; budget++ {
		b := New(budget)
		for i := 0; i < budget; i++ {
			if err := b.Run(fmt.Sprintf("第%d件", i+1), func() error { return nil }); err != nil {
				t.Fatalf("预算 %d，第 %d 件却开不了工：%v", budget, i+1, err)
			}
		}
		var err error
		if died := caught(func() {
			err = b.Run("多出来的这件", func() error { return nil })
		}); died != nil {
			t.Fatalf("预算 %d：第 %d 件开工失败时去动了那张没交出来的作业单：%v",
				budget, budget+1, died)
		}
		if err == nil {
			t.Fatalf("预算 %d，第 %d 件竟然也开得了工", budget, budget+1)
		}
		if got := errs.CodeOf(err); got != errs.CodeBudget {
			t.Fatalf("预算 %d：失败代码是 %s，应当是 %s", budget, got, errs.CodeBudget)
		}
		if got := b.Begun(); got != budget {
			t.Fatalf("预算 %d：开工 %d 件，应当正好 %d 件", budget, got, budget)
		}
		if !b.Balanced() {
			t.Fatalf("预算 %d：应当收支平衡", budget)
		}
	}
}

func TestBudgetRefusalOfADuplicateNameIsAlsoJustHandedBack(t *testing.T) {
	b := New(8)
	var inner error
	if died := caught(func() {
		if err := b.Run("甲", func() error {
			// 甲 还在办，所以里面这次同名开工必定失败。
			inner = b.Run("甲", func() error { return nil })
			return nil
		}); err != nil {
			t.Fatalf("外面这件出错：%v", err)
		}
	}); died != nil {
		t.Fatalf("同名开工失败时去动了那张没交出来的作业单：%v", died)
	}
	if inner == nil {
		t.Fatalf("同名作业竟然重复开了工")
	}
	if got := errs.CodeOf(inner); got != errs.CodeBudget {
		t.Fatalf("失败代码是 %s，应当是 %s：%v", got, errs.CodeBudget, inner)
	}
	if !b.Balanced() {
		t.Fatalf("应当收支平衡：开工 %d 收工 %d", b.Begun(), b.Closed())
	}
	if got := b.Closed(); got != 1 {
		t.Fatalf("收工 %d 件，应当是 1 件", got)
	}
}

func TestBudgetRefusalDoesNotBlameTheEmptyName(t *testing.T) {
	b := New(4)
	var err error
	if died := caught(func() {
		err = b.Run("", func() error { return nil })
	}); died != nil {
		t.Fatalf("作业名为空时开工失败，却去动了那张没交出来的作业单：%v", died)
	}
	if err == nil {
		t.Fatalf("空作业名竟然开得了工")
	}
	if got := errs.CodeOf(err); got != errs.CodeUsage {
		t.Fatalf("失败代码是 %s，应当是 %s：%v", got, errs.CodeUsage, err)
	}
	if !b.Balanced() || b.Begun() != 0 {
		t.Fatalf("开工 %d 件 收工 %d 件，应当都是 0 件", b.Begun(), b.Closed())
	}
}

// 这一条是对照：开工成功的路上，作业单当然要被收掉，而且只收一次。它在两边都过。
func TestBudgetSpentWithinItsLimitClosesEveryPiece(t *testing.T) {
	b := New(5)
	for i := 0; i < 5; i++ {
		if err := b.Run(fmt.Sprintf("第%d件", i+1), func() error { return nil }); err != nil {
			t.Fatalf("第 %d 件出错：%v", i+1, err)
		}
	}
	if b.Begun() != 5 || b.Closed() != 5 || b.InFlight() != 0 {
		t.Fatalf("开工 %d 收工 %d 在办 %d，应当是 5 / 5 / 0", b.Begun(), b.Closed(), b.InFlight())
	}
	if !b.Balanced() {
		t.Fatalf("应当收支平衡")
	}
}
