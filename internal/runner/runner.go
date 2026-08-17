// Package runner executes the plan.
//
// The plan lists every step of the pipeline; a run only does the steps it has switched
// on, so the table of handlers a run builds holds the enabled steps and nobody else.
// Walking the plan therefore means asking that table whether it has a handler for the
// step at hand, and dealing with the answer: a step the run is not doing has no handler
// at all, and what a table hands back for a key it does not hold is nothing - a
// function value that is not there. Taking it and calling it is not a call, it is a
// crash, so the lookup has to be the two-value kind and the missing case has to be the
// skip it is.
//
// A failing step is tried again only when its failure is the kind worth trying again,
// which is a read failure and nothing else. Each attempt is one piece of work on the
// run's board, so a run cannot try for ever: the board refuses to begin anything once
// the budget is spent.
package runner

import (
	"fmt"

	"qingdan/internal/errs"
	"qingdan/internal/fanout"
	"qingdan/internal/model"
	"qingdan/internal/parse"
	"qingdan/internal/policy"
	"qingdan/internal/publish"
	"qingdan/internal/resolve"
	"qingdan/internal/steps"
	"qingdan/internal/waive"
	"qingdan/internal/watch"
)

// DefaultTries is how many attempts a step gets when the caller does not say.
const DefaultTries = 3

// State says how a step turned out.
type State string

// The states a step can end in.
const (
	// StateOk is a step that did its work.
	StateOk State = "ok"
	// StateSkipped is a step this run has not switched on.
	StateSkipped State = "skipped"
	// StateFailed is a step that failed and was not tried again, or ran out of tries.
	StateFailed State = "failed"
	// StateNotRun is a step the run never reached, because an earlier one failed.
	StateNotRun State = "not-run"
)

// Name is what the state is called on a board.
func (s State) Name() string {
	switch s {
	case StateOk:
		return "完成"
	case StateSkipped:
		return "跳过"
	case StateFailed:
		return "失败"
	case StateNotRun:
		return "未执行"
	default:
		return "未知"
	}
}

// Options is what the caller can change about a run.
type Options struct {
	// Budget is how many pieces of work the run may begin, 0 for the default.
	Budget int
	// Tries is how many attempts a step gets, 0 for the default.
	Tries int
	// Sink is where the run report is written, "" to not write it at all.
	Sink string
}

// Outcome is how one step turned out.
type Outcome struct {
	// Step is the step this is about.
	Step steps.Step
	// State says how it turned out.
	State State
	// Note is what the step had to say.
	Note string
	// Tries is how many attempts it took.
	Tries int
	// Err is how it failed, or nil.
	Err error
}

// Line writes the outcome the way the boards print it.
func (o Outcome) Line() string {
	out := fmt.Sprintf("%-9s %s 尝试 %d 次", o.Step.ID, o.State.Name(), o.Tries)
	if o.Note != "" {
		out += " " + o.Note
	}
	if o.Err != nil {
		out += " " + o.Err.Error()
	}
	return out
}

// Run is everything one execution of the plan produced.
type Run struct {
	// Set is the catalogue the run was given.
	Set parse.Set
	// Board is the work board the run was watched on.
	Board *watch.Board
	// Outcomes is one entry per step of the plan, in plan order.
	Outcomes []Outcome
	// Findings is every advisory that applies to the bill.
	Findings []resolve.Finding
	// Live is the findings left after the waivers were applied.
	Live []resolve.Finding
	// Waived is the findings the waivers took off.
	Waived []waive.Waived
	// Breaches is everything the bill got wrong, all four rules folded together.
	Breaches []policy.Breach
	// Written is the report file, where one was written.
	Written publish.Written
	// Err is why the run stopped, or nil where it ran to the end.
	Err error

	// The four rule steps run at the same time, so each writes into its own slot and
	// the slots are folded together once the stage is over.
	licenses  []policy.Breach
	severity  []policy.Breach
	stale     []policy.Breach
	suppliers []policy.Breach

	opt   Options
	tries int
}

// handler does one step's work. The attempt number is handed in because a step may be
// tried more than once and the first attempt is not always like the others.
type handler func(r *Run, try int) (string, error)

// Do executes the plan over a catalogue.
func Do(set parse.Set, opt Options) *Run {
	tries := opt.Tries
	if tries <= 0 {
		tries = DefaultTries
	}
	r := &Run{
		Set:   set,
		Board: watch.New(opt.Budget),
		opt:   opt,
		tries: tries,
	}
	table := r.handlers()

	stopped := false
	for _, stage := range steps.Stages() {
		group := steps.OfStage(stage)
		if stopped {
			for _, step := range group {
				r.Outcomes = append(r.Outcomes, Outcome{Step: step, State: StateNotRun})
			}
			continue
		}
		var got []Outcome
		if len(group) > 1 && group[0].Concurrent {
			got = r.together(stage, group, table)
		} else {
			got = r.oneByOne(group, table)
		}
		r.Outcomes = append(r.Outcomes, got...)
		for _, one := range got {
			if one.State == StateFailed {
				stopped = true
				if r.Err == nil {
					r.Err = one.Err
				}
			}
		}
	}
	r.fold()
	return r
}

// oneByOne runs a stage's steps one after another.
func (r *Run) oneByOne(group []steps.Step, table map[string]handler) []Outcome {
	out := make([]Outcome, 0, len(group))
	for _, step := range group {
		one, ok := table[step.ID]
		if !ok {
			out = append(out, Outcome{Step: step, State: StateSkipped, Note: "本次运行未启用"})
			continue
		}
		got := r.attempt(step, one)
		out = append(out, got)
		if got.State == StateFailed {
			return out
		}
	}
	return out
}

// together runs a stage's steps at the same time.
//
// The whole stage is one piece of work on the board, because the board is the run's own
// and only the run's goroutine touches it.
func (r *Run) together(stage int, group []steps.Step, table map[string]handler) []Outcome {
	out := make([]Outcome, 0, len(group))
	jobs := make([]fanout.Job, 0, len(group))
	for _, step := range group {
		one, ok := table[step.ID]
		if !ok {
			out = append(out, Outcome{Step: step, State: StateSkipped, Note: "本次运行未启用"})
			continue
		}
		step, one := step, one
		jobs = append(jobs, fanout.Job{
			Name: step.ID,
			Work: func() (string, error) { return one(r, 1) },
		})
	}
	if len(jobs) == 0 {
		return out
	}
	var pieces []fanout.Piece
	if err := r.Board.Run(fmt.Sprintf("stage%d", stage), func() error {
		pieces = fanout.Run(jobs)
		return nil
	}); err != nil {
		for _, step := range group {
			out = append(out, Outcome{Step: step, State: StateFailed, Tries: 1, Err: err})
		}
		return out
	}
	for _, piece := range pieces {
		step, err := steps.Find(piece.Name)
		if err != nil {
			continue
		}
		got := Outcome{Step: step, Tries: 1, Note: piece.Note, Err: piece.Err}
		if piece.Err == nil {
			got.State = StateOk
		} else {
			got.State = StateFailed
		}
		out = append(out, got)
	}
	byPlan(out)
	return out
}

// byPlan puts a stage's outcomes back into plan order.
func byPlan(out []Outcome) {
	order := map[string]int{}
	for i, id := range steps.IDs() {
		order[id] = i
	}
	for i := 1; i < len(out); i++ {
		one := out[i]
		j := i - 1
		for j >= 0 && order[out[j].Step.ID] > order[one.Step.ID] {
			out[j+1] = out[j]
			j--
		}
		out[j+1] = one
	}
}

// attempt runs one step, trying again while the failure is worth trying again.
func (r *Run) attempt(step steps.Step, one handler) Outcome {
	out := Outcome{Step: step}
	for try := 1; try <= r.tries; try++ {
		out.Tries = try
		var note string
		var err error
		begun := r.Board.Run(fmt.Sprintf("%s#%d", step.ID, try), func() error {
			note, err = one(r, try)
			return nil
		})
		if begun != nil {
			out.State = StateFailed
			out.Err = begun
			return out
		}
		if err == nil {
			out.State = StateOk
			out.Note = note
			out.Err = nil
			return out
		}
		out.Err = err
		if !errs.Transient(err) {
			out.State = StateFailed
			return out
		}
	}
	out.State = StateFailed
	return out
}

// fold puts the four rule slots together into one list of breaches.
func (r *Run) fold() {
	all := make([]policy.Breach, 0,
		len(r.licenses)+len(r.severity)+len(r.stale)+len(r.suppliers))
	all = append(all, r.licenses...)
	all = append(all, r.severity...)
	all = append(all, r.stale...)
	all = append(all, r.suppliers...)
	policy.Sort(all)
	r.Breaches = all
}

// handlers builds the table of the steps this run is doing.
//
// Only the enabled steps get an entry, which is what makes the two-value lookup at the
// walk necessary.
func (r *Run) handlers() map[string]handler {
	all := map[string]handler{
		steps.IDIntake:   intake,
		steps.IDResolve:  resolveStep,
		steps.IDWaive:    waiveStep,
		steps.IDLicense:  licenseStep,
		steps.IDSeverity: severityStep,
		steps.IDStale:    staleStep,
		steps.IDSupplier: supplierStep,
		steps.IDReport:   reportStep,
		steps.IDPublish:  publishStep,
	}
	out := make(map[string]handler, len(all))
	for _, step := range steps.Enabled(r.Set.Policy, r.opt.Sink) {
		if one, ok := all[step.ID]; ok {
			out[step.ID] = one
		}
	}
	return out
}

// intake takes the advisory feed in through the mirror.
//
// A mirror that has not been asked for anything recently answers the first few attempts
// with a read failure while it warms up. That is a read failure, so it is worth trying
// again - and trying again is the whole point of the mirror being in the plan.
func intake(r *Run, try int) (string, error) {
	mirror := r.Set.Mirror
	if try <= mirror.Cold {
		return "", errs.Mark(errs.CodeIO,
			"镜像 %s 尚未预热，第 %d 次读取失败", mirror.Name, try)
	}
	return fmt.Sprintf("镜像 %s 公告 %d 条 组件 %d 个 豁免 %d 条",
		mirror.Name, len(r.Set.Advisories), r.Set.Bill.Len(), len(r.Set.Waivers)), nil
}

// resolveStep matches the advisories against the bill.
func resolveStep(r *Run, _ int) (string, error) {
	r.Findings = resolve.Run(r.Set.Bill, r.Set.Advisories)
	fixed := resolve.Fixed(r.Set.Bill, r.Set.Advisories)
	absent := resolve.Absent(r.Set.Bill, r.Set.Advisories)
	return fmt.Sprintf("命中 %d 条 已修复 %d 条 不涉及 %d 条",
		len(r.Findings), len(fixed), len(absent)), nil
}

// waiveStep takes the accepted advisories off.
func waiveStep(r *Run, _ int) (string, error) {
	split := waive.Apply(r.Findings, r.Set.Waivers, r.Set.Bill.Anchor)
	r.Live = split.Live
	r.Waived = split.Waived
	expired := waive.Expired(r.Set.Waivers, r.Set.Bill.Anchor)
	idle := waive.Idle(r.Findings, r.Set.Waivers, r.Set.Bill.Anchor)
	return fmt.Sprintf("豁免 %d 条 仍计 %d 条 过期 %d 条 空转 %d 条",
		len(r.Waived), len(r.Live), len(expired), len(idle)), nil
}

// licenseStep applies the banned-licence rule.
func licenseStep(r *Run, _ int) (string, error) {
	r.licenses = policy.Licenses(r.Set.Bill, r.Set.Policy)
	return fmt.Sprintf("禁用许可证 %d 处", len(r.licenses)), nil
}

// severityStep applies the worst-severity rule.
func severityStep(r *Run, _ int) (string, error) {
	r.severity = policy.Severities(r.Live, r.Set.Policy)
	return fmt.Sprintf("严重度超限 %d 处", len(r.severity)), nil
}

// staleStep applies the staleness rule.
func staleStep(r *Run, _ int) (string, error) {
	r.stale = policy.Stale(r.Live, r.Set.Policy)
	return fmt.Sprintf("落后过多 %d 处", len(r.stale)), nil
}

// supplierStep applies the known-supplier rule.
func supplierStep(r *Run, _ int) (string, error) {
	r.suppliers = policy.Suppliers(r.Set.Bill, r.Set.Policy)
	return fmt.Sprintf("供应方未备案 %d 处", len(r.suppliers)), nil
}

// reportStep folds the four rule slots together.
//
// Folding is all it does. Whether a non-compliant bill is a failure is not the
// pipeline's call but the caller's, so the run always walks to the end of the plan and
// the refusal is handed out separately.
func reportStep(r *Run, _ int) (string, error) {
	r.fold()
	return fmt.Sprintf("不合规 %d 处 仍计公告 %d 条", len(r.Breaches), len(r.Live)), nil
}

// publishStep writes the run report out.
func publishStep(r *Run, _ int) (string, error) {
	written, err := publish.Write(r.opt.Sink, Report(r))
	if err != nil {
		return "", err
	}
	r.Written = written
	return written.Line(), nil
}

// Report is the run report, as the lines that go to a file or to a board.
func Report(r *Run) []string {
	out := make([]string, 0, 16)
	out = append(out, fmt.Sprintf("清单 %s 产品 %s 生成于 %s",
		r.Set.Bill.ID, r.Set.Bill.Product, r.Set.Bill.AnchorText()))
	out = append(out, fmt.Sprintf("组件 %d 个 其中直接依赖 %d 个",
		r.Set.Bill.Len(), r.Set.Bill.Direct()))
	out = append(out, fmt.Sprintf("公告命中 %d 条 豁免 %d 条 仍计 %d 条",
		len(r.Findings), len(r.Waived), len(r.Live)))
	out = append(out, fmt.Sprintf("不合规 %d 处", len(r.Breaches)))
	if len(r.Breaches) > 0 {
		out = append(out, "按规则 "+join(policy.TallyLines(r.Breaches)))
	}
	if worst := resolve.Worst(r.Live); worst != "" {
		out = append(out, "最严重 "+worst.Name())
	} else {
		out = append(out, "最严重 无")
	}
	for _, one := range r.Outcomes {
		out = append(out, "步骤 "+one.Line())
	}
	out = append(out, r.Board.Lines()...)
	if r.Err != nil {
		out = append(out, fmt.Sprintf("停在 %s：%v", errs.CodeOf(r.Err), r.Err))
	} else {
		out = append(out, "运行完成")
	}
	return out
}

// join writes a run of counted lines for a sentence.
func join(all []string) string {
	if len(all) == 0 {
		return "（无）"
	}
	out := all[0]
	for _, one := range all[1:] {
		out += " " + one
	}
	return out
}

// Ok reports whether the run reached the end of the plan without failing.
func (r *Run) Ok() bool {
	return r.Err == nil
}

// Refusal is the failure a caller gets when the bill does not satisfy the policy, or
// nil where it does. A run that stopped part way hands back why it stopped instead.
func (r *Run) Refusal() error {
	if r.Err != nil {
		return r.Err
	}
	return policy.Refuse(r.Set.Bill, r.Breaches)
}

// Done is how many steps did their work.
func (r *Run) Done() int {
	n := 0
	for _, one := range r.Outcomes {
		if one.State == StateOk {
			n++
		}
	}
	return n
}

// Retried is how many extra attempts the run spent.
func (r *Run) Retried() int {
	n := 0
	for _, one := range r.Outcomes {
		if one.Tries > 1 {
			n += one.Tries - 1
		}
	}
	return n
}

// Counts how many steps ended in each state.
func (r *Run) Counts() map[State]int {
	out := map[State]int{}
	for _, one := range r.Outcomes {
		out[one.State]++
	}
	return out
}

// Policy is the policy the run judged against, for the boards that print it.
func (r *Run) Policy() model.Policy {
	return r.Set.Policy
}
