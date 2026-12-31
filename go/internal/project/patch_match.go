package project

// Match DSH's LF-normalized text interface. For the grammar and lineage
// of these matching rules, see THIRD_PARTY.md and licenses/fs-patch.txt.

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
)

func normalizeLine(line string, pass int) string {
	switch pass {
	case 0:
		return line
	case 1:
		return strings.TrimRightFunc(line, unicode.IsSpace)
	case 2:
		return strings.TrimSpace(line)
	default:
		return strings.Map(func(r rune) rune {
			switch {
			case r >= 0x2010 && r <= 0x2015 || r == 0x2212:
				return '-'
			case r >= 0x2018 && r <= 0x201b:
				return '\''
			case r >= 0x201c && r <= 0x201f:
				return '"'
			case r == 0xa0 || r >= 0x2002 && r <= 0x200a || r == 0x202f || r == 0x205f || r == 0x3000:
				return ' '
			}
			return r
		}, strings.TrimSpace(line))
	}
}

// A pass over the entire remaining file precedes the next relaxation.
// The EOF marker forces the tail candidate, even if it precedes start.
func seek(lines, pattern []string, start int, eof bool) int {
	if len(pattern) == 0 {
		return start
	}
	if len(pattern) > len(lines) {
		return -1
	}
	if eof {
		start = len(lines) - len(pattern)
	}
	for pass := 0; pass < 4; pass++ {
		if index := matchSequence(lines[start:], pattern, pass); index >= 0 {
			return start + index
		}
	}
	return -1
}

// Fall back to the longest matched prefix on repeated context lines,
// so a 1,000-line hunk is not rescanned at every candidate position.
func matchSequence(lines, pattern []string, pass int) int {
	want := make([]string, len(pattern))
	for i, s := range pattern {
		want[i] = normalizeLine(s, pass)
	}
	prefix := make([]int, len(want))
	advance := func(n int, line string) int {
		for n > 0 && want[n] != line {
			n = prefix[n-1]
		}
		if want[n] == line {
			n++
		}
		return n
	}
	for i := 1; i < len(want); i++ {
		prefix[i] = advance(prefix[i-1], want[i])
	}
	n := 0
	for i, line := range lines {
		n = advance(n, normalizeLine(line, pass))
		if n == len(want) {
			return i + 1 - n
		}
	}
	return -1
}

func mismatch(path string, line int, stage string, sample string) error {
	if chars := []rune(sample); len(chars) > 80 {
		sample = string(chars[:80]) + "…"
	}
	return filesystemError{"FS_PATCH_MISMATCH", fmt.Sprintf("cannot patch \"%s\": hunk at patch line %d (%s) does not match — %s", path, line, stage, sample)}
}

type replacement struct {
	start, count int
	lines        []string
}

func withoutLastEmpty(lines []string) []string {
	if len(lines) != 0 && lines[len(lines)-1] == "" {
		return lines[:len(lines)-1]
	}
	return lines
}

// Each hunk searches the same original text. Publishing a half-applied string
// here would also let later hunks accidentally match a line the model invented.
func applyHunks(before string, hunks []patchHunk, path string) (string, error) {
	if len(before) > maxMutation || strings.Count(before, "\n") > 500000 || len(hunks) > 4096 {
		return "", tooLarge
	}
	lines := withoutLastEmpty(strings.Split(before, "\n"))
	changes := make([]replacement, 0, len(hunks))
	cursor := 0
	for _, h := range hunks {
		if h.context != "" {
			at := seek(lines, []string{h.context}, cursor, false)
			if at < 0 {
				return "", mismatch(path, h.line, "context", h.context)
			}
			cursor = at + 1
		}
		old, next := h.old, h.next
		if len(old) == 0 {
			changes = append(changes, replacement{len(withoutLastEmpty(lines)), 0, next})
			continue
		}
		at := seek(lines, old, cursor, h.eof)
		if at < 0 && old[len(old)-1] == "" {
			old, next = withoutLastEmpty(old), withoutLastEmpty(next)
			at = seek(lines, old, cursor, h.eof)
		}
		if at < 0 {
			return "", mismatch(path, h.line, "oldLines", h.old[0])
		}
		changes = append(changes, replacement{at, len(old), next})
		cursor = at + len(old)
	}
	// Hunk positions refer to the input. A stable, right-to-left splice
	// keeps offsets valid and preserves the order of co-located insertions.
	sort.SliceStable(changes, func(i, j int) bool { return changes[i].start < changes[j].start })
	for _, c := range slices.Backward(changes) {
		end := min(len(lines), c.start+c.count)
		lines = slices.Replace(lines, c.start, end, c.lines...)
	}
	if len(lines) > 0 && lines[len(lines)-1] != "" {
		lines = append(lines, "")
	}
	after := strings.Join(lines, "\n")
	if len(after) > maxMutation {
		return "", tooLarge
	}
	return after, nil
}
