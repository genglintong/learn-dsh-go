package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/appspec"
	"dsh-lesson/internal/toolinput"
	"dsh-lesson/internal/workflow"
)

func (s *sdkSession) presentTool() harness.Tool {
	def := appspec.Definition("present")
	return harness.Tool{Definition: def, RunContent: func(ctx context.Context, args map[string]any) harness.ToolOutput {
		// Validate the whole shape before asking the filesystem about any path.
		if reason := workflow.Check(def.Function.Parameters, args, ""); reason != "" {
			return toolinput.Invalid(reason)
		}
		rows := args["files"].([]any)
		if ceiling := s.runtime.desktop.maxFiles; len(rows) == 0 || len(rows) > ceiling {
			return toolinput.Invalid(fmt.Sprintf("present accepts 1 to %d files", ceiling))
		}
		s.mu.Lock()
		cwd := s.directory.current
		s.mu.Unlock()
		return collectPresentation(ctx, cwd, rows)
	}}
}

func collectPresentation(ctx context.Context, cwd string, rows []any) harness.ToolOutput {
	files := make([]map[string]any, 0, len(rows))
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		item := row.(map[string]any)
		name := item["path"].(string)
		if strings.TrimSpace(name) == "" {
			return toolinput.Invalid("present requires a non-empty file path")
		}
		if ctx.Err() != nil {
			return *sdkGateError("AbortError", "ABORTED", "tool call aborted")
		}
		candidate := name
		if !filepath.IsAbs(name) {
			candidate = filepath.Join(cwd, name)
		}
		path := filepath.Clean(candidate)
		missing := func() harness.ToolOutput {
			return *sdkGateError("FsError", "FS_NOT_FOUND", fmt.Sprintf("Cannot present %s: file not found. Check the path, create the file if needed, and retry.", name))
		}
		notFile := func() harness.ToolOutput {
			return *sdkGateError("FsError", "FS_NOT_REGULAR_FILE", fmt.Sprintf("Cannot present %s: not a regular file", name))
		}
		stat, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return missing()
		}
		if err != nil || !stat.Mode().IsRegular() {
			return notFile()
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return missing()
		}
		target, err := os.Stat(resolved)
		if err != nil {
			return missing()
		}
		if !target.Mode().IsRegular() || !os.SameFile(stat, target) {
			return notFile()
		}
		entry := map[string]any{"path": resolved}
		if description, present := item["description"]; present {
			entry["description"] = description
		}
		files = append(files, entry)
		lines = append(lines, "Presented "+resolved)
	}
	if ctx.Err() != nil {
		return *sdkGateError("AbortError", "ABORTED", "tool call aborted")
	}
	// Publish only if post-tool review accepts the entire result.
	return harness.ToolOutput{Text: strings.Join(lines, "\n"), Meta: map[string]any{"presented": files}}
}
