package learn

func InventoryCut(total, offset, limit int) (start, end, next int, ok bool) {
	if total < 0 || offset < 0 || limit < 1 || limit > 100 {
		return 0, 0, 0, false
	}
	start = min(total, offset)
	end = start + min(limit, total-start)
	next = -1
	if end < total {
		next = end
	}
	return start, end, next, true
}
