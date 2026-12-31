package learn

import "slices"

func AuthOrder(billing, route string, accepts []string) []string {
	order := []string{"api-key", "account"}
	if billing != "auto" {
		order = []string{billing}
	} else if route == "account" {
		order = []string{"account", "api-key"}
	} else if route == "api-key" {
		order = order[:1]
	}
	var result []string
	for _, kind := range order {
		if slices.Contains(accepts, kind) {
			result = append(result, kind)
		}
	}
	return result
}
