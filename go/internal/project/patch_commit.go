package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"dsh-lesson/harness"
)

func (p *plan) live(path string) (target, harness.ToolOutput) {
	t, err := resolve(p.access, path, true)
	if err != nil {
		return target{}, fileFailure(err, "patch", path)
	}
	if prior, ok := p.revisions[path]; !ok || !sameVersion(prior, t.info) {
		t.root.Close()
		return target{}, stale("patch", path, t.info == nil)
	}
	return t, harness.ToolOutput{}
}
func (p *plan) record(path string, info os.FileInfo) {
	p.revisions[path] = info
	if p.observed != nil {
		p.observed.set(path, info)
	}
}

func basis(t target, limit int) *string {
	if t.info == nil {
		return nil
	}
	raw, err := t.original("patch", limit)
	if err != nil {
		return nil
	}
	text := lf(raw)
	return &text
}

func (p *plan) remove(t target) harness.ToolOutput {
	now, err := t.root.Lstat(t.name)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !sameVersion(now, t.info) {
		return stale("delete", t.path, now == nil)
	}
	if err != nil {
		return fileFailure(err, "delete", t.path)
	}
	if err = t.root.Remove(t.name); err != nil {
		return fileFailure(err, "delete", t.path)
	}
	p.record(t.path, nil)
	return harness.ToolOutput{}
}

// A move has two observable effects. Report the destination even if the
// source is concurrently modified and can no longer be removed safely.
func (p *plan) execute(ctx context.Context, ins instruction, changes *[]Hunk) (bool, harness.ToolOutput) {
	source, problem := p.live(ins.path)
	if problem.Code != "" {
		return false, problem
	}
	defer source.root.Close()
	var removed *string
	if ins.kind == "delete" || ins.kind == "move" {
		removed = basis(source, diffBasisLimit-1)
	}
	moved := false
	if ins.kind != "delete" {
		dest := source
		if ins.kind == "move" {
			dest, problem = p.live(ins.dest)
			if problem.Code != "" {
				return false, problem
			}
			defer dest.root.Close()
		}
		var before *string
		if ins.kind == "update" {
			before = basis(dest, maxMutation)
		} else if len(ins.body) < diffBasisLimit {
			before = basis(dest, diffBasisLimit-1)
		}
		info, err := dest.publishWithMode(ctx, ins.body, source.info)
		if errors.Is(err, fs.ErrExist) {
			return false, stale("patch", dest.path, false)
		}
		if err != nil {
			return false, fileFailure(err, "patch", dest.path)
		}
		p.record(dest.path, info)
		if before != nil {
			*changes = append(*changes, Hunks(dest.path, *before, lf(ins.body))...)
		}
		moved = ins.kind == "move"
	}
	if ins.kind == "delete" || moved {
		if !moved && ctx.Err() != nil {
			return false, interrupted()
		}
		if problem = p.remove(source); problem.Code != "" {
			return moved, problem
		}
		if removed != nil {
			*changes = append(*changes, Hunk{Path: source.path, OldText: removed})
		}
	}
	return false, harness.ToolOutput{}
}

func completedLines(done []instruction) []string {
	var added, modified, deleted []string
	for _, ins := range done {
		switch ins.kind {
		case "add":
			added = append(added, "A "+ins.path)
		case "delete":
			deleted = append(deleted, "D "+ins.path)
		case "move":
			modified = append(modified, "M "+ins.dest)
		default:
			modified = append(modified, "M "+ins.path)
		}
	}
	return append(append(added, modified...), deleted...)
}

func stoppedLines(all []instruction, i int, partial bool, problem harness.ToolOutput) []string {
	lines := []string{fmt.Sprintf("Patch stopped after %d of %d operations.", i, len(all))}
	if i > 0 {
		lines = append(lines, "Completed:")
		lines = append(lines, completedLines(all[:i])...)
	}
	ins := all[i]
	target := ins.path
	if ins.dest != "" {
		target += " -> " + ins.dest
	}
	lines = append(lines, "Failed:", fmt.Sprintf("- operation %d (%s %s, patch line %d): %s", i+1, ins.kind, target, ins.line, reason(problem)))
	if partial {
		lines = append(lines, fmt.Sprintf("  destination %s was written; source %s remains", ins.dest, ins.path))
	}
	if i+1 < len(all) {
		lines = append(lines, "Not executed:")
	}
	for j := i + 1; j < len(all); j++ {
		lines = append(lines, fmt.Sprintf("- operation %d (%s %s)", j+1, all[j].kind, all[j].path))
	}
	return lines
}

func (p *plan) commit(ctx context.Context, batch []instruction) harness.ToolOutput {
	changes := []Hunk{}
	result := func(lines []string, stopped bool) harness.ToolOutput {
		return harness.ToolOutput{Text: strings.Join(lines, "\n"), Meta: map[string]any{"stopped": stopped, "diffs": changes}}
	}
	if len(batch) == 0 {
		return result([]string{"Success. No operations in patch."}, false)
	}
	for i, ins := range batch {
		if ctx.Err() != nil {
			if i == 0 {
				return interrupted()
			}
			return result(stoppedLines(batch, i, false, interrupted()), true)
		}
		partial, problem := p.execute(ctx, ins, &changes)
		if problem.Code == "" {
			continue
		}
		if i == 0 && !partial {
			return refuse([]refusal{{i, ins.operation, problem}})
		}
		return result(stoppedLines(batch, i, partial, problem), true)
	}
	return result(append([]string{"Success. Updated the following files:"}, completedLines(batch)...), false)
}
