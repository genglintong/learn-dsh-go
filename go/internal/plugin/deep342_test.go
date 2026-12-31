package plugin

import (
	"testing"
)

func TestDeep342Backup(t *testing.T) {
	q := demoManager(t)
	for _, seed := range []string{"absent", "", "earlier"} {
		file := q.manager.userFile(pnpmLock)
		if seed != "absent" {
			put(t, file, seed)
		}
		state, e := q.manager.backup()
		must(t, e)
		put(t, q.manager.userFile("package.json"), "changed")
		put(t, file, "partial")
		must(t, q.manager.restore(state))
		after, e := q.manager.backup()
		must(t, e)
		same(t, after, state)
	}
}
