package learn

type PageMark struct {
	Request         string
	Version, Offset int
}

func ContinuePage(mark PageMark, request string, current int) (int, string) {
	if mark.Request != request || mark.Offset < 0 {
		return 0, "invalid"
	}
	if mark.Version != current {
		return 0, "stale"
	}
	return mark.Offset, "ok"
}
