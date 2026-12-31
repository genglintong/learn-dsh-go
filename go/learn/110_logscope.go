package learn

import (
	"net/url"
	"strings"
)

func AllowLog(endpoint string, origins []string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return false
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return false
	}
	origin := u.Scheme + "://" + u.Host
	for _, item := range origins {
		if strings.EqualFold(origin, item) {
			return true
		}
	}
	return false
}
