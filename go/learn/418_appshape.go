package learn

// LaunchTarget 保留内置层的相对次序。练习使用短包名，店名不决定应用。
func LaunchTarget(bundles []string) string {
	var host []string
	for _, name := range bundles {
		switch name {
		case "base", "headless", "sdk-minimal", "web-app", "acp-app", "sdk-app":
			host = append(host, name)
		}
	}
	if len(host) == 2 && host[0] == "base" && host[1] == "headless" {
		return "headless"
	}
	if len(host) == 1 && host[0] == "sdk-minimal" {
		return "sdk-minimal"
	}
	return ""
}
