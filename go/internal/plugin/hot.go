package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"time"

	"dsh-lesson/internal/hmr"
	"dsh-lesson/internal/profile"
)

// Modules are explicitly registered by the host. Configurations can select a
// registered factory, but cannot provide code, an import path or a command.
type Stop func(context.Context) error
type LiveModule struct {
	File            string
	Dependencies    []string
	Host, Unmanaged bool
	Start           Start
	Prepare         Prepare
}
type HotOptions struct {
	Modules      map[string]LiveModule
	Watch        bool
	WatchSources bool
	Interval     time.Duration
	OnError      func()
}
type Generation struct {
	Reload
	Pending []hmr.Pending
}

func copyConfig(row Fields) Fields {
	raw, _ := json.Marshal(row)
	var out Fields
	_ = json.Unmarshal(raw, &out)
	return out
}

type liveInstance struct {
	row   Fields
	stop  Stop
	start Start
}
type liveProfile struct {
	manager  *Manager
	config   HotOptions
	files    *hmr.ModuleFiles
	watches  []*hmr.Watch
	cancel   context.CancelFunc
	active   map[string]liveInstance
	order    []string
	packages map[string]string
	failed   map[string]Fields
	last     [32]byte
}
type liveKey struct{ manager *Manager }

func (m *Manager) EnableHotReload(ctx context.Context, opts HotOptions) error {
	if ctx.Value(liveKey{m}) != nil {
		return hmr.ErrNested
	}
	return m.serial.RunExclusive(ctx, func(ctx context.Context) error {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.closed || m.opts.Reconcile != nil {
			return ErrUnavailable
		}
		opts.Modules = maps.Clone(opts.Modules)
		for name, def := range opts.Modules {
			if def.Start == nil && def.Prepare == nil {
				return ErrManifest
			}
			def.Dependencies = slices.Clone(def.Dependencies)
			opts.Modules[name] = def
		}
		h := &liveProfile{manager: m, config: opts, files: hmr.NewModuleFiles(), active: map[string]liveInstance{}}
		result, e := h.refresh(ctx, false, nil)
		if e != nil {
			h.stop(ctx)
			return e
		}
		if opts.Watch || opts.WatchSources {
			if e = h.observe(); e != nil {
				h.stop(ctx)
				return e
			}
		}
		m.hot = h
		m.live = result.Live
		m.opts.Reconcile = func(ctx context.Context, rows []Fields, required []string) (Reload, error) {
			current, e := h.apply(ctx, rows, required)
			if current.RestartReason == "" && len(current.Pending) > 0 {
				current.RestartReason = current.Pending[0].Reason
			}
			return current.Reload, e
		}
		return nil
	})
}
func (m *Manager) RefreshProfile(ctx context.Context, required ...string) (Generation, error) {
	return m.refreshProfile(ctx, false, required)
}
func (m *Manager) refreshProfile(ctx context.Context, automatic bool, required []string) (Generation, error) {
	var current Generation
	if ctx.Value(liveKey{m}) != nil {
		return current, hmr.ErrNested
	}
	e := m.serial.RunExclusive(ctx, func(ctx context.Context) error {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.closed || m.hot == nil {
			return ErrUnavailable
		}
		var e error
		current, e = m.hot.refresh(ctx, automatic, required)
		if current.Live != nil {
			m.live = slices.Clone(current.Live)
		}
		return e
	})
	return current, e
}
func (m *Manager) ModuleActive(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return !m.closed && slices.ContainsFunc(m.live, func(v LiveEntry) bool { return v.ModuleName == name && v.Enabled && v.FiberPhase == "active" })
}

func (h *liveProfile) observe() error {
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	set := hmr.WatchSet{Interval: h.config.Interval, OnError: func(error) {
		if h.config.OnError != nil {
			h.config.OnError()
		}
	}}
	var targets []string
	if h.config.Watch {
		targets = []string{profile.PatchFile, "package.json"}
	}
	for _, name := range targets {
		// Native callbacks have a different lifetime from this transaction.
		w, e := set.Watch(ctx, h.manager.userFile(name), func(wctx context.Context) error {
			_, e := h.manager.refreshProfile(wctx, true, nil)
			return e
		})
		if e != nil {
			return e
		}
		h.watches = append(h.watches, w)
	}
	if h.config.WatchSources {
		known := hmr.Set{}
		for _, factory := range h.config.Modules {
			if factory.Prepare == nil {
				continue
			}
			for _, file := range append([]string{factory.File}, factory.Dependencies...) {
				if !sourcePath(file) || known[file] {
					continue
				}
				known[file] = true
				w, e := set.Watch(ctx, file, func(ctx context.Context) error { return h.manager.replaceSources(ctx, true, []string{file}) })
				if e != nil {
					return e
				}
				h.watches = append(h.watches, w)
			}
		}
	}
	return nil
}
func (h *liveProfile) stop(ctx context.Context) {
	if h.cancel != nil {
		h.cancel()
	}
	for _, watch := range h.watches {
		_ = watch.Close(ctx)
	}
	for _, id := range slices.Backward(h.order) {
		if stop := h.active[id].stop; stop != nil {
			_ = stop(context.WithValue(ctx, liveKey{h.manager}, true))
		}
	}
	h.order = nil
	h.active = nil
}
func (h *liveProfile) refresh(ctx context.Context, automatic bool, required []string) (Generation, error) {
	m := h.manager
	s, e := m.snapshot()
	if e != nil {
		return Generation{}, e
	}
	// A change confined to package dependencies does not select new bundles.
	raw, _ := json.Marshal(s.selected)
	stamp := sha256.Sum256(append(raw, s.patch...))
	if automatic && stamp == h.last {
		return Generation{}, nil
	}
	result, e := h.apply(ctx, s.rows, required)
	if e == nil {
		h.last = stamp
	}
	return result, e
}
func (h *liveProfile) resolution() (map[string]string, bool, error) {
	v, e := h.manager.manifest()
	if e != nil {
		return nil, false, e
	}
	next := map[string]string{}
	for _, name := range v.selected {
		item, e := h.manager.resolve(name)
		if e != nil {
			continue
		}
		if old := h.packages[name]; old != "" && old != item.dir {
			return nil, true, nil
		}
		next[name] = item.dir
	}
	return next, false, nil
}
func (h *liveProfile) moduleGraph() (hmr.Modules, []string) {
	env := hmr.Modules{Importers: hmr.Graph{}, Host: hmr.Set{}}
	var files []string
	for _, id := range h.order {
		mod := h.config.Modules[text(h.active[id].row["name"])]
		if mod.File == "" {
			continue
		}
		files = append(files, mod.File)
		if mod.Host {
			env.Host[mod.File] = true
		}
		env.Running = append(env.Running, hmr.Fiber{ID: id, Module: mod.File, Managed: !mod.Unmanaged})
		for _, file := range mod.Dependencies {
			files = append(files, file)
			env.Importers[file] = append(env.Importers[file], mod.File)
		}
	}
	return env, files
}
func (h *liveProfile) apply(ctx context.Context, rows []Fields, required []string) (Generation, error) {
	var result Generation
	ctx = context.WithValue(ctx, liveKey{h.manager}, true)
	packages, moved, e := h.resolution()
	if e != nil {
		return result, e
	}
	if moved {
		result.RestartReason = "package-moved"
		return result, nil
	}
	at := hmr.FileTime()
	graph, loaded := h.moduleGraph()
	check := h.files.Compare(loaded)
	plan := graph.PlanReplacement(check.Stale)
	result.Pending = plan.Pending
	kept := map[string]bool{}
	for _, p := range plan.Pending {
		kept[p.Path] = true
	}
	defer func() {
		_, urls := h.moduleGraph()
		h.files.Observe(urls, hmr.Observation{At: at, Seen: check.Seen, Retained: kept})
	}()
	selected := map[string]Fields{}
	result.Live = ProjectEntries(rows)
	for _, row := range rows {
		id := text(row["id"])
		if id == "" {
			continue
		}
		if _, ok := selected[id]; ok {
			return Generation{}, ErrManifest
		}
		selected[id] = row
	}
	// Stop children before their providers. A later activation failure must
	// leave the real status visible and retriable, never claim the old copy runs.
	problem := false
	for _, id := range slices.Backward(h.order) {
		previous := h.active[id]
		if !slices.Contains(plan.Fibers, id) && reflect.DeepEqual(previous.row, selected[id]) {
			continue
		}
		if previous.stop != nil && previous.stop(ctx) != nil {
			problem = true
		}
		delete(h.active, id)
	}
	h.order = nil
	failures := map[string]Fields{}
	for i := range result.Live {
		row := &result.Live[i]
		if !row.Enabled || row.ID == "" {
			continue
		}
		factory, registered := h.config.Modules[row.ModuleName]
		if !registered {
			continue
		}
		id := row.ID
		if _, ok := h.active[id]; !ok {
			start, e := factory.load(ctx)
			var stop Stop
			if e == nil {
				stop, e = start(ctx, copyConfig(selected[id]))
			}
			if e != nil {
				if stop != nil {
					_ = stop(ctx)
				}
				row.FiberPhase = "inactive"
				failures[id] = selected[id]
				if slices.Contains(required, id) || !reflect.DeepEqual(h.failed[id], selected[id]) {
					problem = true
				}
				result.Warnings = append(result.Warnings, "plugin activation failed")
				continue
			}
			h.active[id] = liveInstance{row: selected[id], stop: stop, start: start}
		}
		h.order = append(h.order, id)
	}
	h.packages, h.failed = packages, failures
	if problem {
		return result, ErrUnavailable
	}
	return result, nil
}
