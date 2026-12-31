package learn

import (
	"encoding/hex"
	"strings"
)

func PinnedSource(repo, revision, sub string) string {
	if len(revision) != 40 {
		return ""
	}
	if _, err := hex.DecodeString(revision); err != nil {
		return ""
	}
	return strings.TrimSuffix(repo, ".git") + "#" + strings.Trim(sub, "/")
}
