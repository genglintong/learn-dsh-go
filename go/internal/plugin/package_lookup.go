package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
)

type RegistryAttempt struct {
	Registry *string `json:"registry"`
	Problem  string  `json:"problem,omitempty"`
}
type PluginVersion struct {
	Release
	Bundle       bool           `json:"bundle"`
	Deprecated   string         `json:"deprecated,omitempty"`
	Incompatible *Compatibility `json:"incompatible,omitempty"`
}
type VersionList struct {
	Status    string            `json:"status"`
	Problem   string            `json:"problem,omitempty"`
	Attempts  []RegistryAttempt `json:"attempts"`
	Installed string            `json:"installed,omitempty"`
	Registry  *string           `json:"registry"`
	Versions  []PluginVersion   `json:"versions"`
	Omitted   int               `json:"omitted"`
}

var versionFields = []string{"name", "version", "engines", "peerDependencies", "deprecated", "dsh"}
var ansiCode = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

type registryReply struct {
	raw      []byte
	attempts []RegistryAttempt
	registry *string
	problem  string
}

func (r registryReply) item() Fields {
	var v any
	if json.Unmarshal(r.raw, &v) != nil {
		return nil
	}
	if list, ok := v.([]any); ok && len(list) > 0 {
		v = list[len(list)-1]
	}
	return object(v)
}
func (m *Manager) ask(ctx context.Context, spec Spec, fields []string, plan []*string) (registryReply, error) {
	var r registryReply
	for _, uri := range plan {
		args := append([]string{"view", spec.Spec}, fields...)
		args = append(args, "--json")
		args = append(args, registryArgs(uri)...)
		args = append(args, "--config.fetch-retries=0")
		view, e := m.invokePackage(ctx, false, args...)
		if e != nil {
			return r, e
		}
		r.registry = uri
		raw := strings.TrimSpace(ansiCode.ReplaceAllString(view.stdout, ""))
		if raw == "" {
			raw = "null"
		}
		if view.ok() && !view.Truncated && json.Valid([]byte(raw)) {
			r.attempts = append(r.attempts, RegistryAttempt{Registry: uri})
			r.problem = ""
			r.raw = []byte(raw)
			return r, nil
		}
		r.problem = "unknown"
		switch view.Kind {
		case "network", "timeout":
			r.problem = "network"
		case "not-found", "no-matching-version":
			r.problem = "not-found"
		}
		r.attempts = append(r.attempts, RegistryAttempt{Registry: uri, Problem: r.problem})
		if view.ok() || AttributeFailure(view.Kind, view.log, spec) != "registry" {
			break
		}
	}
	return r, nil
}

func (m *Manager) knownPackage(name string) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return false, ErrUnavailable
	}
	v, e := m.manifest()
	if e != nil {
		return false, e
	}
	if slices.Contains(v.selected, name) || slices.Contains(v.dependencies, name) {
		return true, nil
	}
	if m.opts.Anchor == "" {
		return false, nil
	}
	a, e := loadManifest(m.opts.Anchor)
	return slices.Contains(a.dependencies, name), e
}
func (m *Manager) localPackagePath(file string) (string, error) {
	root := m.opts.Dir
	if p := m.opts.Packages; p != nil && p.LocalRoot != "" {
		root = p.LocalRoot
	}
	real, e := filepath.EvalSymlinks(file)
	if e != nil || !under(root, real) {
		return "", ErrUnavailable
	}
	return real, nil
}
func registryValue(v *string) any {
	if v != nil {
		return *v
	}
	return nil
}
func refusedInspection(problem string, replies ...RegistryAttempt) Fields {
	r := Fields{"status": "refused", "problem": problem}
	if len(replies) > 0 {
		values := []any{}
		for _, a := range replies {
			values = append(values, registryValue(a.Registry))
		}
		r["registries"] = values
	}
	return r
}
func (m *Manager) Inspect(ctx context.Context, raw string, registry ...*string) (Fields, error) {
	spec, e := ParseInstallSpec(raw)
	if e != nil {
		return refusedInspection("invalid-spec"), nil
	}
	plan, e := m.plan(ctx, registry...)
	if e != nil {
		return nil, e
	}
	first := plan[0]
	switch spec.Kind {
	case "git", "tarball":
		if spec.Path != "" {
			path, e := m.localPackagePath(spec.Path)
			if e != nil {
				return refusedInspection("not-a-package"), nil
			}
			fi, e := os.Stat(path)
			if e != nil || !fi.Mode().IsRegular() {
				return refusedInspection("not-a-package"), nil
			}
		}
		r := Fields{"status": "accepted", "kind": spec.Kind, "bundle": nil, "registry": registryValue(first)}
		if spec.Host != "" {
			r["host"] = spec.Host
		}
		return r, nil
	case "path":
		dir, e := m.localPackagePath(spec.Path)
		if e != nil || !localFile(dir, "package.json") {
			return refusedInspection("not-a-package"), nil
		}
		info, e := readManifest(filepath.Join(dir, "package.json"))
		name := text(info["name"])
		if e != nil || !packageName.MatchString(name) {
			return refusedInspection("not-a-package"), nil
		}
		exists, e := m.knownPackage(name)
		if e != nil {
			return nil, e
		}
		if exists {
			return refusedInspection("already-installed"), nil
		}
		r := InspectManifest(spec.Kind, info, first)
		if r["bundle"] != true {
			return refusedInspection("not-a-bundle"), nil
		}
		return r, nil
	}
	exists, e := m.knownPackage(spec.Name)
	if e != nil {
		return nil, e
	}
	if exists {
		return refusedInspection("already-installed"), nil
	}
	reply, e := m.ask(ctx, spec, []string{"name", "version", "description", "dsh"}, plan)
	if e != nil {
		return nil, e
	}
	if reply.problem != "" {
		return refusedInspection(reply.problem, reply.attempts...), nil
	}
	info := reply.item()
	if info == nil {
		return refusedInspection("unknown", reply.attempts...), nil
	}
	result := InspectManifest("registry", info, reply.registry)
	if result["bundle"] != true {
		return refusedInspection("not-a-bundle", reply.attempts...), nil
	}
	if result["name"] == nil {
		result["name"] = spec.Name
	}
	return result, nil
}
func (m *Manager) lookupUpdate(name string, requested []*string) (BundleRecord, UpdateTarget, []*string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return BundleRecord{}, UpdateTarget{}, nil, ErrUnavailable
	}
	list, e := m.listing(name)
	if e != nil || len(list) != 1 {
		return BundleRecord{}, UpdateTarget{}, nil, ErrUnavailable
	}
	if source, ok := m.packages.installedFrom[name]; ok && len(requested) == 0 {
		requested = []*string{source}
	}
	v, e := PlanUpdate(list[0].updateInput(), name)
	return list[0], v, requested, e
}
func (m *Manager) fetchVersion(ctx context.Context, name string, v Release, plan []*string, exempt map[string][]string) (PluginVersion, registryReply, error) {
	spec := Spec{Kind: "registry", Spec: name + "@" + v.Version, Name: name}
	res, e := m.ask(ctx, spec, versionFields, plan)
	if e != nil || res.problem != "" {
		return PluginVersion{}, res, e
	}
	facts := VersionFacts(res.item(), name, v.Version)
	record := object(facts["manifest"])
	if text(record["name"]) != name || text(record["version"]) != v.Version {
		res.problem = "unknown"
		return PluginVersion{}, res, nil
	}
	issue, err := EvaluateCompatibility(record, exempt, RuntimeVersion)
	if err != nil {
		res.problem = "unknown"
		return PluginVersion{}, res, nil
	}
	if issue != nil && issue.Exempted {
		issue = nil
	}
	return PluginVersion{v, facts["bundle"] == true, text(facts["deprecated"]), issue}, res, nil
}
func (m *Manager) ListVersions(ctx context.Context, name string, requested ...*string) (VersionList, error) {
	result := VersionList{Status: "refused", Attempts: []RegistryAttempt{}}
	_, target, selection, e := m.lookupUpdate(name, requested)
	if e != nil || target.Kind != "registry" {
		result.Problem = "not-updatable"
		return result, nil
	}
	plan, e := m.plan(ctx, selection...)
	if e != nil {
		return result, e
	}
	listing, e := m.ask(ctx, Spec{Kind: "registry", Name: name, Spec: name}, []string{"versions", "time", "dist-tags"}, plan)
	if e != nil {
		return result, e
	}
	result.Attempts = listing.attempts
	if listing.problem != "" {
		result.Problem = listing.problem
		return result, nil
	}
	newer, e := NewerVersions(listing.raw, target.Installed)
	if e != nil {
		result.Problem = "unknown"
		return result, nil
	}
	list := newer[:min(len(newer), m.opts.Packages.ListLimit)]
	found := make([]PluginVersion, len(list))
	rules := ReadCompatibility(m.opts.Dir).Exemptions
	// Each worker owns a separate slot. A refusal stops assignment of new
	// lookups. All in-flight readers finish before their shared owner returns.
	var mu sync.Mutex
	var next int
	var failed error
	var group sync.WaitGroup
	for range min(len(list), m.opts.Packages.Concurrency) {
		group.Go(func() {
			for {
				mu.Lock()
				if next >= len(list) || failed != nil || result.Problem != "" {
					mu.Unlock()
					return
				}
				idx := next
				next++
				mu.Unlock()
				item, reply, e := m.fetchVersion(ctx, name, list[idx], []*string{listing.registry}, rules)
				if e != nil || reply.problem != "" {
					mu.Lock()
					if result.Problem == "" && failed == nil {
						failed = e
						result.Problem = reply.problem
						result.Attempts = append(slices.Clone(listing.attempts[:len(listing.attempts)-1]), reply.attempts...)
					}
					mu.Unlock()
					return
				}
				found[idx] = item
			}
		})
	}
	group.Wait()
	if failed != nil || result.Problem != "" {
		return result, failed
	}
	result.Status = "listed"
	result.Registry = listing.registry
	result.Installed = target.Installed
	result.Versions = found
	result.Omitted = len(newer) - len(found)
	return result, nil
}
