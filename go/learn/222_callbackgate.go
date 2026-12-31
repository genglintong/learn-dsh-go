package learn

func CallbackDecision(method string, states, codes int, match, available bool) int {
	valid := method == "GET" && states == 1 && codes == 1 && match
	if !valid {
		return 400
	}
	if !available {
		return 410
	}
	return 0
}
