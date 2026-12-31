package learn

func CallAllowance(timeoutMS, perMinute, attempts int) int {
	if timeoutMS <= 0 || perMinute <= 0 || attempts < 0 {
		return 0
	}
	limit := timeoutMS * perMinute / 60000
	return max(0, limit-attempts)
}
