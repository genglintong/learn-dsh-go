// Package launcher owns the argument prefix and boot-free profile inspection.
// It never imports a plugin to read a declaration.
package launcher

import (
	"errors"
	"slices"
	"strings"

	"dsh-lesson/internal/headless"
)

type Mode string

const (
	Run        Mode = ""
	Dump       Mode = "--dump-config"
	Defaults   Mode = "--dump-default-config"
	Schema     Mode = "--dump-config-schema"
	Help       Mode = "--help"
	Version    Mode = "--version"
	Plugin     Mode = "plugin"
	PluginHelp Mode = "plugin-help"
)

type Request struct {
	Name, From    string
	Mode          Mode
	Patches, Args []string
}

var invalid = errors.New("invalid_config")

// Keep the introductory course commands, including their own usage errors.
func Handles(args []string) bool {
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "run", "replay", "rpc", "attempts", "delegate", "fork", "fork-seed", "usage":
		return false
	}
	return true
}

// Parse stops permanently at the first application word. A value, even one
// starting with a dash, belongs to the preceding single-value option.
func Parse(args []string) (Request, error) {
	var req Request
	selected := false
	if tail, ok := headless.Split(args); ok {
		req.Name, selected, args = "headless", true, tail
	} else if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		if args[0] == "plugin" {
			return parsePlugin(args[1:])
		}
		args = append([]string{"--profile"}, args...)
	}
	var dumps []Mode
	for len(args) > 0 {
		word := args[0]
		args = args[1:]
		switch Mode(word) {
		case "-V", Version:
			req.Mode = Version
			return req, nil
		case Dump, Defaults, Schema:
			if !slices.Contains(dumps, Mode(word)) {
				dumps = append(dumps, Mode(word))
			}
			continue
		}
		key, value, joined := strings.Cut(word, "=")
		if key != "--profile" && key != "--from-default-profile" && key != "--patch" {
			req.Args = append([]string{word}, args...)
			break
		}
		if !joined {
			if len(args) == 0 {
				return req, errors.New(key + " requires an argument")
			}
			value, args = args[0], args[1:]
		}
		switch key {
		case "--profile":
			if selected {
				return req, errors.New("select a profile only once")
			}
			req.Name, selected = value, true
		case "--from-default-profile":
			if value == "" {
				return req, errors.New("--from-default-profile needs a name")
			}
			req.From = value
		case "--patch":
			if value == "" {
				return req, errors.New("--patch needs a path")
			}
			req.Patches = append(req.Patches, value)
		}
	}
	if !selected {
		if slices.Contains(req.Args, "-h") || slices.Contains(req.Args, "--help") {
			req.Mode = Help
			return req, nil
		}
		return req, errors.New("--profile <name> is required")
	}
	if req.Name == "" {
		return req, errors.New("--profile needs a name")
	}
	if strings.EqualFold(req.Name, "desktop") {
		return req, errors.New("desktop is managed exclusively by the Electron application")
	}
	return req, req.validateDump(dumps)
}

func (r *Request) validateDump(modes []Mode) error {
	if len(modes) == 0 {
		return nil
	}
	if len(modes) > 1 {
		return errors.New("--dump-config, --dump-default-config, and --dump-config-schema are mutually exclusive")
	}
	if len(r.Args) > 0 {
		return errors.New("config dumps take no app arguments")
	}
	if modes[0] == Defaults && len(r.Patches) > 0 {
		return errors.New("--dump-default-config prints the bundle layers and takes no --patch")
	}
	r.Mode = modes[0]
	return nil
}
