// Package profiles embeds the declarative layers shared by the two hosts.
package profiles

import (
	_ "embed"
	"strings"
)

//go:embed headless.yml
var headless string

func Headless(platform string) string {
	if platform == "windows" {
		return strings.NewReplacer("tool-bash", "tool-pwsh", "bash-sandbox", "pwsh-sandbox").Replace(headless)
	}
	return headless
}
