// Package mcp connects operator-configured servers to a per-agent tool snapshot.
// Only tool names and data cross the model boundary. The transport stays private.
package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

type Retry struct {
	Enabled  bool `json:"enabled"`
	Initial  int  `json:"initialDelayMs"`
	Max      int  `json:"maxDelayMs"`
	Attempts int  `json:"maxAttempts"`
}

type Config struct {
	Name            string            `json:"serverName"`
	Transport       string            `json:"transport"`
	Command         string            `json:"command"`
	Args            []string          `json:"args"`
	Dir             string            `json:"cwd"`
	Env             map[string]string `json:"env"`
	URL             string            `json:"url"`
	Headers         map[string]string `json:"headers"`
	Startup         int               `json:"startupTimeoutMs"`
	Timeout         int               `json:"toolCallTimeoutMs"`
	Close           int               `json:"closeTimeoutMs"`
	Fail            bool              `json:"failOnStartupError"`
	Loading         string            `json:"toolLoading"`
	Summary         int               `json:"catalogDescriptionMaxLength"`
	MaxInstructions int               `json:"maxInstructionBytes"`
	Retry           Retry             `json:"reconnect"`
}

var (
	serverName  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	sectionName = regexp.MustCompile(`^mcp:[A-Za-z0-9_-]{1,32}(:tools)?$`)
	envName     = regexp.MustCompile(`^[A-Za-z_][A-Za-z_0-9]*$`)
	fieldName   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	sensitive   = regexp.MustCompile(`(?i)auth|cookie|secret|token|password|key`)
	invalid     = errors.New("invalid MCP configuration")
)

func Section(name string) bool {
	return name == "mcp-resource-servers" || sectionName.MatchString(name)
}
func ms(n int) time.Duration { return time.Duration(n) * time.Millisecond }

// Parse resolves explicit environment references, never arbitrary shell syntax.
func Parse(fields map[string]any, existing []Config) (Config, error) {
	c := Config{Timeout: 60000, Startup: 60000, Close: 5000, Loading: "eager", Summary: 160, MaxInstructions: 32768, Retry: Retry{true, 500, 30000, 10}}
	data, err := json.Marshal(fields)
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err != nil || d.Decode(&c) != nil || !serverName.MatchString(c.Name) || (c.Loading != "eager" && c.Loading != "on-demand") {
		return Config{}, invalid
	}
	for _, raw := range fields {
		if raw == nil {
			return Config{}, invalid
		}
	}
	for _, other := range existing {
		if c.Name == other.Name {
			return Config{}, invalid
		}
	}
	for _, v := range []int{c.Startup, c.Timeout, c.Close, c.MaxInstructions, c.Summary, c.Retry.Initial, c.Retry.Max, c.Retry.Attempts} {
		if v < 1 || v > 2147483647 {
			return Config{}, invalid
		}
	}
	if c.Summary < 4 || c.Retry.Initial > c.Retry.Max {
		return Config{}, invalid
	}
	var values map[string]string
	switch c.Transport {
	case "stdio":
		if strings.TrimSpace(c.Command) == "" || c.URL != "" || c.Headers != nil {
			return Config{}, invalid
		}
		values = c.Env
	case "streamable-http":
		u, err := url.Parse(c.URL)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || c.Command != "" || c.Args != nil || c.Env != nil || c.Dir != "" {
			return Config{}, invalid
		}
		local := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
		if u.Scheme != "https" && !(u.Scheme == "http" && local) {
			return Config{}, invalid
		}
		values = c.Headers
	default:
		return Config{}, invalid
	}
	for k, v := range values {
		if c.Transport == "stdio" {
			if !envName.MatchString(k) {
				return Config{}, invalid
			}
		} else {
			key := strings.ToLower(k)
			if !fieldName.MatchString(k) || strings.HasPrefix(key, "mcp-") || key == "host" || key == "content-length" || key == "connection" || key == "transfer-encoding" || key == "accept" || key == "content-type" {
				return Config{}, invalid
			}
		}
		if strings.HasPrefix(v, "${env:") && strings.HasSuffix(v, "}") {
			name := v[6 : len(v)-1]
			if !envName.MatchString(name) || os.Getenv(name) == "" {
				return Config{}, invalid
			}
			v = os.Getenv(name)
			values[k] = v
		} else if sensitive.MatchString(k) {
			return Config{}, invalid
		}
		if strings.ContainsAny(v, "\x00\r\n") {
			return Config{}, invalid
		}
	}
	return c, nil
}

func (c Config) clean(msg string) string {
	for _, m := range []map[string]string{c.Env, c.Headers} {
		for k, v := range m {
			if v != "" && (sensitive.MatchString(k) || len(v) >= 6) {
				msg = strings.ReplaceAll(msg, v, "[redacted]")
			}
		}
	}
	return msg
}
