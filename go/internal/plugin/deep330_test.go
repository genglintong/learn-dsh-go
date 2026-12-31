package plugin

import (
	"path/filepath"
	"testing"
)

func TestDeep330PolicyHealth(t *testing.T) {
	d := t.TempDir()
	if !ReadCompatibility(d).Rewritable {
		t.Fatal("缺省可以新建")
	}
	put(t, filepath.Join(d, CompatibilityFile), `{"fruit@1.0.0":["0.2.3-alpha.3"],"unversioned":["1.0.0"]}`)
	r := ReadCompatibility(d)
	same(t, r.Exemptions, map[string][]string{"fruit@1.0.0": {RuntimeVersion}})
	same(t, len(r.Warnings), 1)
	same(t, r.Rewritable, false)
}
