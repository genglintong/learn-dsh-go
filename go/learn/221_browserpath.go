package learn

import "net/url"

func PageTarget(home, given string, rewrite bool) string {
	u, e := url.Parse(given)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || u.EscapedPath() != "/dsh/authorize" {
		return ""
	}
	same := u.Scheme+"://"+u.Host == home
	if !same && !(rewrite && u.Scheme == "https") {
		return ""
	}
	return home + u.RequestURI()
}
