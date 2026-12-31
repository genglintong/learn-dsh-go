package learn

func AcceptReport(saved, staged string, outerOK bool) string {
	if saved != "" {
		return saved
	}
	if !outerOK {
		return ""
	}
	return staged
}
