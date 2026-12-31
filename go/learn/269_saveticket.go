package learn

// Each attempt owns its error. The next attempt only needs to know it finished.
func QueueSave(order []string, write func(string) bool) ([]bool, bool) {
	var results []bool
	saved := false
	for _, name := range order {
		ok := write(name)
		results = append(results, ok)
		saved = saved || ok
	}
	return results, saved
}
