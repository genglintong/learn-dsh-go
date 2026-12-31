package project

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"dsh-lesson/harness"
)

// Tool descriptions and guidance are part of the upstream model-facing
// interface. See THIRD_PARTY.md for attribution.
const patchDescription = "Create, update, delete, or move UTF-8 text files with one patch; prefer it over multiple edit calls when a change spans several files or separated regions."
const patchInput = "Patch text: start with *** Begin Patch and end with *** End Patch. Use *** Add File: path with + lines; *** Update File: path, optionally followed by *** Move to: path, with @@ or @@ context and space-prefixed context, + added, or - removed lines; *** End of File anchors the last hunk to the file end. Use *** Delete File: path to delete. Paths are relative to the Session working directory."
const PatchGuidance = "Prefer apply_patch over separate edit calls for changes across files or separated regions. Give every hunk enough surrounding context lines to match one place in the current file. The whole patch is checked first (syntax, hunk matching, missing files) and a rejected patch changes nothing; once applying starts, operations run in order, stop at the first failure, and are not rolled back, so re-read affected files before retrying when needed."

// Revisions always mean actual disk versions. Proposed content belongs to
// shadow, never to the session's record of files that the model has read.
type plan struct {
	access    Access
	observed  *Observations
	revisions map[string]os.FileInfo
	shadow    map[string]proposed
	remaining int
}

type proposed struct {
	present bool
	text    string
	crlf    bool
}

type instruction struct {
	operation
	body string
}

type refusal struct {
	index   int
	op      operation
	problem harness.ToolOutput
}

func refuse(rs []refusal) harness.ToolOutput {
	first := rs[0].problem
	var out strings.Builder
	fmt.Fprintf(&out, "Error: Patch rejected before any change (%d problems):", len(rs))
	for _, r := range rs {
		fmt.Fprintf(&out, "\n- operation %d (%s %s, patch line %d): %s", r.index+1, r.op.kind, r.op.path, r.op.line, reason(r.problem))
	}
	first.Text = out.String()
	return first
}
func reason(problem harness.ToolOutput) string {
	return strings.TrimPrefix(problem.Text, "Error: ")
}

func (s Session) patch(ctx context.Context, input string) harness.ToolOutput {
	if ctx.Err() != nil {
		return interrupted()
	}
	ops, err := parsePatch(input)
	if err != nil {
		out := fileFailure(err, "patch", "")
		if out.Code == "PATCH_SYNTAX" {
			out.ErrorName = "PatchToolError"
		}
		return out
	}
	s.Store.mu.Lock()
	defer s.Store.mu.Unlock()
	p := newPlan(s.Current(), s.Observed)
	batch, problems := p.preflight(ctx, ops)
	if ctx.Err() != nil {
		return interrupted()
	}
	if len(problems) != 0 {
		return refuse(problems)
	}
	return p.commit(ctx, batch)
}

func newPlan(a Access, o *Observations) *plan {
	return &plan{access: a, observed: o, revisions: map[string]os.FileInfo{}, shadow: map[string]proposed{}, remaining: 64 << 20}
}

func (p *plan) absolute(name string) (string, bool) {
	root, rel, ok := selectRoot(p.access, name)
	if !ok {
		return "", false
	}
	return filepath.Join(root, rel), true
}

func (p *plan) preflight(ctx context.Context, ops []operation) ([]instruction, []refusal) {
	var batch []instruction
	var refusals []refusal
	for i, op := range ops {
		if ctx.Err() != nil {
			break
		}
		absolute, ok := p.absolute(op.path)
		if ok {
			op.path = absolute
		}
		if ok && op.kind == "move" {
			op.dest, ok = p.absolute(op.dest)
		}
		if !ok || p.access.ReadOnly {
			refusals = append(refusals, refusal{i, op, denied()})
			continue
		}
		prepared, problem := p.simulate(op)
		if problem.Code != "" {
			refusals = append(refusals, refusal{i, op, problem})
			continue
		}
		batch = append(batch, prepared)
	}
	return batch, refusals
}

// Read a target once for its first operation. Later operations on the same
// path see the preceding admitted proposal, including a simulated deletion.
func (p *plan) inspect(path, verb string, read bool) (proposed, harness.ToolOutput) {
	var value proposed
	if v, ok := p.shadow[path]; ok {
		if !v.present && verb != "write" {
			return value, fail("FS_NOT_FOUND", fmt.Sprintf("cannot %s \"%s\": not found", verb, path))
		}
		return v, harness.ToolOutput{}
	}
	t, err := resolve(p.access, path, true)
	if err != nil {
		return value, fileFailure(err, verb, path)
	}
	defer t.root.Close()
	if prior, ok := p.revisions[path]; ok && !sameVersion(prior, t.info) {
		return value, stale(verb, path, t.info == nil)
	}
	p.revisions[path] = t.info
	if p.observed != nil {
		prev, known := p.observed.get(path)
		if prev == nil && ((!known && verb != "write") || t.info != nil) {
			return value, fail("FS_NOT_OBSERVED", fmt.Sprintf("cannot modify \"%s\": file has not been read — read the file, then retry", path))
		}
		if prev != nil && !sameVersion(prev, t.info) && (verb == "write" || t.info != nil) {
			return value, fail("FS_STALE_VERSION", fmt.Sprintf("cannot %s \"%s\": file changed since it was read", verb, path))
		}
	}
	if t.info == nil {
		if verb != "write" {
			return value, fail("FS_NOT_FOUND", fmt.Sprintf("cannot %s \"%s\": not found", verb, path))
		}
		return value, harness.ToolOutput{}
	}
	if !t.info.Mode().IsRegular() {
		return value, irregular("modify", path)
	}
	value.present = true
	if read {
		raw, err := t.original("patch", maxMutation)
		if err != nil {
			return value, fileFailure(err, "patch", path)
		}
		value.text = lf(raw)
		value.crlf = prefersCRLF(raw)
	}
	return value, harness.ToolOutput{}
}

// Only a completely accepted operation may change the shadow. Return every
// independent problem, with no mutation of the real filesystem or read set.
func (p *plan) simulate(op operation) (instruction, harness.ToolOutput) {
	ins := instruction{operation: op}
	if op.kind == "move" && op.path == op.dest {
		return ins, fail("FS_SAME_TARGET", fmt.Sprintf("cannot move \"%s\" to itself", op.path))
	}
	verb := op.kind
	switch verb {
	case "add":
		verb = "write"
	case "update":
		verb = "edit"
	}
	before, problem := p.inspect(op.path, verb, op.kind == "update" || op.kind == "move")
	if problem.Code != "" {
		return ins, problem
	}
	path := op.path
	after := proposed{present: true}
	switch op.kind {
	case "delete":
		p.shadow[path] = proposed{}
		return ins, harness.ToolOutput{}
	case "add":
		if len(op.added) > 0 {
			after.text = strings.Join(op.added, "\n") + "\n"
		}
	default:
		if op.kind == "move" {
			path = op.dest
			if _, problem := p.inspect(path, "write", false); problem.Code != "" {
				return ins, problem
			}
		}
		text, err := applyHunks(before.text, op.hunks, op.path)
		if err != nil {
			return ins, fileFailure(err, "patch", op.path)
		}
		after.text, after.crlf = text, before.crlf
	}
	ins.body = after.text
	if after.crlf {
		ins.body = strings.ReplaceAll(ins.body, "\n", "\r\n")
	}
	if len(ins.body) > min(maxMutation, p.remaining) {
		return ins, fileFailure(tooLarge, "patch", path)
	}
	p.remaining -= len(ins.body)
	if op.kind == "move" {
		p.shadow[op.path] = proposed{}
	}
	p.shadow[path] = after
	return ins, harness.ToolOutput{}
}
