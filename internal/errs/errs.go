// Package errs is the one kind of failure this pipeline reports.
//
// Every failure carries a code; the code decides the status the runner leaves with,
// and it also decides whether a step may be tried again. Both of those are answered
// by asking the standard matching whether a failure counts as a given kind, so the
// value that stands for a kind has to be **one** value for the whole run of the
// program: a kind is represented by a package level error created once, and the
// accessor hands back that very value. Build a fresh value each time it is asked for
// and nothing can ever be matched against it - two errors created from the same text
// are two different errors - so every question about a failure's kind comes back no.
package errs

import (
	"errors"
	"fmt"
	"sort"
)

// Code says what kind of failure this is.
type Code string

// The codes the pipeline knows.
const (
	// CodeUsage is a command line the pipeline cannot make sense of.
	CodeUsage Code = "USAGE"
	// CodeNotFound is something the caller named that is not there.
	CodeNotFound Code = "NOT_FOUND"
	// CodeParse is a bill of materials the pipeline cannot read.
	CodeParse Code = "PARSE"
	// CodePolicy is a bill that does not satisfy the policy in force.
	CodePolicy Code = "POLICY"
	// CodeIO is a file the pipeline could not read or write. A failure of this kind
	// is the only kind worth trying again.
	CodeIO Code = "IO"
	// CodeBudget is a run that has spent the work its budget allowed.
	CodeBudget Code = "BUDGET"
	// CodeInternal is a failure with no better code.
	CodeInternal Code = "INTERNAL"
)

// codes is every code, in the order the pipeline lists them.
var codes = []Code{CodeUsage, CodeNotFound, CodeParse, CodePolicy, CodeIO, CodeBudget, CodeInternal}

// Codes hands back every code the pipeline knows.
func Codes() []Code {
	out := make([]Code, len(codes))
	copy(out, codes)
	return out
}

// Known reports whether the code is one the pipeline knows.
func Known(code Code) bool {
	for _, one := range codes {
		if one == code {
			return true
		}
	}
	return false
}

// exits maps a code to the status the runner leaves with.
var exits = map[Code]int{
	CodeUsage:    2,
	CodeNotFound: 3,
	CodeParse:    4,
	CodePolicy:   5,
	CodeIO:       6,
	CodeBudget:   7,
	CodeInternal: 1,
}

// The value that stands for each kind. These are created once, when the program
// starts, because a kind has to be one value for anything to be matched against it.
var (
	ErrUsage    = errors.New("命令行无法解析")
	ErrNotFound = errors.New("找不到指定的对象")
	ErrParse    = errors.New("物料清单无法解析")
	ErrPolicy   = errors.New("不满足当前生效的策略")
	ErrIO       = errors.New("文件读写失败")
	ErrBudget   = errors.New("本次运行的作业预算已经用尽")
	ErrInternal = errors.New("流水线内部出错")
)

// sentinels ties each code to the one value that stands for it.
var sentinels = map[Code]error{
	CodeUsage:    ErrUsage,
	CodeNotFound: ErrNotFound,
	CodeParse:    ErrParse,
	CodePolicy:   ErrPolicy,
	CodeIO:       ErrIO,
	CodeBudget:   ErrBudget,
	CodeInternal: ErrInternal,
}

// Sentinel hands back the value that stands for a kind.
//
// The value comes out of the table built when the program started, so every caller
// asking about the same kind is handed the same value and the standard matching can
// answer. Handing back something newly made here would make every such question
// answer no, however the failure was built.
func Sentinel(code Code) error {
	if one, ok := sentinels[code]; ok {
		return one
	}
	return ErrInternal
}

// Fault is one failure: a code, what happened, and possibly the failure underneath.
type Fault struct {
	// Code says what kind of failure this is.
	Code Code
	// What is the sentence the pipeline prints.
	What string
	// Cause is the failure this one grew out of, or nil.
	Cause error
}

// Error prints the code, the sentence, and the failure underneath.
func (f Fault) Error() string {
	if f.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", f.Code, f.What, f.Cause)
	}
	return fmt.Sprintf("%s: %s", f.Code, f.What)
}

// Unwrap hands back the failure this one grew out of.
func (f *Fault) Unwrap() error {
	if f == nil {
		return nil
	}
	return f.Cause
}

// Is answers whether this fault counts as the target.
//
// Two faults are the same kind when their codes match, and against anything else the
// target has to be the value that stands for this fault's kind.
func (f *Fault) Is(target error) bool {
	if f == nil || target == nil {
		return false
	}
	var other *Fault
	if errors.As(target, &other) {
		return other != nil && f.Code == other.Code
	}
	return target == Sentinel(f.Code)
}

// New builds a failure with a code.
//
// The failure is handed back as a pointer, which is what puts Unwrap and Is into the
// method set the caller ends up holding.
func New(code Code, format string, args ...any) error {
	if !Known(code) {
		code = CodeInternal
	}
	return &Fault{Code: code, What: fmt.Sprintf(format, args...)}
}

// Wrap builds a failure that carries the failure underneath it.
func Wrap(code Code, cause error, format string, args ...any) error {
	if cause == nil {
		return New(code, format, args...)
	}
	if !Known(code) {
		code = CodeInternal
	}
	return &Fault{Code: code, What: fmt.Sprintf(format, args...), Cause: cause}
}

// Mark builds a failure that is nothing but a sentence and the kind it belongs to.
//
// Unlike New this does not build a Fault: the kind is carried by wrapping the value
// that stands for it, which is the plainest way a package can report a kind without
// depending on this package's own failure type.
func Mark(code Code, format string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(format, args...), Sentinel(code))
}

// CodeOf reads the code off a failure.
//
// A Fault says its own code. Anything else is asked, kind by kind, whether it counts
// as that kind - which is how a failure built by Mark is classified.
func CodeOf(err error) Code {
	if err == nil {
		return ""
	}
	var f *Fault
	if errors.As(err, &f) && f != nil {
		return f.Code
	}
	for _, code := range codes {
		if errors.Is(err, Sentinel(code)) {
			return code
		}
	}
	return CodeInternal
}

// ExitOf works out the status the runner should leave with.
func ExitOf(err error) int {
	if err == nil {
		return 0
	}
	if status, ok := exits[CodeOf(err)]; ok {
		return status
	}
	return 1
}

// Transient reports whether a failure is worth trying again.
//
// Only a read or write failure is: everything else says the input or the policy is
// what it is, and trying again would only produce the same answer. The question is
// put to the standard matching rather than to the code, so that a failure wrapped by
// an outer layer is still recognised.
func Transient(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, Sentinel(CodeIO))
}

// SameKind reports whether two failures are the same kind.
func SameKind(a, b error) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return CodeOf(a) == CodeOf(b)
}

// Deepest walks to the bottom of a chain of failures.
func Deepest(err error) error {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err
		}
		err = next
	}
}

// Depth counts how many failures a chain holds.
func Depth(err error) int {
	n := 0
	for err != nil {
		n++
		err = errors.Unwrap(err)
	}
	return n
}

// Tally counts failures by code.
type Tally struct {
	counts map[Code]int
}

// NewTally builds an empty tally.
func NewTally() *Tally {
	return &Tally{counts: map[Code]int{}}
}

// Add records one failure.
func (t *Tally) Add(err error) {
	if err == nil {
		return
	}
	t.counts[CodeOf(err)]++
}

// Count reads back how many failures carried a code.
func (t *Tally) Count(code Code) int {
	return t.counts[code]
}

// Kinds is how many distinct codes the tally holds.
func (t *Tally) Kinds() int {
	return len(t.counts)
}

// Total is how many failures the tally holds.
func (t *Tally) Total() int {
	n := 0
	for _, c := range t.counts {
		n += c
	}
	return n
}

// Lines lists the tally, the most common code first, then by code.
func (t *Tally) Lines() []string {
	kinds := make([]Code, 0, len(t.counts))
	for code := range t.counts {
		kinds = append(kinds, code)
	}
	sort.Slice(kinds, func(i, j int) bool {
		if t.counts[kinds[i]] != t.counts[kinds[j]] {
			return t.counts[kinds[i]] > t.counts[kinds[j]]
		}
		return kinds[i] < kinds[j]
	})
	out := make([]string, 0, len(kinds))
	for _, code := range kinds {
		out = append(out, fmt.Sprintf("%s %d", code, t.counts[code]))
	}
	return out
}
