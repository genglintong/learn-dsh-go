package learn

import "regexp"

func WalletText(currency, amount string) string {
	if currency != "CNY" && currency != "USD" {
		return ""
	}
	number := regexp.MustCompile(`^-?([0-9]+([.][0-9]*)?|[.][0-9]+)([Ee][+-]?[0-9]+)?$`)
	if !number.MatchString(amount) {
		return ""
	}
	return amount
}
