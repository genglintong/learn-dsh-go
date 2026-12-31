package learn

import (
	"slices"
	"testing"
)

func Test366Limits(t *testing.T) {
	files := map[string]bool{"/package.json": true, "/p/package.json": true, "/p/a/package.json": true, "/pp/package.json": true}
	if got := NearbyManifests("/p/a/src/b", "/p", files); !slices.Equal(got, []string{"/p/a/package.json", "/p/package.json"}) {
		t.Error(got)
	}
	if got := NearbyManifests("/pp/b", "/p", files); len(got) > 0 {
		t.Error(got)
	}
	if got := NearbyManifests("/misc", "/", files); len(got) != 1 {
		t.Error(got)
	}
}
