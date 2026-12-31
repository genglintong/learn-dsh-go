package learn

// Times in the exercise are seconds. Inputs are already validated zones.
func ChooseDeskZone(now, last, interval int, prior, incoming []string) (string, bool, bool) {
	if last > 0 && now >= last && now-last < interval {
		return "", false, false
	}
	zones := map[string]bool{}
	for _, batch := range [][]string{prior, incoming} {
		for _, zone := range batch {
			if zone != "" {
				zones[zone] = true
			}
		}
	}
	if len(zones) == 1 {
		for zone := range zones {
			return zone, true, false
		}
	}
	return "UTC", true, true
}
