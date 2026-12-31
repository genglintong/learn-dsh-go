package learn

type ShopSetting struct {
	Name  string
	Score int
}

func CheckSetting(before ShopSetting, changes []ShopSetting) (ShopSetting, bool) {
	next := before
	for _, candidate := range changes {
		next = candidate
	}
	if next.Name == "" {
		return before, false
	}
	if next.Score < 1 || next.Score > 20 {
		return before, false
	}
	return next, true
}
