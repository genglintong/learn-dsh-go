package plugin

// Package names from DSH 841f76d, packages/util/official-bundles/src.
// See THIRD_PARTY.md. Catalog artwork and executable packages are not bundled.
var protectedModules = []string{
	"@deepseek-ai/dsh-plugin-manager",
	"@deepseek-ai/cordis-plugin-loader",
	"@deepseek-ai/cordis-plugin-include",
	"@deepseek-ai/dsh-api-gateway",
	"@deepseek-ai/dsh-host-webserver",
	"@deepseek-ai/dsh-client-modules",
	"@deepseek-ai/dsh-client-ui-plugin-manager",
	"@deepseek-ai/dsh-host-plugin-inventory",
	"@deepseek-ai/dsh-typert-registry",
	"@deepseek-ai/dsh-api-remotes",
	"@deepseek-ai/dsh-api-remote-access",
	"@deepseek-ai/cordis-plugin-timer",
	"@deepseek-ai/dsh-client-connection",
	"@deepseek-ai/dsh-host-frontend-static",
	"@deepseek-ai/dsh-tools",
	"@deepseek-ai/dsh-hmr",
}

var optionalBundles = []string{
	"@deepseek-ai/dsh-cua-bundle",
	"@deepseek-ai/dsh-cua-mcp",
	"@deepseek-ai/dsh-timeline",
	"@deepseek-ai/dsh-office-frame-forwarding-bundle",
	"@deepseek-ai/dsh-experimental-session-search",
	"@deepseek-ai/dsh-experimental-ralph-bundle",
	"@deepseek-ai/dsh-experimental-terminal-bundle",
	"@deepseek-ai/dsh-experimental-badge-skill-bundle",
	"@deepseek-ai/dsh-experimental-session-titles-bundle",
	"@deepseek-ai/dsh-experimental-voice-input-bundle",
	"@deepseek-ai/dsh-read-aloud-bundle",
	"@deepseek-ai/dsh-experimental-cot-translation-bundle",
	"@deepseek-ai/dsh-experimental-auto-review",
	"@deepseek-ai/dsh-experimental-inspector-profile",
	"@deepseek-ai/dsh-experimental-liveshare",
	"@deepseek-ai/dsh-experimental-plugin-market-bundle",
	"@deepseek-ai/dsh-experimental-tool-worktree",
	"@deepseek-ai/dsh-experimental-forge-bundle",
	"@deepseek-ai/dsh-deepseek-chat-import",
	"@deepseek-ai/dsh-client-ui-connectors",
}

var onDemandBundles = []string{
	"@deepseek-ai/dsh-subagent-claude-code",
	"@deepseek-ai/dsh-subagent-codex",
}
