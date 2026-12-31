package learn

import (
	"slices"
	"strings"
)

func PresetDelegates(tools []string) string {
	var choices []string
	for _, tool := range []string{"subagent", "subagent_fork"} {
		if slices.Contains(tools, tool) {
			choices = append(choices, tool)
		}
	}
	return strings.Join(choices, " 或 ")
}
