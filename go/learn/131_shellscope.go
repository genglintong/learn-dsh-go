package learn

func ChoosePowerShell(reuse bool, body string) []string {
	// The persistent case selects startup arguments. The script is sent later.
	args := []string{"-NoLogo", "-NoProfile"}
	if reuse {
		return args
	}
	return append(args, "-NonInteractive", "-Command", body)
}
