package learn

import (
	"slices"
	"strings"
	"testing"
)

func Test411InstallWords(t *testing.T) {
	for _, tc := range []struct {
		command string
		want    []string
	}{
		{"--silent add tea -D @shop/quote@2 tea", []string{"tea", "@shop/quote@2", "tea"}},
		{"i --offline file:./tea.tgz", []string{"file:./tea.tgz"}},
		{"install stock", []string{"stock"}},
		{"why add stock", nil}, {"install --offline", nil}, {"--silent", nil}, {"remove tea", nil},
		{"--filter shop add tea", nil},
	} {
		args := strings.Fields(tc.command)
		original := slices.Clone(args)
		result := InstallWords(args)
		if !slices.Equal(result, tc.want) {
			t.Errorf("命令 %q 的预查清单错误，收到 %v", tc.command, result)
		}
		if len(result) > 0 {
			result[0] = "changed"
		}
		if !slices.Equal(args, original) {
			t.Error("改预查清单不应影响转交给包管理器的原始参数")
		}
	}
}
