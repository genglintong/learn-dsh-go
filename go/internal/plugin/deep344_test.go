package plugin

import (
	"path/filepath"
	"testing"
)

func TestDeep344Verify(t *testing.T) {
	q := demoManager(t)
	after, e := q.manager.manifest()
	must(t, e)
	before, e := q.manager.directFiles(after)
	must(t, e)
	verify := func(name, v string) error {
		return q.manager.verifyPackageFiles(before, after, &PackageIdentity{name, v})
	}
	must(t, verify("extra", "1.0.0"))
	same(t, errorCode(verify("extra", "2.0.0")), "unexpected-package")
	same(t, errorCode(verify("pear", "1.0.0")), "unexpected-package")
	folder := filepath.Join(q.dir, "node_modules", "extra")
	put(t, filepath.Join(folder, "cordis.patch.yml"), "- insert: [{ id: a, name: price }]\n")
	put(t, filepath.Join(folder, "node_modules", "price", "package.json"), `{"name":"price","version":"1.0.0","engines":{"dsh":">=9"}}`)
	same(t, errorCode(verify("extra", "1.0.0")), "incompatible-version")
}
