// Package policy holds a bill up against the policy in force.
//
// Four rules: no component may be offered under a banned licence, no advisory that
// still applies may be worse than the worst severity allowed, no component may sit
// more minor steps behind its fix than the staleness rule permits, and every
// component must come from a known supplier. A bill that breaks any of them is
// refused, and the refusal carries the kind "policy" so that the runner can tell it
// apart from a read failure - which is the only kind worth trying again.
package policy

import (
	"fmt"
	"sort"

	"qingdan/internal/errs"
	"qingdan/internal/model"
	"qingdan/internal/resolve"
)

// Rule says which rule a breach broke.
type Rule string

// The four rules.
const (
	// RuleLicense is a component offered under a banned licence.
	RuleLicense Rule = "R-LICENSE"
	// RuleSeverity is an advisory that still applies and is worse than allowed.
	RuleSeverity Rule = "R-SEVERITY"
	// RuleStale is a component too many minor steps behind its fix.
	RuleStale Rule = "R-STALE"
	// RuleSupplier is a component from a supplier the policy does not know.
	RuleSupplier Rule = "R-SUPPLIER"
)

// rules is every rule, in the order the boards list them.
var rules = []Rule{RuleLicense, RuleSeverity, RuleStale, RuleSupplier}

// Rules hands back every rule.
func Rules() []Rule {
	out := make([]Rule, len(rules))
	copy(out, rules)
	return out
}

// Name is what the rule is called on a board.
func (r Rule) Name() string {
	switch r {
	case RuleLicense:
		return "禁用许可证"
	case RuleSeverity:
		return "严重度超限"
	case RuleStale:
		return "版本落后过多"
	case RuleSupplier:
		return "供应方未备案"
	default:
		return "未知规则"
	}
}

// Breach is one thing a bill got wrong.
type Breach struct {
	// Rule is the rule that was broken.
	Rule Rule
	// Component is the component it was broken on.
	Component string
	// Detail is the sentence the boards print.
	Detail string
}

// Line writes the breach the way the boards print it.
func (b Breach) Line() string {
	return fmt.Sprintf("%s %s %s %s", b.Rule, b.Rule.Name(), b.Component, b.Detail)
}

// Licenses applies the banned-licence rule.
func Licenses(bill model.Bill, p model.Policy) []Breach {
	out := make([]Breach, 0, 4)
	for _, component := range bill.Components {
		if !p.Bans(component.License) {
			continue
		}
		out = append(out, Breach{
			Rule:      RuleLicense,
			Component: component.Name,
			Detail:    fmt.Sprintf("许可证 %s 在禁用清单里", component.License),
		})
	}
	Sort(out)
	return out
}

// Suppliers applies the known-supplier rule.
func Suppliers(bill model.Bill, p model.Policy) []Breach {
	out := make([]Breach, 0, 4)
	for _, component := range bill.Components {
		if p.Knows(component.Supplier) {
			continue
		}
		out = append(out, Breach{
			Rule:      RuleSupplier,
			Component: component.Name,
			Detail:    fmt.Sprintf("供应方 %q 不在备案名单里", component.Supplier),
		})
	}
	Sort(out)
	return out
}

// Severities applies the worst-severity rule to the findings that still count.
func Severities(live []resolve.Finding, p model.Policy) []Breach {
	out := make([]Breach, 0, 4)
	if !p.WorstAllowed.Known() {
		return out
	}
	for _, one := range live {
		if one.Advisory.Severity.Rank() <= p.WorstAllowed.Rank() {
			continue
		}
		out = append(out, Breach{
			Rule:      RuleSeverity,
			Component: one.Component.Name,
			Detail: fmt.Sprintf("%s 严重度 %s，高于允许的 %s",
				one.Advisory.ID, one.Advisory.Severity.Name(), p.WorstAllowed.Name()),
		})
	}
	Sort(out)
	return out
}

// Stale applies the staleness rule to the findings that still count.
func Stale(live []resolve.Finding, p model.Policy) []Breach {
	out := make([]Breach, 0, 4)
	if p.StaleMinor <= 0 {
		return out
	}
	for _, one := range live {
		if one.Behind <= p.StaleMinor {
			continue
		}
		out = append(out, Breach{
			Rule:      RuleStale,
			Component: one.Component.Name,
			Detail: fmt.Sprintf("现用 %s，修复于 %s，落后 %d 档，超过允许的 %d 档",
				one.Component.Version, one.Advisory.FixedIn, one.Behind, p.StaleMinor),
		})
	}
	Sort(out)
	return out
}

// Check works out everything a bill gets wrong, by running all four rules.
//
// The findings handed in are the advisories that still apply, that is the ones left
// after the waivers have been taken off; a waived advisory is not a breach.
func Check(bill model.Bill, live []resolve.Finding, p model.Policy) []Breach {
	out := make([]Breach, 0, 8)
	out = append(out, Licenses(bill, p)...)
	out = append(out, Severities(live, p)...)
	out = append(out, Stale(live, p)...)
	out = append(out, Suppliers(bill, p)...)
	Sort(out)
	return out
}

// Sort puts the breaches in the order the boards list them: by rule, then by
// component, then by the sentence.
func Sort(all []Breach) {
	order := map[Rule]int{}
	for i, one := range rules {
		order[one] = i
	}
	sort.SliceStable(all, func(i, j int) bool {
		if order[all[i].Rule] != order[all[j].Rule] {
			return order[all[i].Rule] < order[all[j].Rule]
		}
		if all[i].Component != all[j].Component {
			return all[i].Component < all[j].Component
		}
		return all[i].Detail < all[j].Detail
	})
}

// Tally counts the breaches by rule.
func Tally(all []Breach) map[Rule]int {
	out := map[Rule]int{}
	for _, one := range all {
		out[one.Rule]++
	}
	return out
}

// TallyLines writes the tally in rule order.
func TallyLines(all []Breach) []string {
	counts := Tally(all)
	out := make([]string, 0, len(rules))
	for _, one := range rules {
		if counts[one] == 0 {
			continue
		}
		out = append(out, fmt.Sprintf("%s %d", one, counts[one]))
	}
	return out
}

// Refuse turns a bill's breaches into the failure the runner gets, or nil where the
// bill satisfies the policy.
//
// The failure is marked as a policy failure, which is what tells the runner it is not
// worth trying again.
func Refuse(bill model.Bill, all []Breach) error {
	if len(all) == 0 {
		return nil
	}
	return errs.Mark(errs.CodePolicy,
		"清单 %s 有 %d 处不合规，首条是 %s %s %s",
		bill.ID, len(all), all[0].Rule, all[0].Component, all[0].Detail)
}

// Broke lists the names of the components with at least one breach, each once, in the
// order the breaches are sorted.
func Broke(all []Breach) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(all))
	for _, one := range all {
		if seen[one.Component] {
			continue
		}
		seen[one.Component] = true
		out = append(out, one.Component)
	}
	return out
}
