package delivery

import (
	"net/url"
	"slices"
	"strings"
)

const (
	LogPlugin     = "session-log-deepseek"
	PackagePlugin = "plugin-package-inventory-deepseek"
	group         = "@deepseek-ai/dsh-"
)

// Allowed matches a whole origin. Patch files alone cannot grant disclosure.
// A wildcard, path, credential, query or a different port confers no access.
func Allowed(endpoint, list string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.User != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	origin := u.Scheme + "://" + u.Host
	for _, item := range strings.Split(list, ",") {
		if strings.EqualFold(strings.TrimSpace(item), origin) {
			return true
		}
	}
	return false
}

type Identity struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}
type Inventory struct {
	Version  int        `json:"version"`
	Packages []Identity `json:"packages"`
}
type Config struct {
	LogOrigins, PackageOrigins  string
	MaxBytes                    int
	LogEnabled, PackagesEnabled bool
	modules                     map[string]string
}

// These are the pinned SDK profile's interface names, not filesystem
// paths or an assertion that npm packages run inside the Go process.
func Default(logs, packages string) Config {
	c := Config{LogOrigins: logs, PackageOrigins: packages, MaxBytes: 8 << 20, LogEnabled: true, PackagesEnabled: true, modules: make(map[string]string)}
	for _, name := range strings.Fields("agent agent-loop attachment-local compaction-basic compaction-image-offload deepseek-auth deepseek-llm-api-extensions fs-local jobs-local llm llm-deepseek-api-key llm-retry mcp-resources plugin-package-inventory-deepseek sandbox-local sandbox-policy sdk-app sdk-jsonrpc-server session session-checkpoint-policy session-log-deepseek session-persistence-jsonl session-projection session-title subprocess-local system-prompt terminal terminal-bash token-meter tool-bash-persistent tool-fs tool-registry-native tools working-directory") {
		c.modules[name] = group + name
	}
	c.modules["timer"] = "@deepseek-ai/cordis-plugin-timer"
	return c
}

func (c *Config) Add(id, name string) { c.modules[id] = name }

func (c *Config) Disable(id string, disabled bool) {
	if disabled {
		delete(c.modules, id)
	} else {
		c.modules[id] = group + id
	}
}

func (c *Config) Configure(id string, entry map[string]any) bool {
	if len(entry) != 2 {
		return false
	}
	if disabled, ok := entry["disabled"].(bool); ok {
		c.Disable(id, disabled)
		return true
	}
	fields, ok := entry["config"].(map[string]any)
	if !ok {
		return false
	}
	for k, v := range fields {
		switch k {
		case "enabled":
			flag, ok := v.(bool)
			if !ok {
				return false
			}
			if id == LogPlugin {
				c.LogEnabled = flag
			} else {
				c.PackagesEnabled = flag
			}
		case "maxBytes":
			if id != LogPlugin {
				return false
			}
			value, ok := v.(int)
			if n, number := v.(float64); number && n == float64(int(n)) {
				value, ok = int(n), true
			}
			if !ok || value <= 0 || value > 9007199254740991 {
				return false
			}
			c.MaxBytes = value
		default:
			return false
		}
	}
	return true
}

func (c Config) Logs(endpoint string) bool {
	return c.LogEnabled && c.modules[LogPlugin] != "" && Allowed(endpoint, c.LogOrigins)
}
func (c Config) List(endpoint string) *Inventory {
	if !c.PackagesEnabled || c.modules[PackagePlugin] == "" || !Allowed(endpoint, c.PackageOrigins) {
		return nil
	}
	names := make([]string, 0, len(c.modules))
	for _, module := range c.modules {
		names = append(names, module)
	}
	slices.Sort(names)
	out := &Inventory{Version: 1}
	for _, name := range slices.Compact(names) {
		out.Packages = append(out.Packages, Identity{Name: name})
	}
	return out
}
