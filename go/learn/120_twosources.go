package learn

type Observation struct {
	ID, Parent     string
	Created, Depth int
}

func PreferObservation(live, disk *Observation) (string, bool) {
	if live != nil && disk != nil && *live != *disk {
		return "conflict", false
	}
	if live != nil {
		return "live", disk != nil
	}
	if disk != nil {
		return "disk", true
	}
	return "missing", false
}
