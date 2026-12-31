package plugin

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"
)

// An omitted version part describes an interval. Its endpoints use "-0"
// so the first prerelease of the next series falls outside the interval.
// A complete version without a suffix, by contrast, names a stable release.
type rangePoint struct {
	numbers [3]uint64
	parts   int
	version string
}

var decimalPart = regexp.MustCompile("^(0|[1-9][0-9]*)$")

func parsePoint(raw string) (rangePoint, bool) {
	var p rangePoint
	raw = strings.TrimPrefix(raw, "v")
	if raw == "" || len(raw) > 256 {
		return p, false
	}
	core := raw
	if i := strings.IndexAny(core, "+-"); i >= 0 {
		core = core[:i]
	}
	parts := strings.Split(core, ".")
	if len(parts) > 3 {
		return p, false
	}
	for i, v := range parts {
		if v == "x" || v == "X" || v == "*" {
			continue
		}
		if p.parts != i || !decimalPart.MatchString(v) {
			return p, false
		}
		value, err := strconv.ParseUint(v, 10, 53)
		if err != nil {
			return p, false
		}
		p.numbers[i] = value
		p.parts++
	}
	if p.parts == 3 {
		p.version = versionKey(raw)
		return p, p.version != "" && strings.TrimPrefix(p.version, "v") == raw
	}
	if core != raw {
		return p, false
	}
	p.version = p.edge(-1)
	return p, true
}

func (p rangePoint) edge(bump int) string {
	n := p.numbers
	if bump >= 0 {
		n[bump]++
		for i := bump + 1; i < len(n); i++ {
			n[i] = 0
		}
	}
	return fmt.Sprintf("v%d.%d.%d-0", n[0], n[1], n[2])
}

func (p rangePoint) accepts(current, op string) bool {
	if p.parts == 0 {
		return op != "<" && op != ">"
	}
	c := semver.Compare(current, p.version)
	below := func(index int) bool { return semver.Compare(current, p.edge(index)) < 0 }
	switch op {
	case "~", "~>":
		return c >= 0 && below(min(p.parts-1, 1))
	case "^":
		index := 0
		for index+1 < p.parts && p.numbers[index] == 0 {
			index++
		}
		return c >= 0 && below(index)
	case ">=":
		return c >= 0
	case "<":
		return c < 0
	}
	if p.parts < 3 {
		switch op {
		case ">":
			return !below(p.parts - 1)
		case "<=":
			return below(p.parts - 1)
		default:
			return c >= 0 && below(p.parts-1)
		}
	}
	switch op {
	case ">":
		return c > 0
	case "<=":
		return c <= 0
	default:
		return c == 0
	}
}

var rangeOps = []string{"<=", ">=", "~>", "~", "^", "<", ">", "="}

func matchGroup(current, clause string) (bool, bool) {
	words := strings.Fields(clause)
	if len(words) == 3 && words[1] == "-" {
		a, ok := parsePoint(words[0])
		b, valid := parsePoint(words[2])
		if !ok || !valid {
			return false, false
		}
		lower := a.version
		if semver.Prerelease(lower) == "" {
			lower = a.edge(-1)
		}
		if a.parts != 0 && semver.Compare(current, lower) < 0 {
			return false, true
		}
		if b.parts == 0 {
			return true, true
		}
		if semver.Prerelease(b.version) != "" && b.parts == 3 {
			return semver.Compare(current, b.version) <= 0, true
		}
		return semver.Compare(current, b.edge(b.parts-1)) < 0, true
	}
	match := true
	for i := 0; i < len(words); i++ {
		value, op := words[i], ""
		for _, prefix := range rangeOps {
			if tail, found := strings.CutPrefix(value, prefix); found {
				value, op = tail, prefix
				if value == "" && i+1 < len(words) {
					i++
					value = words[i]
				}
				break
			}
		}
		point, ok := parsePoint(value)
		if !ok {
			return false, false
		}
		match = match && point.accepts(current, op)
	}
	return match, true
}

// Satisfies uses the host's include-prerelease semantics for npm ranges.
// Validate each alternative, even after a match, to reject malformed rules.
func Satisfies(runtimeVersion, requirement string) bool {
	key := versionKey(runtimeVersion)
	if key == "" || strings.TrimSpace(requirement) == "" || len(requirement) > 8192 {
		return false
	}
	accepted := false
	for branch := range strings.SplitSeq(requirement, "||") {
		matched, valid := matchGroup(key, branch)
		if !valid {
			return false
		}
		accepted = accepted || matched
	}
	return accepted
}
