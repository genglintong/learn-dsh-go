package learn

type DeploymentSite struct {
	Scheme, Host string
	Port         int
	UserInfo     bool
}

func SameSite(a, b DeploymentSite) bool {
	if a.UserInfo || b.UserInfo || a.Scheme != b.Scheme {
		return false
	}
	port := func(s DeploymentSite) int {
		if s.Port > 0 {
			return s.Port
		}
		if s.Scheme == "https" {
			return 443
		}
		return 80
	}
	return a.Host == b.Host && port(a) == port(b)
}
