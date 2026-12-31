package learn

import (
	"testing"
)

func Test422StoreCodec(t *testing.T) {
	const home = "dshHomePath('sessions')"
	for _, tc := range []struct{ id, root, codec, want string }{
		{"session-persistence-jsonl", home, "none", "none"},
		{"sessions", home, "zstd", "zstd"},
		{"sessions", "other", "none", ""},
		{"other", home, "zstd", ""},
		{"sessions", home, "gzip", ""},
		{"sessions", "dshHomePath('elsewhere')", "none", ""},
	} {
		if got, ok := StoreCodec(tc.id, tc.root, tc.codec); got != tc.want || ok != (tc.want != "") {
			t.Fatalf("目录固定时只传编码。期望 %q，得到 %q、%t", tc.want, got, ok)
		}
	}
}
