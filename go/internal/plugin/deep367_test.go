package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeep367Relocation(t *testing.T) {
	f := liveDemo(t, "Moved")
	f.clean()
	next := filepath.Join(filepath.Dir(f.dir), "node_modules", "extra")
	from := filepath.Dir(f.entry)
	must(t, os.MkdirAll(filepath.Dir(next), 0700))
	must(t, os.Rename(from, next))
	for range 2 {
		r, e := f.manager.RefreshProfile(t.Context())
		must(t, e)
		same(t, r.RestartReason, "package-moved")
	}
	must(t, os.Rename(next, from))
	f.clean()
	f.expect("start1")
}
