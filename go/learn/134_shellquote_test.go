package learn

import (
	"testing"
)

func Test134Escaping(t *testing.T) {
	cases := map[string]string{
		"$price": "`$price", "\"x\"": "`\"x`\"", "`n": "``n", "\r\n": "`n", "a\x1bb": "a`eb", "🍎": "🍎",
		"$fee=2\r\n\"账单\"": "`$fee=2`n`\"账单`\"",
	}
	for input, want := range cases {
		if got := QuotePowerScript(input); got != want {
			t.Fatalf("%q => %q, want %q", input, got, want)
		}
	}
}
