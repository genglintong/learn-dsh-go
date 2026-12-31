package projection

import (
	"encoding/json"
	"math"
	"slices"
	"time"

	"dsh-lesson/internal/storage"
)

const (
	Name  = "session_projcache"
	Table = "sessions"
)

type Config struct {
	Every    int
	Interval time.Duration
}
type Cache struct {
	store    *storage.Store
	domain   *storage.Domain
	registry Registry
	config   Config
}

func checkpoint(v storage.Value) bool {
	var raw struct {
		Identity map[string]any            `json:"identity"`
		Rows     map[string]map[string]any `json:"rows"`
	}
	if json.Unmarshal(v, &raw) != nil || raw.Rows == nil || raw.Identity == nil {
		return false
	}
	integer := func(v any, low float64) bool {
		n, ok := v.(float64)
		return ok && n >= low && n <= 9007199254740991 && math.Trunc(n) == n
	}
	if !integer(raw.Identity["createdAt"], 0) {
		return false
	}
	for _, key := range []string{"formatVersion", "inheritedEventCount"} {
		if n, ok := raw.Identity[key]; ok && !integer(n, 0) {
			return false
		}
	}
	if cwd, ok := raw.Identity["cwd"]; ok {
		if _, ok = cwd.(string); !ok {
			return false
		}
	}
	if flag, ok := raw.Identity["isSeeded"]; ok {
		if _, ok = flag.(bool); !ok {
			return false
		}
	}
	for _, row := range raw.Rows {
		if _, ok := row["val"]; !ok || !integer(row["ver"], 0) || !integer(row["seq"], -1) {
			return false
		}
	}
	return true
}

func Open(root string, registry Registry, config Config) (*Cache, error) {
	if config.Every < 1 || config.Interval <= 0 || root == "" {
		return nil, ErrState
	}
	store := storage.NewJSON(root, nil)
	domain, e := store.Domains.Open(storage.Spec{
		Name: Name, Version: 7, CompatibleVersions: []int{3, 4, 5, 6},
		Layout: storage.PerRecord, BackupAndSkip: true,
		Tables: map[string]storage.Validator{Table: checkpoint},
	})
	if e != nil {
		_ = store.Close()
		return nil, e
	}
	return &Cache{store, domain, slices.Clone(registry), config}, nil
}
func (c *Cache) Close() error { return c.store.Close() }
func (c *Cache) Save(id string, record Record) error {
	data, err := json.Marshal(record)
	if err != nil || !checkpoint(data) {
		return ErrState
	}
	return c.domain.Put(Table, id, data)
}
func (c *Cache) get(h Header) *Record {
	v, e := c.domain.Get(Table, h.ID)
	if e != nil || v == nil {
		return nil
	}
	var record Record
	if json.Unmarshal(v, &record) != nil || !record.Identity.sameLife(h) {
		return nil
	}
	return &record
}

// Listing needs only lifecycle agreement. Resuming a seeded session also
// needs to agree on how many events came from the parent.
func (c *Cache) View(h Header, keys ...string) *Snapshot {
	record := c.get(h)
	if record == nil || record.Identity.Version != h.Version {
		return nil
	}
	return c.registry.View(record.Rows, keys...)
}
func (c *Cache) Predecessor(h Header) *Snapshot {
	record := c.get(h)
	if record == nil || record.Identity.Version >= h.Version {
		return nil
	}
	return c.registry.View(record.Rows, "title")
}
func (c *Cache) base(h Header) (Rows, error) {
	if h.Inherited < 0 || !h.Seeded && h.Inherited > 0 {
		return nil, ErrIdentity
	}
	record := c.get(h)
	if record == nil || record.Identity != h.identity() {
		return nil, nil
	}
	return record.Rows, nil
}
func (c *Cache) Hydrate(h Header, events []Event) (Rows, *Snapshot, error) {
	rows, e := c.base(h)
	if e != nil {
		return nil, nil, e
	}
	fresh, snap, e := c.registry.Restore(rows, events, 0, h)
	if rows != nil && e != nil {
		return c.registry.Restore(nil, events, 0, h)
	}
	return fresh, snap, e
}
func (c *Cache) Cold(h Header, events []Event) (*Snapshot, error) {
	rows, e := c.base(h)
	if e != nil {
		return nil, e
	}
	fresh, snap, e := c.registry.Restore(rows, events, 0, h)
	if e != nil {
		return nil, e
	}
	_ = c.Save(h.ID, Record{h.identity(), fresh})
	return snap, nil
}
