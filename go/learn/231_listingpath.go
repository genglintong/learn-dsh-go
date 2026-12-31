package learn

import "net/url"

func DirectoryURL(base string) string {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return ""
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/models"
}
