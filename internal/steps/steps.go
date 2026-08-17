// Package steps is the pipeline definition: which pieces of work a run does, in what
// order, and which of them may run alongside each other.
//
// The definition is fixed. What varies from run to run is which steps are switched on:
// a rule the policy does not set is not worth a step, and writing the report out only
// happens when the caller says where to. A step that is switched off still appears in
// the plan, marked skipped, because a plan that quietly dropped it would be a plan
// nobody could audit.
package steps

import (
	"fmt"

	"qingdan/internal/errs"
	"qingdan/internal/model"
)

// The ids the steps are known by.
const (
	// IDIntake takes the advisory feed in through the mirror.
	IDIntake = "intake"
	// IDResolve matches the advisories against the bill.
	IDResolve = "resolve"
	// IDWaive takes the accepted advisories off.
	IDWaive = "waive"
	// IDLicense applies the banned-licence rule.
	IDLicense = "license"
	// IDSeverity applies the worst-severity rule.
	IDSeverity = "severity"
	// IDStale applies the staleness rule.
	IDStale = "stale"
	// IDSupplier applies the known-supplier rule.
	IDSupplier = "supplier"
	// IDReport folds everything into the run report.
	IDReport = "report"
	// IDPublish writes the run report out.
	IDPublish = "publish"
)

// Step is one piece of work in the pipeline.
type Step struct {
	// ID is what the step is known by.
	ID string
	// Name is what the step is called on a board.
	Name string
	// Stage groups the steps that may run at the same time; stages run in order.
	Stage int
	// Concurrent says whether the step may run alongside its peers in the same stage.
	Concurrent bool
	// Why says what switches the step on, "" for a step that is always on.
	Why string
}

// Line writes the step the way the boards print it.
func (s Step) Line(on bool) string {
	state := "启用"
	if !on {
		state = "跳过"
	}
	why := s.Why
	if why == "" {
		why = "总是执行"
	}
	together := "独占"
	if s.Concurrent {
		together = "可并行"
	}
	return fmt.Sprintf("%-9s 第 %d 阶段 %s %s %s %s", s.ID, s.Stage, together, state, s.Name, why)
}

// plan is the pipeline, in the order it runs.
var plan = []Step{
	{ID: IDIntake, Name: "接入公告源", Stage: 1},
	{ID: IDResolve, Name: "匹配公告与组件", Stage: 2},
	{ID: IDWaive, Name: "应用豁免", Stage: 3},
	{ID: IDLicense, Name: "许可证规则", Stage: 4, Concurrent: true},
	{ID: IDSeverity, Name: "严重度规则", Stage: 4, Concurrent: true},
	{ID: IDStale, Name: "落后档数规则", Stage: 4, Concurrent: true,
		Why: "策略设置了落后档数上限时启用"},
	{ID: IDSupplier, Name: "供应方规则", Stage: 4, Concurrent: true,
		Why: "策略给出了备案供应方名单时启用"},
	{ID: IDReport, Name: "汇总运行报告", Stage: 5},
	{ID: IDPublish, Name: "落盘运行报告", Stage: 6,
		Why: "调用方用 -publish 要求落盘时启用"},
}

// Plan hands back the pipeline definition.
func Plan() []Step {
	out := make([]Step, len(plan))
	copy(out, plan)
	return out
}

// Count is how many steps the pipeline holds.
func Count() int {
	return len(plan)
}

// IDs lists the step ids in the order the pipeline runs them.
func IDs() []string {
	out := make([]string, 0, len(plan))
	for _, one := range plan {
		out = append(out, one.ID)
	}
	return out
}

// Find looks one step up by id.
func Find(id string) (Step, error) {
	for _, one := range plan {
		if one.ID == id {
			return one, nil
		}
	}
	return Step{}, errs.New(errs.CodeNotFound,
		"没有编号为 %q 的步骤，可用的是 %v", id, IDs())
}

// Stages lists the stage numbers in order, each once.
func Stages() []int {
	out := make([]int, 0, len(plan))
	for _, one := range plan {
		if len(out) == 0 || out[len(out)-1] != one.Stage {
			out = append(out, one.Stage)
		}
	}
	return out
}

// OfStage lists the steps of one stage, in plan order.
func OfStage(stage int) []Step {
	out := make([]Step, 0, 3)
	for _, one := range plan {
		if one.Stage == stage {
			out = append(out, one)
		}
	}
	return out
}

// On reports whether a run switches a step on.
//
// Three steps are conditional: the staleness rule needs a limit to compare against,
// the supplier rule needs a list to check against, and writing the report out needs
// somewhere to write it.
func On(id string, p model.Policy, sink string) bool {
	switch id {
	case IDStale:
		return p.StaleMinor > 0
	case IDSupplier:
		return len(p.KnownSuppliers) > 0
	case IDPublish:
		return sink != ""
	default:
		return true
	}
}

// Enabled lists the steps a run switches on, in plan order.
func Enabled(p model.Policy, sink string) []Step {
	out := make([]Step, 0, len(plan))
	for _, one := range plan {
		if On(one.ID, p, sink) {
			out = append(out, one)
		}
	}
	return out
}

// Skipped lists the steps a run switches off, in plan order.
func Skipped(p model.Policy, sink string) []Step {
	out := make([]Step, 0, 3)
	for _, one := range plan {
		if !On(one.ID, p, sink) {
			out = append(out, one)
		}
	}
	return out
}
