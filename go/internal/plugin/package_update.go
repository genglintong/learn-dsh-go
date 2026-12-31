package plugin

import (
	"context"
	"dsh-lesson/internal/atomicwrite"
	"golang.org/x/mod/semver"
	"slices"
)

func (m *Manager) planUpdate(ctx context.Context, name, version string, opts UpdateOptions, source UpdateTarget, requested []*string) (string, []*string, error) {
	if versionKey(version) == "" || semver.Compare(versionKey(version), versionKey(source.Installed)) <= 0 {
		return "", nil, ErrSpec
	}
	if source.Kind == "git" {
		if opts.Spec == "" || PinnedGitOrigin(opts.Spec) != source.Origin {
			return "", nil, ErrSpec
		}
		if m.opts.Reconcile != nil && m.opts.Packages.CheckOrigin != nil {
			spec, _ := ParseInstallSpec(opts.Spec)
			if e := m.opts.Packages.CheckOrigin(ctx, spec); e != nil {
				return "", nil, e
			}
		}
		return opts.Spec, requested, nil
	}
	if opts.Spec != "" {
		return "", nil, ErrSpec
	}
	plan, e := m.plan(ctx, requested...)
	if e != nil {
		return "", nil, e
	}
	item, asked, e := m.fetchVersion(ctx, name, Release{Version: version}, plan, ReadCompatibility(m.opts.Dir).Exemptions)
	if e != nil || asked.problem != "" {
		return "", nil, ErrUnavailable
	}
	if !item.Bundle {
		return "", nil, failure("not-bundle")
	}
	if item.Incompatible != nil {
		return "", nil, ErrIncompatible
	}
	return name + "@" + version, []*string{asked.registry}, nil
}
func (m *Manager) approveUpdate(ctx context.Context, names []string) error {
	if names == nil {
		return nil
	}
	release, e := atomicwrite.Acquire(ctx, m.userFile("package.json"))
	if e != nil {
		return e
	}
	defer release()
	if e := m.packages.ctx.Err(); e != nil {
		return e
	}
	return ApproveBuilds(ctx, m.opts.Dir, names)
}
func (m *Manager) UpdateBundle(ctx context.Context, name, version string, opts UpdateOptions) UpdateResult {
	announce := func(step string) { m.announce(PackageProgress{RequestID: opts.RequestID, Step: step}) }
	announce("checking")
	item, target, requested, e := m.lookupUpdate(name, opts.Registry)
	out := UpdateResult{From: target.Installed, To: version, Step: "check"}
	fail := func(e error) UpdateResult {
		out.Result = Change{Stage: "install", Target: name, Application: "failed", Error: &Fault{errorCode(e)}}
		return out
	}
	if e != nil || m.opts.Packages == nil {
		return fail(ErrSpec)
	}
	spec, registry, e := m.planUpdate(ctx, name, version, opts, target, requested)
	if e != nil {
		return fail(e)
	}
	if e = m.approveUpdate(ctx, opts.ApprovedBuilds); e != nil {
		return fail(e)
	}
	hot := m.opts.Reconcile != nil
	oldSource := []*string{}
	settled := func(stage, input string, r Change, e error) Change {
		if e != nil {
			return Change{Stage: stage, Target: input, Application: "failed", Error: &Fault{errorCode(e)}}
		}
		return r
	}
	failed := func(r Change) bool { return r.Application == "failed" || r.Application == "cancelled" }
	if hot {
		m.mu.RLock()
		if origin, ok := m.packages.installedFrom[name]; ok {
			oldSource = append(oldSource, origin)
		}
		m.mu.RUnlock()
		announce("removing")
		r, e := m.RemoveBundle(ctx, name)
		out.Step = "remove"
		out.Result = settled("remove", name, r, e)
		if failed(out.Result) {
			return out
		}
	}
	announce("installing")
	out.Step = "install"
	input := InstallOptions{Expected: &PackageIdentity{name, version}, Enabled: &item.Enabled, Registry: registry, RequestID: opts.RequestID, SaveExact: target.Kind == "registry"}
	r, e := m.InstallBundle(ctx, spec, input)
	out.Result = settled("install", spec, r, e)
	out.Result.ApprovedBuilds = slices.Clone(opts.ApprovedBuilds)
	if !hot || !failed(out.Result) {
		return out
	}
	announce("restoring")
	repairCtx := m.packages.ctx
	if out.Result.Stage == "enable" {
		_, _ = m.RemoveBundle(repairCtx, name)
	}
	previous := target.Source
	if target.Kind == "registry" {
		previous = name + "@" + target.Installed
	}
	r, e = m.InstallBundle(repairCtx, previous, InstallOptions{Enabled: &item.Enabled, SaveExact: input.SaveExact, Registry: oldSource})
	restored := settled("install", previous, r, e)
	out.Restore = &restored
	return out
}
