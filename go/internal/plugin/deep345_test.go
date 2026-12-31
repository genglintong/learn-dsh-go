package plugin

import (
	"testing"
)

func TestDeep345Rebuild(t *testing.T) {
	q := packageLesson(t, false)
	for _, expected := range []string{"--config.lockfile=false", "--frozen-lockfile"} {
		before, e := q.manager.backup()
		must(t, e)
		put(t, q.manager.userFile("package.json"), "partial")
		var r Change
		must(t, q.manager.repairPackageTree(before, &r))
		same(t, r.Repair, "restored")
		same(t, q.file(".repair-mode"), expected)
		put(t, q.manager.userFile(pnpmLock), "earlier")
	}
}
