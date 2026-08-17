// Package model is what a software bill of materials holds, plus the advisories,
// waivers and policy the pipeline judges it against.
//
// Nothing here reads a clock. A bill is pinned to the instant it was generated, and
// every window - a waiver's validity, a maintenance pause - is measured from that
// instant, so a run over the same bill produces the same numbers on every machine.
package model

import (
	"sort"
	"strings"
	"time"

	"qingdan/internal/ver"
)

// Kind says how a component got into the bill.
type Kind string

// The two kinds of component.
const (
	// KindDirect is a component the product depends on itself.
	KindDirect Kind = "direct"
	// KindIndirect is a component pulled in by another component.
	KindIndirect Kind = "indirect"
)

// Name is what the kind is called on a board.
func (k Kind) Name() string {
	switch k {
	case KindDirect:
		return "直接依赖"
	case KindIndirect:
		return "间接依赖"
	default:
		return "未知"
	}
}

// Severity says how bad an advisory is.
type Severity string

// The severities, lowest first.
const (
	SeverityLow      Severity = "low"
	SeverityMedium   Severity = "medium"
	SeverityHigh     Severity = "high"
	SeverityCritical Severity = "critical"
)

// severities is every severity, lowest first.
var severities = []Severity{SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical}

// Severities hands back every severity, lowest first.
func Severities() []Severity {
	out := make([]Severity, len(severities))
	copy(out, severities)
	return out
}

// Rank is how bad the severity is, counted from 1.
func (s Severity) Rank() int {
	for i, one := range severities {
		if one == s {
			return i + 1
		}
	}
	return 0
}

// Known reports whether the severity is one the pipeline knows.
func (s Severity) Known() bool {
	return s.Rank() > 0
}

// Name is what the severity is called on a board.
func (s Severity) Name() string {
	switch s {
	case SeverityLow:
		return "低"
	case SeverityMedium:
		return "中"
	case SeverityHigh:
		return "高"
	case SeverityCritical:
		return "严重"
	default:
		return "未知"
	}
}

// AtLeast reports whether the severity is the floor or worse.
func (s Severity) AtLeast(floor Severity) bool {
	return s.Rank() >= floor.Rank() && s.Known()
}

// Component is one entry on a bill.
type Component struct {
	// Name is what the component is called, "group/artifact" style.
	Name string
	// Version is the version the bill names.
	Version ver.Version
	// Kind says whether the product depends on it directly.
	Kind Kind
	// License is the licence the component is offered under.
	License string
	// Supplier is who ships it.
	Supplier string
}

// Key is the name and version together, which is what a waiver names.
func (c Component) Key() string {
	return c.Name + "@" + c.Version.String()
}

// Bill is one whole software bill of materials.
type Bill struct {
	// ID is the short name the command line uses.
	ID string
	// Product is what the bill describes.
	Product string
	// Anchor is the instant the bill was generated; every window is measured from it.
	Anchor time.Time
	// Components is what the bill holds, in the order it holds them.
	Components []Component
}

// Len is how many components the bill holds.
func (b Bill) Len() int {
	return len(b.Components)
}

// AnchorText writes the bill's anchor the way the boards print it.
func (b Bill) AnchorText() string {
	return b.Anchor.Format("2006-01-02 15:04:05 -07:00")
}

// Find looks a component up by name.
func (b Bill) Find(name string) (Component, bool) {
	for _, one := range b.Components {
		if one.Name == name {
			return one, true
		}
	}
	return Component{}, false
}

// Direct is how many components the product depends on itself.
func (b Bill) Direct() int {
	n := 0
	for _, one := range b.Components {
		if one.Kind == KindDirect {
			n++
		}
	}
	return n
}

// Licenses lists the licences on the bill, each once, in alphabetical order.
func (b Bill) Licenses() []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(b.Components))
	for _, one := range b.Components {
		if seen[one.License] {
			continue
		}
		seen[one.License] = true
		out = append(out, one.License)
	}
	sort.Strings(out)
	return out
}

// Clone copies the bill and its components.
func (b Bill) Clone() Bill {
	out := b
	out.Components = make([]Component, len(b.Components))
	copy(out.Components, b.Components)
	return out
}

// Mirror is the advisory feed mirror a run reads through.
//
// A mirror that has not been asked for anything recently answers the first few
// attempts with a read failure while it warms up, which is why a read failure is the
// one kind of failure worth trying again.
type Mirror struct {
	// Name is what the mirror is called.
	Name string
	// Cold is how many attempts it answers with a read failure before it warms up.
	Cold int
}

// Advisory is one published problem with one component.
type Advisory struct {
	// ID is what the advisory is known by.
	ID string
	// Component is the component the advisory is about.
	Component string
	// Introduced is the first version that has the problem.
	Introduced ver.Version
	// FixedIn is the first version that does not, and the version every check
	// compares a bill's version against.
	FixedIn ver.Version
	// Severity says how bad it is.
	Severity Severity
	// Title is the one-line description.
	Title string
}

// Affects reports whether an advisory applies to a version.
//
// The version has to be at or above where the problem was introduced and below where
// it was fixed. Both halves are ordering questions on the numbers.
func (a Advisory) Affects(v ver.Version) bool {
	if ver.Below(v, a.Introduced) {
		return false
	}
	return ver.Below(v, a.FixedIn)
}

// Waiver is a decision to accept one advisory on one component for a while.
type Waiver struct {
	// ID is what the waiver is known by.
	ID string
	// Advisory is the advisory being accepted.
	Advisory string
	// Component is the component it is accepted on.
	Component string
	// Until is the last instant the waiver holds, measured against a bill's anchor.
	Until time.Time
	// By is who granted it.
	By string
	// Reason is why.
	Reason string
}

// Holds reports whether the waiver still holds at an instant.
func (w Waiver) Holds(at time.Time) bool {
	return !at.After(w.Until)
}

// UntilText writes the waiver's end the way the boards print it.
func (w Waiver) UntilText() string {
	return w.Until.Format("2006-01-02 15:04:05 -07:00")
}

// Policy is what a bill has to satisfy.
type Policy struct {
	// ID is what the policy is known by.
	ID string
	// BannedLicenses are the licences no component may be offered under.
	BannedLicenses []string
	// WorstAllowed is the worst severity an unfixed advisory may carry.
	WorstAllowed Severity
	// StaleMinor is how many minor steps behind the fixed version a component may
	// sit before it counts as stale, 0 to switch the rule off.
	StaleMinor int
	// KnownSuppliers are the suppliers a component may come from, empty to allow any.
	KnownSuppliers []string
}

// Bans reports whether a licence is on the banned list.
func (p Policy) Bans(license string) bool {
	for _, one := range p.BannedLicenses {
		if strings.EqualFold(one, license) {
			return true
		}
	}
	return false
}

// Knows reports whether a supplier is one the policy allows.
func (p Policy) Knows(supplier string) bool {
	if len(p.KnownSuppliers) == 0 {
		return true
	}
	for _, one := range p.KnownSuppliers {
		if strings.EqualFold(one, supplier) {
			return true
		}
	}
	return false
}

// SortComponents puts the components in the order the boards list them: direct
// dependencies first, then by name.
func SortComponents(all []Component) {
	sort.SliceStable(all, func(i, j int) bool {
		if (all[i].Kind == KindDirect) != (all[j].Kind == KindDirect) {
			return all[i].Kind == KindDirect
		}
		return all[i].Name < all[j].Name
	})
}

// SortAdvisories puts the advisories in the order the boards list them: worst first,
// then by id.
func SortAdvisories(all []Advisory) {
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Severity.Rank() != all[j].Severity.Rank() {
			return all[i].Severity.Rank() > all[j].Severity.Rank()
		}
		return all[i].ID < all[j].ID
	})
}
