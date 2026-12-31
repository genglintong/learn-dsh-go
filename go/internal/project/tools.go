// Package project provides local, cwd-bound file tools for the SDK. It owns
// no model client. All side effects go through an already-authorized Tool.
package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"dsh-lesson/harness"
)

// Config is the resolved tool-fs plugin. sdk-minimal without a patch has
// only ReadImage. Each explicit plugin config replaces its predecessor.
type Config struct {
	Read, ReadImage, Write, Edit, ApplyPatch          bool
	ReadLimit, MaxLineLength, MaxBytes, StreamMinSize int
}

func Defaults() Config {
	return Config{Read: true, ReadImage: true, Write: true, Edit: true, ApplyPatch: true, ReadLimit: 2000, MaxLineLength: 2000, MaxBytes: 50 << 10, StreamMinSize: 10 << 20}
}

// A Store belongs to one SDK server. Reads may overlap. Mutations across
// sessions must not both accept the same observed revision.
type Store struct{ mu sync.RWMutex }

// Observations are scoped to a live session and canonical target. They are
// deliberately not restored from the tool/result presentation metadata.
type Observations struct {
	mu   sync.Mutex
	seen map[string]os.FileInfo
}

func (o *Observations) get(path string) (os.FileInfo, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	info, ok := o.seen[path]
	return info, ok
}
func (o *Observations) set(path string, info os.FileInfo) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.seen == nil {
		o.seen = make(map[string]os.FileInfo)
	}
	o.seen[path] = info
}

// Access must carry the absolute, canonical directory recorded for this step.
type Access struct {
	Additional []string
	CWD        string
	ReadOnly   bool
}
type Session struct {
	// A permission decision returns a grant for one invocation. Never
	// install it in Current, which belongs to the entire session.
	PermissionFields map[string]any
	Permit           func(context.Context, string, string, map[string]any) (Access, *harness.ToolOutput)
	Store            *Store
	Observed         *Observations // nil when fs-observation-policy is absent
	DidWrite         func(string)  // direct write/edit publication, before result review
	Config           Config
	Current          func() Access
	ArchiveDir       func(string) string // read-only exception for this owner's recovery files
}

func fail(code harness.Code, message string) harness.ToolOutput {
	return harness.ToolOutput{Code: code, ErrorName: "FsError", OmitErrorReason: true, Text: "Error: " + message}
}
func denied() harness.ToolOutput {
	return fail("FS_PERMISSION_DENIED", "file access is outside the allowed project scope")
}
func interrupted() harness.ToolOutput {
	return harness.ToolOutput{Code: harness.ToolAborted, ErrorName: "AbortError", Text: "Error: tool call aborted"}
}
func invalid(message string) harness.ToolOutput {
	return harness.ToolOutput{Code: "INVALID_ARGS", ErrorName: "ToolArgsError", Text: "Error: invalid arguments: " + message, OmitErrorReason: true}
}

type filesystemError struct {
	code    harness.Code
	message string
}

func (e filesystemError) Error() string { return e.message }

func fileFailure(err error, verb, path string) harness.ToolOutput {
	var known filesystemError
	switch {
	case errors.As(err, &known):
		return fail(known.code, known.message)
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		return interrupted()
	case errors.Is(err, fs.ErrNotExist):
		return fail("FS_NOT_FOUND", fmt.Sprintf("cannot %s \"%s\": not found", verb, path))
	case errors.Is(err, fs.ErrPermission):
		return denied()
	default:
		return fail("FS_IO", fmt.Sprintf("cannot %s \"%s\": filesystem operation failed", verb, path))
	}
}

func (s Session) Tools() []harness.Tool {
	var tools []harness.Tool
	add := func(name, description string, props map[string]any, required []string) {
		if name != "read" && s.Permit != nil {
			for k, v := range s.PermissionFields {
				props[k] = v
			}
		}
		t := harness.Tool{Definition: harness.ToolDefinition{Type: "function", Function: harness.ToolSchema{Name: name, Description: description,
			Parameters: map[string]any{"type": "object", "properties": props, "required": required}}}}
		if name == "read" {
			t.ConcurrencySafe = func(any) bool { return true }
		}
		run := func(ctx context.Context, args map[string]any, callID string) harness.ToolOutput {
			for key := range args {
				if _, ok := props[key]; !ok {
					return invalid("unexpected argument " + key)
				}
			}
			owner := s
			if name != "read" && s.Permit != nil {
				access, reject := s.Permit(ctx, name, callID, args)
				if reject != nil {
					return *reject
				}
				if ctx.Err() != nil {
					return interrupted()
				}
				owner.Current = func() Access { return access }
			}
			if name == "apply_patch" {
				input, ok := args["input"].(string)
				if !ok {
					return invalid("input must be a string")
				}
				return owner.patch(ctx, input)
			}
			file, ok := args["file_path"].(string)
			if !ok || strings.TrimSpace(file) == "" {
				return invalid("file_path must be a non-empty string")
			}
			if ctx.Err() != nil {
				return interrupted()
			}
			switch name {
			case "read":
				return s.read(ctx, file, args)
			case "write":
				return owner.write(ctx, file, args)
			default:
				return owner.edit(ctx, file, args)
			}
		}
		t.RunContent = func(ctx context.Context, args map[string]any) harness.ToolOutput { return run(ctx, args, "") }
		if s.Permit != nil && name != "read" {
			t.RunCallContent = run
		}
		tools = append(tools, t)
	}
	field := func(kind, description string) map[string]string {
		return map[string]string{"type": kind, "description": description}
	}
	if s.Config.Read {
		add("read", "Read a UTF-8 text file and return line-numbered content.", map[string]any{
			"file_path": field("string", "Path to read, resolved by the filesystem backend."),
			"offset":    field("number", "1-based first line to return. Defaults to 1."),
			"limit":     field("number", fmt.Sprintf("Maximum number of lines to return. Defaults to %d.", s.Config.ReadLimit)),
		}, []string{"file_path"})
	}
	if s.Config.Write {
		add("write", "Create or fully replace a UTF-8 text file.", map[string]any{
			"file_path": field("string", "Path to write, resolved by the filesystem backend. Provide `file_path` before `content` in the arguments."),
			"content":   field("string", "Full UTF-8 text content to write."),
		}, []string{"file_path", "content"})
	}
	if s.Config.Edit {
		add("edit", "Edit an existing UTF-8 text file by replacing literal text.", map[string]any{
			"file_path":   field("string", "Path to edit, resolved by the filesystem backend. Provide `file_path` before `old_string` and `new_string` in the arguments."),
			"old_string":  field("string", "Literal text to replace."),
			"new_string":  field("string", "Literal replacement text. Use an empty string to delete the match."),
			"replace_all": field("boolean", "Replace all matches. Defaults to false; when false, old_string must appear exactly once."),
		}, []string{"file_path", "old_string", "new_string"})
	}
	if s.Config.ApplyPatch {
		add("apply_patch", patchDescription, map[string]any{"input": field("string", patchInput)}, []string{"input"})
	}
	return tools
}

// validatePath is a spelling check. os.Root is still required during actual
// I/O: resolving an absolute path once cannot pin its parent directories.
func validatePath(cwd, requested string) (string, bool) {
	if !filepath.IsAbs(cwd) || strings.ContainsAny(requested, "\x00\r\n") {
		return "", false
	}
	for _, part := range strings.Split(filepath.ToSlash(requested), "/") {
		if part == ".." {
			return "", false
		}
	}
	if filepath.IsAbs(requested) {
		rel, err := filepath.Rel(cwd, requested)
		if err != nil {
			return "", false
		}
		requested = rel
	}
	return filepath.Clean(requested), filepath.IsLocal(requested)
}

type target struct {
	root       *os.Root
	name, path string
	info       os.FileInfo
}

// selectRoot checks spelling first. An explicitly granted sibling may be
// addressed with leading ".." components. Never clean away a named ancestor
// before authorization: it might be a symlink. resolve reopens the chosen
// directory and verifies that it still denotes the same physical directory.
func selectRoot(a Access, name string) (string, string, bool) {
	rel, local := validatePath(a.CWD, name)
	if len(a.Additional) == 0 {
		return a.CWD, rel, local
	}
	if !filepath.IsAbs(a.CWD) || strings.ContainsAny(name, "\x00\r\n") {
		return "", "", false
	}
	absolute := filepath.IsAbs(name)
	named := absolute
	for _, part := range strings.Split(filepath.ToSlash(name), "/") {
		switch part {
		case "", ".":
		case "..":
			if named {
				return "", "", false
			}
		default:
			named = true
		}
	}
	path := name
	if !absolute {
		path = filepath.Join(a.CWD, name)
	}
	root := a.CWD
	for _, raw := range a.Additional {
		if !filepath.IsAbs(raw) {
			return "", "", false
		}
		physical, err := filepath.EvalSymlinks(raw)
		if err != nil {
			return "", "", false
		}
		delta, err := filepath.Rel(physical, raw)
		info, statErr := os.Stat(physical)
		if err != nil || delta != "." || statErr != nil || !info.IsDir() {
			return "", "", false
		}
		if !local {
			if child, ok := validatePath(physical, path); ok {
				root, rel, local = physical, child, true
			}
		}
	}
	return root, rel, local
}

// A failed resolution never pumps files through arbitrary host paths.
func resolve(a Access, name string, modify bool) (target, error) {
	cwd, rel, ok := selectRoot(a, name)
	a.CWD = cwd
	if !ok || (modify && a.ReadOnly) {
		return target{}, fs.ErrPermission
	}
	// An old canonical pathname may now name a link, including a link
	// in an ancestor. Check the opened directory against the spelling
	// captured by the SDK, not merely the components beneath the root.
	root, err := os.OpenRoot(a.CWD)
	if err != nil {
		return target{}, fs.ErrPermission
	}
	real, resolveErr := filepath.EvalSymlinks(a.CWD)
	held, rootErr := root.Stat(".")
	current, pathErr := os.Lstat(a.CWD)
	if resolveErr != nil || rootErr != nil || pathErr != nil || real != a.CWD || !current.IsDir() || !os.SameFile(held, current) {
		_ = root.Close()
		return target{}, fs.ErrPermission
	}
	t := target{root: root, name: rel, path: filepath.Join(a.CWD, rel)}
	prefix := ""
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		prefix = filepath.Join(prefix, part)
		cur, err := root.Lstat(prefix)
		if errors.Is(err, fs.ErrNotExist) {
			return t, nil
		}
		if err != nil || cur.Mode()&os.ModeSymlink != 0 {
			_ = root.Close()
			return target{}, fs.ErrPermission
		}
		if prefix == rel {
			t.info = cur
		} else if !cur.IsDir() {
			_ = root.Close()
			return target{}, filesystemError{"FS_NOT_FOUND", "a parent path segment is not a directory"}
		}
	}
	return t, nil
}

// Searchable permits a regular file, a directory, or a missing path (so that
// rg can report it). Search is never an observation for a subsequent write.
// rg reopens the path by name, so this guard is not an OS sandbox.
func Searchable(cwd, path string) bool {
	if path == "" {
		path = "."
	}
	t, err := resolve(Access{CWD: cwd}, path, false)
	if err != nil {
		return false
	}
	defer t.root.Close()
	return t.info == nil || t.info.IsDir() || t.info.Mode().IsRegular()
}
