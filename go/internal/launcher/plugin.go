package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"dsh-lesson/internal/atomicwrite"
	"dsh-lesson/internal/plugin"
)

const pluginUsage = `Usage: dsh plugin --profile <name> <command> [args...]

  version-exemptions
  allow-version <package@version> --dsh-version <exact> --accept-risk
  revoke-version <package@version> --dsh-version <exact>

Other commands run local pnpm in this profile. Use trusted packages only.
`

// The first forwarded word ends DSH option parsing, even when a later
// argument looks like one of the launcher's selectors.
func parsePlugin(args []string) (Request, error) {
	r := Request{Mode: Plugin}
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if arg == "-h" || arg == "--help" {
			return Request{Mode: PluginHelp}, nil
		}
		flag, value, joined := strings.Cut(arg, "=")
		if flag != "--profile" {
			r.Args = append([]string{arg}, args...)
			break
		}
		if !joined && len(args) > 0 {
			value, args = args[0], args[1:]
		}
		if value == "" || r.Name != "" || strings.EqualFold(value, "desktop") {
			return r, errors.New("invalid plugin profile")
		}
		r.Name = value
	}
	if r.Name == "" || len(r.Args) == 0 {
		return r, errors.New("plugin requires --profile <name> and a command")
	}
	return r, nil
}

type versionRequest struct {
	action, key, runtime string
	risk                 bool
}

// Unrecognized commands belong to pnpm. A malformed DSH command must
// never fall through to the external process.
func parseVersion(args []string) (versionRequest, error) {
	var v versionRequest
	if len(args) == 0 {
		return v, invalid
	}
	switch args[0] {
	case "version-exemptions":
		if len(args) != 1 {
			return v, plugin.ErrExemption
		}
		return versionRequest{action: args[0]}, nil
	case "allow-version", "revoke-version":
		v.action = args[0]
	default:
		return v, nil
	}
	for i := 1; i < len(args); i++ {
		word := args[i]
		switch {
		case word == "--accept-risk" && v.action == "allow-version" && !v.risk:
			v.risk = true
		case word == "--dsh-version" && i+1 < len(args) && v.runtime == "":
			i++
			v.runtime = args[i]
			if v.runtime == "" {
				return v, plugin.ErrExemption
			}
		case strings.HasPrefix(word, "--dsh-version=") && v.runtime == "":
			v.runtime = strings.TrimPrefix(word, "--dsh-version=")
			if v.runtime == "" {
				return v, plugin.ErrExemption
			}
		case word != "" && !strings.HasPrefix(word, "-") && v.key == "":
			v.key = word
		default:
			return v, plugin.ErrExemption
		}
	}
	if v.key == "" || v.runtime == "" {
		return v, plugin.ErrExemption
	}
	return v, nil
}

func (v versionRequest) apply(ctx context.Context, dir string, out, diag io.Writer) error {
	if v.action == "version-exemptions" {
		state := plugin.ReadCompatibility(dir)
		for range state.Warnings {
			fmt.Fprintln(diag, "dsh: warning: invalid version exemption")
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(state.Exemptions)
	}
	allow := v.action == "allow-version"
	verb := "revoked"
	if allow {
		fmt.Fprintln(diag, "dsh: warning: incompatible plugins can corrupt data. Approval applies only to these exact versions.")
		verb = "allowed"
	}
	if e := plugin.SetVersionExemption(ctx, dir, v.key, v.runtime, allow, v.risk); e != nil {
		return plugin.ErrExemption
	}
	_, e := fmt.Fprintf(out, "dsh: %s %s for DSH %s\n", verb, v.key, v.runtime)
	return e
}

// Management must work before a profile can boot. Never reset cordis.yml,
// migrate bundles, or load a user's possibly broken patches here.
func ensurePluginProfile(dir, name string) error {
	info, err := os.Lstat(filepath.Join(dir, "package.json"))
	if os.IsNotExist(err) {
		bundles, ok := templates[name]
		if !ok {
			bundles = []string{prefix + "base"}
		}
		return createProfile(dir, name, bundles)
	}
	if err != nil || !info.Mode().IsRegular() {
		return invalid
	}
	return nil
}

func (r Request) manage(home string, out, diag io.Writer) int {
	fail := func(msg error) int { fmt.Fprintln(diag, "dsh:", msg); return 1 }
	v, e := parseVersion(r.Args)
	if e != nil {
		return fail(e)
	}
	dir, e := profilePath(home, r.Name)
	if e != nil {
		return fail(invalid)
	}
	unlock, e := lockProfile(home, dir)
	if e != nil {
		return fail(invalid)
	}
	defer unlock()
	ctx := context.Background()
	release, e := atomicwrite.Acquire(ctx, filepath.Join(dir, "package.json"))
	if e != nil {
		return fail(invalid)
	}
	defer release()
	if ensurePluginProfile(dir, r.Name) != nil {
		return fail(invalid)
	}
	if v.action != "" {
		if v.apply(ctx, dir, out, diag) != nil {
			return fail(plugin.ErrExemption)
		}
		return 0
	}
	for range plugin.ReadCompatibility(dir).Warnings {
		fmt.Fprintln(diag, "dsh: warning: invalid version exemption")
	}
	cwd, e := os.Getwd()
	if e != nil {
		return fail(invalid)
	}
	return plugin.RunProfileCommand(ctx, dir, cwd, os.Getenv("DSH_LESSON_INSTALL_ANCHOR"), r.Args, out, diag)
}
