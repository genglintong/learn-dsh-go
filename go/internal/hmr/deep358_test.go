package hmr

import (
	"testing"
	"time"
)

func TestDeep358LaterWrite(t *testing.T) {
	f, p, paths := source(t)
	write(t, p, "v1", 4000)
	f.Refresh(paths)
	write(t, p, "v2", 5000)
	check := f.Compare(paths)
	f.Observe(paths, Observation{Seen: check.Seen, Retained: map[string]bool{p: true}})
	same(t, f.Compare(paths).Stale, paths)
	write(t, p, "v3", 6000)
	f.Observe(paths, Observation{Seen: check.Seen, At: time.UnixMilli(5000)})
	same(t, f.Compare(paths).Stale, paths)
	current := f.Compare(paths)
	f.Observe(paths, Observation{Seen: current.Seen})
	same(t, len(f.Compare(paths).Stale), 0)
	f.Observe(nil, Observation{})
	same(t, len(f.records), 0)
}
