package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"dsh-lesson/profiles"
)

// Only a local user invokes this adapter. Neither the wire protocol nor any
// tool registration exposes a command, an argument vector or a search path.
func cliOptions(cwd string) (*PackageOptions, error) {
	bin, e := exec.LookPath("pnpm")
	if e != nil || !filepath.IsAbs(bin) {
		return nil, ErrUnavailable
	}
	real, e := filepath.EvalSymlinks(bin)
	if e != nil {
		return nil, ErrUnavailable
	}
	opts := PackageOptions{Command: bin, LocalRoot: cwd}
	switch filepath.Ext(real) {
	case ".js", ".mjs", ".cjs":
		node, e := exec.LookPath("node")
		if e != nil || !filepath.IsAbs(node) {
			return nil, ErrUnavailable
		}
		opts.Command, opts.Args = node, []string{real}
	}
	return setupPackageOptions(&opts)
}

func anchorPathSpec(word, cwd string) string {
	path := word
	if strings.HasPrefix(word, "file:") || strings.HasPrefix(word, "link:") {
		path = word[5:]
	}
	switch {
	case path == "." || path == "..", strings.HasPrefix(path, "./"), strings.HasPrefix(path, "../"), strings.HasPrefix(path, ".\\"), strings.HasPrefix(path, "..\\"):
		return word[:len(word)-len(path)] + filepath.Join(cwd, path)
	default:
		return word
	}
}

// Locate only explicit install targets. The original command and the order
// of its arguments still belong to pnpm, even if no lookup is appropriate.
func namedSpecs(args []string) []string {
	var specs []string
	install := false
	for _, word := range args {
		if strings.HasPrefix(word, "-") {
			continue
		}
		if !install {
			if word != "add" && word != "install" && word != "i" {
				return nil
			}
			install = true
			continue
		}
		specs = append(specs, word)
	}
	return specs
}

func (m *Manager) preflightCLI(ctx context.Context, args []string) error {
	var registry *string
	offline := false
	for _, arg := range args {
		if arg == "--offline" || arg == "--offline=true" || arg == "--config.offline=true" {
			offline = true
		}
		if raw, ok := strings.CutPrefix(arg, "--registry="); ok {
			uri, e := NormalizeRegistry(raw)
			if e != nil {
				return ErrRegistry
			}
			registry = &uri
		}
	}
	for _, raw := range namedSpecs(args) {
		spec, e := ParseInstallSpec(raw)
		if e != nil || offline && spec.Kind == "registry" {
			continue
		}
		if e = m.preflight(ctx, spec, registry); errors.Is(e, ErrIncompatible) {
			return e
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return nil
}

// Build a candidate, without changing the old slice. One unsupported new
// layer rejects the whole selection, including any proposed removals.
func reconcileSelection(before, after manifestView, inspect func(string, bool) (bool, error)) (next, plain []string, err error) {
	old := make(map[string]bool, len(before.dependencies))
	for _, name := range before.dependencies {
		old[name] = true
	}
	deps := make(map[string]bool, len(after.dependencies))
	for _, name := range after.dependencies {
		deps[name] = true
	}
	for _, name := range after.selected {
		if !old[name] && !deps[name] {
			next = append(next, name)
			continue
		}
		if !deps[name] {
			continue
		}
		bundle, e := inspect(name, false)
		if e != nil {
			return nil, nil, e
		}
		if bundle {
			next = append(next, name)
		}
	}
	for _, name := range after.dependencies {
		if old[name] {
			continue
		}
		bundle, e := inspect(name, true)
		if e != nil {
			return nil, nil, e
		}
		if !bundle {
			plain = append(plain, name)
			continue
		}
		if !slices.Contains(next, name) {
			next = append(next, name)
		}
	}
	return next, plain, nil
}

func (m *Manager) activateCLI(before, after manifestView, diag io.Writer) error {
	next, plain, e := reconcileSelection(before, after, func(name string, added bool) (bool, error) {
		if profiles.ShippedBundle(name) {
			return true, nil
		}
		item, e := m.resolve(name)
		if errors.Is(e, failure("not-bundle")) {
			return false, nil
		}
		if e != nil {
			return false, e
		}
		if added {
			if platforms, present := item.definition["platforms"]; present && platforms == nil {
				return false, ErrManifest
			}
			if e = m.opts.Host.Check(item.definition["platforms"]); e != nil {
				return false, e
			}
			if e = item.readPatches(); e != nil {
				return false, e
			}
		}
		return true, nil
	})
	if e != nil {
		return e
	}
	for _, name := range plain {
		fmt.Fprintf(diag, "dsh: warning: %s installed as a plain dependency\n", name)
	}
	if slices.Equal(next, after.selected) {
		return nil
	}
	after.setSelection(next)
	return m.save(after)
}

func (m *Manager) forwardCLI(ctx context.Context, cwd string, args []string, out, diag io.Writer) (int, error) {
	home, e := m.packageHome()
	if e != nil || previousRun(filepath.Join(home, "run.json")) != nil {
		return 1, ErrUnavailable
	}
	before, e := m.manifest()
	if e != nil {
		return 1, e
	}
	backup, e := m.backup()
	if e != nil {
		return 1, e
	}
	files, e := m.directFiles(before)
	if e != nil {
		return 1, e
	}
	argv := slices.Clone(args)
	for i, arg := range argv {
		argv[i] = anchorPathSpec(arg, cwd)
	}
	if e = m.preflightCLI(ctx, argv); e != nil {
		if errors.Is(e, ErrIncompatible) {
			fmt.Fprintln(diag, "dsh: incompatible version, nothing was installed")
		}
		return 1, e
	}
	res, e := m.runPackage(ctx, true, out, diag, argv...)
	if e != nil {
		return 1, e
	}
	if !res.ok() {
		return max(1, res.ExitCode), nil
	}
	after, e := m.manifest()
	if e == nil {
		e = m.verifyPackageFiles(files, after, nil)
	}
	if e != nil {
		var change Change
		repairErr := m.repairPackageTree(backup, &change)
		if repairErr == nil && change.Repair == "restored" {
			fmt.Fprintln(diag, "dsh: installation rejected, profile files and packages restored")
		} else {
			fmt.Fprintln(diag, "dsh: installation rejected, repair incomplete. Check the manifest and reinstall.")
		}
		return 1, e
	}
	if e = m.activateCLI(before, after, diag); e != nil {
		fmt.Fprintln(diag, "dsh: activation failed, dependencies retained and bundle selection unchanged")
		return 1, e
	}
	return 0, nil
}

// RunProfileCommand assumes the caller holds the profile's package.json
// writer lock. The manager is deliberately not booted for a repair command.
func RunProfileCommand(ctx context.Context, dir, cwd, anchor string, args []string, out, diag io.Writer) int {
	dir, e := filepath.EvalSymlinks(dir)
	if e != nil {
		return 1
	}
	if _, e = installationRoots(anchor); e != nil {
		fmt.Fprintln(diag, "dsh: invalid installation anchor")
		return 1
	}
	opts, e := cliOptions(cwd)
	if e != nil {
		fmt.Fprintln(diag, "dsh: pnpm was not found on PATH")
		return 127
	}
	m := Manager{opts: ProfileOptions{Dir: dir, Anchor: anchor, Host: Platform(), Packages: opts}, packages: newPackageState()}
	defer m.packages.stop()
	code, e := m.forwardCLI(ctx, cwd, args, out, diag)
	if code == 127 {
		fmt.Fprintln(diag, "dsh: pnpm could not start")
	}
	if e != nil {
		fmt.Fprintln(diag, "dsh: plugin command failed")
	}
	return code
}
