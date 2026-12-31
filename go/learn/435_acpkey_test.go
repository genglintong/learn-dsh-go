package learn

import (
	"encoding/base64"
	"testing"
)

func Test435ReadDeskKey(t *testing.T) {
	for _, k := range []DeskKey{{20, "b"}, {0, "门店"}, {(1 << 53) - 1, "z"}} {
		if got, ok := ReadDeskKey(k.Encode()); !ok || got != k {
			t.Fatalf("丢失位置 %v", k)
		}
	}
	for _, s := range []string{`[20, "b"]`, `[20,""]`, `[-1,"a"]`, `[null,"a"]`, `[9007199254740992,"a"]`, `[1,"a",3]`, `["1","a"]`} {
		if _, ok := ReadDeskKey(base64.RawURLEncoding.EncodeToString([]byte(s))); ok {
			t.Errorf("不应接受 %s", s)
		}
	}
	k := DeskKey{20, "b"}
	for _, s := range []string{k.Encode() + "=", k.Encode() + "\n", "??"} {
		if _, ok := ReadDeskKey(s); ok {
			t.Error("接受了非规范编码")
		}
	}
}
