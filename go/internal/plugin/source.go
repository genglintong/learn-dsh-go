package plugin

import (
	"errors"
	"io/fs"
	"net/url"
	"regexp"
	"strings"
)

const OfficialRegistry = "https://registry.npmjs.org/"
const MirrorRegistry = "https://registry.npmmirror.com/"

func NormalizeRegistry(raw string) (string, error) {
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || u.Hostname() == "" || u.User != nil || u.Scheme != "http" && u.Scheme != "https" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return "", ErrRegistry
	}
	u.Host = hostKey(u)
	if !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
		if u.RawPath != "" {
			u.RawPath += "/"
		}
	}
	return u.String(), nil
}

// nil selects the package manager's own registry. Absence of a requested
// registry is distinct from that explicit choice.
type Registries struct {
	Registry  *string  `json:"registry"`
	Resolved  *string  `json:"resolved"`
	Fallbacks []string `json:"fallbackRegistries"`
}

func (r Registries) Plan(request ...*string) ([]*string, error) {
	home := ""
	var err error
	if r.Resolved != nil {
		home, err = NormalizeRegistry(*r.Resolved)
		if err != nil {
			return nil, err
		}
	}
	public := home == OfficialRegistry
	fallbacks := make([]*string, 0, len(r.Fallbacks))
	for _, value := range r.Fallbacks {
		normalized, e := NormalizeRegistry(value)
		if e != nil {
			return nil, e
		}
		fallbacks = append(fallbacks, &normalized)
		if home == normalized {
			public = true
		}
	}
	key := func(v *string) (string, error) {
		if v == nil {
			return home, nil
		}
		return NormalizeRegistry(*v)
	}
	first := r.Registry
	if len(request) > 0 {
		first = request[0]
	}
	firstKey, err := key(first)
	if err != nil {
		return nil, err
	}
	if first != nil {
		first = &firstKey
	}
	out := []*string{first}
	if !public && (first == nil || firstKey == home) {
		return out, nil
	}
	seen := map[string]bool{}
	for _, raw := range append([]*string{r.Registry}, fallbacks...) {
		if raw == nil && !public {
			continue
		}
		k, e := key(raw)
		if e != nil {
			return nil, e
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		if k == firstKey {
			continue
		}
		if raw != nil {
			raw = &k
		}
		out = append(out, raw)
	}
	if !seen[firstKey] {
		return out[:1], nil
	}
	return out, nil
}

var installFailures = []struct {
	kind    string
	matches *regexp.Regexp
}{
	{"build-blocked", regexp.MustCompile(`ERR_PNPM_IGNORED_BUILDS|Ignored build scripts|ERR_PNPM_GIT_DEP_PREPARE_NOT_ALLOWED`)},
	{"not-found", regexp.MustCompile(`ERR_PNPM_FETCH_404|\bE404\b|404 Not Found|Not Found - GET`)},
	{"no-matching-version", regexp.MustCompile(`ERR_PNPM_NO_MATCHING_VERSION|\bETARGET\b|No matching version`)},
	{"disk-full", regexp.MustCompile(`(?i)\bENOSPC\b|no space left on device`)},
	{"permission", regexp.MustCompile(`(?i)\bEACCES\b|\bEPERM\b|permission denied`)},
	{"integrity", regexp.MustCompile(`ERR_PNPM_TARBALL_INTEGRITY|ERR_PNPM_BAD_TARBALL_SIZE|\bEINTEGRITY\b`)},
	{"unknown", regexp.MustCompile(`The requested URL returned error: 40[134]\b`)},
	{"network", regexp.MustCompile(`\b(?:ENOTFOUND|ECONNRESET|ETIMEDOUT|ECONNREFUSED|EAI_AGAIN|FETCH_ERROR)\b|ERR_PNPM_META_FETCH_FAIL|ERR_PNPM_FETCH_5\d\d|ERR_PNPM_FETCH_TIMEOUT|socket hang up|Could not resolve host|unable to access`)},
}

func ClassifyInstallFailure(log string, cause error, timedOut bool) string {
	if timedOut {
		return "timeout"
	}
	if errors.Is(cause, fs.ErrNotExist) {
		return "pnpm-missing"
	}
	for _, rule := range installFailures {
		if rule.matches.MatchString(log) {
			return rule.kind
		}
	}
	return "unknown"
}

var errorLine = regexp.MustCompile(`ERR_|ERROR|\berror\b|fatal:|Could not resolve|unable to access|ssh:|\bE[A-Z]{4,}\b`)

func AttributeFailure(kind, log string, spec Spec) string {
	switch kind {
	case "network", "timeout", "not-found", "no-matching-version":
	default:
		return "other"
	}
	if spec.Host != "" && (spec.Kind == "git" || spec.Kind == "tarball") {
		for line := range strings.SplitSeq(log, "\n") {
			if errorLine.MatchString(line) && strings.Contains(strings.ToLower(line), strings.ToLower(spec.Host)) {
				return "spec-host"
			}
		}
	}
	return "registry"
}
