package plugin

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
)

func (m *Manager) knownSpec(spec Spec) string {
	if spec.Kind == "registry" {
		return spec.Name
	}
	if spec.Kind == "path" {
		dir, e := m.localPackagePath(spec.Path)
		if e == nil && localFile(dir, "package.json") {
			data, _ := readManifest(filepath.Join(dir, "package.json"))
			return text(data["name"])
		}
	}
	return ""
}

func (m *Manager) addAttempts(ctx context.Context, spec Spec, opts InstallOptions, files profileBackup, r *Change) error {
	if spec.Path != "" {
		if _, e := m.localPackagePath(spec.Path); e != nil {
			return ErrSpec
		}
	}
	if cfg := m.opts.Packages; spec.Kind == "git" && cfg.CheckOrigin != nil {
		if e := cfg.CheckOrigin(ctx, spec); e != nil {
			r.FailedAt = "spec-host"
			return e
		}
	}
	plan, e := m.plan(ctx, opts.Registry...)
	if e != nil {
		return e
	}
	for i, uri := range plan {
		if i > 0 {
			if e = m.restore(files); e != nil {
				return e
			}
		}
		if ctx.Err() != nil {
			return context.Canceled
		}
		r.Registries = append(r.Registries, uri)
		m.announce(PackageProgress{RequestID: opts.RequestID, Phase: "installing", Attempt: &PackageAttempt{uri, i + 1, len(plan)}})
		if e := m.preflight(ctx, spec, uri); e != nil {
			return e
		}
		args := []string{"add", spec.Spec}
		if opts.SaveExact {
			args = append(args, "--save-exact")
		}
		args = append(args, registryArgs(uri)...)
		run, e := m.invokePackage(ctx, true, args...)
		if e != nil {
			return e
		}
		r.PackageResult = &run.PackageResult
		r.FailedAt = ""
		if ctx.Err() != nil {
			return context.Canceled
		}
		if run.ok() {
			return nil
		}
		if !run.TimedOut {
			at := AttributeFailure(run.Kind, run.log, spec)
			if at != "other" {
				r.FailedAt = at
			}
			if at == "registry" && i+1 < len(plan) {
				continue
			}
		}
		r.PendingBuilds, _ = RecordPendingBuilds(ctx, m.opts.Dir, run.log)
		return ErrUnavailable
	}
	return ErrUnavailable
}

func (m *Manager) stagePackage(c *installControl, spec Spec, opts InstallOptions, before manifestView, known string, files profileBackup, r *Change) (string, string, error) {
	prior, e := m.directFiles(before)
	if e != nil {
		return "", "", e
	}
	if e = m.addAttempts(c.ctx, spec, opts, files, r); e != nil {
		return "", "", e
	}
	after, e := m.manifest()
	if e != nil {
		return "", "", e
	}
	if e = m.verifyPackageFiles(prior, after, opts.Expected); e != nil {
		// An exit status of zero followed by a failed postcondition requires
		// repairing installed files as well as restoring the two profile files.
		r.PackageResult.ExitCode = 1
		_ = m.repairPackageTree(files, r)
		return "", "", e
	}
	name, e := installedName(before, after, known)
	if e != nil {
		return "", "", e
	}
	item, e := m.resolve(name)
	if e != nil {
		return "", "", e
	}
	issue, e := EvaluateCompatibility(item.info, ReadCompatibility(m.opts.Dir).Exemptions, RuntimeVersion)
	if e != nil {
		return "", "", e
	}
	if issue != nil && !issue.Exempted {
		return "", "", ErrIncompatible
	}
	if e = item.readPatches(); e != nil {
		return "", "", e
	}
	if e = m.packages.commit(c); e != nil {
		return "", "", e
	}
	return name, text(item.info["version"]), nil
}
func (m *Manager) install(ctx context.Context, c *installControl, input string, opts InstallOptions, r *Change) error {
	if m.opts.Packages == nil {
		return ErrUnavailable
	}
	spec, e := ParseInstallSpec(input)
	if e != nil || strings.HasPrefix(spec.Spec, "-") || strings.TrimSpace(input) != input {
		return ErrSpec
	}
	if c.ctx.Err() != nil {
		return context.Canceled
	}
	before, e := m.manifest()
	if e != nil {
		return e
	}
	known := m.knownSpec(spec)
	if known != "" && m.opts.Reconcile != nil && slices.Contains(before.dependencies, known) {
		return failure("already-installed")
	}
	if opts.ApprovedBuilds != nil {
		if e := ApproveBuilds(c.ctx, m.opts.Dir, opts.ApprovedBuilds); e != nil {
			return e
		}
		r.ApprovedBuilds = slices.Clone(opts.ApprovedBuilds)
	}
	backup, e := m.backup()
	if e != nil {
		return e
	}
	name, version, e := m.stagePackage(c, spec, opts, before, known, backup, r)
	if e != nil {
		if err := m.restore(backup); err != nil {
			r.Repair = "failed"
			return ErrUnavailable
		}
		if c.ctx.Err() != nil || errors.Is(e, context.Canceled) {
			return context.Canceled
		}
		return e
	}
	m.packages.installedFrom[name] = r.Registries[len(r.Registries)-1]
	m.announce(PackageProgress{RequestID: opts.RequestID, Phase: "applying"})
	r.Stage = "enable"
	r.Target = name
	r.Bundle = name
	r.Version = version
	var ids []string
	if opts.Enabled == nil || *opts.Enabled {
		ids, e = m.selectBundle(name, true)
		if e != nil {
			return e
		}
	}
	if slices.Contains(before.dependencies, name) && m.opts.Reconcile == nil {
		return nil
	}
	return m.reload(ctx, r, ids)
}
func (m *Manager) InstallBundle(ctx context.Context, spec string, opts InstallOptions) (Change, error) {
	enabled := opts.Enabled == nil || *opts.Enabled
	req := Change{Stage: "install", Target: spec, Enabled: &enabled}
	c, ok := m.packages.begin(ctx, opts.RequestID)
	if !ok {
		req.Application = "failed"
		req.Error = &Fault{"invalid-spec"}
		return req, nil
	}
	r, e := m.change(ctx, "install", req, nil, func(r *Change) error { return m.install(ctx, c, spec, opts, r) })
	m.packages.end(opts.RequestID, c, r, e)
	return r, e
}
func (m *Manager) uninstall(ctx context.Context, name string, r *Change) error {
	uri, exists := m.packages.installedFrom[name]
	if !exists {
		uri = m.opts.Packages.Registry
	}
	args := []string{"remove", name}
	if uri != nil {
		args = append(args, "--config.registry="+*uri)
	}
	out, e := m.invokePackage(ctx, true, args...)
	if e != nil {
		return e
	}
	r.PackageResult = &out.PackageResult
	if !out.ok() {
		return ErrUnavailable
	}
	return nil
}
