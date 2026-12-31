package learn

type RestartCell struct {
	Seq        int
	Compatible bool
}

func FirstLogRead(cells []RestartCell) (int, bool) {
	if len(cells) == 0 {
		return 0, false
	}
	start := cells[0].Seq
	for _, row := range cells {
		if !row.Compatible {
			return 0, true
		}
		start = min(start, row.Seq)
	}
	return max(0, start), true
}
