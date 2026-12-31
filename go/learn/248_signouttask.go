package learn

func CancelMember(running bool, provider string, pending int) (bool, int) {
	cancel := running && provider == "deepseek-account"
	return cancel, pending
}
