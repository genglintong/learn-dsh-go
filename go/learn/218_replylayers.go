package learn

func PlatformReply(status, outer, business int, signed bool) string {
	if status == 401 && signed {
		return "expired"
	}
	if status < 200 || status >= 300 {
		return "network"
	}
	if outer == 40003 && signed {
		return "expired"
	}
	if outer != 0 || business != 0 {
		return "protocol"
	}
	return "ok"
}
