package learn

import "testing"

func Test397PluginURL(t *testing.T) {
	for _, tc := range []struct {
		name   string
		insert bool
		want   string
	}{
		{"./a #1.js", true, "file:///shop/rules/a%20%231.js"}, {"../quote.js", true, "file:///shop/quote.js"},
		{"/other/quote.js", true, "file:///other/quote.js"}, {"pkg/tools", true, "pkg/tools"},
		{"./quote.js", false, "./quote.js"}, {"file:///shop/quote.js", true, "file:///shop/quote.js"},
	} {
		got := PluginURL("/shop/rules/sale.yml", tc.name, tc.insert)
		if got != tc.want {
			t.Errorf("%s 被错误地解释为 %s", tc.name, got)
		}
	}
}
