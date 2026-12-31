package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDeep341Previous(t *testing.T) {
	file := filepath.Join(t.TempDir(), "run.json")
	must(t, previousRun(file))
	live, _ := json.Marshal(Fields{"pid": os.Getpid(), "grouped": false})
	for _, raw := range []string{"{}", `{"pid":-1,"grouped":true}`, string(live)} {
		put(t, file, raw)
		if previousRun(file) == nil {
			t.Fatal("应保留记录并停止")
		}
		after, e := os.ReadFile(file)
		must(t, e)
		same(t, string(after), raw)
	}
}
