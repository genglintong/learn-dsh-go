//go:build !unix && !windows

package main

import (
	"context"

	"dsh-lesson/harness"
)

const sdkBashAvailable = false

type sdkBash struct{}

func (*sdkBash) close() error      { return nil }
func (*sdkBash) beginOpening()     {}
func (*sdkBash) hasActivity() bool { return false }

func (*sdkBash) run(context.Context, sdkBashConfig, string, []string, func() (string, string)) harness.ToolOutput {
	return harness.ToolOutput{Text: "tool_execution_failed", Code: "tool_execution_failed"}
}
