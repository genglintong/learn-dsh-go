package project

import (
	"slices"
	"strings"
)

type Hunk struct {
	Path    string  `json:"path"`
	OldText *string `json:"oldText"`
	NewText string  `json:"newText"`
}

func diffLines(s string) []string {
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func diffText(lines []string) string {
	return strings.TrimSuffix(strings.Join(lines, ""), "\n")
}

// Hunks emits presentation evidence, never instructions for a mutation.
// Match the middle by edit distance so a long unchanged span stays cheap.
func Hunks(path, before, after string) []Hunk {
	out := []Hunk{}
	if before == after {
		return out
	}
	if strings.Count(before, "\n") > 500000 || strings.Count(after, "\n") > 500000 {
		h := Hunk{Path: path, NewText: strings.TrimSuffix(after, "\n")}
		if before != "" {
			old := strings.TrimSuffix(before, "\n")
			h.OldText = &old
		}
		return []Hunk{h}
	}
	a, b := diffLines(before), diffLines(after)
	appendHunk := func(i, j, u, v int) {
		h := Hunk{Path: path, NewText: diffText(b[j:v])}
		if i < u {
			old := diffText(a[i:u])
			h.OldText = &old
		}
		out = append(out, h)
	}
	i, j := 0, 0
	for i < len(a) && j < len(b) && a[i] == b[j] {
		i++
		j++
	}
	endA, endB := len(a), len(b)
	for endA > i && endB > j && a[endA-1] == b[endB-1] {
		endA--
		endB--
	}
	const padding = 3
	firstA, firstB := max(0, i-padding), max(0, j-padding)
	for _, span := range alignedRuns(a[i:endA], b[j:endB]) {
		if span.size <= 2*padding {
			continue
		}
		x, y := span.a+i, span.b+j
		appendHunk(firstA, firstB, x+padding, y+padding)
		firstA, firstB = x+span.size-padding, y+span.size-padding
	}
	appendHunk(firstA, firstB, min(len(a), endA+padding), min(len(b), endB+padding))
	return out
}

type run struct{ a, b, size int }

// alignedRuns walks Myers' edit graph. Layer d covers all paths using d
// edits. Slot i is the furthest row in a reached with i deletions and
// d-i insertions. A row determines its column (row - 2*i + d).
// A dense rewrite beyond the work budget simply yields a single hunk.
func alignedRuns(a, b []string) []run {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	const maxEdits = 512
	if len(a)-len(b) > maxEdits || len(b)-len(a) > maxEdits {
		return nil
	}
	// Callers have removed the common prefix.
	layers := [][]int{{0}}
	comparisons := 0
	deleted := func(prev []int, i int) bool { return i > 0 && (i == len(prev) || prev[i-1] >= prev[i]) }
	for d := 1; d <= min(maxEdits, len(a)+len(b)); d++ {
		prev := layers[d-1]
		cur := make([]int, d+1)
		for i := 0; i <= d; i++ {
			var x int
			if deleted(prev, i) {
				x = prev[i-1] + 1
			} else {
				x = prev[i]
			}
			y := x - 2*i + d
			for x < len(a) && y < len(b) && a[x] == b[y] {
				comparisons++
				if comparisons > 4<<20 {
					return nil
				}
				x++
				y++
			}
			cur[i] = x
			if x != len(a) || y != len(b) {
				continue
			}
			var spans []run
			for step := d; step > 0; step-- {
				layer := layers[step-1]
				drop := deleted(layer, i)
				if drop {
					i--
				}
				from := layer[i]
				size := x - from
				if drop {
					size--
				}
				if size > 0 {
					spans = append(spans, run{x - size, y - size, size})
				}
				x, y = from, from-2*i+step-1
			}
			slices.Reverse(spans)
			return spans
		}
		layers = append(layers, cur)
	}
	return nil
}
