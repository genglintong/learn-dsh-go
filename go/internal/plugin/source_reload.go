package plugin

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"dsh-lesson/internal/hmr"
)

type Start func(context.Context, Fields) (Stop, error)
type Prepare func(context.Context) (Start, error)

func (mod LiveModule) load(ctx context.Context) (Start, error) {
	if mod.Prepare == nil {
		return mod.Start, nil
	}
	start, e := mod.Prepare(ctx)
	if e != nil {
		return nil, e
	}
	if start == nil {
		return nil, ErrUnavailable
	}
	return start, nil
}
func sourcePath(file string) bool {
	return file != "" && !strings.Contains("/"+filepath.ToSlash(file), "/node_modules/") && !strings.HasPrefix(file, "node:")
}

// ReplaceSources handles a source edit, not a profile reconciliation. A
// candidate must fully load before the first running instance is stopped.
func (m *Manager) ReplaceSources(ctx context.Context, files ...string) error {
	return m.replaceSources(ctx, false, files)
}
func (m *Manager) replaceSources(ctx context.Context, automatic bool, files []string) error {
	if ctx.Value(liveKey{m}) != nil {
		return hmr.ErrNested
	}
	return m.serial.RunExclusive(ctx, func(ctx context.Context) error {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.closed || m.hot == nil {
			return ErrUnavailable
		}
		if automatic {
			files = m.hot.files.Compare(files).Stale
		}
		return m.hot.installSources(context.WithValue(ctx, liveKey{m}, true), files)
	})
}

type candidate struct {
	id    string
	old   liveInstance
	start Start
}

func (h *liveProfile) candidates(ctx context.Context, paths []string) ([]candidate, error) {
	graph, known := h.moduleGraph()
	var changed []string
	for _, file := range paths {
		if sourcePath(file) && slices.Contains(known, file) {
			changed = append(changed, file)
		}
	}
	plan := graph.PlanReplacement(changed)
	if len(plan.Pending) > 0 {
		return nil, ErrUnavailable
	}
	var out []candidate
	prepared := map[string]Start{}
	for _, id := range h.order {
		if !slices.Contains(plan.Fibers, id) {
			continue
		}
		old := h.active[id]
		key := text(old.row["name"])
		def := h.config.Modules[key]
		if !sourcePath(def.File) {
			continue
		}
		if def.Prepare == nil {
			return nil, ErrUnavailable
		}
		if prepared[key] == nil {
			start, e := def.load(ctx)
			if e != nil {
				return nil, e
			}
			prepared[key] = start
		}
		out = append(out, candidate{id, old, prepared[key]})
	}
	return out, nil
}
func (h *liveProfile) installSources(ctx context.Context, changed []string) error {
	candidates, e := h.candidates(ctx, changed)
	if e != nil {
		return e
	}
	for i, item := range candidates {
		if item.old.stop != nil {
			if err := item.old.stop(ctx); err != nil && h.config.OnError != nil {
				h.config.OnError()
			}
		}
		delete(h.active, item.id)
		stop, e := item.start(ctx, copyConfig(item.old.row))
		if e != nil {
			repair := context.WithoutCancel(ctx)
			if stop != nil {
				_ = stop(repair)
			}
			h.restoreSources(repair, candidates[:i+1])
			return e
		}
		h.active[item.id] = liveInstance{row: item.old.row, stop: stop, start: item.start}
	}
	if len(candidates) > 0 {
		h.files.Refresh(changed)
	}
	return nil
}
func (h *liveProfile) restoreSources(ctx context.Context, removed []candidate) {
	for _, item := range removed {
		if replacement := h.active[item.id]; replacement.stop != nil {
			_ = replacement.stop(ctx)
		}
		delete(h.active, item.id)
		restored := item.old
		stop, e := restored.start(ctx, copyConfig(restored.row))
		if e == nil {
			restored.stop = stop
			h.active[item.id] = restored
			continue
		}
		if stop != nil {
			_ = stop(ctx)
		}
		for i, row := range h.manager.live {
			if row.ID == item.id {
				h.manager.live[i].FiberPhase = "inactive"
			}
		}
		if h.config.OnError != nil {
			h.config.OnError()
		}
	}
	h.order = slices.DeleteFunc(h.order, func(id string) bool { _, ok := h.active[id]; return !ok })
}
