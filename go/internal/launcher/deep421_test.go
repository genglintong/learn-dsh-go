package launcher

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDeep421FinalDelta(t *testing.T) {
	create := Layer{Label: prefix + "base", Patches: []Row{{"insert": []any{Row{"id": "tool-fs", "name": "files", "config": Row{"read": true, "write": true}}}}}}
	change := func(label, guard string, value bool) Layer {
		return Layer{label, []Row{{"id": "tool-fs", "name": guard, "config": Row{"write": value}}}}
	}
	valid := change("stock", "files", false)
	miss := change("collision", "other", true)
	reset := change(prefix+"headless", "files", true)
	edit := Row{"id": "tool-fs", "config": Row{"write": false}}
	for _, tc := range []struct {
		layers   []Layer
		want     []Row
		warnings int
	}{
		{[]Layer{valid, create}, nil, 1},
		{[]Layer{create, valid, miss}, []Row{edit}, 1},
		{[]Layer{create, valid, reset}, nil, 0},
		{[]Layer{create, reset, valid}, []Row{edit}, 0},
	} {
		bytes, _ := json.Marshal(tc.layers)
		changes, warnings, e := runtimeChanges(tc.layers)
		after, _ := json.Marshal(tc.layers)
		if e != nil || warnings != tc.warnings || !reflect.DeepEqual(changes, tc.want) || string(bytes) != string(after) {
			t.Fatalf("最终树的差异应是 %v、警告 %d，实际为 %v、%d", tc.want, tc.warnings, changes, warnings)
		}
	}
}
