// Package watch is the work board a run is watched on.
//
// A run is given a budget: how many pieces of work it may begin at all. Beginning a
// piece of work therefore either hands back a span to close later, or it fails
// because the budget is spent - and those are two different outcomes, so the failure
// has to be dealt with before anything is done with the span. A span is only a span
// once the beginning succeeded; arranging for it to be closed before that has been
// established arranges to close nothing, which is not a tidy no-op but a read of a
// span that was never handed out.
//
// Time here is counted in ticks rather than read off a clock, so a board's numbers
// are the same on every run and on every machine.
package watch

import (
	"fmt"
	"sort"

	"qingdan/internal/errs"
)

// DefaultBudget is how many pieces of work a run may begin when the caller does not
// say.
const DefaultBudget = 64

// Board watches the work of one run.
type Board struct {
	budget  int
	begun   int
	closed  int
	tick    int
	open    map[string]int
	order   []string
	spent   map[string]int
	longest string
	most    int
}

// New builds a board with a budget.
func New(budget int) *Board {
	if budget <= 0 {
		budget = DefaultBudget
	}
	return &Board{
		budget: budget,
		open:   map[string]int{},
		spent:  map[string]int{},
	}
}

// Span is one piece of work that has begun and not yet been closed.
type Span struct {
	board *Board
	name  string
	at    int
}

// Name is what the piece of work is called.
func (s *Span) Name() string {
	if s == nil {
		return ""
	}
	return s.name
}

// Done closes the piece of work.
//
// A span is what Begin hands back when beginning succeeded, so closing one is a read
// of the board it came from.
func (s *Span) Done() {
	s.board.close(s.name, s.at)
}

// Begin begins one piece of work.
//
// It fails when the run's budget is spent, and it fails when a piece of work by that
// name is already in flight.
func (b *Board) Begin(name string) (*Span, error) {
	if name == "" {
		return nil, errs.New(errs.CodeUsage, "作业名为空")
	}
	if _, busy := b.open[name]; busy {
		return nil, errs.New(errs.CodeBudget, "作业 %q 已经在办，不能重复开工", name)
	}
	if b.begun >= b.budget {
		return nil, errs.New(errs.CodeBudget,
			"本次运行的作业预算 %d 已经用尽，装不下 %q", b.budget, name)
	}
	b.tick++
	b.begun++
	b.open[name] = b.tick
	b.order = append(b.order, name)
	return &Span{board: b, name: name, at: b.tick}, nil
}

// close records that a piece of work finished.
func (b *Board) close(name string, at int) {
	if _, busy := b.open[name]; !busy {
		return
	}
	b.tick++
	delete(b.open, name)
	b.closed++
	took := b.tick - at
	b.spent[name] = took
	if took > b.most {
		b.most = took
		b.longest = name
	}
}

// Run runs one piece of work with the board watching.
//
// Beginning either succeeds and hands back a span, or fails; the failure is dealt
// with first, and only a span that was actually handed out is arranged to be closed.
func (b *Board) Run(name string, work func() error) error {
	span, err := b.Begin(name)
	if err != nil {
		return err
	}
	defer span.Done()
	return work()
}

// Budget is how many pieces of work the run may begin.
func (b *Board) Budget() int {
	return b.budget
}

// Begun is how many pieces of work have begun.
func (b *Board) Begun() int {
	return b.begun
}

// Closed is how many pieces of work have been closed.
func (b *Board) Closed() int {
	return b.closed
}

// InFlight is how many pieces of work have begun and not been closed.
func (b *Board) InFlight() int {
	return len(b.open)
}

// Left is how much of the budget is unspent.
func (b *Board) Left() int {
	if b.begun >= b.budget {
		return 0
	}
	return b.budget - b.begun
}

// Balanced reports whether every piece of work that began has been closed.
func (b *Board) Balanced() bool {
	return b.begun == b.closed && len(b.open) == 0
}

// Open lists the pieces of work still in flight, in alphabetical order.
func (b *Board) Open() []string {
	out := make([]string, 0, len(b.open))
	for name := range b.open {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Order lists the pieces of work in the order they began.
func (b *Board) Order() []string {
	out := make([]string, len(b.order))
	copy(out, b.order)
	return out
}

// Took is how many ticks a piece of work took, 0 when it never closed.
func (b *Board) Took(name string) int {
	return b.spent[name]
}

// Longest is the piece of work that took the most ticks, and how many.
func (b *Board) Longest() (string, int) {
	return b.longest, b.most
}

// Ticks is how many ticks the board has counted.
func (b *Board) Ticks() int {
	return b.tick
}

// Lines writes the board the way the report prints it.
func (b *Board) Lines() []string {
	out := make([]string, 0, 6)
	out = append(out, fmt.Sprintf("开工 %d 件 收工 %d 件 在办 %d 件",
		b.begun, b.closed, len(b.open)))
	out = append(out, fmt.Sprintf("预算 %d 件 余额 %d 件 收支平衡 %s",
		b.budget, b.Left(), yesNo(b.Balanced())))
	if b.longest == "" {
		out = append(out, "最久 无")
	} else {
		out = append(out, fmt.Sprintf("最久 %s，%d 拍", b.longest, b.most))
	}
	if len(b.open) > 0 {
		for _, name := range b.Open() {
			out = append(out, "未收工 "+name)
		}
	}
	return out
}

// yesNo writes a boolean the way the boards write it.
func yesNo(v bool) string {
	if v {
		return "是"
	}
	return "否"
}
