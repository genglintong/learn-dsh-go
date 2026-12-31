package plugin

import (
	"testing"
)

func TestDeep369Candidates(t *testing.T) {
	f := sourceDemo(t, "Batch")
	put(t, f.entry, "2")
	put(t, f.price, "import")
	if e := f.manager.ReplaceSources(t.Context(), f.entry, f.price); e == nil {
		t.Fatal("第二个导入失败仍然上线")
	}
	f.expect("start1", "starta")
	put(t, f.price, "b")
	must(t, f.manager.ReplaceSources(t.Context(), f.price, f.entry, f.entry))
	f.expect("start1", "starta", "stop1", "start2", "stopa", "startb")
}
