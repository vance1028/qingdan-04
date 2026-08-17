package fanout

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

// 这里的安排是：一件活起一个 goroutine，等它们全部结束，再去读它们留下的东西。
// 这个次序之所以走得通，只因为它们汇报用的那条通道事先就有装下每一份的余地——往
// 有余地的通道里送不等任何人，所以每个 goroutine 都能结束，那个「等」也就能回来。
// 通道没有余地，同一个安排立刻死住：第一次送在等人来读，来读的人在「等」的另一边
// 等着送的人，从此谁也不动了。

func TestFanoutCollectsEveryPiece(t *testing.T) {
	// 第 4 阶段是四条规则一起跑，所以 4 是这条流水线真正用到的那个数；
	// 前后各走一遍，说明它跟件数无关。
	for _, n := range []int{1, 2, 3, 4, 5, 8, 13} {
		pieces := took(t, fmt.Sprintf("%d 件活", n), func() []Piece { return Run(jobs(n)) })
		if len(pieces) != n {
			t.Fatalf("%d 件活拿回 %d 份，应当 %d 份：%v", n, len(pieces), n, Names(pieces))
		}
		seen := map[string]bool{}
		for _, one := range pieces {
			if seen[one.Name] {
				t.Fatalf("%d 件活里 %q 拿回了两份", n, one.Name)
			}
			seen[one.Name] = true
			if !one.Ok() {
				t.Fatalf("%d 件活里 %q 带着失败：%v", n, one.Name, one.Err)
			}
			if one.Note != "做完了 "+one.Name {
				t.Fatalf("%d 件活里 %q 说的是 %q", n, one.Name, one.Note)
			}
		}
		if got := Failed(pieces); got != 0 {
			t.Fatalf("%d 件活里失败 %d 份，应当 0 份", n, got)
		}
	}
}

func TestFanoutReturnsWithoutAnybodyReadingFirst(t *testing.T) {
	// 每件活都要送出一份，而收的人一直等到所有活都结束之后才开始读。
	// 送出去这件事本身不能等人。
	for n := 1; n <= 12; n++ {
		var sent int64
		all := make([]Job, 0, n)
		for i := 0; i < n; i++ {
			name := fmt.Sprintf("第%02d件", i+1)
			all = append(all, Job{Name: name, Work: func() (string, error) {
				atomic.AddInt64(&sent, 1)
				return name, nil
			}})
		}
		pieces := took(t, fmt.Sprintf("%d 件活各送一份", n), func() []Piece { return Run(all) })
		if len(pieces) != n {
			t.Fatalf("%d 件活拿回 %d 份", n, len(pieces))
		}
		if got := atomic.LoadInt64(&sent); got != int64(n) {
			t.Fatalf("%d 件活只做了 %d 件", n, got)
		}
	}
}

func TestFanoutRunsEveryJobExactlyOnce(t *testing.T) {
	const n = 6
	var counts [n]int64
	all := make([]Job, 0, n)
	for i := 0; i < n; i++ {
		at := i
		all = append(all, Job{Name: fmt.Sprintf("第%02d件", i+1), Work: func() (string, error) {
			atomic.AddInt64(&counts[at], 1)
			return "做完了", nil
		}})
	}
	pieces := took(t, "六件活各做一次", func() []Piece { return Run(all) })
	if len(pieces) != n {
		t.Fatalf("拿回 %d 份，应当 %d 份", len(pieces), n)
	}
	for i := range counts {
		if got := atomic.LoadInt64(&counts[i]); got != 1 {
			t.Fatalf("第 %d 件做了 %d 次，应当正好 1 次", i+1, got)
		}
	}
}

func TestFanoutIsSortedByNameWhateverTheFinishOrder(t *testing.T) {
	// 让名字最靠后的先完事、最靠前的最后完事，拿回来的次序仍然要按名字。
	all := []Job{
		{Name: "license", Work: func() (string, error) {
			time.Sleep(30 * time.Millisecond)
			return "甲", nil
		}},
		{Name: "severity", Work: func() (string, error) {
			time.Sleep(20 * time.Millisecond)
			return "乙", nil
		}},
		{Name: "stale", Work: func() (string, error) {
			time.Sleep(10 * time.Millisecond)
			return "丙", nil
		}},
		{Name: "supplier", Work: func() (string, error) { return "丁", nil }},
	}
	pieces := took(t, "先完的排在后面", func() []Piece { return Run(all) })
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
	if notes := Notes(pieces); len(notes) != 4 || notes[0] != "甲" || notes[3] != "丁" {
		t.Fatalf("每份说的话没有跟着自己的名字：%v", notes)
	}
}

func TestFanoutKeepsEachFailureWithItsOwnJob(t *testing.T) {
	const n = 8
	all := make([]Job, 0, n)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("第%02d件", i+1)
		bad := i%2 == 1
		all = append(all, Job{Name: name, Work: func() (string, error) {
			if bad {
				return "", fmt.Errorf("%s 没干成", name)
			}
			return "做完了 " + name, nil
		}})
	}
	pieces := took(t, "一半成一半败", func() []Piece { return Run(all) })
	if len(pieces) != n {
		t.Fatalf("拿回 %d 份，应当 %d 份", len(pieces), n)
	}
	if got := Failed(pieces); got != n/2 {
		t.Fatalf("失败 %d 份，应当 %d 份", got, n/2)
	}
	for i, one := range pieces {
		bad := i%2 == 1
		if bad {
			if one.Ok() {
				t.Fatalf("%q 本该带着失败", one.Name)
			}
			if got, want := one.Err.Error(), one.Name+" 没干成"; got != want {
				t.Fatalf("%q 的失败是 %q，应当是 %q", one.Name, got, want)
			}
			continue
		}
		if !one.Ok() {
			t.Fatalf("%q 不该带着失败：%v", one.Name, one.Err)
		}
		if one.Note != "做完了 "+one.Name {
			t.Fatalf("%q 说的是 %q", one.Name, one.Note)
		}
	}
}

func TestFanoutOnASingleJobStillNeedsNoReader(t *testing.T) {
	// 一件活是最小的情形，也是最能说明问题的：没有第二个 goroutine 能替它把
	// 那一份读走。
	pieces := took(t, "一件活", func() []Piece {
		return Run([]Job{{Name: "只此一件", Work: func() (string, error) { return "做完了", nil }}})
	})
	if len(pieces) != 1 {
		t.Fatalf("拿回 %d 份，应当 1 份", len(pieces))
	}
	if pieces[0].Name != "只此一件" || pieces[0].Note != "做完了" {
		t.Fatalf("拿回的是 %q %q", pieces[0].Name, pieces[0].Note)
	}
}
