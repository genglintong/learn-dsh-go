package mcp

import (
	"context"
	"maps"
	"slices"
	"strings"
	"unicode/utf16"

	"dsh-lesson/harness"
	"dsh-lesson/internal/toolinput"
)

func (s *server) catalog(tools map[string]remoteTool) string {
	name := s.cfg.Name
	var rows []string
	for _, raw := range slices.Sorted(maps.Keys(tools)) {
		line, _, _ := strings.Cut(strings.TrimSpace(tools[raw].description), "\n")
		line = strings.Join(strings.Fields(line), " ")
		if units := utf16.Encode([]rune(line)); len(units) > s.cfg.Summary {
			cut := s.cfg.Summary - 3
			if utf16.IsSurrogate(rune(units[cut-1])) && units[cut-1] <= 0xdbff {
				cut--
			}
			line = string(utf16.Decode(units[:cut])) + "..."
		}
		row := "- " + raw
		if line != "" {
			row += ": " + line
		}
		rows = append(rows, row)
	}
	return "### On-demand tools from MCP server " + name + "\n\nThese tools are not in your tool list. Before calling one, load it with " + PublicName(name, "load_tools") + ".\n\n" + strings.Join(rows, "\n")
}

// No name becomes visible until every name in this call has been checked.
// A duplicate in the same request is not an earlier registration.
func load(name string, offered map[string]remoteTool, present map[string]bool, requested []string) harness.ToolOutput {
	reject := func(reason string) harness.ToolOutput {
		return harness.ToolOutput{IsError: true, Text: "Error: " + reason}
	}
	if len(requested) == 0 {
		return reject(PublicName(name, "load_tools") + " requires at least one tool name")
	}
	var unknown []string
	for _, raw := range requested {
		if _, ok := offered[raw]; !ok {
			unknown = append(unknown, `"`+raw+`"`)
		}
	}
	if len(unknown) > 0 {
		return reject("MCP server " + name + " does not offer " + strings.Join(unknown, ", ") + "; use names from its on-demand tool list")
	}
	var added, already, lines []string
	seen := map[string]bool{}
	for _, raw := range requested {
		if seen[raw] {
			continue
		}
		seen[raw] = true
		public := offered[raw].public
		if present[raw] {
			already = append(already, public)
		} else {
			present[raw] = true
			added = append(added, public)
		}
	}
	if len(added) > 0 {
		lines = append(lines, "Loaded: "+strings.Join(added, ", ")+".")
	}
	if len(already) > 0 {
		lines = append(lines, "Already loaded: "+strings.Join(already, ", ")+".")
	}
	return harness.ToolOutput{Text: strings.Join(lines, "\n")}
}

func (s *server) loader(agent string) harness.Tool {
	name := s.cfg.Name
	spec := toolinput.Spec{Name: PublicName(name, "load_tools"), Description: `Add tools from MCP server ` + name + ` to your tool list. The system prompt lists them under "On-demand tools from MCP server ` + name + `"`, Fields: []toolinput.Field{{Name: "tools", Kind: "strings", Description: "Tool names exactly as that list shows them.", Required: true}}}
	return spec.Tool(func(ctx context.Context, in fields) harness.ToolOutput {
		var requested []string
		for _, raw := range in["tools"].([]any) {
			requested = append(requested, raw.(string))
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.active == nil {
			return failure("MCP_SERVER_UNAVAILABLE", "MCP server disconnected")
		}
		if s.loaded[agent] == nil {
			s.loaded[agent] = map[string]bool{}
		}
		return load(name, s.active.tools, s.loaded[agent], requested)
	})
}
