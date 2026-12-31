package learn

import (
	"slices"
	"testing"
)

func Test372Route(t *testing.T) {
	for _, prefix := range [][]string{{"headless"}, {"--profile=headless"}, {"--profile", "headless"}} {
		got, ok := RunWords(append(prefix, "--json", "stock"))
		if !ok || !slices.Equal(got, []string{"--json", "stock"}) {
			t.Error(got, ok)
		}
	}
	if _, ok := RunWords([]string{"--profile"}); ok {
		t.Error("缺名称")
	}
	if _, ok := RunWords(nil); ok {
		t.Error("无入口")
	}
	if _, ok := RunWords([]string{"rpc", "headless"}); ok {
		t.Error("误抢其他命令")
	}
}
