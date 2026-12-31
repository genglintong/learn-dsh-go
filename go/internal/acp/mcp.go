package acp

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"dsh-lesson/internal/mcp"
	"golang.org/x/net/http/httpguts"
	"golang.org/x/text/unicode/norm"
)

var validName = regexp.MustCompile("^[A-Za-z0-9_-]{1,32}$")
var unsafeName = regexp.MustCompile("[^A-Za-z0-9_-]+")

func namespace(name string) (string, error) {
	if strings.TrimSpace(name) == "" || strings.IndexFunc(name, func(c rune) bool { return c < 32 || c == 127 }) >= 0 {
		return "", Invalid("mcpServers contains an invalid server name")
	}
	if validName.MatchString(name) {
		return name, nil
	}
	slug := strings.Trim(unsafeName.ReplaceAllString(norm.NFKD.String(name), "_"), "_")
	if slug == "" {
		slug = "server"
	}
	hash := sha256.Sum256([]byte(name))
	return fmt.Sprintf("%s_%x", slug[:min(20, len(slug))], hash[:4]), nil
}

func pairs(raw any, key string, headers bool) (map[string]string, error) {
	list, ok := raw.([]any)
	if !ok {
		return nil, Invalid("")
	}
	out := map[string]string{}
	seen := map[string]bool{}
	for _, row := range list {
		f, _ := row.(Fields)
		name, n := f["name"].(string)
		value, v := f["value"].(string)
		if !n || !v {
			return nil, Invalid("")
		}
		identity := name
		if headers {
			if !httpguts.ValidHeaderFieldName(name) || !httpguts.ValidHeaderFieldValue(value) {
				return nil, Invalid(key + " contains an invalid header entry")
			}
			identity = strings.ToLower(name)
		} else if name == "" || strings.ContainsAny(name, "=\x00") || strings.ContainsRune(value, 0) {
			return nil, Invalid(key + " contains an invalid environment entry")
		}
		if seen[identity] {
			return nil, Invalid(key + " contains duplicate name: " + name)
		}
		seen[identity] = true
		out[name] = value
	}
	return out, nil
}

// Validate the entire declaration before starting any command. Environment
// pairs are literal ACP data, never references into the launcher's secrets.
func Servers(raw any, cwd string) ([]mcp.Config, error) {
	rows, ok := raw.([]any)
	if !ok {
		return nil, Invalid("")
	}
	var configs []mcp.Config
	seen := map[string]bool{}
	for i, row := range rows {
		f, _ := row.(Fields)
		label, n := f["name"].(string)
		if !n {
			return nil, Invalid("")
		}
		name, e := namespace(label)
		if e != nil {
			return nil, e
		}
		if seen[name] {
			return nil, Invalid("mcpServers contains duplicate normalized name: " + name)
		}
		seen[name] = true
		key := fmt.Sprintf("mcpServers[%d]", i)
		fields := Fields{"serverName": name, "failOnStartupError": true}
		var entries map[string]string
		if kind, typed := f["type"]; !typed {
			cmd, c := f["command"].(string)
			args, a := f["args"].([]any)
			if !c || !a {
				return nil, Invalid("")
			}
			if !filepath.IsAbs(cmd) {
				return nil, Invalid(key + ".command must be an absolute path")
			}
			for _, arg := range args {
				if _, ok := arg.(string); !ok {
					return nil, Invalid("")
				}
			}
			entries, e = pairs(f["env"], key+".env", false)
			if e != nil {
				return nil, e
			}
			fields["transport"], fields["command"], fields["args"], fields["cwd"] = "stdio", cmd, args, cwd
		} else if kind == "http" {
			address, ok := f["url"].(string)
			if !ok {
				return nil, Invalid("")
			}
			u, err := url.Parse(address)
			if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
				return nil, Invalid(key + ".url must be an absolute HTTP(S) URL")
			}
			entries, e = pairs(f["headers"], key+".headers", true)
			if e != nil {
				return nil, e
			}
			fields["transport"], fields["url"] = "streamable-http", address
		} else if kind == "sse" {
			return nil, Invalid(key + " transport sse is not supported")
		} else {
			return nil, Invalid("")
		}
		cfg, e := mcp.Parse(fields, configs)
		if e != nil {
			return nil, Invalid(key + " is invalid")
		}
		if cfg.Transport == "stdio" {
			cfg.Env = entries
		} else {
			cfg.Headers = entries
		}
		configs = append(configs, cfg)
	}
	return configs, nil
}
