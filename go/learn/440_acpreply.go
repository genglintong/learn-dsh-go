package learn

// pending maps a reverse RPC request to exactly one tool call.
// This exercise has one reader. The transport guards the same operation.
func AnswerOnce(pending map[string]string, request, outcome, choice string) (string, string) {
	call, ok := pending[request]
	if !ok {
		return "", ""
	}
	delete(pending, request)
	if outcome == "cancelled" {
		return call, "cancelled"
	}
	if outcome == "selected" && choice == "allow-once" {
		return call, "allowed-once"
	}
	return call, "rejected"
}
