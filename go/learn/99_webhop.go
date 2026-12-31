package learn

import (
	"net/url"
	"strings"
)

// The exercise uses canonical origins with explicit ports. The runtime
// additionally normalizes international host names and default ports.
func NextWebPage(current, location string, remaining int) string {
	if remaining <= 0 || location == "" {
		return "!stop"
	}
	base, err := url.Parse(current)
	if err != nil || base.Host == "" || base.User != nil || (base.Scheme != "http" && base.Scheme != "https") {
		return "!invalid"
	}
	next, err := base.Parse(location)
	if err != nil || next.User != nil {
		return "!invalid"
	}
	if next.Scheme != base.Scheme || !strings.EqualFold(next.Host, base.Host) {
		return "!foreign"
	}
	return next.String()
}
