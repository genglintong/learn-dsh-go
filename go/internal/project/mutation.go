package project

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"dsh-lesson/harness"
)

const maxMutation = 16 << 20
const diffBasisLimit = 10 << 20

func (s Session) write(ctx context.Context, path string, args map[string]any) harness.ToolOutput {
	text, ok := args["content"].(string)
	if !ok {
		return invalid("content must be a string")
	}
	return s.mutate(ctx, path, mutation{body: text})
}

func (s Session) edit(ctx context.Context, path string, args map[string]any) harness.ToolOutput {
	old, ok := args["old_string"].(string)
	if !ok || old == "" {
		return invalid("old_string must be a non-empty string")
	}
	next, ok := args["new_string"].(string)
	if !ok {
		return invalid("new_string must be a string")
	}
	if old == next {
		return invalid("old_string and new_string must differ")
	}
	all, ok := args["replace_all"].(bool)
	if _, has := args["replace_all"]; has && !ok {
		return invalid("replace_all must be a boolean")
	}
	return s.mutate(ctx, path, mutation{old: old, body: next, all: all})
}

type mutation struct {
	old, body string
	all       bool
}

func lf(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// Count non-overlapping literal matches before allocating the result. The
// replacement is user data: a dollar sign is never a capture substitution.
func Replace(text, old, next string, all bool, path string) (string, error) {
	old, next = lf(old), lf(next)
	if old == "" {
		return "", filesystemError{"FS_EDIT_NOT_FOUND", "old_string must be a non-empty string"}
	}
	count := strings.Count(text, old)
	if count == 0 {
		return "", filesystemError{"FS_EDIT_NOT_FOUND", fmt.Sprintf("old_string was not found in \"%s\"", path)}
	}
	if count > 1 && !all {
		return "", filesystemError{"FS_AMBIGUOUS_EDIT", fmt.Sprintf("old_string matched %d times in \"%s\"; provide a more specific old_string or set replace_all to true", count, path)}
	}
	if growth := len(next) - len(old); growth > 0 && count > (maxMutation-len(text))/growth {
		return "", tooLarge
	}
	return strings.ReplaceAll(text, old, next), nil
}

var tooLarge = filesystemError{"FS_TOO_LARGE", "file exceeds the local mutation budget"}

func prefersCRLF(raw string) bool {
	// The upstream local provider samples the first 4096 UTF-16 units.
	units, nl, pairs := 0, 0, 0
	var previous rune
	for _, r := range raw {
		if units >= 4096 {
			break
		}
		units++
		if r > 0xffff {
			units++
		}
		if r == '\n' {
			nl++
			if previous == '\r' {
				pairs++
			}
		}
		previous = r
	}
	return pairs > nl-pairs
}

func sameVersion(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return sameContentsInfo(a, b) && sameChangeTime(a, b)
}

func sameContentsInfo(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime() == b.ModTime() && a.Mode() == b.Mode()
}
func stale(verb, path string, missing bool) harness.ToolOutput {
	why := "file changed since it was read"
	if verb == "write" && missing {
		why = "file no longer exists"
	}
	return fail("FS_STALE_VERSION", fmt.Sprintf("cannot %s \"%s\": %s — re-read the file, then retry", verb, path, why))
}

// A write may create an unobserved file. Editing requires a positive read.
// The absence of a read is different from a read that observed absence.
func (s Session) guard(t target, verb string) harness.ToolOutput {
	if s.Observed != nil {
		prior, known := s.Observed.get(t.path)
		if prior == nil {
			if verb != "write" && known {
				return fileFailure(fs.ErrNotExist, verb, t.path)
			}
			if verb != "write" || t.info != nil {
				return fail("FS_NOT_OBSERVED", fmt.Sprintf("cannot modify \"%s\": file has not been read — read the file, then retry", t.path))
			}
		} else if !sameVersion(prior, t.info) {
			return stale(verb, t.path, t.info == nil)
		}
	}
	if t.info == nil && verb != "write" {
		return stale(verb, t.path, true)
	}
	if t.info != nil && !t.info.Mode().IsRegular() {
		return irregular(verb, t.path)
	}
	return harness.ToolOutput{}
}

func (t target) original(verb string, limit int) (string, error) {
	if t.info.Size() > int64(limit) {
		return "", tooLarge
	}
	f, err := t.openChecked()
	if err != nil {
		return "", err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return "", err
	}
	if len(raw) > limit {
		return "", tooLarge
	}
	problem := ""
	if bytes.IndexByte(raw, 0) >= 0 {
		problem = "binary file"
	} else if !utf8.Valid(raw) {
		problem = "invalid UTF-8 text"
	}
	if problem != "" {
		return "", filesystemError{"FS_NOT_TEXT", fmt.Sprintf("cannot %s \"%s\": %s", verb, t.path, problem)}
	}
	return strings.TrimPrefix(string(raw), "\ufeff"), nil
}

func (s Session) mutate(ctx context.Context, name string, m mutation) harness.ToolOutput {
	verb := "write"
	if m.old != "" {
		verb = "edit"
	}
	if len(m.body) > maxMutation {
		return fileFailure(tooLarge, verb, "")
	}
	access := s.Current()
	s.Store.mu.Lock()
	defer s.Store.mu.Unlock()
	if ctx.Err() != nil {
		return interrupted()
	}
	t, err := resolve(access, name, true)
	if err != nil {
		return fileFailure(err, verb, "")
	}
	defer t.root.Close()
	if problem := s.guard(t, verb); problem.Code != "" {
		return problem
	}

	var before string
	after, body := lf(m.body), m.body
	var compare bool
	if verb == "edit" {
		raw, err := t.original(verb, maxMutation)
		if err != nil {
			return fileFailure(err, verb, t.path)
		}
		before, compare = lf(raw), true
		after, err = Replace(before, m.old, m.body, m.all, t.path)
		if err != nil {
			return fileFailure(err, verb, t.path)
		}
		body = after
		if prefersCRLF(raw) {
			if strings.Count(after, "\n") > maxMutation-len(after) {
				return fileFailure(tooLarge, verb, t.path)
			}
			body = strings.ReplaceAll(after, "\n", "\r\n")
		}
	} else if t.info != nil && len(body) < diffBasisLimit {
		raw, err := t.original(verb, diffBasisLimit-1)
		if err == nil {
			before, compare = lf(raw), true
		}
	}
	var diffs = []Hunk{}
	if compare {
		diffs = Hunks(t.path, before, after)
	}
	meta := map[string]any{"path": t.path, "diffs": diffs}
	var text string
	if verb == "edit" {
		text = "The file " + t.path + " has been updated successfully."
		if m.all {
			text = "The file " + t.path + " has been updated. All occurrences were successfully replaced."
		}
	} else {
		op, summary := "create", "Created file"
		if t.info != nil {
			op, summary = "update", "Updated file"
		}
		text = envelope(t.path, summary)
		meta["operation"] = op
	}
	info, err := t.publish(ctx, body)
	if errors.Is(err, fs.ErrExist) {
		return stale(verb, t.path, false)
	}
	if err != nil {
		return fileFailure(err, verb, t.path)
	}
	if s.Observed != nil {
		s.Observed.set(t.path, info)
	}
	if s.DidWrite != nil {
		s.DidWrite(t.path)
	}
	return harness.ToolOutput{Meta: meta, Text: text}
}

// Publish one complete file from the same directory. The old name stays
// visible until rename. No-clobber creation uses link rather than a
// check-then-rename sequence. Pin the directory even during cleanup.
func (t target) publish(ctx context.Context, text string) (os.FileInfo, error) {
	return t.publishWithMode(ctx, text, t.info)
}
func (t target) publishWithMode(ctx context.Context, text string, inherit os.FileInfo) (os.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	parent, name := filepath.Dir(t.name), filepath.Base(t.name)
	if t.info == nil && parent != "." {
		if err := t.root.MkdirAll(parent, 0755); err != nil {
			return nil, err
		}
	}
	dir, err := t.root.OpenRoot(parent)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	tmp := ".dsh-" + rand.Text() + ".tmp"
	out, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = dir.Remove(tmp)
		}
	}()
	defer func() {
		if out != nil {
			_ = out.Close()
		}
	}()
	if _, err = out.WriteString(text); err != nil {
		return nil, err
	}
	if inherit != nil {
		if err = out.Chmod(inherit.Mode().Perm()); err != nil {
			return nil, err
		}
	}
	if err = out.Sync(); err != nil {
		return nil, err
	}
	written, err := out.Stat()
	if err != nil {
		return nil, err
	}
	err = out.Close()
	out = nil
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if t.info == nil {
		err = dir.Link(tmp, name)
	} else {
		current, e := dir.Lstat(name)
		if errors.Is(e, fs.ErrNotExist) || e == nil && !sameVersion(t.info, current) {
			return nil, fs.ErrExist
		}
		if e != nil {
			return nil, e
		}
		err = dir.Rename(tmp, name)
	}
	if err != nil {
		return nil, err
	}
	// Link, rename and removal of the temp name may all advance ctime.
	// Observe the final directory entry only after the last such operation.
	if t.info == nil {
		if err = dir.Remove(tmp); err != nil {
			return nil, err
		}
	}
	cleanup = false
	published, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !sameContentsInfo(written, published) {
		return nil, fs.ErrExist
	}
	return published, nil
}
