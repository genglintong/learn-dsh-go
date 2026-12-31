package learn

type ListingCell struct {
	Seq           int
	Public, Valid bool
}

func VisibleCut(cells []ListingCell) (int, bool) {
	low := 0
	found := false
	for _, row := range cells {
		if !row.Public || !row.Valid {
			continue
		}
		if !found || row.Seq < low {
			low = row.Seq
		}
		found = true
	}
	return low, found
}
