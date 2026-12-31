package learn

func AccountSettlement(total, last, current int, sameStep, retried bool) int {
	if sameStep && !retried {
		total -= last
	}
	return total + current
}
