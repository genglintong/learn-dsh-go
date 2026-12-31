package account

import (
	"strings"
	"testing"
)

func TestDeep225Exact(t *testing.T) {
	good := `{"normal_wallets":[{"currency":"CNY","balance":"1.00000000000000001"}],"bonus_wallets":[{"currency":"USD","balance":"-.5e-2"}]}`
	b := parseBalance([]byte(good))
	if b.Status != "ready" || b.Value[0].Balance != "1.00000000000000001" || b.BonusWallets[0].Balance != "-.5e-2" {
		t.Fatal("两类余额都要保持原文")
	}
	for _, s := range []string{`{"normal_wallets":[]}`, strings.Replace(good, "USD", "EUR", 1), strings.Replace(good, "-.5e-2", "NaN", 1)} {
		if parseBalance([]byte(s)).Status != "failed" {
			t.Fatal("拒绝不完整的快照")
		}
	}
}
