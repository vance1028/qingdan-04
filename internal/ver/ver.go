// Package ver reads and orders the versions a bill of materials names.
//
// A version is three numbers and an optional pre-release tag, written
// MAJOR.MINOR.PATCH or MAJOR.MINOR.PATCH-TAG. Ordering is by the three numbers, each
// compared **as a number**, and only then by the tag: a release with a tag sits below
// the same three numbers without one, because a pre-release comes before the release
// it leads up to. Comparing the versions as the text they were written in is a
// different order and a wrong one - written out, 1.10.0 sits below 1.9.0 and 10.0.0
// sits below 2.0.0, because the second character decides it. Every "is this at least
// that" question in the pipeline goes through here, so an order that is wrong here is
// wrong everywhere: a dependency already past the version that fixes an advisory
// would still be reported as exposed.
package ver

import (
	"strconv"
	"strings"

	"qingdan/internal/errs"
)

// Version is one version of one component.
type Version struct {
	// Major, Minor and Patch are the three numbers, in order.
	Major int
	Minor int
	Patch int
	// Tag is the pre-release tag, or "" for a plain release.
	Tag string
	// Raw is the text the version was written as.
	Raw string
}

// Zero is the version that sits below every other, used where a bill names none.
var Zero = Version{Raw: "0.0.0"}

// Parse reads one version.
func Parse(text string) (Version, error) {
	raw := strings.TrimSpace(text)
	if raw == "" {
		return Version{}, errs.New(errs.CodeParse, "版本号为空")
	}
	// A leading v is common in tags and means nothing here.
	body := strings.TrimPrefix(raw, "v")
	tag := ""
	if at := strings.IndexByte(body, '-'); at >= 0 {
		tag = body[at+1:]
		body = body[:at]
		if tag == "" {
			return Version{}, errs.New(errs.CodeParse, "版本号 %q 的预发布标记为空", raw)
		}
	}
	parts := strings.Split(body, ".")
	if len(parts) != 3 {
		return Version{}, errs.New(errs.CodeParse, "版本号 %q 不是三段", raw)
	}
	numbers := make([]int, 0, 3)
	for i, part := range parts {
		n, err := number(part)
		if err != nil {
			return Version{}, errs.Wrap(errs.CodeParse, err, "版本号 %q 的第 %d 段无法解析", raw, i+1)
		}
		numbers = append(numbers, n)
	}
	return Version{
		Major: numbers[0],
		Minor: numbers[1],
		Patch: numbers[2],
		Tag:   tag,
		Raw:   raw,
	}, nil
}

// number reads a run of decimal digits with no leading zero padding.
func number(text string) (int, error) {
	if text == "" {
		return 0, errs.New(errs.CodeParse, "缺少数字")
	}
	if len(text) > 1 && text[0] == '0' {
		return 0, errs.New(errs.CodeParse, "%q 有多余的前导零", text)
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return 0, errs.New(errs.CodeParse, "%q 含有非数字字符", text)
		}
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return 0, errs.Wrap(errs.CodeParse, err, "%q 不是整数", text)
	}
	return n, nil
}

// MustParse reads a version the caller knows is well formed, for tables written by
// hand inside the pipeline.
func MustParse(text string) Version {
	one, err := Parse(text)
	if err != nil {
		return Version{Raw: text}
	}
	return one
}

// String writes the version back the way it is ordered, not the way it was written.
func (v Version) String() string {
	out := strconv.Itoa(v.Major) + "." + strconv.Itoa(v.Minor) + "." + strconv.Itoa(v.Patch)
	if v.Tag != "" {
		out += "-" + v.Tag
	}
	return out
}

// Pre reports whether the version is a pre-release.
func (v Version) Pre() bool {
	return v.Tag != ""
}

// Compare orders two versions: -1 when a sits below b, 0 when they are the same
// version, 1 when a sits above b.
//
// The three numbers are compared as numbers, one after another, and the tag only
// decides a tie: no tag sits above a tag, and two tags fall back to their text.
func Compare(a, b Version) int {
	if a.Major != b.Major {
		return sign(a.Major - b.Major)
	}
	if a.Minor != b.Minor {
		return sign(a.Minor - b.Minor)
	}
	if a.Patch != b.Patch {
		return sign(a.Patch - b.Patch)
	}
	switch {
	case a.Tag == b.Tag:
		return 0
	case a.Tag == "":
		return 1
	case b.Tag == "":
		return -1
	case a.Tag < b.Tag:
		return -1
	default:
		return 1
	}
}

// sign turns a difference into -1, 0 or 1.
func sign(d int) int {
	switch {
	case d < 0:
		return -1
	case d > 0:
		return 1
	default:
		return 0
	}
}

// Less reports whether a sits below b.
func Less(a, b Version) bool {
	return Compare(a, b) < 0
}

// Same reports whether the two are the same version.
func Same(a, b Version) bool {
	return Compare(a, b) == 0
}

// AtLeast reports whether v is the floor or above it, which is the question every
// "has this been fixed yet" check asks.
func AtLeast(v, floor Version) bool {
	return Compare(v, floor) >= 0
}

// Below reports whether v sits below the floor.
func Below(v, floor Version) bool {
	return Compare(v, floor) < 0
}

// Sort puts a run of versions in order, lowest first.
func Sort(all []Version) {
	for i := 1; i < len(all); i++ {
		one := all[i]
		j := i - 1
		for j >= 0 && Compare(all[j], one) > 0 {
			all[j+1] = all[j]
			j--
		}
		all[j+1] = one
	}
}

// Highest is the version that sits above all the others.
func Highest(all []Version) (Version, bool) {
	if len(all) == 0 {
		return Version{}, false
	}
	best := all[0]
	for _, one := range all[1:] {
		if Compare(one, best) > 0 {
			best = one
		}
	}
	return best, true
}

// Behind is how many minor steps v sits below the floor, 0 when it is at or above it.
//
// This is what the staleness rule counts, so it is counted on the numbers and never
// on the text.
func Behind(v, floor Version) int {
	if AtLeast(v, floor) {
		return 0
	}
	if v.Major != floor.Major {
		return (floor.Major-v.Major)*100 + (floor.Minor - v.Minor)
	}
	return floor.Minor - v.Minor
}
