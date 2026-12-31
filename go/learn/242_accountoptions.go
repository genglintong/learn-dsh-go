package learn

import "math"

func ReadTiming(wait, age float64) bool {
	if !(wait > 0 && wait <= math.MaxInt32) {
		return false
	}
	return age >= 0 && age <= 9223372036854 && age == math.Trunc(age)
}
