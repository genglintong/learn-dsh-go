package learn

func HostDelivery(live bool, origin, target, requestHost string) bool {
	if !live {
		return false
	}
	if origin != target {
		return false
	}
	return requestHost == "" || requestHost == target
}
