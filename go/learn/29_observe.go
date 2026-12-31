package learn

// Version 0 means absent. A missing key is different from an observed 0.
// Only this exercise uses an integer to stand for a file revision.
type ReadSet map[string]int

func (seen ReadSet) CheckFile(path string, current int, create bool) string {
	prior, known := seen[path]
	if prior == 0 {
		if create && current == 0 {
			return ""
		}
		if !create && known {
			return "FS_NOT_FOUND"
		}
		return "FS_NOT_OBSERVED"
	}
	if prior != current {
		return "FS_STALE_VERSION"
	}
	return ""
}
