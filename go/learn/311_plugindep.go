package learn

import (
	"path/filepath"
	"strings"
)

func SavedDependency(dir, name, actual, value string) string {
	kind, location, ok := strings.Cut(value, ":")
	if !ok || kind != "file" && kind != "link" {
		return name + "@" + value
	}
	if !filepath.IsAbs(location) {
		location = filepath.Join(dir, location)
	}
	spec := kind + ":" + filepath.Clean(location)
	if name != actual {
		return name + "@" + spec
	}
	return spec
}
