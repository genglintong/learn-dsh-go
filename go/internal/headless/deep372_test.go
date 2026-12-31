package headless

import (
	"slices"
	"testing"
)

func TestDeep372Split(t *testing.T) {
	for _, prefix := range [][]string{{"headless"}, {"--profile=headless"}, {"--profile", "headless"}} {
		args := append(prefix, "--patch", "extra.yml", "--json", "--", "-x")
		tail, ok := Split(args)
		if !ok || !slices.Equal(tail, args[len(prefix):]) {
			t.Error("只移除入口")
		}
	}
	for _, args := range [][]string{nil, {"--profile"}, {"rpc", "headless"}, {"--profile", "sdk-minimal"}} {
		if _, ok := Split(args); ok {
			t.Error("不属于这个命令")
		}
	}
}
