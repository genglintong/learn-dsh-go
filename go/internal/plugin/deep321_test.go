package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeep321AllOrNothing(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, policyName)
	base := "allowBuilds:\n  fruit: set this to true or false\n  stock: false\n"
	put(t, file, base)
	same(t, ApproveBuilds(t.Context(), dir, []string{"fruit", "stock"}), ErrStale)
	data, e := os.ReadFile(file)
	must(t, e)
	same(t, string(data), base)
	must(t, ApproveBuilds(t.Context(), dir, []string{"fruit"}))
	p, e := readPolicy(dir)
	must(t, e)
	same(t, p.keys["fruit"].Tag, "!!bool")
	same(t, p.keys["fruit"].Value, "true")
	same(t, p.keys["stock"].Value, "false")
	same(t, ApproveBuilds(t.Context(), dir, []string{"fruit"}), ErrStale)
}
