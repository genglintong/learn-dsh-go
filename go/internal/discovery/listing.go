package discovery

import (
	"encoding/json"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
	"golang.org/x/mod/semver"
)

const maxSafeInteger = 1<<53 - 1

var (
	language    = regexp.MustCompile(`^[a-z]{2,8}(-[a-z0-9]{1,8})*$`)
	fullVersion = regexp.MustCompile(`^([0-9]+)[.]([0-9]+)[.]([0-9]+)([+-].+)?$`)
)

func ModelListingURL(base string) (string, error) {
	u, e := url.Parse(base)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Scheme != "https" && u.Scheme != "http" {
		return "", ErrConfig
	}
	return u.Scheme + "://" + u.Host + "/models", nil
}
func object(v any) map[string]any {
	fields, _ := v.(map[string]any)
	return fields
}
func flag(v any) string {
	value, _ := v.(string)
	return value
}
func capacity(v any) (int64, bool) {
	n, ok := v.(float64)
	return int64(n), ok && n > 0 && n <= maxSafeInteger && math.Trunc(n) == n
}
func requirementOf(row map[string]any) Requirement {
	level := row
	for _, key := range []string{"client_requirements", Product} {
		raw, ok := level[key]
		if !ok {
			return Requirement{}
		}
		level = object(raw)
		if level == nil {
			return Requirement{Invalid: true}
		}
	}
	if v, ok := level["min_version"]; ok {
		return Requirement{flag(v), flag(v) == ""}
	}
	return Requirement{}
}
func parseVersion(raw string) string {
	if len(raw) > 256 {
		return ""
	}
	v := strings.TrimPrefix(strings.TrimSpace(raw), "v")
	fields := fullVersion.FindStringSubmatch(v)
	if fields == nil || !semver.IsValid("v"+v) {
		return ""
	}
	for _, part := range fields[1:4] {
		value, e := strconv.ParseUint(part, 10, 53)
		if e != nil || value > maxSafeInteger {
			return ""
		}
	}
	return "v" + v
}
func gateOf(required Requirement, known bool, version string) string {
	if required.Invalid {
		return Unsupported
	}
	if required.Minimum == "" {
		if known {
			return ""
		}
		return Unsupported
	}
	threshold, current := parseVersion(required.Minimum), parseVersion(version)
	if threshold == "" || current == "" {
		return Unsupported
	}
	if semver.Compare(current, threshold) < 0 {
		return Upgrade
	}
	return ""
}
func modalities(row map[string]any, key string) []string {
	v, found := row[key]
	if !found {
		return []string{"text"}
	}
	entries, _ := v.([]any)
	var out []string
	for _, entry := range entries {
		if name := flag(entry); (name == "text" || name == "image") && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}
func capabilities(row map[string]any) (Model, bool) {
	m := Model{ID: flag(row["id"]), Name: flag(row["name"]), InputModalities: modalities(row, "input_modalities")}
	details := object(object(row["api_capabilities"])["anthropic_messages"])
	if details == nil || len(m.InputModalities) == 0 || !slices.Contains(modalities(row, "output_modalities"), "text") {
		return Model{}, false
	}
	for k, to := range map[string]*int64{"context_window": &m.ContextWindow, "max_output_tokens": &m.MaxTokens} {
		if value, exists := row[k]; exists {
			n, ok := capacity(value)
			if !ok {
				return Model{}, false
			}
			*to = n
		}
	}
	if value := details["system_prompt_update"]; value != nil {
		m.SystemPromptUpdate = "leading-only"
		if value == "in-history" {
			m.SystemPromptUpdate = "in-history"
		}
	}
	if value := details["tool_update"]; value != nil {
		m.ToolUpdate = "leading-only"
		if value == "in-history" || value == "addition-only" {
			m.ToolUpdate = flag(value)
		}
	}
	return m, true
}
func badgeText(raw string) (string, bool) {
	for _, r := range raw {
		if unicode.IsOneOf([]*unicode.RangeTable{unicode.Cc, unicode.Zl, unicode.Zp, unicode.Bidi_Control}, r) {
			return "", false
		}
	}
	text := strings.TrimFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' })
	if uniseg.GraphemeClusterCount(text) > 12 {
		return "", false
	}
	for _, r := range text {
		invisible := unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Variation_Selector, r) ||
			unicode.Is(unicode.Other_Default_Ignorable_Code_Point, r)
		if !invisible {
			return text, true
		}
	}
	return "", false
}
func badgeOf(row map[string]any) (*Badge, bool) {
	level := row
	for _, key := range []string{"client_metadata", Product, "badge"} {
		v := level[key]
		if v == nil {
			return nil, false
		}
		level = object(v)
		if level == nil {
			return nil, true
		}
	}
	tone := flag(level["tone"])
	if tone != "info" && tone != "success" && tone != "warning" {
		tone = "neutral"
	}
	var text any
	switch value := level["text"].(type) {
	case string:
		label, ok := badgeText(value)
		if !ok {
			return nil, true
		}
		text = label
	case map[string]any:
		labels := make(map[string]string, len(value))
		for lang, raw := range value {
			label, ok := badgeText(flag(raw))
			if !ok || !language.MatchString(lang) {
				return nil, true
			}
			labels[lang] = label
		}
		if labels["en"] == "" {
			return nil, true
		}
		text = labels
	default:
		return nil, true
	}
	return &Badge{text, tone}, false
}
func Parse(raw []byte) (*Listing, error) {
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil {
		return nil, ErrInvalid
	}
	rows, _ := body["data"].([]any)
	out := &Listing{}
	seen := map[string]bool{}
	for _, v := range rows {
		row := object(v)
		id := flag(row["id"])
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		facts, ok := capabilities(row)
		badge, bad := badgeOf(row)
		out.Entries = append(out.Entries, Entry{ID: id, Name: flag(row["name"]), Requirement: requirementOf(row), Badge: badge, BadBadge: bad, Usable: ok, Facts: facts})
	}
	if len(out.Entries) == 0 {
		return nil, ErrInvalid
	}
	out.Skipped = len(rows) - len(out.Entries)
	return out, nil
}
