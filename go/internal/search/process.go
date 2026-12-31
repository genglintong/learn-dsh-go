package search

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"dsh-lesson/harness"
)

// Keep draining a full pipe. Stopping Read at the display limit can leave
// the child blocked in Write and turn a size error into a timeout.
type capture struct {
	data  []byte
	limit int
	lossy bool
	tail  bool
}

func (b *capture) Write(chunk []byte) (int, error) {
	n := len(chunk)
	if excess := n - (b.limit - len(b.data)); excess > 0 {
		b.lossy = true
		if !b.tail {
			chunk = chunk[:n-excess]
		} else if n >= b.limit {
			b.data = b.data[:0]
			chunk = chunk[n-b.limit:]
		} else {
			b.data = b.data[:copy(b.data, b.data[excess:])]
		}
	}
	b.data = append(b.data, chunk...)
	return n, nil
}

func executable() string {
	if override := os.Getenv("DSH_RG_PATH"); override != "" {
		if !filepath.IsAbs(override) {
			return ""
		}
		return override
	}
	// Search the host's PATH, never a model-supplied working directory.
	path, err := exec.LookPath("rg")
	if err != nil || !filepath.IsAbs(path) {
		return ""
	}
	return path
}
func failure(code harness.Code, message string) harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: " + message, Code: code, ErrorName: "SearchError", OmitErrorReason: true}
}

func classify(tool string, exit int, stderr capture) harness.ToolOutput {
	detail := strings.TrimSpace(string(bytes.ToValidUTF8(stderr.data, []byte("�"))))
	if detail != "" && stderr.lossy {
		detail += " [stderr truncated]"
	}
	lower := strings.ToLower(detail)
	if strings.Contains(lower, "regex parse error") || strings.Contains(lower, "error parsing glob") {
		return failure("SEARCH_INVALID_PATTERN", tool+" pattern rejected by ripgrep: "+detail)
	}
	msg := fmt.Sprintf("%s search failed (exit %d)", tool, exit)
	if detail != "" {
		msg += ": " + detail
	}
	return failure("SEARCH_FAILED", msg)
}
func (c Config) execute(parent context.Context, tool, cwd string, in Input) harness.ToolOutput {
	ctx := parent
	stdout := capture{limit: c.RawBytes}
	stderr := capture{limit: c.StderrBytes, tail: true}
	cmd := exec.CommandContext(ctx, executable(), Args(tool, in)...)
	cmd.Dir = cwd
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Env = []string{"LC_ALL=C"}
	if root := os.Getenv("SystemRoot"); root != "" {
		cmd.Env = append(cmd.Env, "SystemRoot="+root)
	}
	cmd.Cancel = func() error {
		if err := cmd.Process.Signal(os.Interrupt); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
	cmd.WaitDelay = time.Duration(c.GraceMS) * time.Millisecond
	err := cmd.Run()
	if parent.Err() == context.Canceled {
		return harness.ToolOutput{Code: harness.ToolAborted, Text: "Error: tool call aborted"}
	}
	if ctx.Err() != nil {
		return failure("SEARCH_ABORTED", tool+" was aborted before completion (tool timeout or caller cancellation)")
	}
	if err != nil {
		var status *exec.ExitError
		if !errors.As(err, &status) {
			return failure("SEARCH_FAILED", tool+" could not start its search command (ripgrep launch failed)")
		}
		if name := killedBy(status.ProcessState); name != "" {
			return failure("SEARCH_FAILED", tool+" search command was killed by signal "+name)
		}
		if status.ExitCode() != 1 {
			return classify(tool, status.ExitCode(), stderr)
		}
	}
	// Never return a partial line or an incomplete set as a complete result.
	if stdout.lossy {
		return failure("SEARCH_RAW_OUTPUT_OVERFLOW", fmt.Sprintf("%s produced more raw output than the subprocess seam retained within the %d-byte cap; narrow pattern, path, or include and retry", tool, c.RawBytes))
	}
	raw := string(bytes.ToValidUTF8(stdout.data, []byte("�")))
	if len(raw) > c.RawBytes {
		return failure("SEARCH_RAW_OUTPUT_OVERFLOW", fmt.Sprintf("%s produced %d bytes of raw output, over the %d-byte cap; narrow pattern, path, or include and retry", tool, len(raw), c.RawBytes))
	}
	if err != nil {
		raw = ""
	}
	if tool == "glob" {
		return c.glob(raw, cwd, in.Path)
	}
	return c.grep(raw, cwd)
}
