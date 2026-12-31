package learn

func AccountResult(revoked bool, code string, status int) (string, bool) {
	if revoked {
		return "需要登录", false
	}
	if code == "QUOTA" {
		return "账号额度不足", false
	}
	if status == 401 {
		return "授权已失效", true
	}
	return code, false
}
