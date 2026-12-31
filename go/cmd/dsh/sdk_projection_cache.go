package main

import (
	"encoding/json"
	"math"
	"path/filepath"
	"time"

	"dsh-lesson/harness"
	"dsh-lesson/internal/projection"
)

type sdkProjectionCache = projection.Cache
type sdkProjectionPolicy struct{ config projection.Config }

func (p *sdkProjectionPolicy) insert(id string, fields map[string]any) bool {
	switch id {
	case "storage":
		return len(fields) == 0
	case "storage-json":
		// This is a closed set of built-in declarations. Never evaluate patch code.
		return len(fields) == 1 && fields["root"] == "dshHomePath('storages')"
	case "storage-domain":
		return len(fields) == 1 && fields["backend"] == "json"
	case "session-projection-cache":
		n, ok := catalogInteger(fields["writeEveryEvents"])
		ms, valid := catalogInteger(fields["writeIntervalMs"])
		if len(fields) != 2 || !ok || !valid || ms > math.MaxInt32 || n > math.MaxInt32 {
			return false
		}
		p.config = projection.Config{Every: int(n), Interval: time.Duration(ms) * time.Millisecond}
		return true
	}
	return false
}
func (p sdkProjectionPolicy) complete(seen map[string]bool) bool {
	return (!seen["storage-json"] || seen["storage"]) &&
		(!seen["storage-domain"] || seen["storage-json"]) &&
		(p.config.Every == 0 || seen["storage-domain"])
}
func (p sdkProjectionPolicy) open() (*projection.Cache, error) {
	if p.config.Every == 0 {
		return nil, nil
	}
	home := sdkDSHHome()
	if home == "" {
		return nil, harness.Code("invalid_config")
	}
	cache, e := projection.Open(filepath.Join(home, "storages"), sdkProjectionUnits(), p.config)
	if e != nil {
		return nil, harness.Code("session_io")
	}
	return cache, nil
}

// Cache failures never certify or invalidate the authoritative journal.
type sdkProjectionLink struct {
	owner   *projection.Cache
	stream  *projection.Stream
	startup []sdkEventRow
}

func (l *sdkProjectionLink) close() {
	if l.stream != nil {
		_ = l.stream.Close()
	}
	*l = sdkProjectionLink{}
}
func toProjectionEvent(event sdkEvent) (projection.Event, error) {
	wire, e := offsetSDKEvent(event, -1)
	if e != nil {
		return projection.Event{}, e
	}
	var data map[string]any
	if json.Unmarshal(wire.Data, &data) != nil {
		return projection.Event{}, projection.ErrState
	}
	return projection.Event{Seq: wire.Seq, Type: wire.Type, Data: data, SurfaceOp: wire.SurfaceOp}, nil
}

// A resumed session becomes observable after repair and the resume marker.
// Include just those new committed rows in the initial creation checkpoint.
func (t *sdkTimeline) beginCache(cache *projection.Cache) {
	if cache != nil && t.native {
		t.checkpoints.owner = cache
		t.checkpoints.startup = []sdkEventRow{}
	}
}
func (t *sdkTimeline) cacheCreated(rows []sdkEventRow) {
	if t.checkpoints.startup == nil {
		return
	}
	committed := append(rows[:len(rows):len(rows)], t.checkpoints.startup...)
	t.checkpoints.startup = nil
	t.bindCache(t.checkpoints.owner, committed)
}

func (t *sdkTimeline) bindCache(cache *projection.Cache, rows []sdkEventRow) {
	if cache == nil || !t.native {
		return
	}
	t.checkpoints.owner = cache
	if t.deliveryHeader == nil {
		return
	}
	raw, e := json.Marshal(t.deliveryHeader)
	var header projection.Header
	if e != nil || json.Unmarshal(raw, &header) != nil || header.ID != t.nativeID || header.Version != 4 {
		t.checkpoints.close()
		return
	}
	_, header.Seeded = t.deliveryHeader["seedLength"]
	events := make([]projection.Event, 0, len(rows))
	for _, row := range rows {
		for _, event := range row.events() {
			next, e := toProjectionEvent(event)
			if e != nil {
				t.checkpoints.close()
				return
			}
			if header.Seeded && next.Type == "session/end-seed" && next.Data["inherited"] == true {
				header.Inherited = next.Seq
			}
			events = append(events, next)
		}
	}
	stream, e := cache.Track(header, events)
	if e != nil {
		t.checkpoints.close()
		return
	}
	t.checkpoints.stream = stream
}
func (t *sdkTimeline) cacheCommitted(row sdkEventRow) {
	if t.checkpoints.owner == nil {
		return
	}
	if t.checkpoints.startup != nil {
		t.checkpoints.startup = append(t.checkpoints.startup, row)
		return
	}
	if t.checkpoints.stream == nil {
		t.bindCache(t.checkpoints.owner, nil)
	}
	if t.checkpoints.stream == nil {
		return
	}
	for _, event := range row.events() {
		next, e := toProjectionEvent(event)
		if e != nil {
			t.checkpoints.close()
			return
		}
		t.checkpoints.stream.Observe(next)
	}
}
