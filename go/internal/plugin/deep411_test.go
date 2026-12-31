package plugin

import (
	"slices"
	"strings"
	"testing"
)

func TestDeep411InstallSpecs(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want []string
	}{
		{"--silent add stock --save-dev tea stock", []string{"stock", "tea", "stock"}},
		{"install --registry=https://example.org/ @shop/quote@2", []string{"@shop/quote@2"}},
		{"i --offline file:./tea.tgz", []string{"file:./tea.tgz"}},
		{"why add stock", nil}, {"install --offline", nil}, {"--silent", nil}, {"remove tea", nil},
	} {
		args := strings.Fields(tc.raw)
		original := slices.Clone(args)
		got := namedSpecs(args)
		if !slices.Equal(got, tc.want) {
			t.Errorf("只预查具名安装命令，%q 得到 %q", tc.raw, got)
		}
		if len(got) > 0 {
			got[0] = "other"
		}
		if !slices.Equal(original, args) {
			t.Error("预查列表不能改动原命令")
		}
	}
}
