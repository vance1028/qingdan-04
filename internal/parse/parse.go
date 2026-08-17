// Package parse reads a catalogue: a bill of materials together with the advisories,
// waivers and policy the pipeline judges it against.
//
// The text is one record per line, fields separated by a vertical bar, the first field
// naming the kind of record. Blank lines and lines beginning with # are ignored.
// Anything the pipeline cannot make sense of is a parse failure that names the line it
// happened on, because whoever is fixing a catalogue by hand needs the line number
// more than anything else.
package parse

import (
	"strconv"
	"strings"
	"time"

	"qingdan/internal/errs"
	"qingdan/internal/model"
	"qingdan/internal/ver"
)

// StampLayout is how an instant is written in a catalogue.
const StampLayout = "2006-01-02 15:04:05 -07:00"

// Set is everything one catalogue holds.
type Set struct {
	// Bill is the bill of materials.
	Bill model.Bill
	// Advisories are the published problems, in the order the catalogue lists them.
	Advisories []model.Advisory
	// Waivers are the accepted advisories.
	Waivers []model.Waiver
	// Policy is what the bill has to satisfy.
	Policy model.Policy
	// Mirror is the advisory feed mirror the run reads through.
	Mirror model.Mirror
}

// Stamp reads an instant.
func Stamp(value string) (time.Time, error) {
	raw := strings.TrimSpace(value)
	when, err := time.Parse(StampLayout, raw)
	if err != nil {
		return time.Time{}, errs.Wrap(errs.CodeParse, err, "时刻 %q 无法解析", raw)
	}
	return when, nil
}

// row is one record with the line it came from.
type row struct {
	at     int
	fields []string
}

// rows cuts a body into records, dropping blanks and comments.
func rows(body string) []row {
	out := make([]row, 0, 16)
	for i, raw := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, "|")
		fields := make([]string, 0, len(parts))
		for _, part := range parts {
			fields = append(fields, strings.TrimSpace(part))
		}
		out = append(out, row{at: i + 1, fields: fields})
	}
	return out
}

// want checks that a record has exactly the number of fields it should.
func want(one row, n int) error {
	if len(one.fields) == n {
		return nil
	}
	return errs.New(errs.CodeParse,
		"第 %d 行的 %s 记录有 %d 个字段，应当有 %d 个",
		one.at, one.fields[0], len(one.fields), n)
}

// Read reads a whole catalogue.
func Read(id, body string) (Set, error) {
	out := Set{Bill: model.Bill{ID: id}, Policy: model.Policy{ID: id}}
	seenProduct := false
	seenGenerated := false

	for _, one := range rows(body) {
		switch one.fields[0] {
		case "product":
			if err := want(one, 2); err != nil {
				return Set{}, err
			}
			out.Bill.Product = one.fields[1]
			seenProduct = true
		case "generated":
			if err := want(one, 2); err != nil {
				return Set{}, err
			}
			when, err := Stamp(one.fields[1])
			if err != nil {
				return Set{}, errs.Wrap(errs.CodeParse, err, "第 %d 行的生成时刻无法解析", one.at)
			}
			out.Bill.Anchor = when
			seenGenerated = true
		case "component":
			component, err := readComponent(one)
			if err != nil {
				return Set{}, err
			}
			out.Bill.Components = append(out.Bill.Components, component)
		case "advisory":
			advisory, err := readAdvisory(one)
			if err != nil {
				return Set{}, err
			}
			out.Advisories = append(out.Advisories, advisory)
		case "waiver":
			waiver, err := readWaiver(one)
			if err != nil {
				return Set{}, err
			}
			out.Waivers = append(out.Waivers, waiver)
		case "ban":
			if err := want(one, 2); err != nil {
				return Set{}, err
			}
			out.Policy.BannedLicenses = append(out.Policy.BannedLicenses, one.fields[1])
		case "worst":
			if err := want(one, 2); err != nil {
				return Set{}, err
			}
			severity := model.Severity(one.fields[1])
			if !severity.Known() {
				return Set{}, errs.New(errs.CodeParse,
					"第 %d 行的严重度 %q 不是已知的一档", one.at, one.fields[1])
			}
			out.Policy.WorstAllowed = severity
		case "stale":
			if err := want(one, 2); err != nil {
				return Set{}, err
			}
			n, err := strconv.Atoi(one.fields[1])
			if err != nil || n < 0 {
				return Set{}, errs.New(errs.CodeParse,
					"第 %d 行的落后档数 %q 不是非负整数", one.at, one.fields[1])
			}
			out.Policy.StaleMinor = n
		case "supplier":
			if err := want(one, 2); err != nil {
				return Set{}, err
			}
			out.Policy.KnownSuppliers = append(out.Policy.KnownSuppliers, one.fields[1])
		case "mirror":
			if err := want(one, 3); err != nil {
				return Set{}, err
			}
			cold, err := strconv.Atoi(one.fields[2])
			if err != nil || cold < 0 {
				return Set{}, errs.New(errs.CodeParse,
					"第 %d 行镜像的预热次数 %q 不是非负整数", one.at, one.fields[2])
			}
			out.Mirror = model.Mirror{Name: one.fields[1], Cold: cold}
		default:
			return Set{}, errs.New(errs.CodeParse,
				"第 %d 行的记录类型 %q 不认识", one.at, one.fields[0])
		}
	}

	if !seenProduct {
		return Set{}, errs.New(errs.CodeParse, "目录 %s 没有 product 记录", id)
	}
	if !seenGenerated {
		return Set{}, errs.New(errs.CodeParse, "目录 %s 没有 generated 记录", id)
	}
	if len(out.Bill.Components) == 0 {
		return Set{}, errs.New(errs.CodeParse, "目录 %s 一个组件也没有", id)
	}
	if !out.Policy.WorstAllowed.Known() {
		out.Policy.WorstAllowed = model.SeverityCritical
	}
	if out.Mirror.Name == "" {
		out.Mirror = model.Mirror{Name: "local", Cold: 0}
	}
	return out, nil
}

// readComponent reads one component record.
func readComponent(one row) (model.Component, error) {
	if err := want(one, 6); err != nil {
		return model.Component{}, err
	}
	version, err := ver.Parse(one.fields[2])
	if err != nil {
		return model.Component{}, errs.Wrap(errs.CodeParse, err,
			"第 %d 行组件 %s 的版本号无法解析", one.at, one.fields[1])
	}
	kind := model.Kind(one.fields[3])
	if kind != model.KindDirect && kind != model.KindIndirect {
		return model.Component{}, errs.New(errs.CodeParse,
			"第 %d 行组件 %s 的依赖类型 %q 不认识", one.at, one.fields[1], one.fields[3])
	}
	if one.fields[1] == "" {
		return model.Component{}, errs.New(errs.CodeParse, "第 %d 行的组件名为空", one.at)
	}
	return model.Component{
		Name:     one.fields[1],
		Version:  version,
		Kind:     kind,
		License:  one.fields[4],
		Supplier: one.fields[5],
	}, nil
}

// readAdvisory reads one advisory record.
func readAdvisory(one row) (model.Advisory, error) {
	if err := want(one, 7); err != nil {
		return model.Advisory{}, err
	}
	introduced, err := ver.Parse(one.fields[3])
	if err != nil {
		return model.Advisory{}, errs.Wrap(errs.CodeParse, err,
			"第 %d 行公告 %s 的引入版本无法解析", one.at, one.fields[1])
	}
	fixed, err := ver.Parse(one.fields[4])
	if err != nil {
		return model.Advisory{}, errs.Wrap(errs.CodeParse, err,
			"第 %d 行公告 %s 的修复版本无法解析", one.at, one.fields[1])
	}
	severity := model.Severity(one.fields[5])
	if !severity.Known() {
		return model.Advisory{}, errs.New(errs.CodeParse,
			"第 %d 行公告 %s 的严重度 %q 不是已知的一档", one.at, one.fields[1], one.fields[5])
	}
	if ver.Below(fixed, introduced) {
		return model.Advisory{}, errs.New(errs.CodeParse,
			"第 %d 行公告 %s 的修复版本 %s 低于引入版本 %s",
			one.at, one.fields[1], fixed, introduced)
	}
	return model.Advisory{
		ID:         one.fields[1],
		Component:  one.fields[2],
		Introduced: introduced,
		FixedIn:    fixed,
		Severity:   severity,
		Title:      one.fields[6],
	}, nil
}

// readWaiver reads one waiver record.
func readWaiver(one row) (model.Waiver, error) {
	if err := want(one, 7); err != nil {
		return model.Waiver{}, err
	}
	until, err := Stamp(one.fields[4])
	if err != nil {
		return model.Waiver{}, errs.Wrap(errs.CodeParse, err,
			"第 %d 行豁免 %s 的截止时刻无法解析", one.at, one.fields[1])
	}
	return model.Waiver{
		ID:        one.fields[1],
		Advisory:  one.fields[2],
		Component: one.fields[3],
		Until:     until,
		By:        one.fields[5],
		Reason:    one.fields[6],
	}, nil
}
