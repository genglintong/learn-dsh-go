package launcher

import (
	"reflect"
	"testing"
)

func TestDeep422StorageIdentity(t *testing.T) {
	for _, id := range []string{"sessions", "session-persistence-jsonl"} {
		for _, codec := range []string{"none", "zstd"} {
			config := Row{"root": Row{"__jsExpr": "dshHomePath('sessions')"}, "compression": codec}
			got, e := nativeEdit(id, "config", config)
			if e != nil || !reflect.DeepEqual(got, Row{"id": "sessions", "config": Row{"compression": codec}}) {
				t.Fatal("只传固定目录的编码，不求值也不传入目录引用")
			}
		}
	}
	for _, cfg := range []Row{
		{"root": "other", "compression": "none"},
		{"root": Row{"__jsExpr": "dshHomePath('sessions')"}, "compression": "gzip"},
		{"root": Row{"__jsExpr": "dshHomePath('other')"}, "compression": "none"},
		{"root": Row{"__jsExpr": "dshHomePath('sessions')", "more": true}, "compression": "none"},
		{"root": Row{"__jsExpr": "dshHomePath('sessions')"}, "compression": "none", "workers": 64},
		{"compression": "zstd"},
	} {
		if _, ok := sessionCodec("sessions", cfg); ok {
			t.Fatal("改写目录、添加字段或传入未知编码均应拒绝")
		}
	}
}
