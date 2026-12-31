// Package projection turns a durable event prefix into versioned, restartable
// state. A state cell and its client-facing view may have different shapes.
package projection

import (
	"errors"
	"slices"
)

var (
	ErrIdentity = errors.New("invalid checkpoint identity")
	ErrGap      = errors.New("projection event sequence is not contiguous")
	ErrRewind   = errors.New("projection requires a full log")
	ErrState    = errors.New("invalid projection state")
)

type Header struct {
	ID        string `json:"id"`
	Version   int    `json:"version"`
	Created   int64  `json:"createdAt"`
	CWD       string `json:"cwd,omitempty"`
	Seeded    bool   `json:"isSeeded"`
	Inherited int    `json:"inheritedEventCount"`
}
type Identity struct {
	Version   int    `json:"formatVersion"`
	Created   int64  `json:"createdAt"`
	CWD       string `json:"cwd,omitempty"`
	Seeded    bool   `json:"isSeeded"`
	Inherited int    `json:"inheritedEventCount"`
}

func (h Header) identity() Identity {
	return Identity{h.Version, h.Created, h.CWD, h.Seeded, h.Inherited}
}
func (i Identity) sameLife(h Header) bool {
	return i.Created == h.Created && i.CWD == h.CWD && i.Seeded == h.Seeded
}

type Event struct {
	Seq       int            `json:"seq"`
	Type      string         `json:"type"`
	Data      map[string]any `json:"data"`
	SurfaceOp any            `json:"surfaceOp,omitempty"`
}
type Row struct {
	Version int `json:"ver"`
	Seq     int `json:"seq"`
	Value   any `json:"val"`
}
type Rows map[string]Row
type Record struct {
	Identity Identity `json:"identity"`
	Rows     Rows     `json:"rows"`
}
type Snapshot struct {
	AsOfSeq int            `json:"asOfSeq"`
	Values  map[string]any `json:"values"`
}
type Definition struct {
	Key     string
	Version int
	Init    func(Header) any
	Valid   func(any) bool
	Apply   func(any, Event) (any, error)
	View    func(any) any
}
type Registry []Definition

// Read one already-observed event too. If the log has shrunk since the
// checkpoint, that overlap distinguishes truncation from an empty new tail.
func (r Registry) Floor(rows Rows) (int, bool) {
	floor := 0
	for i, def := range r {
		row, ok := rows[def.Key]
		if !ok || row.Version != def.Version {
			return 0, true
		}
		if i == 0 || row.Seq < floor {
			floor = max(0, row.Seq)
		}
	}
	return floor, len(r) > 0
}

func (r Registry) View(rows Rows, keys ...string) *Snapshot {
	var snapshot *Snapshot
	for _, def := range r {
		if def.View == nil || keys != nil && !slices.Contains(keys, def.Key) {
			continue
		}
		row, ok := rows[def.Key]
		if !ok || row.Version != def.Version || !def.Valid(row.Value) {
			continue
		}
		if snapshot == nil {
			snapshot = &Snapshot{row.Seq, map[string]any{}}
		}
		snapshot.AsOfSeq = min(snapshot.AsOfSeq, row.Seq)
		snapshot.Values[def.Key] = def.View(row.Value)
	}
	return snapshot
}

func (r Registry) Restore(rows Rows, events []Event, base int, h Header) (Rows, *Snapshot, error) {
	if base < 0 {
		return nil, nil, ErrGap
	}
	for i, event := range events {
		if event.Seq != base+i {
			return nil, nil, ErrGap
		}
	}
	end := base + len(events) - 1
	next := make(Rows, len(r))
	view := &Snapshot{end, map[string]any{}}
	for _, def := range r {
		row, ok := rows[def.Key]
		usable := ok && row.Version == def.Version && row.Seq >= base-1 && row.Seq <= end
		if !usable {
			if base != 0 {
				return nil, nil, ErrRewind
			}
			row = Row{def.Version, -1, def.Init(h)}
		} else if !def.Valid(row.Value) {
			return nil, nil, ErrState
		}
		for _, event := range events[row.Seq+1-base:] {
			value, e := def.Apply(row.Value, event)
			if e != nil {
				return nil, nil, e
			}
			row.Value = value
		}
		row.Seq = end
		next[def.Key] = row
		if def.View != nil {
			view.Values[def.Key] = def.View(row.Value)
		}
	}
	return next, view, nil
}
