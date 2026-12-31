package learn

import "slices"

func HostSupports(host string, wsl bool, available []string) bool {
	if available == nil {
		return true
	}
	if slices.Contains(available, host) {
		return true
	}
	return host == "linux" && wsl && slices.Contains(available, "wsl")
}
