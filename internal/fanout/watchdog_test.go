package fanout

import (
	"fmt"
	"testing"
	"time"
)

// patience is how long a piece of work gets before the test calls it stuck.
const patience = 2 * time.Second

// stuck remembers that something already failed to come back, so the rest of the
// package's tests fail at once instead of each waiting out the whole patience. Tests
// in one package run one after another, so a plain variable is enough.
var stuck bool

// took runs work on another goroutine and waits for it here, so that an assertion is
// only ever made from the test's own goroutine. A crash on the other goroutine is
// carried back rather than taking the whole test binary down with it.
func took[T any](t *testing.T, what string, work func() T) T {
	t.Helper()
	var zero T
	if stuck {
		t.Fatalf("%s：前面已经有一处没回来，这里不再等", what)
		return zero
	}
	done := make(chan T, 1)
	died := make(chan string, 1)
	go func() {
		defer func() {
			if it := recover(); it != nil {
				died <- fmt.Sprintf("%v", it)
			}
		}()
		done <- work()
	}()
	select {
	case got := <-done:
		return got
	case it := <-died:
		t.Fatalf("%s：中途崩了：%s", what, it)
		return zero
	case <-time.After(patience):
		stuck = true
		t.Fatalf("%s：等了 %s 还没回来", what, patience)
		return zero
	}
}
