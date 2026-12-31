package learn

import (
	"testing"
)

func Test272Choice(t *testing.T) {
	menu := []MenuModel{{"api", "shop", []string{"off"}}, {"account", "shop", []string{"high", "off"}}}
	if !ValidateChoice(menu, "api", "shop", "") || !ValidateChoice(menu, "account", "shop", "high") {
		t.Fatal("合法选项需通过")
	}
	if ValidateChoice(menu, "api", "shop", "high") || ValidateChoice(menu, "api", "Shop", "") || ValidateChoice(menu, "x", "shop", "off") {
		t.Fatal("不要借用其他位置的能力")
	}
}
