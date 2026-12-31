package learn

func KeepProgram(persistent bool, ending string) bool {
	if !persistent {
		return false
	}
	switch ending {
	case "ok", "exception", "quota":
		return true
	}
	return false
}
