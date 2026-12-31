package learn

func PresentDesk(names []string, kinds map[string]string, accepted bool, publish func([]string)) bool {
	if len(names) == 0 || len(names) > 8 {
		return false
	}
	staged := make([]string, 0, len(names))
	for _, name := range names {
		if kinds[name] != "file" {
			return false
		}
		staged = append(staged, name)
	}
	if !accepted {
		return false
	}
	publish(staged)
	return true
}
