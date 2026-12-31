package learn

func ContactChoice(mobile, alternate, email bool) string {
	if mobile {
		return "mobile"
	}
	if alternate {
		return "alternate"
	}
	if email {
		return "email"
	}
	return "none"
}
