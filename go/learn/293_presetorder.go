package learn

type PresetOption struct {
	ID    string
	Order *int
}

func PresetBefore(a, b PresetOption) bool {
	if a.Order != nil && b.Order != nil && *a.Order != *b.Order {
		return *a.Order < *b.Order
	}
	if (a.Order == nil) != (b.Order == nil) {
		return a.Order != nil
	}
	return a.ID < b.ID
}
