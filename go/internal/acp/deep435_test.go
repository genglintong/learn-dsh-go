package acp

import (
	"encoding/base64"
	"testing"
)

func TestDeep435Cursor(t *testing.T) {
	for _, k := range []Header{{ID: "b", Created: 20}, {ID: "<柜台>", Created: 0}, {ID: "x", Created: 1<<53 - 1}} {
		got, err := decodeCursor(cursor(k))
		if err != nil || k != got {
			t.Fatalf("游标未往返 %+v %v", got, err)
		}
	}
	for _, v := range []string{`[0, "a"]`, `[null,"a"]`, `[-1,"a"]`, `[9007199254740992,"a"]`, `[1,"a",3]`, `[1,""]`, `{}`} {
		if _, err := decodeCursor(base64.RawURLEncoding.EncodeToString([]byte(v))); err == nil || responseError(err).Code != -32602 {
			t.Fatalf("游标 %s 的错误类别不对", v)
		}
	}
}
