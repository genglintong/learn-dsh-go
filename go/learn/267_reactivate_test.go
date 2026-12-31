package learn

import (
	"testing"
)

func Test267Publish(t *testing.T) {
	for _, tc := range []struct {
		ok, restored             bool
		seen, file, live, result string
	}{
		{true, false, "b", "b", "b", "成功"}, {false, true, "b", "a", "a", "已回滚"},
		{false, true, "c", "c", "a", "保留外部修改"}, {false, false, "b", "a", "a", "恢复需检查"},
	} {
		f, v, r := PublishChange("a", "b", tc.seen, tc.ok, tc.restored)
		if f != tc.file || v != tc.live || r != tc.result {
			t.Fatal("区分文件、内存最后确认值和恢复状态")
		}
	}
}
