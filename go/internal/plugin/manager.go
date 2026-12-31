package plugin

import (
	"bytes"
	"context"
	"crypto/rand"
	"dsh-lesson/internal/atomicwrite"
	"dsh-lesson/internal/hmr"
	"dsh-lesson/internal/profile"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

type failure string

func (f failure) Error() string { return string(f) }
func errorCode(err error) string {
	var f failure
	switch {
	case errors.As(err, &f):
		return string(f)
	case errors.Is(err, ErrPlatform), errors.Is(err, ErrIncompatible):
		return err.Error()
	case errors.Is(err, ErrSpec):
		return "invalid-spec"
	case errors.Is(err, ErrStale):
		return "stale-approval"
	default:
		return "operation-error"
	}
}

type Change struct {
	PackageReceipt
	Stage         string   `json:"stage"`
	Target        string   `json:"target"`
	Enabled       *bool    `json:"enabled,omitempty"`
	Changed       bool     `json:"changed"`
	Application   string   `json:"application"`
	RestartReason string   `json:"restartReason,omitempty"`
	Warnings      []string `json:"warnings,omitempty"`
	Error         *Fault   `json:"error,omitempty"`
}
type Operation struct {
	ID            string  `json:"id"`
	Phase         string  `json:"phase"`
	Reason        string  `json:"reason"`
	Stage         string  `json:"stage"`
	Target        *string `json:"target"`
	Time          string  `json:"time"`
	Version       string  `json:"version,omitempty"`
	Enabled       *bool   `json:"enabled,omitempty"`
	Application   string  `json:"application,omitempty"`
	RestartReason string  `json:"restartReason,omitempty"`
	Changed       *bool   `json:"changed,omitempty"`
	ErrorCode     string  `json:"errorCode,omitempty"`
}
type Reload struct {
	Live          []LiveEntry
	Warnings      []string
	RestartReason string
}
type ReconcileFunc func(context.Context, []Fields, []string) (Reload, error)

func (m *Manager) diskState() ([][]byte, error) {
	result := [][]byte{}
	for _, file := range []string{"package.json", profile.PatchFile, policyName, CompatibilityFile} {
		b, e := optionalFile(m.userFile(file), 4<<20)
		if e != nil {
			return nil, e
		}
		result = append(result, b)
	}
	return result, nil
}
func (m *Manager) identity(reason, target string) (*string, string) {
	if reason == "plugin" {
		for _, r := range m.live {
			if r.EntryID == target && units(target) <= 256 {
				return &target, ""
			}
		}
		return nil, ""
	}
	if reason == "install" {
		if spec, e := ParseInstallSpec(target); e == nil && spec.Kind == "registry" {
			return &spec.Name, ""
		}
		return nil, ""
	}
	if !packageName.MatchString(target) || len(target) > 214 {
		return nil, ""
	}
	if p, e := m.resolve(target); e == nil && exactVersion(text(p.info["version"])) {
		return &target, text(p.info["version"])
	}
	return &target, ""
}
func (m *Manager) emit(op Operation) {
	if m.opts.Report == nil {
		return
	}
	// Diagnostics cannot affect an already committed change.
	defer func() { _ = recover() }()
	op.Time = time.Now().UTC().Format(time.RFC3339Nano)
	m.opts.Report(op)
}

type mutation func(*Change) error

func (m *Manager) change(ctx context.Context, reason string, request Change, identity *Operation, apply mutation) (Change, error) {
	if ctx.Value(liveKey{m}) != nil {
		return Change{}, hmr.ErrNested
	}
	m.mu.RLock()
	var target *string
	var version string
	if identity == nil {
		target, version = m.identity(reason, request.Target)
	} else {
		target, version = identity.Target, identity.Version
	}
	m.mu.RUnlock()
	op := Operation{ID: rand.Text(), Phase: "started", Reason: reason, Target: target, Version: version, Stage: request.Stage, Enabled: request.Enabled}
	m.emit(op)
	var r Change
	err := m.serial.RunExclusive(ctx, func(current context.Context) error {
		var err error
		r, err = m.transaction(current, request, apply)
		return err
	})
	if errors.Is(err, hmr.ErrClosed) {
		err = ErrUnavailable
	}
	if err != nil {
		op.Phase = "unknown"
		m.emit(op)
		return Change{}, err
	}
	op.Phase = "settled"
	if r.Bundle != "" && packageName.MatchString(r.Bundle) {
		v := r.Bundle
		op.Target = &v
		if exactVersion(r.Version) {
			op.Version = r.Version
		}
	}
	op.Stage = r.Stage
	op.Application = r.Application
	op.RestartReason = r.RestartReason
	op.Changed = &r.Changed
	if r.Error != nil {
		op.ErrorCode = r.Error.Code
	}
	m.emit(op)
	return r, nil
}
func (m *Manager) transaction(ctx context.Context, r Change, apply mutation) (Change, error) {
	release, e := atomicwrite.Acquire(ctx, m.userFile("package.json"))
	if e != nil {
		return Change{}, e
	}
	defer release()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Change{}, ErrUnavailable
	}
	if e = ctx.Err(); e != nil {
		return Change{}, e
	}
	before, e := m.diskState()
	if e != nil {
		return Change{}, e
	}
	r.Application = "applied"
	if m.opts.Reconcile == nil {
		r.Application = "restart-required"
		r.RestartReason = "no-hmr"
	}
	if err := apply(&r); err != nil {
		if errors.Is(err, context.Canceled) {
			r.Application = "cancelled"
		} else {
			r.Application = "failed"
			r.Error = &Fault{errorCode(err)}
		}
	}
	if r.Application == "applied" && r.RestartReason != "" {
		r.Application = "restart-required"
	}
	if r.Application != "restart-required" {
		r.RestartReason = ""
	}
	after, e := m.diskState()
	if e != nil {
		return Change{}, e
	}
	r.Changed = !slices.EqualFunc(before, after, bytes.Equal)
	return r, nil
}

func (m *Manager) reload(ctx context.Context, r *Change, required []string) error {
	snapshot, e := m.snapshot()
	if e != nil {
		return e
	}
	if m.opts.Reconcile == nil {
		r.Warnings = []string{}
		return nil
	}
	status, e := m.opts.Reconcile(ctx, snapshot.rows, required)
	if status.Live != nil && (e == nil || m.hot != nil) {
		m.live = slices.Clone(status.Live)
	}
	if e != nil {
		return e
	}
	r.RestartReason = status.RestartReason
	r.Warnings = slices.Clone(status.Warnings)
	return nil
}
func (m *Manager) SetPluginEnabled(ctx context.Context, id string, enabled bool) (Change, error) {
	return m.change(ctx, "plugin", Change{Stage: "enable", Target: id, Enabled: &enabled}, nil, func(r *Change) error {
		s, e := m.snapshot()
		if e != nil {
			return e
		}
		rows := AddressEntries(m.live, s.rows, m.opts.OwnerEntryID)
		i := slices.IndexFunc(rows, func(v LiveEntry) bool { return v.EntryID == id })
		if i < 0 {
			return failure("unknown-plugin")
		}
		row := rows[i]
		if row.ReadOnlyReason != "" {
			return failure(row.ReadOnlyReason)
		}
		data, changed, e := profile.SwitchPatch(s.patch, s.base, row.PatchID, row.ModuleName, enabled)
		if e != nil {
			return e
		}
		if changed {
			if e = atomicwrite.Publish(m.userFile(profile.PatchFile), data); e != nil {
				return e
			}
		}
		var required []string
		if enabled {
			required = []string{row.PatchID}
		}
		if e = m.reload(ctx, r, required); e != nil {
			return e
		}
		if m.opts.Reconcile != nil && !slices.ContainsFunc(m.live, func(item LiveEntry) bool { return item.EntryID == id && item.Enabled == enabled }) {
			r.Application = "overridden"
		}
		return nil
	})
}

func (m *Manager) save(v manifestView) error {
	// Marshal map values safely while retaining the package manager's
	// dependency order, which also determines the catalog order.
	if deps := object(v.data["dependencies"]); deps != nil {
		var ordered bytes.Buffer
		ordered.WriteByte('{')
		for i, name := range v.dependencies {
			if i != 0 {
				ordered.WriteByte(',')
			}
			k, _ := json.Marshal(name)
			value, e := json.Marshal(deps[name])
			if e != nil {
				return ErrManifest
			}
			ordered.Write(k)
			ordered.WriteByte(':')
			ordered.Write(value)
		}
		ordered.WriteByte('}')
		v.data["dependencies"] = json.RawMessage(ordered.Bytes())
	}
	b, e := json.MarshalIndent(v.data, "", "  ")
	if e != nil {
		return ErrManifest
	}
	return atomicwrite.Publish(m.userFile("package.json"), append(b, '\n'))
}
func (m *Manager) selectBundle(name string, enabled bool) ([]string, error) {
	v, e := m.manifest()
	if e != nil {
		return nil, e
	}
	selected := slices.Contains(v.selected, name)
	var ids []string
	if enabled || !selected {
		p, e := m.resolve(name)
		if e != nil {
			return nil, e
		}
		if enabled {
			if e = m.readiness(p, ReadCompatibility(m.opts.Dir).Exemptions); e != nil {
				return nil, e
			}
			if e = p.readPatches(); e != nil {
				return nil, e
			}
			rows, _ := profile.Compose(p.patches)
			for _, row := range profile.Flatten(rows) {
				if id := text(row["id"]); id != "" {
					ids = append(ids, id)
				}
			}
			if m.protects(p.patches) {
				m.guards[name] = true
			}
		}
	} else {
		p, err := m.resolve(name)
		if m.guards[name] || err == nil && p.readPatches() == nil && m.protects(p.patches) {
			return nil, failure("management-required")
		}
	}
	if selected == enabled {
		return ids, nil
	}
	if enabled {
		v.setSelection(append(v.selected, name))
	} else {
		v.setSelection(slices.DeleteFunc(v.selected, func(v string) bool { return v == name }))
	}
	return ids, m.save(v)
}
func (m *Manager) SetBundleEnabled(ctx context.Context, name string, enabled bool) (Change, error) {
	return m.change(ctx, "bundle", Change{Stage: "enable", Target: name, Enabled: &enabled}, nil, func(r *Change) error {
		ids, e := m.selectBundle(name, enabled)
		if e != nil {
			return e
		}
		return m.reload(ctx, r, ids)
	})
}

func (m *Manager) ListVersionExemptions() CompatibilityFileState {
	return ReadCompatibility(m.opts.Dir)
}
func (m *Manager) SetVersionExemption(ctx context.Context, key, current string, enabled, risk bool) (Change, error) {
	op := Operation{}
	if ValidExemption(key, current) {
		i := strings.LastIndexByte(key, '@')
		name := key[:i]
		op.Target = &name
		op.Version = key[i+1:]
	}
	return m.change(ctx, "bundle", Change{Stage: "enable", Target: key, Enabled: &enabled}, &op, func(r *Change) error {
		if e := SetVersionExemption(ctx, m.opts.Dir, key, current, enabled, risk); e != nil {
			return e
		}
		return m.reload(ctx, r, nil)
	})
}
func (m *Manager) RemoveBundle(ctx context.Context, name string) (Change, error) {
	return m.change(ctx, "remove", Change{Stage: "remove", Target: name}, nil, func(r *Change) error {
		list, e := m.listing(name)
		if e != nil {
			return e
		}
		if name == "" || len(list) != 1 || !list[0].Removable {
			return failure("not-removable")
		}
		b := list[0]
		if m.opts.Reconcile == nil && (slices.Contains(m.started, name) || b.Error == nil && slices.ContainsFunc(b.Rows, func(v BundleRow) bool { return v.EntryID != "" })) {
			return failure("stop-profile")
		}
		if b.Installed && m.opts.Remove == nil && m.opts.Packages == nil {
			return failure("operation-error")
		}
		if b.Enabled {
			if _, e = m.selectBundle(name, false); e != nil {
				return e
			}
			if e = m.reload(ctx, r, nil); e != nil {
				return e
			}
		}
		for _, row := range b.Rows {
			for _, live := range m.live {
				if live.ID == row.RowID && live.ModuleName == row.ModuleName && live.FiberPhase == "active" {
					return failure("bundle-in-use")
				}
			}
		}
		if !b.Installed {
			return nil
		}
		if m.opts.Remove != nil {
			e = m.opts.Remove(ctx, name)
		} else {
			e = m.uninstall(ctx, name, r)
		}
		if e != nil {
			return e
		}
		delete(m.packages.installedFrom, name)
		return m.reload(ctx, r, nil)
	})
}
