package credentials

import (
	"slices"
	"testing"
)

func TestDeep207Policy(t *testing.T) {
	for _, row := range []struct {
		bill, kind string
		want       []string
	}{
		{"auto", "", []string{APIKey, Account}}, {"", Account, []string{Account, APIKey}},
		{"auto", APIKey, []string{APIKey}}, {Account, APIKey, []string{Account}}, {APIKey, Account, []string{APIKey}}} {
		if got := order(row.bill, row.kind); !slices.Equal(got, row.want) {
			t.Fatal("候选顺序", row.bill, row.kind, got)
		}
	}
}
