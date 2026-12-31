package search

import (
	"context"
	"fmt"

	"dsh-lesson/harness"
	"dsh-lesson/internal/project"
)

// Public tool and guidance strings follow the pinned DSH protocol.
const (
	GlobGuidance = "Use the glob tool — not shell find — to discover files by path pattern."
	GrepGuidance = "Use the grep tool — not shell grep or rg — to search file contents. Use read on a matched file when you need surrounding context."
)

func (c Config) schema(name string) harness.ToolDefinition {
	str := func(desc string) any { return map[string]any{"type": "string", "description": desc} }
	model := harness.ToolSchema{Name: name}
	// Preserve the order seen by the model. encoding/json sorts map keys.
	type properties struct {
		Pattern any `json:"pattern"`
		Path    any `json:"path"`
		Include any `json:"include,omitempty"`
	}
	var props properties
	if name == "glob" {
		large := "keeps the first paths"
		if c.Sample {
			large = "is sampled across top-level entries"
		}
		model.Description = fmt.Sprintf("Find files, not directories, whose paths match a glob pattern, including hidden and ignored files. Returns up to %d paths in modification-time order; a larger result %s and reports where the complete list was saved.", c.Paths, large)
		props = properties{
			Pattern: str("Glob pattern to match file paths against (e.g. \"**/*.ts\", \"src/**/*.test.js\"). A pattern with no \"/\" matches the basename at any depth, so \"*\" and \"*.ts\" both search the whole tree; include a separator to anchor the depth."),
			Path:    str("Directory to search in. Defaults to the session workspace; a relative path resolves against it."),
		}
	} else {
		model.Description = fmt.Sprintf("Search file contents with a ripgrep regular expression. Returns matching lines with line numbers, grouped by file. Returns up to %d matches; a larger result reports where the complete match list was saved.", c.Matches)
		props = properties{
			Pattern: str("Regular expression to search for (ripgrep syntax)."),
			Path:    str("File or directory to search. Defaults to the session workspace; a relative path resolves against it."),
			Include: str("One glob filter for which files to search (e.g. \"*.ts\", \"*.{js,jsx}\"). Not a list; negation is not supported."),
		}
	}
	model.Parameters = map[string]any{"type": "object", "properties": props, "required": []string{"pattern"}}
	return harness.ToolDefinition{Type: "function", Function: model}
}

func (c Config) Tools(cwd func() string) []harness.Tool {
	var result []harness.Tool
	for _, name := range []string{"glob", "grep"} {
		result = append(result, harness.Tool{
			TimeoutMS: c.TimeoutMS, Definition: c.schema(name), ConcurrencySafe: func(any) bool { return true },
			RunContent: func(ctx context.Context, args map[string]any) harness.ToolOutput {
				in, why := Parse(name, args)
				if why != "" {
					return harness.ToolOutput{Code: "INVALID_ARGS", ErrorName: "ToolArgsError", Text: "Error: invalid arguments: " + why, OmitErrorReason: true}
				}
				directory := cwd()
				scope := directory
				if name == "grep" && c.ArchiveDir != nil {
					if archive := c.ArchiveDir(in.Path); archive != "" {
						scope = archive
					}
				}
				if !project.Searchable(scope, in.Path) {
					return harness.ToolOutput{Code: "FS_PERMISSION_DENIED", ErrorName: "FsError", Text: "Error: file access is outside the allowed project scope", OmitErrorReason: true}
				}
				return c.execute(ctx, name, directory, in)
			},
		})
	}
	return result
}
