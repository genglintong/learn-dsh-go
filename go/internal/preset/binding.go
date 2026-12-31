package preset

import (
	"slices"
	"sync"
)

type Lease struct {
	registry   *Registry
	generation *generation
	once       sync.Once
}

func (r *Registry) Acquire(id string) (*Lease, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	record, e := r.requested(id)
	if e != nil {
		return nil, e
	}
	if record.live == nil || record.broken != "" {
		return nil, ErrInvalid
	}
	return r.retain(record.live), nil
}
func (r *Registry) retain(g *generation) *Lease {
	g.refs++
	return &Lease{registry: r, generation: g}
}
func (l *Lease) Key() uint64 { return l.generation.key }
func (l *Lease) Close() {
	l.once.Do(func() {
		r := l.registry
		r.mu.Lock()
		l.generation.refs--
		dispose := r.collect(l.generation)
		r.mu.Unlock()
		if dispose != nil {
			dispose()
		}
	})
}

type Binding struct {
	serial   sync.Mutex
	mu       sync.RWMutex
	lease    *Lease
	selected string
}

func (r *Registry) Mount(id, recorded string) (*Binding, error) {
	l, err := r.Acquire(id)
	if err != nil {
		return nil, err
	}
	return &Binding{lease: l, selected: recorded}, nil
}
func (b *Binding) ComposeFrom() (*Binding, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.lease == nil {
		return nil, ErrNotFound
	}
	l := b.lease
	r := l.registry
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil, ErrNotFound
	}
	return &Binding{lease: r.retain(l.generation), selected: l.generation.id}, nil
}
func (b *Binding) Close() {
	b.serial.Lock()
	defer b.serial.Unlock()
	b.mu.Lock()
	l := b.lease
	b.lease = nil
	b.mu.Unlock()
	if l != nil {
		l.Close()
	}
}
func (b *Binding) Selected() string { b.mu.RLock(); defer b.mu.RUnlock(); return b.selected }
func (b *Binding) live() *generation {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.lease == nil {
		return nil
	}
	return b.lease.generation
}
func (b *Binding) ID() string {
	if g := b.live(); g != nil {
		return g.id
	}
	return ""
}
func (b *Binding) Service(key string) any {
	if g := b.live(); g != nil {
		return g.services[key]
	}
	return nil
}
func (b *Binding) Tools() []string {
	if g := b.live(); g != nil {
		return slices.Clone(g.tools)
	}
	return nil
}
func (b *Binding) Sections() []string {
	if g := b.live(); g != nil {
		return slices.Clone(g.sections)
	}
	return nil
}

// Select serializes only this agent. A failing write does not poison the
// next operation. The selected projection follows the durable event.
func (b *Binding) Select(id string, started func() bool, appendEvent func(string) error) error {
	b.serial.Lock()
	defer b.serial.Unlock()
	if started != nil && started() {
		return ErrLocked
	}
	if id == "" {
		return ErrNotFound
	}
	b.mu.RLock()
	current, recorded := b.lease, b.selected
	b.mu.RUnlock()
	if current == nil {
		return ErrNotFound
	}
	next, err := current.registry.Acquire(id)
	if err != nil {
		return err
	}
	if next.Key() == current.Key() && recorded == id {
		next.Close()
		return nil
	}
	if appendEvent != nil {
		if e := appendEvent(id); e != nil {
			next.Close()
			return e
		}
	}
	b.mu.Lock()
	b.lease = next
	b.selected = id
	b.mu.Unlock()
	current.Close()
	return nil
}
