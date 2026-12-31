package profiles

import "embed"

// Catalog holds the pinned, uncomposed declarations. Unlike Headless, it is
// for inspection only. The runtime still mounts only implemented tools.
//
//go:embed catalog/*.yml catalog/*.json
var Catalog embed.FS

// ShippedBundle names the six patches compiled into the course launcher.
func ShippedBundle(name string) bool {
	switch name {
	case "@deepseek-ai/dsh-base", "@deepseek-ai/dsh-headless", "@deepseek-ai/dsh-sdk-minimal",
		"@deepseek-ai/dsh-acp-app", "@deepseek-ai/dsh-sdk-app", "@deepseek-ai/dsh-web-app":
		return true
	}
	return false
}
