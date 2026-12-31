package plugin

import (
	"testing"
)

func TestDeep316Sorted(t *testing.T) {
	f := fixture(t)
	got, e := NewerVersions(f.Releases, "1.0.0")
	must(t, e)
	same(t, got, f.Newer)
	got, e = NewerVersions(f.Releases, "3.1.4")
	must(t, e)
	same(t, len(got), 0)
	_, e = NewerVersions(f.Releases, "unreleased")
	same(t, e, ErrManifest)
}
