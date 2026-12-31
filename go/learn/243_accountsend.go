package learn

func AdmitCall(signed bool, refusal string, allowed bool) string {
	if !signed {
		return "需要登录"
	}
	if refusal != "" {
		return refusal
	}
	if !allowed {
		return "需要登录"
	}
	return "发送"
}
