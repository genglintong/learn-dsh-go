package learn

// JobSeat is a snapshot taken under the registry lock. Stopping still
// occupies a seat until the producer confirms exit.
type JobSeat struct {
	Owner, State string
}

func ChooseJob(seats []JobSeat, owner string, limit int, background, controller, promote bool) string {
	used := 0
	for _, s := range seats {
		if s.Owner == owner && (s.State == "running" || s.State == "stopping") {
			used++
		}
	}
	if background {
		if !controller {
			return "no-controller"
		}
		if used >= limit {
			return "full"
		}
		return "background"
	}
	if controller && promote && used < limit {
		return "track"
	}
	return "direct"
}
