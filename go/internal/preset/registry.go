package preset

import (
	"maps"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"
)

type Module struct {
	Requires []string
	Start    func(config, services Fields) (Contribution, error)
}
type Contribution struct {
	Tools, Sections []string
	Services        Fields
	Close           func()
}
type generation struct {
	key                      uint64
	id                       string
	refs                     int
	retired                  bool
	services                 Fields
	tools, sections, modules []string
	rows                     []View
	close                    []func()
}

func (g *generation) dispose() {
	for i := len(g.close) - 1; i >= 0; i-- {
		g.close[i]()
	}
}

type record struct {
	def    Definition
	broken string
	live   *generation
}
type Registry struct {
	mu sync.Mutex
	// Registration can call module factories. Readers never observe a
	// half-mounted tree, and callbacks do not run under mu.
	mountMu     sync.Mutex
	modules     map[string]Module
	defaults    Defaults
	defs        map[string]*record
	order       []string
	next        uint64
	generations map[uint64]*generation
	closed      bool
}

func New(opts Defaults, modules map[string]Module) *Registry {
	return &Registry{modules: maps.Clone(modules), defaults: opts, defs: map[string]*record{}, generations: map[uint64]*generation{}}
}
func (r *Registry) SetDefault(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.defaults.SelectedDefault = id
}
func (r *Registry) defaultID() string {
	if r.defaults.SelectedDefault != "" {
		return r.defaults.SelectedDefault
	}
	return r.defaults.Default
}
func (r *Registry) DefaultID() string { r.mu.Lock(); defer r.mu.Unlock(); return r.defaultID() }
func (r *Registry) Register(def Definition) (func(), error) {
	owned, e := duplicate(def)
	if e != nil || strings.TrimSpace(def.ID) == "" {
		return nil, ErrInvalid
	}
	r.mountMu.Lock()
	defer r.mountMu.Unlock()
	r.mu.Lock()
	busy := r.closed || r.defs[def.ID] != nil
	r.mu.Unlock()
	if busy {
		return nil, ErrConflict
	}
	record := r.activate(owned)
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		if record.live != nil {
			record.live.dispose()
		}
		return nil, ErrConflict
	}
	r.order = append(r.order, def.ID)
	r.defs[def.ID] = record
	if g := record.live; g != nil {
		r.next++
		g.key = r.next
		r.generations[g.key] = g
	}
	r.mu.Unlock()
	return sync.OnceFunc(func() { r.unregister(record) }), nil
}
func (r *Registry) activate(def Definition) *record {
	item := &record{def: def, broken: EntryListProblem(def.Plugins)}
	if item.broken != "" {
		return item
	}
	g := &generation{id: def.ID, services: Fields{}, rows: []View{}, modules: []string{}}
	rows, _ := duplicate(def.Plugins)
	var plan []entry
	flattenRows(rows, true, nil, &plan)
	pending := []int{}
	for i, row := range plan {
		g.rows = append(g.rows, row.view)
		if row.view.Enabled == "conditional" {
			item.broken = "condition requires a host decision"
			return item
		}
		if row.view.Enabled == true {
			pending = append(pending, i)
		}
	}
	// A later declaration can provide an earlier entry's dependency. Each
	// pass either starts a plugin or finishes with a diagnostic.
	for len(pending) > 0 {
		waiting := []int{}
		for _, i := range pending {
			row := plan[i]
			m, ok := r.modules[row.view.ModuleName]
			if !ok {
				item.broken = "plugin is unavailable"
				break
			}
			ready := true
			for _, name := range m.Requires {
				if _, exists := g.services[name]; !exists {
					ready = false
					break
				}
			}
			if !ready {
				waiting = append(waiting, i)
				continue
			}
			if reason := g.start(m, row); reason != "" {
				item.broken = reason
				break
			}
			g.rows[i].FiberState = 2
		}
		if item.broken == "" && len(waiting) == len(pending) {
			item.broken = "waiting for a required service"
		}
		if item.broken != "" {
			g.dispose()
			return item
		}
		pending = waiting
	}
	for _, view := range g.rows {
		if view.Enabled == true {
			g.modules = append(g.modules, view.ModuleName)
		}
	}
	item.live = g
	return item
}
func (g *generation) start(m Module, row entry) string {
	if m.Start == nil {
		return ""
	}
	supplied, err := m.Start(row.config, maps.Clone(g.services))
	if supplied.Close != nil {
		g.close = append(g.close, supplied.Close)
	}
	if err != nil {
		return "plugin activation failed"
	}
	for k, v := range supplied.Services {
		if !row.isolated[k] {
			return "preset services require isolation"
		}
		if _, exists := g.services[k]; exists {
			return "duplicate service"
		}
		g.services[k] = v
	}
	for _, tool := range supplied.Tools {
		if tool == "" || slices.Contains(g.tools, tool) {
			return "invalid or duplicate tool"
		}
		g.tools = append(g.tools, tool)
	}
	g.sections = append(g.sections, supplied.Sections...)
	return ""
}
func (r *Registry) unregister(record *record) {
	r.mu.Lock()
	id := record.def.ID
	if r.defs[id] != record {
		r.mu.Unlock()
		return
	}
	delete(r.defs, id)
	if i := slices.Index(r.order, id); i >= 0 {
		r.order = slices.Delete(r.order, i, i+1)
	}
	g := record.live
	if g != nil {
		g.retired = true
	}
	dispose := r.collect(g)
	r.mu.Unlock()
	if dispose != nil {
		dispose()
	}
}

// Caller holds mu. Teardown always runs after unlocking, once the final
// agent, child or inspection lease has released its revision.
func (r *Registry) collect(g *generation) func() {
	if g == nil || !g.retired || g.refs > 0 || r.generations[g.key] != g {
		return nil
	}
	delete(r.generations, g.key)
	return g.dispose
}
func (r *Registry) Close() {
	r.mu.Lock()
	r.closed = true
	records := slices.Collect(maps.Values(r.defs))
	r.mu.Unlock()
	for _, d := range records {
		r.unregister(d)
	}
}
func (r *Registry) requested(id string) (*record, error) {
	if id == "" {
		id = r.defaultID()
	}
	if id == "" {
		return nil, ErrNoDefault
	}
	item := r.defs[id]
	if item == nil || r.closed {
		return nil, ErrNotFound
	}
	return item, nil
}
func (r *Registry) Resolve(name string) (Metadata, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	item, err := r.requested(name)
	if err != nil {
		return Metadata{}, err
	}
	return Metadata{ID: item.def.ID, Broken: item.broken}, nil
}
func (r *Registry) List() []Metadata {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Metadata{}
	for _, id := range r.order {
		item := r.defs[id]
		d := item.def
		var order *float64
		if d.Order != nil {
			v := *d.Order
			order = &v
		}
		out = append(out, Metadata{d.ID, d.Name, d.Description, order, item.broken, d.ID == r.defaultID()})
	}
	slices.SortFunc(out, compareMetadata)
	return out
}
func compareMetadata(a, b Metadata) int {
	if a.Order != nil && (b.Order == nil || *a.Order < *b.Order) {
		return -1
	}
	if b.Order != nil && (a.Order == nil || *b.Order < *a.Order) {
		return 1
	}
	return strings.Compare(a.ID, b.ID)
}

// ReadDocument returns the trusted author's composition, including plugin config.
func (r *Registry) ReadDocument(id string) (Document, error) {
	return r.readDocument(id, false)
}

// PublicDocument discloses the shape of a composition to a controller.
// Plugin arguments and dynamic conditions are private even in disabled groups.
func (r *Registry) PublicDocument(id string) (Document, error) {
	return r.readDocument(id, true)
}

func filteredRows(rows []any) []any {
	out := make([]any, 0, len(rows))
	for _, raw := range rows {
		row := object(raw)
		view := Fields{}
		for _, k := range []string{"name", "id"} {
			if s, ok := row[k].(string); ok {
				view[k] = s
			}
		}
		if b, ok := row["disabled"].(bool); ok {
			view["disabled"] = b
		} else if row["disabled"] != nil {
			view["disabled"] = "conditional"
		}
		if row["group"] == true {
			children, _ := row["config"].([]any)
			view["group"], view["config"] = true, filteredRows(children)
		}
		out = append(out, view)
	}
	return out
}

func (r *Registry) PublicInventory() []Composition {
	views := r.Inventory()
	for _, v := range views {
		for i := range v.Rows {
			v.Rows[i].Condition = ""
		}
	}
	return views
}

func (r *Registry) readDocument(id string, public bool) (Document, error) {
	r.mu.Lock()
	record := r.defs[id]
	r.mu.Unlock()
	if record == nil {
		return Document{}, ErrNotFound
	}
	d := record.def
	if public {
		d.Plugins = filteredRows(d.Plugins)
	}
	data, e := yaml.Marshal(d.Plugins)
	if e != nil {
		return Document{}, ErrInvalid
	}
	return Document{d.ID, d.Name, d.Description, string(data)}, nil
}
func (r *Registry) Inventory() []Composition {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Composition{}
	for _, id := range r.order {
		record := r.defs[id]
		d := record.def
		rows := Flatten(d.Plugins)
		if g := record.live; g != nil {
			rows, _ = duplicate(g.rows)
		}
		out = append(out, Composition{id, d.Name, d.Description, id == r.defaultID(), record.broken, rows})
	}
	return out
}
func (r *Registry) Inspect() []Inspection {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []Inspection{}
	for _, key := range slices.Sorted(maps.Keys(r.generations)) {
		g := r.generations[key]
		out = append(out, Inspection{g.id, slices.Clone(g.modules)})
	}
	return out
}
