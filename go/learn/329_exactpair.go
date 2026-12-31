package learn

import (
	"golang.org/x/mod/semver"
	"strings"
)

func VersionPair(key, current string) (string, string, bool) {
	exact := func(v string) bool {
		main, _, _ := strings.Cut(v, "-")
		main, _, _ = strings.Cut(main, "+")
		return strings.Count(main, ".") == 2 && semver.IsValid("v"+v)
	}
	i := strings.LastIndexByte(key, '@')
	if i <= 0 || !exact(key[i+1:]) || !exact(current) {
		return "", "", false
	}
	return key[:i], key[i+1:], true
}
