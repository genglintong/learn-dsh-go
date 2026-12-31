package learn

// TracePrice 层内可以反复写价。只比较每层结束时的值，返回从 1 开始的层号。
func TracePrice(initial int, layers ...[]int) (int, []int) {
	price := initial
	var changed []int
	for i, edits := range layers {
		before := price
		for _, value := range edits {
			price = value
		}
		if price != before {
			changed = append(changed, i+1)
		}
	}
	return price, changed
}
