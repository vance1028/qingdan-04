// Command qingdan is a software bill of materials compliance pipeline.
//
// It works on the catalogues it ships with, so it needs no files and no network to be
// useful. Every subcommand writes a board to the standard output; a subcommand that
// cannot do what it was asked writes the failure to the standard error and leaves with
// the status that failure's kind stands for.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"qingdan/internal/errs"
	"qingdan/internal/parse"
	"qingdan/internal/publish"
	"qingdan/internal/report"
	"qingdan/internal/runner"
	"qingdan/internal/seed"
)

// Version is what the pipeline answers when asked.
const Version = "qingdan 1.0.0"

// ReportName is what a published run report is called.
const ReportName = "qingdan-report.txt"

// usage is the help board.
var usage = []string{
	"qingdan — 软件物料清单合规巡检流水线",
	"",
	"用法：qingdan <子命令> [选项]",
	"",
	"子命令：",
	"  version                        打印版本",
	"  help                           打印本说明",
	"  codes                          列出退出状态",
	"  catalogues                     列出内置目录",
	"  overview [-bill main]          目录概览",
	"  components [-bill main]        逐个列出组件",
	"  advisories [-bill main]        逐条列出公告及其判定",
	"  versions [-bill main]          现用版本与修复版本逐条比对",
	"  findings [-bill main]          命中的公告，含豁免与仍计",
	"  waivers [-bill main]           豁免清单及其状态",
	"  policy [-bill main]            当前生效的策略",
	"  steps                          列出流水线定义",
	"  plan [-bill main] [-publish]   列出本次会执行哪些步骤",
	"  run [-bill main] [-publish]    执行流水线",
	"      [-budget N] [-tries N]     作业预算与单步最多尝试次数",
	"",
	"退出状态：0 正常 1 内部错误 2 用法错误 3 找不到对象 4 解析失败 5 不满足策略 6 读写失败 7 预算用尽",
}

func main() {
	os.Exit(Run(os.Args[1:], os.Stdout, os.Stderr))
}

// Run does what the command line asks and hands back the status to leave with.
func Run(args []string, out, errOut io.Writer) int {
	lines, err := dispatch(args)
	for _, line := range lines {
		fmt.Fprintln(out, line)
	}
	if err != nil {
		fmt.Fprintln(errOut, err.Error())
		return errs.ExitOf(err)
	}
	return 0
}

// dispatch works out which board was asked for.
func dispatch(args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, errs.New(errs.CodeUsage, "没有给出子命令，可用的是 %s", strings.Join(names(), " "))
	}
	name, rest := args[0], args[1:]
	switch name {
	case "version":
		return []string{Version}, bare(name, rest)
	case "help":
		return usage, bare(name, rest)
	case "codes":
		return report.Codes(), bare(name, rest)
	case "steps":
		if err := bare(name, rest); err != nil {
			return nil, err
		}
		return report.Steps(), nil
	case "catalogues":
		if err := bare(name, rest); err != nil {
			return nil, err
		}
		all, err := seed.Library()
		if err != nil {
			return nil, err
		}
		return report.Catalogues(all), nil
	case "overview":
		return oneBill(name, rest, report.Overview)
	case "components":
		return oneBill(name, rest, report.Components)
	case "advisories":
		return oneBill(name, rest, report.Advisories)
	case "versions":
		return oneBill(name, rest, report.Versions)
	case "findings":
		return oneBill(name, rest, report.Findings)
	case "waivers":
		return oneBill(name, rest, report.Waivers)
	case "policy":
		return oneBill(name, rest, report.Policy)
	case "plan":
		return doPlan(rest)
	case "run":
		return doRun(rest)
	default:
		return nil, errs.New(errs.CodeUsage, "不认识的子命令 %q，可用的是 %s",
			name, strings.Join(names(), " "))
	}
}

// names lists every subcommand, in the order the help board lists them.
func names() []string {
	return []string{
		"version", "help", "codes", "catalogues", "overview", "components",
		"advisories", "versions", "findings", "waivers", "policy", "steps",
		"plan", "run",
	}
}

// bare refuses any option at all.
func bare(name string, rest []string) error {
	if len(rest) == 0 {
		return nil
	}
	return errs.New(errs.CodeUsage, "子命令 %s 不接受选项，却给了 %s", name, strings.Join(rest, " "))
}

// set builds a flag set that keeps its complaints to itself, so that every failure the
// pipeline reports goes through the one path.
func set(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parseFlags reads the options and turns any complaint into a usage failure.
func parseFlags(fs *flag.FlagSet, rest []string) error {
	if err := fs.Parse(rest); err != nil {
		return errs.Wrap(errs.CodeUsage, err, "子命令 %s 的选项无法解析", fs.Name())
	}
	if fs.NArg() > 0 {
		return errs.New(errs.CodeUsage, "子命令 %s 有多余的参数 %s",
			fs.Name(), strings.Join(fs.Args(), " "))
	}
	return nil
}

// oneBill runs a board that takes a single catalogue.
func oneBill(name string, rest []string, board func(parse.Set) []string) ([]string, error) {
	fs := set(name)
	which := fs.String("bill", seed.IDMain, "目录编号")
	if err := parseFlags(fs, rest); err != nil {
		return nil, err
	}
	one, err := seed.Find(*which)
	if err != nil {
		return nil, err
	}
	return board(one), nil
}

// doPlan lists what a run would do.
func doPlan(rest []string) ([]string, error) {
	fs := set("plan")
	which := fs.String("bill", seed.IDMain, "目录编号")
	sink := fs.Bool("publish", false, "把运行报告落盘")
	if err := parseFlags(fs, rest); err != nil {
		return nil, err
	}
	one, err := seed.Find(*which)
	if err != nil {
		return nil, err
	}
	where := ""
	if *sink {
		where = ReportName
	}
	return report.Plan(one, where), nil
}

// doRun executes the pipeline.
//
// Where the caller asked for the report to be written, it is written into a directory
// made for this run and removed again afterwards: the board prints the file's name and
// its counts, never the directory, so the output does not depend on where the run
// happened.
func doRun(rest []string) ([]string, error) {
	fs := set("run")
	which := fs.String("bill", seed.IDMain, "目录编号")
	sink := fs.Bool("publish", false, "把运行报告落盘")
	budget := fs.Int("budget", 0, "本次运行的作业预算，0 表示用默认值")
	tries := fs.Int("tries", 0, "单步最多尝试次数，0 表示用默认值")
	if err := parseFlags(fs, rest); err != nil {
		return nil, err
	}
	if *budget < 0 {
		return nil, errs.New(errs.CodeUsage, "-budget %d 不能是负数", *budget)
	}
	if *tries < 0 {
		return nil, errs.New(errs.CodeUsage, "-tries %d 不能是负数", *tries)
	}
	one, err := seed.Find(*which)
	if err != nil {
		return nil, err
	}

	opt := runner.Options{Budget: *budget, Tries: *tries}
	if *sink {
		dir, err := publish.Dir("qingdan-")
		if err != nil {
			return nil, err
		}
		defer publish.Drop(dir)
		opt.Sink = filepath.Join(dir, ReportName)
	}
	return report.Run(one, opt)
}
