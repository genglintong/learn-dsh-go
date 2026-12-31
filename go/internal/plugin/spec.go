// Package plugin implements the course host's package, profile and
// disclosure rules without resolving names against an ambient installation.
package plugin

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	ErrSpec        = errors.New("plugin-manager/invalid-spec")
	ErrRegistry    = errors.New("plugin-manager/invalid-registry")
	ErrManifest    = errors.New("plugin-manager/invalid-manifest")
	ErrPolicy      = errors.New("plugin-manager/invalid-build-policy")
	ErrStale       = errors.New("plugin-manager/stale-approval")
	ErrUnavailable = errors.New("plugin-manager/target-unavailable")
)

type Spec struct {
	Kind  string `json:"kind"`
	Spec  string `json:"spec"`
	Name  string `json:"name,omitempty"`
	Range string `json:"range,omitempty"`
	Path  string `json:"path,omitempty"`
	Host  string `json:"host,omitempty"`
}

var (
	packageName = regexp.MustCompile(`^(?:@[a-z0-9][a-z0-9._~-]*/)?[a-z0-9][a-z0-9._~-]*$`)
	gitRemote   = regexp.MustCompile(`(?i)^git(?:\+[a-z]+)?://|^git@[^:]+:`)
	hostedRepo  = regexp.MustCompile(`(?i)^https?://[^/]+/[^/]+/[^/#]+(?:#.*)?$`)
	archive     = regexp.MustCompile(`(?i)\.(?:tgz|tar\.gz)(?:#.*)?$`)
	rawHTTP     = regexp.MustCompile(`(?i)^https?://`)
	gitPrefix   = regexp.MustCompile(`(?i)^git\+`)
	fullCommit  = regexp.MustCompile(`(?i)^[a-f0-9]{40}$`)
	scheme      = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)
	scp         = regexp.MustCompile(`^[^@/:\s]+@[^:/\s]+:`)
	webLogin    = regexp.MustCompile(`(?i)^((?:git\+)?https?://)[^/]*@`)
	hosted      = map[string]string{"github": "github.com", "gitlab": "gitlab.com", "bitbucket": "bitbucket.org", "gist": "gist.github.com"}
)

func hostKey(u *url.URL) string {
	h := strings.ToLower(u.Host)
	if u.Scheme == "https" && u.Port() == "443" || u.Scheme == "http" && u.Port() == "80" {
		h = strings.TrimSuffix(h, ":"+u.Port())
	}
	return h
}
func ParseInstallSpec(raw string) (Spec, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, "\x00\r\n") || webLogin.MatchString(s) {
		return Spec{}, ErrSpec
	}
	local := s
	if strings.HasPrefix(s, "file:") || strings.HasPrefix(s, "link:") {
		local = s[5:]
	}
	if local != s || filepath.IsAbs(local) {
		if !filepath.IsAbs(local) {
			return Spec{}, ErrSpec
		}
		kind := "path"
		if archive.MatchString(local) {
			kind = "tarball"
		}
		return Spec{Kind: kind, Spec: s, Path: local}, nil
	}
	prefix, _, has := strings.Cut(s, ":")
	short := hosted[strings.ToLower(prefix)]
	git := has && short != "" || gitRemote.MatchString(s) || hostedRepo.MatchString(s)
	tar := archive.MatchString(s)
	if git && !tar || rawHTTP.MatchString(s) {
		kind := "git"
		host := short
		switch {
		case tar:
			kind = "tarball"
		case !git:
			return Spec{}, ErrSpec
		case strings.HasPrefix(strings.ToLower(s), "git@"):
			host = strings.ToLower(strings.TrimPrefix(prefix[4:], "//"))
		}
		if host == "" {
			u, e := url.Parse(gitPrefix.ReplaceAllString(s, ""))
			if e != nil || u.Host == "" {
				return Spec{}, ErrSpec
			}
			if _, present := u.User.Password(); present {
				return Spec{}, ErrSpec
			}
			host = hostKey(u)
		}
		return Spec{Kind: kind, Spec: s, Host: host}, nil
	}
	name, version := s, ""
	if at := strings.IndexByte(s[1:], '@'); at >= 0 {
		name, version = s[:at+1], s[at+2:]
		if version == "" {
			return Spec{}, ErrSpec
		}
	}
	if !packageName.MatchString(name) || len(name) > 214 {
		return Spec{}, ErrSpec
	}
	return Spec{Kind: "registry", Spec: s, Name: name, Range: version}, nil
}

// PinnedGitOrigin compares repository and subdirectory independently of the
// immutable revision. Missing, ambiguous and moving revisions have no key.
func PinnedGitOrigin(spec string) string {
	parsed, e := ParseInstallSpec(spec)
	if e != nil || parsed.Kind != "git" {
		return ""
	}
	location, suffix, ok := strings.Cut(parsed.Spec, "#")
	if !ok {
		return ""
	}
	path := ""
	seenPath, seenCommit := false, false
	for _, token := range strings.Split(suffix, "&") {
		if part, ok := strings.CutPrefix(token, "path:"); ok && !seenPath {
			path = strings.Trim(part, "/")
			seenPath = true
		} else if !seenCommit && fullCommit.MatchString(token) {
			seenCommit = true
		} else {
			return ""
		}
	}
	if !seenCommit {
		return ""
	}
	pre, body, _ := strings.Cut(location, ":")
	switch {
	case hosted[strings.ToLower(pre)] != "":
		location = parsed.Host + "/" + body
	case strings.HasPrefix(strings.ToLower(pre), "git@"):
		location = parsed.Host + "/" + body
	default:
		_, address, _ := strings.Cut(location, "://")
		authority, rest, _ := strings.Cut(address, "/")
		if at := strings.LastIndexByte(authority, '@'); at >= 0 {
			authority = authority[at+1:]
		}
		location = strings.ToLower(authority) + "/" + rest
	}
	location = strings.TrimRight(location, "/")
	if strings.HasSuffix(strings.ToLower(location), ".git") {
		location = location[:len(location)-4]
	}
	return location + "#" + path
}
func DependencySpec(name, recorded, dir, actual string) string {
	prefix, body, ok := strings.Cut(recorded, ":")
	var spec string
	if ok && (prefix == "file" || prefix == "link") {
		if body == "~" || strings.HasPrefix(body, "~/") {
			if home, e := os.UserHomeDir(); e == nil {
				body = filepath.Join(home, strings.TrimPrefix(body, "~"))
			}
		}
		if !filepath.IsAbs(body) {
			body = filepath.Join(dir, body)
		}
		spec = prefix + ":" + filepath.Clean(body)
	} else if scheme.MatchString(recorded) && !isRegistryPrefix(prefix) || scp.MatchString(recorded) {
		spec = webLogin.ReplaceAllString(recorded, "$1")
	} else {
		return name + "@" + recorded
	}
	if actual != "" && actual != name {
		return name + "@" + spec
	}
	return spec
}
func isRegistryPrefix(prefix string) bool {
	switch strings.ToLower(prefix) {
	case "npm", "jsr", "workspace", "catalog":
		return true
	}
	return false
}
