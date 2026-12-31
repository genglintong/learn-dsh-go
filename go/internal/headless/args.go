// Package headless implements the one-shot task boundary. A task and its
// event stream belong to this invocation, not to the entire session history.
package headless

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
)

const Help = `Usage: dsh --profile headless [options] [task...]

Answer one task and exit. Send the answer to stdout and diagnostics to stderr.
Join task words with spaces. Pass - or omit the task to read stdin.

  --json                       emit one JSON object per line
  --session-id <id>            continue a saved session in its original directory
  --permission-mode <preset>   read-only, workspace-write or danger-full-access
  --approval-policy <policy>   ask or never, applied after the permission preset
  --add-dir <path>             additional absolute writable root (repeatable)
  -h, --help                   show this help

  dsh headless --json "check stock"
  dsh --profile headless --patch ./extra.yml -
`

const Required = "a task is required, for example: dsh --profile headless \"run the tests\""

type Options struct {
	Help, JSON, Pipe                      bool
	Patches, Roots                        []string
	SessionID, Permission, Approval, Task string
}

func Split(args []string) (rest []string, ok bool) {
	if len(args) > 0 && (args[0] == "headless" || args[0] == "--profile=headless") {
		return args[1:], true
	}
	if len(args) > 1 && args[0] == "--profile" && args[1] == "headless" {
		return args[2:], true
	}
	return nil, false
}

var optionNames = map[string]string{
	"--session-id": "id", "--permission-mode": "preset", "--approval-policy": "policy", "--add-dir": "path", "--patch": "path",
}

// JSONRequested must work even if parsing later fails. A value which
// happens to be spelled --json and the text after -- are not switches.
func JSONRequested(args []string) bool {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
			return false
		case "--json":
			return true
		}
		if _, ok := optionNames[args[i]]; ok {
			i++
		}
	}
	return false
}

func Parse(args []string, tty bool) (options Options, err error) {
	options.JSON = JSONRequested(args)
	var words []string
	app := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			words = append(words, args[i+1:]...)
			break
		}
		if arg == "--help" || arg == "-h" {
			options.Help = true
			return
		}
		if arg == "--json" {
			app = true
			options.JSON = true
			continue
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			app = true
			words = append(words, arg)
			continue
		}
		key, value, joined := strings.Cut(arg, "=")
		param, known := optionNames[key]
		if !known || key == "--patch" && app {
			return options, errors.New("unknown option")
		}
		if !joined {
			i++
			if i >= len(args) {
				return options, fmt.Errorf("option '%s <%s>' argument missing", key, param)
			}
			value = args[i]
		}
		if key == "--patch" {
			if value == "" {
				return options, errors.New("--patch needs a path")
			}
			options.Patches = append(options.Patches, value)
			continue
		}
		app = true
		switch key {
		case "--session-id":
			if strings.TrimSpace(value) == "" {
				return options, errors.New("--session-id requires a non-empty session id")
			}
			options.SessionID = value
		case "--permission-mode":
			options.Permission = strings.TrimSpace(value)
			if options.Permission == "" {
				return options, errors.New("--permission-mode requires a non-empty preset name")
			}
		case "--approval-policy":
			if value != "ask" && value != "never" {
				return options, errors.New("invalid approval policy. Allowed choices are ask, never.")
			}
			options.Approval = value
		case "--add-dir":
			if !filepath.IsAbs(value) || strings.ContainsRune(value, 0) {
				return options, errors.New("--add-dir requires an absolute directory path in the execution environment")
			}
			if !slices.Contains(options.Roots, value) {
				options.Roots = append(options.Roots, value)
			}
		}
	}
	if len(words) > 1 && slices.Contains(words, "-") {
		return options, errors.New("`-` must be the only task argument")
	}
	options.Task = strings.Join(words, " ")
	if strings.TrimSpace(options.Task) == "" && (len(words) > 0 || tty) {
		return options, errors.New(Required)
	}
	options.Pipe = len(words) == 0 || options.Task == "-"
	return
}

// Read the pipe only after checking the requested execution policy. Keep
// whitespace intact so a task passed through a pipe round-trips exactly.
func (o Options) ReadTask(in io.Reader) (string, error) {
	if !o.Pipe {
		return o.Task, nil
	}
	raw, e := io.ReadAll(in)
	if e != nil {
		return "", errors.New("could not read task")
	}
	task := strings.ToValidUTF8(string(raw), "\uFFFD")
	if strings.TrimSpace(task) == "" {
		return "", errors.New(Required)
	}
	return task, nil
}
