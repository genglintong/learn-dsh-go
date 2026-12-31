package learn

func NoticeAction(style, kind, name string) bool {
	if style != "primary" && style != "secondary" {
		return false
	}
	if kind == "dismiss" {
		return true
	}
	return kind == "app_route" && name == "account"
}
