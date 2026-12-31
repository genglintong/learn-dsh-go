package learn

import (
	"slices"
	"testing"
)

func Test207Order(t *testing.T) {
	both := []string{"account", "api-key"}
	cases := []struct {
		bill, route   string
		allowed, want []string
	}{
		{"auto", "account", both, both}, {"auto", "api-key", both, both[1:]}, {"auto", "", both, []string{"api-key", "account"}},
		{"account", "api-key", both, both[:1]}, {"auto", "api-key", both[:1], nil}, {"api-key", "account", nil, nil}}
	for _, c := range cases {
		if got := AuthOrder(c.bill, c.route, c.allowed); !slices.Equal(got, c.want) {
			t.Fatal("授权顺序", c, got)
		}
	}
}
