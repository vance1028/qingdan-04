// Package waive takes the accepted advisories off a run's findings.
//
// A waiver names one advisory on one component and holds until an instant. Whether it
// still holds is asked against the bill's own generation instant, never against a
// clock, so a run over the same catalogue splits the findings the same way every time.
package waive

import (
	"fmt"
	"sort"
	"time"

	"qingdan/internal/errs"
	"qingdan/internal/model"
	"qingdan/internal/resolve"
)

// Waived is one finding taken off by one waiver.
type Waived struct {
	// Finding is the advisory that applied.
	Finding resolve.Finding
	// Waiver is the decision that took it off.
	Waiver model.Waiver
}

// Line writes the pair the way the boards print it.
func (w Waived) Line() string {
	return fmt.Sprintf("%s %s %s 豁免至 %s 批准人 %s 理由 %s",
		w.Waiver.ID,
		w.Finding.Advisory.ID,
		w.Finding.Component.Name,
		w.Waiver.UntilText(),
		w.Waiver.By,
		w.Waiver.Reason)
}

// Split is what a run's findings look like once the waivers have been applied.
type Split struct {
	// Live are the findings that still count.
	Live []resolve.Finding
	// Waived are the findings taken off, with the waiver that took each one off.
	Waived []Waived
}

// Apply splits the findings at an instant.
//
// A waiver matches when it names both the advisory and the component, and when it
// still holds at the instant handed in. Where more than one waiver matches, the one
// that holds longest wins, so the split does not depend on the order the catalogue
// listed the waivers in.
func Apply(findings []resolve.Finding, waivers []model.Waiver, at time.Time) Split {
	out := Split{
		Live:   make([]resolve.Finding, 0, len(findings)),
		Waived: make([]Waived, 0, len(waivers)),
	}
	for _, finding := range findings {
		best, ok := pick(finding, waivers, at)
		if !ok {
			out.Live = append(out.Live, finding)
			continue
		}
		out.Waived = append(out.Waived, Waived{Finding: finding, Waiver: best})
	}
	resolve.Sort(out.Live)
	sort.SliceStable(out.Waived, func(i, j int) bool {
		return out.Waived[i].Waiver.ID < out.Waived[j].Waiver.ID
	})
	return out
}

// pick finds the waiver that takes a finding off, if any.
func pick(finding resolve.Finding, waivers []model.Waiver, at time.Time) (model.Waiver, bool) {
	var best model.Waiver
	found := false
	for _, one := range waivers {
		if one.Advisory != finding.Advisory.ID || one.Component != finding.Component.Name {
			continue
		}
		if !one.Holds(at) {
			continue
		}
		if !found || one.Until.After(best.Until) {
			best = one
			found = true
		}
	}
	return best, found
}

// Expired lists the waivers that no longer hold at an instant, in id order.
func Expired(waivers []model.Waiver, at time.Time) []model.Waiver {
	out := make([]model.Waiver, 0, len(waivers))
	for _, one := range waivers {
		if one.Holds(at) {
			continue
		}
		out = append(out, one)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Idle lists the waivers that hold but take nothing off, in id order. A waiver that
// covers an advisory the bill is no longer exposed to is worth reporting: it is a
// decision nobody has to keep renewing.
func Idle(findings []resolve.Finding, waivers []model.Waiver, at time.Time) []model.Waiver {
	used := map[string]bool{}
	for _, finding := range findings {
		if one, ok := pick(finding, waivers, at); ok {
			used[one.ID] = true
		}
	}
	out := make([]model.Waiver, 0, len(waivers))
	for _, one := range waivers {
		if used[one.ID] || !one.Holds(at) {
			continue
		}
		out = append(out, one)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Find looks a waiver up by id.
func Find(waivers []model.Waiver, id string) (model.Waiver, error) {
	for _, one := range waivers {
		if one.ID == id {
			return one, nil
		}
	}
	return model.Waiver{}, errs.New(errs.CodeNotFound, "没有编号为 %q 的豁免", id)
}
