package learn

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
)

var badToolChar = regexp.MustCompile(`[^A-Za-z0-9_-]`)

// ExposedName handles ASCII names here. The transport also matches
// JavaScript's length rules for non-ASCII names.
func ExposedName(server, raw string) string {
	joined := "mcp__" + server + "__" + raw
	safe := badToolChar.ReplaceAllString(joined, "_")
	if joined == safe && len(safe) <= 64 {
		return joined
	}
	sum := sha256.Sum256([]byte(server + "\x00" + raw))
	suffix := hex.EncodeToString(sum[:6])
	prefix := safe[:min(len(safe), 51)]
	return prefix + "_" + suffix
}
