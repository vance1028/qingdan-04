package fanout

import (
	"errors"
	"fmt"
	"testing"
)

// jobs builds n jobs that each report their own name and never fail.
func jobs(n int) []Job {
	out := make([]Job, 0, n)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("第%02d件", i+1)
		out = append(out, Job{Name: name, Work: func() (string, error) {
			return "做完了 " + name, nil
		}})
	}
	return out
}

func TestRunOnNoJobsHandsBackNothing(t *testing.T) {
	if got := Run(nil); got != nil {
		t.Fatalf("没有活时拿回 %v，应当是 nil", got)
	}
	if got := Run([]Job{}); got != nil {
		t.Fatalf("没有活时拿回 %v，应当是 nil", got)
	}
}

func TestRunHandsBackOnePiecePerJob(t *testing.T) {
	pieces := took(t, "四件活", func() []Piece { return Run(jobs(4)) })
	if len(pieces) != 4 {
		t.Fatalf("拿回 %d 份，应当 4 份：%v", len(pieces), Names(pieces))
	}
	for i, one := range pieces {
		if !one.Ok() {
			t.Fatalf("第 %d 份带着失败：%v", i+1, one.Err)
		}
		if one.Note != "做完了 "+one.Name {
			t.Fatalf("第 %d 份说的是 %q", i+1, one.Note)
		}
	}
}

func TestRunSortsThePiecesByName(t *testing.T) {
	all := []Job{
		{Name: "supplier", Work: func() (string, error) { return "丁", nil }},
		{Name: "license", Work: func() (string, error) { return "甲", nil }},
		{Name: "stale", Work: func() (string, error) { return "丙", nil }},
		{Name: "severity", Work: func() (string, error) { return "乙", nil }},
	}
	pieces := took(t, "四条规则", func() []Piece { return Run(all) })
	want := []string{"license", "severity", "stale", "supplier"}
	got := Names(pieces)
	if len(got) != len(want) {
		t.Fatalf("拿回 %d 份，应当 %d 份：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 份是 %q，应当是 %q（整列 %v）", i+1, got[i], want[i], got)
		}
	}
}

func TestPieceOkSaysWhetherItCameBackClean(t *testing.T) {
	if !(Piece{Name: "甲"}).Ok() {
		t.Fatalf("没有失败的一份应当算作干净")
	}
	if (Piece{Name: "甲", Err: errors.New("出事了")}).Ok() {
		t.Fatalf("带着失败的一份不应当算作干净")
	}
}

func TestFirstIsTheFirstFailureInSortedOrder(t *testing.T) {
	boom := errors.New("乙没干成")
	bang := errors.New("丙也没干成")
	pieces := []Piece{
		{Name: "甲"},
		{Name: "乙", Err: boom},
		{Name: "丙", Err: bang},
	}
	if got := First(pieces); !errors.Is(got, boom) {
		t.Fatalf("第一处失败是 %v，应当是 %v", got, boom)
	}
	if got := First([]Piece{{Name: "甲"}}); got != nil {
		t.Fatalf("都干净时拿回 %v，应当是 nil", got)
	}
	if got := First(nil); got != nil {
		t.Fatalf("一份也没有时拿回 %v，应当是 nil", got)
	}
}

func TestFailedCountsThePiecesThatFailed(t *testing.T) {
	pieces := []Piece{
		{Name: "甲"},
		{Name: "乙", Err: errors.New("出事了")},
		{Name: "丙", Err: errors.New("也出事了")},
		{Name: "丁"},
	}
	if got := Failed(pieces); got != 2 {
		t.Fatalf("失败 %d 份，应当 2 份", got)
	}
	if got := Failed(nil); got != 0 {
		t.Fatalf("一份也没有时失败 %d 份，应当 0 份", got)
	}
}

func TestNotesOnlyListsTheCleanPiecesThatSaidSomething(t *testing.T) {
	pieces := []Piece{
		{Name: "甲", Note: "甲说的话"},
		{Name: "乙", Note: "乙说的话", Err: errors.New("出事了")},
		{Name: "丙"},
		{Name: "丁", Note: "丁说的话"},
	}
	want := []string{"甲说的话", "丁说的话"}
	got := Notes(pieces)
	if len(got) != len(want) {
		t.Fatalf("拿回 %d 句，应当 %d 句：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 句是 %q，应当是 %q", i+1, got[i], want[i])
		}
	}
}

func TestRunKeepsAFailingJobsFailure(t *testing.T) {
	boom := errors.New("规则没跑成")
	all := []Job{
		{Name: "甲", Work: func() (string, error) { return "甲说的话", nil }},
		{Name: "乙", Work: func() (string, error) { return "", boom }},
	}
	pieces := took(t, "一件成一件败", func() []Piece { return Run(all) })
	if len(pieces) != 2 {
		t.Fatalf("拿回 %d 份，应当 2 份", len(pieces))
	}
	if got := Failed(pieces); got != 1 {
		t.Fatalf("失败 %d 份，应当 1 份", got)
	}
	if !errors.Is(First(pieces), boom) {
		t.Fatalf("第一处失败是 %v，应当是 %v", First(pieces), boom)
	}
	if got := Notes(pieces); len(got) != 1 || got[0] != "甲说的话" {
		t.Fatalf("干净的那份说的是 %v", got)
	}
}
