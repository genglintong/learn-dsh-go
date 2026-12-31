package learn

func Unsubscribe(ids []int, stop int) []int {
	var active []int
	for _, id := range ids {
		if id != stop {
			active = append(active, id)
		}
	}
	return active
}
