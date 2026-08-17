package runner

import (
	"path/filepath"
	"testing"

	"qingdan/internal/parse"
	"qingdan/internal/seed"
	"qingdan/internal/steps"
)

// 计划列着流水线的每一步，而一次运行只做它开着的那些，所以一次运行建的处理表里
// 只有开着的步骤。走一遍计划因此就是拿手上这一步去问那张表有没有对应的处理，并且
// 把答案当回事：这次不做的那一步在表里根本没有条目，而表对一个没有的键交出来的是
// 「没有」——一个不在那里的函数值。把它拿走去调用不是一次调用，而是一次崩溃。

// bare copies a catalogue and switches off as much of the policy as asked, so that the
// plan really does have steps this run is not doing.
func bare(t *testing.T, id string, stale bool, suppliers bool) parse.Set {
	t.Helper()
	set := catalogue(t, id)
	if !stale {
		set.Policy.StaleMinor = 0
	}
	if !suppliers {
		set.Policy.KnownSuppliers = nil
	}
	return set
}

func TestSkippedStepIsReportedNotCalled(t *testing.T) {
	// 落盘那一步只在调用方指定了落盘位置时才开着。没指定，它就是「本次不做」。
	for _, id := range []string{seed.IDMain, seed.IDClean} {
		r := run(t, id, Options{})
		step := outcome(t, r, steps.IDPublish)
		if step.State != StateSkipped {
			t.Fatalf("目录 %s：落盘的状态是 %s，应当是 %s（%v）",
				id, step.State, StateSkipped, step.Err)
		}
		if step.Note != "本次运行未启用" {
			t.Fatalf("目录 %s：落盘那一步说的是 %q", id, step.Note)
		}
		if step.Tries != 0 {
			t.Fatalf("目录 %s：落盘尝试了 %d 次，应当一次也没有", id, step.Tries)
		}
		if step.Err != nil {
			t.Fatalf("目录 %s：跳过一步不该带出失败：%v", id, step.Err)
		}
		if r.Written.Name != "" || r.Written.Bytes != 0 || r.Written.Lines != 0 {
			t.Fatalf("目录 %s：没落盘却留下了 %v", id, r.Written)
		}
	}
}

func TestSkippedStepDoesNotStopTheRun(t *testing.T) {
	r := run(t, seed.IDClean, Options{})
	if r.Err != nil {
		t.Fatalf("跳过一步不该让运行停下：%v", r.Err)
	}
	if !r.Ok() {
		t.Fatalf("运行应当跑到底")
	}
	if counts := r.Counts(); counts[StateNotRun] != 0 {
		t.Fatalf("有 %d 步没执行，跳过一步不该连累后面", counts[StateNotRun])
	}
	if counts := r.Counts(); counts[StateFailed] != 0 {
		t.Fatalf("有 %d 步失败，跳过不是失败", counts[StateFailed])
	}
	if err := r.Refusal(); err != nil {
		t.Fatalf("合规基线不该被拒收：%v", err)
	}
}

func TestSkippedStepsAreExactlyTheOnesThePlanSwitchedOff(t *testing.T) {
	cases := []struct {
		what      string
		stale     bool
		suppliers bool
		sink      string
	}{
		{"全开着，且要落盘", true, true, "报告.txt"},
		{"全开着，不落盘", true, true, ""},
		{"关掉落后档数", false, true, ""},
		{"关掉供应方名单", true, false, ""},
		{"两条规则都关掉", false, false, ""},
		{"两条规则都关掉，但要落盘", false, false, "报告.txt"},
	}
	for _, one := range cases {
		set := bare(t, seed.IDClean, one.stale, one.suppliers)
		opt := Options{}
		if one.sink != "" {
			opt.Sink = filepath.Join(t.TempDir(), one.sink)
		}
		r := took(t, one.what, func() *Run { return Do(set, opt) })

		want := map[string]bool{}
		for _, step := range steps.Skipped(set.Policy, opt.Sink) {
			want[step.ID] = true
		}
		got := map[string]bool{}
		for _, step := range r.Outcomes {
			if step.State == StateSkipped {
				got[step.Step.ID] = true
			}
		}
		if len(got) != len(want) {
			t.Fatalf("%s：跳过 %d 步，计划说该跳过 %d 步（%v）",
				one.what, len(got), len(want), stepStates(r))
		}
		for id := range want {
			if !got[id] {
				t.Fatalf("%s：%s 本该跳过，实际是 %v", one.what, id, stepStates(r))
			}
		}
		if r.Err != nil {
			t.Fatalf("%s：运行不该停在半路：%v", one.what, r.Err)
		}
	}
}

func TestSkippedStepStillAppearsInThePlanOrder(t *testing.T) {
	order := map[string]int{}
	for i, id := range steps.IDs() {
		order[id] = i
	}
	set := bare(t, seed.IDClean, false, false)
	r := took(t, "两条规则都关掉", func() *Run { return Do(set, Options{}) })
	if len(r.Outcomes) != steps.Count() {
		t.Fatalf("运行结果 %d 步，流水线共 %d 步：%v",
			len(r.Outcomes), steps.Count(), stepStates(r))
	}
	for i := 1; i < len(r.Outcomes); i++ {
		if order[r.Outcomes[i-1].Step.ID] > order[r.Outcomes[i].Step.ID] {
			t.Fatalf("运行结果没有按计划次序：%v", stepStates(r))
		}
	}
	seen := map[string]bool{}
	for _, one := range r.Outcomes {
		if seen[one.Step.ID] {
			t.Fatalf("%s 出现了两次：%v", one.Step.ID, stepStates(r))
		}
		seen[one.Step.ID] = true
	}
}

// 同一个阶段里，开着的和不做的挨在一起——这一半走的是并行那条路，它本来就照规矩
// 用了两值查表。这里特意指定了落盘位置，于是整条计划只有第 4 阶段里有不做的步骤，
// 所以这一条两边都过：它是对照，正好说明该照着它改的是另一半。
func TestSkippedStepsSitBesideTheirWorkingPeersInOneStage(t *testing.T) {
	set := bare(t, seed.IDClean, false, false)
	sink := filepath.Join(t.TempDir(), "报告.txt")
	r := took(t, "第四阶段一半开一半关", func() *Run { return Do(set, Options{Sink: sink}) })
	want := map[string]State{
		steps.IDLicense:  StateOk,
		steps.IDSeverity: StateOk,
		steps.IDStale:    StateSkipped,
		steps.IDSupplier: StateSkipped,
		steps.IDPublish:  StateOk,
	}
	for id, state := range want {
		got := outcome(t, r, id)
		if got.State != state {
			t.Fatalf("%s 的状态是 %s，应当是 %s（%v）", id, got.State, state, got.Err)
		}
	}
	if r.Err != nil {
		t.Fatalf("运行不该停在半路：%v", r.Err)
	}
	if got := len(r.Breaches); got != 0 {
		t.Fatalf("合规基线上不合规 %d 处，应当 0 处", got)
	}
}

func TestSkippedStepIsNotCountedAsDone(t *testing.T) {
	r := run(t, seed.IDClean, Options{})
	counts := r.Counts()
	if counts[StateSkipped] != 1 {
		t.Fatalf("跳过 %d 步，应当 1 步：%v", counts[StateSkipped], stepStates(r))
	}
	if r.Done() != steps.Count()-1 {
		t.Fatalf("完成 %d 步，应当 %d 步", r.Done(), steps.Count()-1)
	}
	if counts[StateOk] != r.Done() {
		t.Fatalf("完成 %d 步，状态账上却是 %d 步", r.Done(), counts[StateOk])
	}
}
