package learn

// Each edge is an actual replacement. Later rows can never lead back.
func FollowReplacements(seq int, next map[int]int) []int {
	var path []int
	for {
		child, ok := next[seq]
		if !ok {
			return path
		}
		if child <= seq {
			return nil
		}
		path = append(path, child)
		seq = child
	}
}
