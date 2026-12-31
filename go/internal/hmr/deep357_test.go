package hmr

import (
	"os"
	"testing"
	"time"
)

func TestDeep357Compare(t *testing.T) {
	f, p, paths := source(t)
	f.Observe(nil, Observation{At: time.UnixMilli(5000)})
	write(t, p, "one", 2999)
	same(t, len(f.Compare(paths).Stale), 0)
	write(t, p, "one", 3000)
	same(t, f.Compare(paths).Stale, paths)
	f.Refresh(paths)
	write(t, p+".next", "two", 3000)
	must(t, os.Rename(p+".next", p))
	result := f.Compare([]string{p, p})
	same(t, result.Stale, paths)
	same(t, len(result.Seen), 1)
	f.Refresh(paths)
	same(t, len(f.Compare(paths).Stale), 0)
}
