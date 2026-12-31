package learn

import (
	"path/filepath"
	"slices"
)

type FileUse struct {
	Tool, Path      string
	Failed, Aborted bool
}

// BelowCWD only returns directories between the working directory and a file.
// The actual file is opened by the instruction reader, never by this function.
func BelowCWD(cwd string, calls []FileUse) []string {
	var out []string
	for _, call := range calls {
		if call.Failed || call.Aborted || !slices.Contains([]string{"read", "write", "edit"}, call.Tool) {
			continue
		}
		target := call.Path
		if !filepath.IsAbs(target) {
			target = filepath.Join(cwd, target)
		}
		rel, err := filepath.Rel(cwd, filepath.Dir(target))
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		var reverse []string
		for dir := rel; dir != "."; dir = filepath.Dir(dir) {
			reverse = append(reverse, dir)
		}
		slices.Reverse(reverse)
		for _, dir := range reverse {
			if !slices.Contains(out, dir) {
				out = append(out, dir)
			}
		}
	}
	return out
}
