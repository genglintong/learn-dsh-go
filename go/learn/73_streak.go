package learn

// Key includes both the tool name and all canonical arguments.
type Streak struct {
	Key string
	N   int
}

func (s Streak) Hit(key string, ignored, restart, failed bool) (Streak, string) {
	if restart && !failed {
		return Streak{}, ""
	}
	if ignored {
		return s, ""
	}
	if key != s.Key {
		s = Streak{Key: key}
	}
	s.N++
	switch s.N {
	case 2:
		return s, "gentle"
	case 3:
		return s, "detail"
	}
	return s, ""
}
