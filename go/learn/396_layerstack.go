package learn

// StackPrice 沿着一个字段记录每一层写完的值。指针为 nil 代表缺席，
// 指向 0 代表商店明确将商品设为免费。
func StackPrice(base int, profile, home *int, cli []int, defaults bool) []int {
	values := []int{base}
	if defaults {
		return values
	}
	for _, layer := range []*int{profile, home} {
		if layer != nil {
			values = append(values, *layer)
		}
	}
	return append(values, cli...)
}
