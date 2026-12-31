package launcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"dsh-lesson/internal/plugin"
)

const usage = `Usage: dsh [--profile] <name> [options] [app-args...]
       dsh plugin --profile <name> <command> [args...]

  --patch <path>                 add a YAML patch (repeatable)
  --from-default-profile <name>  replace a custom profile with a shipped template
  --dump-default-config          show bundle layers only
  --dump-config                  show composed YAML with origins
  --dump-config-schema           show JSON Schema and completeness
  -V, --version                  show the DSH compatibility version

Inspect acp, headless, sdk, sdk-minimal or web. Run headless or sdk-minimal.
The launcher stops at the first application argument. See headless --help.
`

type BootFunc func(Start) int

func Execute(argv []string, home string, out, diagnostic io.Writer, boot BootFunc) int {
	fail := func(e error) int { fmt.Fprintln(diagnostic, "dsh:", e); return 1 }
	req, e := Parse(argv)
	if e != nil {
		return fail(e)
	}
	switch req.Mode {
	case Help:
		fmt.Fprint(out, usage)
		return 0
	case PluginHelp:
		fmt.Fprint(out, pluginUsage)
		return 0
	case Version:
		fmt.Fprintln(out, plugin.RuntimeVersion)
		return 0
	}
	if req.Name == "lesson-controller" && req.From == "" && req.Mode == Run {
		return boot(Start{Runtime: req.Name, Paths: req.Patches, Args: req.Args})
	}
	// A course SDK without a configured home remains ephemeral. It must not
	// inherit ambient settings or create persistent state in the user's HOME.
	if home == "" && req.Mode == Run && req.Name == "sdk-minimal" && req.From == "" {
		return boot(Start{Runtime: req.Name, Paths: req.Patches, Args: req.Args})
	}
	if home == "" {
		root, e := os.UserHomeDir()
		if e != nil {
			return fail(invalid)
		}
		home = filepath.Join(root, ".dsh-lesson")
	}
	home, e = filepath.Abs(home)
	if e != nil {
		return fail(invalid)
	}
	if req.Mode == Plugin {
		return req.manage(home, out, diagnostic)
	}
	selected, e := req.Prepare(home)
	if e != nil {
		return fail(e)
	}
	if req.Mode == Run {
		start, skipped, warnings, e := selected.startup(home)
		if e != nil {
			return fail(e)
		}
		for range skipped {
			fmt.Fprintln(diagnostic, "dsh: skipped unavailable profile bundle")
		}
		for range warnings {
			fmt.Fprintln(diagnostic, "dsh: skipped unmatched bundle patch")
		}
		start.Paths, e = OverlayPaths(selected.Dir, home, req.Patches, false)
		if e != nil {
			return fail(e)
		}
		start.Args = req.Args
		if start.Runtime == "sdk" || start.Runtime == "web" {
			layers, _, layerErr := selected.Layers(home, req)
			if layerErr != nil {
				return fail(layerErr)
			}
			for _, row := range Compose(layers).Entries {
				start.Entries = append(start.Entries, Row{"id": row["id"], "name": row["name"], "disabled": row["disabled"], "group": row["group"]})
			}
		}
		return boot(start)
	}
	layers, skipped, e := selected.Layers(home, req)
	if e != nil {
		return fail(invalid)
	}
	tree := Compose(layers)
	for range skipped {
		fmt.Fprintln(diagnostic, "dsh: skipped unavailable profile bundle")
	}
	if req.Mode == Schema {
		cwd, e := os.Getwd()
		if e != nil {
			return fail(invalid)
		}
		doc, notes, complete, e := buildSchema(req.Name, home, cwd, selected, tree, skipped)
		if e != nil {
			return fail(invalid)
		}
		return emitSchema(out, diagnostic, doc, notes, complete)
	}
	data, e := renderGroups(tree)
	if e != nil {
		return fail(invalid)
	}
	for _, w := range tree.Warnings {
		fmt.Fprintf(diagnostic, "dsh: [%s] %s\n", w.Label, w.Message)
	}
	if _, e = io.WriteString(out, data); e != nil {
		return fail(errors.New("output failed"))
	}
	return 0
}

// Incomplete does not mean empty. Consumers get the document and also
// an unambiguous process status, including for lossy projections.
func emitSchema(out, diagnostic io.Writer, doc Row, notes []Diagnostic, complete bool) int {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if encoder.Encode(doc) != nil {
		return 1
	}
	for _, n := range notes {
		suffix := ""
		if n.Path != "" {
			suffix = " [" + n.Path + "]"
		}
		fmt.Fprintf(diagnostic, "dsh: %s:%s %s\n", n.Level, suffix, n.Message)
	}
	if !complete {
		return 1
	}
	return 0
}
