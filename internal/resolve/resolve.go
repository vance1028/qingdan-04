// Package resolve matches the published advisories against what a bill actually
// ships.
//
// An advisory applies to a component when the version on the bill sits at or above
// where the problem was introduced and below where it was fixed. Both halves are
// ordering questions on the three numbers of a version, never on the text they were
// written in.
package resolve

import (
	"fmt"
	"sort"

	"qingdan/internal/model"
	"qingdan/internal/ver"
)

// Finding is one advisory that applies to one component on the bill.
type Finding struct {
	// Advisory is the published problem.
	Advisory model.Advisory
	// Component is the entry on the bill it applies to.
	Component model.Component
	// Behind is how many minor steps the shipped version sits below the fix.
	Behind int
}

// Key is what a waiver names: the advisory and the component together.
func (f Finding) Key() string {
	return f.Advisory.ID + "/" + f.Component.Name
}

// Line writes the finding the way the boards print it.
func (f Finding) Line() string {
	return fmt.Sprintf("%s %s %s 现用 %s 修复于 %s 落后 %d 档 %s",
		f.Advisory.ID,
		f.Advisory.Severity.Name(),
		f.Component.Name,
		f.Component.Version,
		f.Advisory.FixedIn,
		f.Behind,
		f.Advisory.Title)
}

// Run works out every advisory that applies to the bill.
//
// The result is ordered worst first, then by advisory id, then by component name, so
// two runs over the same catalogue list the findings the same way.
func Run(bill model.Bill, advisories []model.Advisory) []Finding {
	out := make([]Finding, 0, len(advisories))
	for _, component := range bill.Components {
		for _, advisory := range advisories {
			if advisory.Component != component.Name {
				continue
			}
			if !advisory.Affects(component.Version) {
				continue
			}
			out = append(out, Finding{
				Advisory:  advisory,
				Component: component,
				Behind:    ver.Behind(component.Version, advisory.FixedIn),
			})
		}
	}
	Sort(out)
	return out
}

// Sort puts the findings in the order the boards list them.
func Sort(all []Finding) {
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Advisory.Severity.Rank() != all[j].Advisory.Severity.Rank() {
			return all[i].Advisory.Severity.Rank() > all[j].Advisory.Severity.Rank()
		}
		if all[i].Advisory.ID != all[j].Advisory.ID {
			return all[i].Advisory.ID < all[j].Advisory.ID
		}
		return all[i].Component.Name < all[j].Component.Name
	})
}

// Fixed lists the advisories that name a component on the bill but no longer apply to
// it, because the shipped version is already at or above the fix. This is the control
// half of the same question and the boards print it next to the findings.
func Fixed(bill model.Bill, advisories []model.Advisory) []model.Advisory {
	out := make([]model.Advisory, 0, len(advisories))
	for _, advisory := range advisories {
		component, ok := bill.Find(advisory.Component)
		if !ok {
			continue
		}
		if advisory.Affects(component.Version) {
			continue
		}
		if ver.Below(component.Version, advisory.Introduced) {
			continue
		}
		out = append(out, advisory)
	}
	model.SortAdvisories(out)
	return out
}

// Absent lists the advisories about components the bill does not ship at all.
func Absent(bill model.Bill, advisories []model.Advisory) []model.Advisory {
	out := make([]model.Advisory, 0, len(advisories))
	for _, advisory := range advisories {
		if _, ok := bill.Find(advisory.Component); ok {
			continue
		}
		out = append(out, advisory)
	}
	model.SortAdvisories(out)
	return out
}

// Worst is the worst severity among the findings, "" where there are none.
func Worst(all []Finding) model.Severity {
	worst := model.Severity("")
	for _, one := range all {
		if one.Advisory.Severity.Rank() > worst.Rank() {
			worst = one.Advisory.Severity
		}
	}
	return worst
}

// Tally counts the findings by severity.
func Tally(all []Finding) map[model.Severity]int {
	out := map[model.Severity]int{}
	for _, one := range all {
		out[one.Advisory.Severity]++
	}
	return out
}

// TallyLines writes the tally in severity order, worst first.
func TallyLines(all []Finding) []string {
	counts := Tally(all)
	order := model.Severities()
	out := make([]string, 0, len(order))
	for i := len(order) - 1; i >= 0; i-- {
		one := order[i]
		if counts[one] == 0 {
			continue
		}
		out = append(out, fmt.Sprintf("%s %d", one.Name(), counts[one]))
	}
	return out
}

// Components lists the names of the components with at least one finding, each once,
// in the order the findings are sorted.
func Components(all []Finding) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(all))
	for _, one := range all {
		if seen[one.Component.Name] {
			continue
		}
		seen[one.Component.Name] = true
		out = append(out, one.Component.Name)
	}
	return out
}

// Deepest is the finding that sits furthest behind its fix, plus how far.
func Deepest(all []Finding) (Finding, int) {
	var best Finding
	most := -1
	for _, one := range all {
		if one.Behind > most {
			most = one.Behind
			best = one
		}
	}
	if most < 0 {
		most = 0
	}
	return best, most
}
