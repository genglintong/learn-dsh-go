package hmr

import "strings"

// Imports point from an entry to its dependencies. Replacement uses the
// opposite direction, from one modified file to all of its consumers.
type Graph map[string][]string
type Set map[string]bool

func (g Graph) Reach(roots []string) []string {
	seen := Set{}
	var queue []string
	enqueue := func(id string) {
		if !seen[id] {
			seen[id] = true
			queue = append(queue, id)
		}
	}
	for _, id := range roots {
		enqueue(id)
	}
	for i := 0; i < len(queue); i++ {
		for _, id := range g[queue[i]] {
			enqueue(id)
		}
	}
	return queue
}

// AnalyzeChanges accepts a dependency of a source update only when it can
// reach one of the changed files. Cycles with no such path stay untouched.
func AnalyzeChanges(changed, externals []string, linked Graph) (accepted, declined Set) {
	accepted, declined = Set{}, Set{}
	reverse := Graph{}
	for _, id := range externals {
		declined[id] = true
	}
	queue := append([]string{}, changed...)
	visited := Set{}
	for i := 0; i < len(queue); i++ {
		source := queue[i]
		if visited[source] {
			continue
		}
		visited[source] = true
		for _, d := range linked[source] {
			if declined[d] || strings.HasPrefix(d, "node:") || strings.Contains(d, "/node_modules/") {
				continue
			}
			reverse[d] = append(reverse[d], source)
			queue = append(queue, d)
		}
	}
	for _, id := range reverse.Reach(changed) {
		accepted[id] = true
	}
	for id := range visited {
		if !accepted[id] {
			declined[id] = true
		}
	}
	return
}

type Fiber struct {
	ID      string
	Module  string
	Parent  string
	Managed bool
}
type Pending struct {
	Path   string
	Reason string
}
type Replacement struct {
	Pending                             []Pending
	Evicted, Manifests, Plugins, Fibers []string
}
type Modules struct {
	Importers Graph
	Roots     []string
	Host      Set
	Running   []Fiber
}

func HasOwner(id string, all map[string]Fiber, affected Set) bool {
	seen := Set{}
	for id != "" && !seen[id] {
		seen[id] = true
		item, ok := all[id]
		if !ok {
			return false
		}
		if item.Managed && affected[id] {
			return true
		}
		id = item.Parent
	}
	return false
}

func unique() func(*[]string, string) {
	seen := Set{}
	return func(out *[]string, s string) {
		if !seen[s] {
			*out = append(*out, s)
			seen[s] = true
		}
	}
}

// PlanReplacement never stops a host module or an unowned plugin. Classify
// each changed dependency separately so an unrelated one can still reload.
func (m Modules) PlanReplacement(stale []string) Replacement {
	var plan Replacement
	byID := map[string]Fiber{}
	instances := map[string][]Fiber{}
	for _, f := range m.Running {
		byID[f.ID] = f
		instances[f.Module] = append(instances[f.Module], f)
	}
	evict, invalidate, plugin, stop := unique(), unique(), unique(), unique()
	for _, file := range stale {
		paths := m.Importers.Reach([]string{file})
		affected := Set{}
		var running []Fiber
		reason := ""
		for _, k := range paths {
			if m.Host[k] {
				reason = "host-module"
				break
			}
			for _, fiber := range instances[k] {
				affected[fiber.ID] = true
				running = append(running, fiber)
			}
		}
		if reason == "" {
			for _, f := range running {
				if !HasOwner(f.ID, byID, affected) {
					reason = "unmanaged-plugin"
					break
				}
			}
		}
		if reason != "" {
			plan.Pending = append(plan.Pending, Pending{file, reason})
			continue
		}
		for _, manifest := range PackageManifests(file, m.Roots) {
			invalidate(&plan.Manifests, manifest)
		}
		for _, k := range paths {
			evict(&plan.Evicted, k)
		}
		for _, f := range running {
			plugin(&plan.Plugins, f.Module)
			stop(&plan.Fibers, f.ID)
		}
	}
	return plan
}
