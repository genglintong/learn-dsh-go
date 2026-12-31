package learn

import "unicode/utf8"

// KeepOutput takes complete UTF-8 chunks and a byte budget. The caller
// keeps the original history, so the surviving last chunk must be copied.
func KeepOutput(chunks []string, limit int) (kept []string, lost bool) {
	if limit < 0 {
		limit = 0
	}
	size := 0
	for _, s := range chunks {
		size += len(s)
	}
	if size <= limit {
		return chunks, false
	}
	for len(chunks) > 1 && size > limit {
		size -= len(chunks[0])
		chunks = chunks[1:]
	}
	if size <= limit {
		return chunks, true
	}
	tail := chunks[0][size-limit:]
	for len(tail) > 0 && !utf8.RuneStart(tail[0]) {
		tail = tail[1:]
	}
	if tail == "" {
		return nil, true
	}
	return []string{tail}, true
}
