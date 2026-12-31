package learn

import (
	"net/url"
	"slices"
	"strings"
)

func FollowCatalog(base string, actual, builtin []string) bool {
	u, e := url.Parse(base)
	if e != nil || u.User != nil || u.Scheme != "https" {
		return false
	}
	if !strings.EqualFold(u.Hostname(), "api.deepseek.com") {
		return false
	}
	if u.Port() != "" && u.Port() != "443" {
		return false
	}
	return slices.Equal(actual, builtin)
}
