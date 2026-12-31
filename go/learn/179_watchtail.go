package learn

func LostPrefix(total int, kept []string, from int) (int, bool) {
	earliest := total
	for _, part := range kept {
		earliest -= len(part)
	}
	return earliest, from < earliest
}
