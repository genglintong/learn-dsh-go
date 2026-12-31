package plugin

import (
	"path/filepath"
	"testing"
)

func TestDeep320Remember(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, policyName), "allowBuilds:\n  apple: true\n  stock: false\n  pear: set this to true or false\n")
	for range 2 {
		queue, e := RecordPendingBuilds(t.Context(), dir, "Ignored build scripts: apple, stock, pear, fruit, fruit")
		must(t, e)
		same(t, queue, []string{"pear", "fruit"})
	}
	got, e := readPolicy(dir)
	must(t, e)
	same(t, got.keys["stock"].Value, "false")
	same(t, got.keys["apple"].Value, "true")
}
