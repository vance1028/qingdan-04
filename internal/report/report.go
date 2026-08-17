// Package report writes the boards the command line prints.
//
// Every board is a run of lines and nothing is written to a stream from here, so a
// board can be asserted line by line in a test. Nothing on a board is read off a clock:
// the windows come from the catalogue's own generation instant and the work board counts
// in ticks, so a board is the same on every run and on every machine.
package report

import (
	"fmt"
	"strings"

	"qingdan/internal/errs"
	"qingdan/internal/model"
	"qingdan/internal/parse"
	"qingdan/internal/policy"
	"qingdan/internal/resolve"
	"qingdan/internal/runner"
	"qingdan/internal/steps"
	"qingdan/internal/waive"
)

// Catalogues lists the library.
func Catalogues(all []parse.Set) []string {
	out := make([]string, 0, len(all)+1)
	out = append(out, fmt.Sprintf("目录 %d 份", len(all)))
	for _, set := range all {
		out = append(out, fmt.Sprintf("%-6s %-34s 组件 %2d 个 公告 %d 条 豁免 %d 条 镜像 %s 预热 %d 次 生成于 %s",
			set.Bill.ID, set.Bill.Product, set.Bill.Len(),
			len(set.Advisories), len(set.Waivers),
			set.Mirror.Name, set.Mirror.Cold, set.Bill.AnchorText()))
	}
	return out
}

// Overview is the headline board for one catalogue.
func Overview(set parse.Set) []string {
	findings := resolve.Run(set.Bill, set.Advisories)
	split := waive.Apply(findings, set.Waivers, set.Bill.Anchor)
	breaches := policy.Check(set.Bill, split.Live, set.Policy)
	out := make([]string, 0, 10)
	out = append(out, fmt.Sprintf("%s %s", set.Bill.ID, set.Bill.Product))
	out = append(out, fmt.Sprintf("生成于 %s 镜像 %s 预热 %d 次",
		set.Bill.AnchorText(), set.Mirror.Name, set.Mirror.Cold))
	out = append(out, fmt.Sprintf("组件 %d 个 直接依赖 %d 个 许可证 %d 种",
		set.Bill.Len(), set.Bill.Direct(), len(set.Bill.Licenses())))
	out = append(out, fmt.Sprintf("公告 %d 条 命中 %d 条 已修复 %d 条 不涉及 %d 条",
		len(set.Advisories), len(findings),
		len(resolve.Fixed(set.Bill, set.Advisories)),
		len(resolve.Absent(set.Bill, set.Advisories))))
	out = append(out, fmt.Sprintf("豁免 %d 条 仍计 %d 条 过期 %d 条 空转 %d 条",
		len(split.Waived), len(split.Live),
		len(waive.Expired(set.Waivers, set.Bill.Anchor)),
		len(waive.Idle(findings, set.Waivers, set.Bill.Anchor))))
	out = append(out, "按严重度 "+join(resolve.TallyLines(split.Live)))
	out = append(out, fmt.Sprintf("不合规 %d 处", len(breaches)))
	out = append(out, "按规则 "+join(policy.TallyLines(breaches)))
	if worst := resolve.Worst(split.Live); worst != "" {
		out = append(out, "最严重 "+worst.Name())
	} else {
		out = append(out, "最严重 无")
	}
	return out
}

// Components lists a bill component by component.
func Components(set parse.Set) []string {
	all := set.Bill.Clone().Components
	model.SortComponents(all)
	out := make([]string, 0, len(all)+1)
	out = append(out, fmt.Sprintf("%s 组件 %d 个 其中直接依赖 %d 个",
		set.Bill.ID, set.Bill.Len(), set.Bill.Direct()))
	for _, one := range all {
		out = append(out, fmt.Sprintf("%-14s %-8s %s %-13s %s",
			one.Name, one.Version, one.Kind.Name(), one.License, one.Supplier))
	}
	return out
}

// Advisories lists the advisories and what each one means for this bill.
func Advisories(set parse.Set) []string {
	all := make([]model.Advisory, len(set.Advisories))
	copy(all, set.Advisories)
	model.SortAdvisories(all)
	out := make([]string, 0, len(all)+1)
	out = append(out, fmt.Sprintf("%s 公告 %d 条", set.Bill.ID, len(all)))
	for _, one := range all {
		out = append(out, fmt.Sprintf("%s %-4s %-14s 引入 %-8s 修复 %-8s %s %s",
			one.ID, one.Severity.Name(), one.Component,
			one.Introduced, one.FixedIn, verdict(set, one), one.Title))
	}
	return out
}

// verdict says what one advisory means for this bill.
func verdict(set parse.Set, one model.Advisory) string {
	component, ok := set.Bill.Find(one.Component)
	if !ok {
		return "不涉及"
	}
	if one.Affects(component.Version) {
		return "受影响"
	}
	return "已修复"
}

// Versions pairs every advisory against the version the bill actually ships, which is
// the plainest place the ordering of two versions can be read off a board.
func Versions(set parse.Set) []string {
	all := make([]model.Advisory, len(set.Advisories))
	copy(all, set.Advisories)
	model.SortAdvisories(all)
	out := make([]string, 0, len(all)+1)
	out = append(out, fmt.Sprintf("%s 版本比对 %d 条", set.Bill.ID, len(all)))
	for _, one := range all {
		component, ok := set.Bill.Find(one.Component)
		if !ok {
			out = append(out, fmt.Sprintf("%s %-14s 清单未使用", one.ID, one.Component))
			continue
		}
		out = append(out, fmt.Sprintf("%s %-14s 现用 %-8s 修复于 %-8s 现用是否已达修复 %s 判定 %s",
			one.ID, one.Component, component.Version, one.FixedIn,
			yesNo(!one.Affects(component.Version)), verdict(set, one)))
	}
	return out
}

// Findings lists the advisories that apply, with the waivers taken off.
func Findings(set parse.Set) []string {
	findings := resolve.Run(set.Bill, set.Advisories)
	split := waive.Apply(findings, set.Waivers, set.Bill.Anchor)
	out := make([]string, 0, len(findings)+4)
	out = append(out, fmt.Sprintf("%s 命中 %d 条 豁免 %d 条 仍计 %d 条",
		set.Bill.ID, len(findings), len(split.Waived), len(split.Live)))
	out = append(out, "按严重度 "+join(resolve.TallyLines(split.Live)))
	for _, one := range split.Live {
		out = append(out, "仍计 "+one.Line())
	}
	for _, one := range split.Waived {
		out = append(out, "豁免 "+one.Line())
	}
	if len(findings) == 0 {
		out = append(out, "没有命中任何公告")
	}
	return out
}

// Waivers lists the waivers and where each one stands.
func Waivers(set parse.Set) []string {
	findings := resolve.Run(set.Bill, set.Advisories)
	expired := waive.Expired(set.Waivers, set.Bill.Anchor)
	idle := waive.Idle(findings, set.Waivers, set.Bill.Anchor)
	stale := map[string]bool{}
	for _, one := range expired {
		stale[one.ID] = true
	}
	spare := map[string]bool{}
	for _, one := range idle {
		spare[one.ID] = true
	}
	out := make([]string, 0, len(set.Waivers)+2)
	out = append(out, fmt.Sprintf("%s 豁免 %d 条 过期 %d 条 空转 %d 条",
		set.Bill.ID, len(set.Waivers), len(expired), len(idle)))
	for _, one := range set.Waivers {
		state := "在效"
		switch {
		case stale[one.ID]:
			state = "过期"
		case spare[one.ID]:
			state = "空转"
		}
		out = append(out, fmt.Sprintf("%s %s %-14s %s 至 %s 批准人 %s 理由 %s",
			one.ID, one.Advisory, one.Component, state, one.UntilText(), one.By, one.Reason))
	}
	if len(set.Waivers) == 0 {
		out = append(out, "没有豁免")
	}
	return out
}

// Policy prints the policy in force.
func Policy(set parse.Set) []string {
	p := set.Policy
	out := make([]string, 0, 8)
	out = append(out, fmt.Sprintf("%s 策略", set.Bill.ID))
	out = append(out, "禁用许可证 "+list(p.BannedLicenses))
	out = append(out, "允许的最高严重度 "+p.WorstAllowed.Name())
	if p.StaleMinor > 0 {
		out = append(out, fmt.Sprintf("允许落后 %d 档", p.StaleMinor))
	} else {
		out = append(out, "落后档数 不检查")
	}
	out = append(out, "备案供应方 "+list(p.KnownSuppliers))
	out = append(out, fmt.Sprintf("规则 %d 条 %s", len(policy.Rules()), ruleNames()))
	return out
}

// ruleNames writes every rule id and name.
func ruleNames() string {
	parts := make([]string, 0, 4)
	for _, one := range policy.Rules() {
		parts = append(parts, string(one)+" "+one.Name())
	}
	return strings.Join(parts, " / ")
}

// Steps lists the pipeline definition.
func Steps() []string {
	all := steps.Plan()
	out := make([]string, 0, len(all)+1)
	out = append(out, fmt.Sprintf("流水线 %d 步 分 %d 个阶段", len(all), len(steps.Stages())))
	for _, one := range all {
		out = append(out, one.Line(true))
	}
	return out
}

// Plan lists what a run over one catalogue would actually do.
func Plan(set parse.Set, sink string) []string {
	all := steps.Plan()
	on := steps.Enabled(set.Policy, sink)
	off := steps.Skipped(set.Policy, sink)
	live := map[string]bool{}
	for _, one := range on {
		live[one.ID] = true
	}
	out := make([]string, 0, len(all)+3)
	out = append(out, fmt.Sprintf("%s 计划 %d 步 启用 %d 步 跳过 %d 步",
		set.Bill.ID, len(all), len(on), len(off)))
	where := sink
	if where == "" {
		where = "（未指定，落盘步骤跳过）"
	}
	out = append(out, "落盘位置 "+where)
	for _, one := range all {
		out = append(out, one.Line(live[one.ID]))
	}
	return out
}

// Run executes the plan and writes the run report.
func Run(set parse.Set, opt runner.Options) ([]string, error) {
	r := runner.Do(set, opt)
	return runner.Report(r), r.Refusal()
}

// Codes lists the exit statuses the pipeline leaves with.
func Codes() []string {
	out := make([]string, 0, len(errs.Codes())+1)
	out = append(out, "退出状态")
	for _, code := range errs.Codes() {
		out = append(out, fmt.Sprintf("%-10s %d", string(code), errs.ExitOf(errs.Sentinel(code))))
	}
	return out
}

// join writes a run of counted lines for a sentence.
func join(all []string) string {
	if len(all) == 0 {
		return "（无）"
	}
	return strings.Join(all, " ")
}

// list writes a run of names for a sentence.
func list(all []string) string {
	if len(all) == 0 {
		return "（无）"
	}
	return strings.Join(all, "、")
}

// yesNo writes a boolean the way the boards write it.
func yesNo(v bool) string {
	if v {
		return "是"
	}
	return "否"
}
