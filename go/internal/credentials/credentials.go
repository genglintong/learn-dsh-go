// Package credentials keeps model authorization out of prompts and events.
// Only references may come from a project patch. Values are resolved by the host.
package credentials

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
)

var (
	refPattern = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*$")
	keyPart    = regexp.MustCompile("^[a-z][a-z0-9-]*$")
	modelRef   = regexp.MustCompile("^DSH_MODEL_[A-Za-z0-9_]+_API_KEY$")
	ErrInvalid = errors.New("INVALID_CREDENTIAL")
	ErrName    = errors.New("INVALID_REFERENCE")
)

const DefaultRef = "DEEPSEEK_API_KEY"

type Key string

func IsRef(s string) bool { return refPattern.MatchString(s) }
func ParseKey(s string) (Key, error) {
	scope, id, ok := strings.Cut(s, "/")
	if !ok || !keyPart.MatchString(scope) || !keyPart.MatchString(id) {
		return "", ErrName
	}
	return Key(s), nil
}
func (k Key) Scope() string { scope, _, _ := strings.Cut(string(k), "/"); return scope }
func (k Key) ID() string    { _, id, _ := strings.Cut(string(k), "/"); return id }

// Project patches cannot nominate arbitrary process environment variables.
// A host may explicitly grant additional names for existing deployments.
func ModelRefAllowed(ref, extra string) bool {
	if !IsRef(ref) {
		return false
	}
	if ref == DefaultRef || modelRef.MatchString(ref) {
		return true
	}
	for _, allowed := range strings.Split(extra, ",") {
		if ref == strings.TrimSpace(allowed) {
			return true
		}
	}
	return false
}

// Child processes must not receive a host-specified credential just because
// its name lacks the usual secret-related suffixes. Fold case for Windows.
func PrivateName(name, extra string) bool {
	if modelRef.MatchString(strings.ToUpper(name)) || strings.EqualFold(name, DefaultRef) || strings.EqualFold(name, "DSH_ACCOUNT_ACCESS_TOKEN") || strings.EqualFold(name, "DSH_LESSON_PROFILE_DIR") || strings.EqualFold(name, "DSH_ACCOUNT_BASE_URL") {
		return true
	}
	for _, entry := range strings.Split(extra, ",") {
		if name != "" && strings.EqualFold(strings.TrimSpace(entry), name) {
			return true
		}
	}
	return false
}

func Normalize(value string) (string, error) {
	// JavaScript trim accepts a BOM but not the C1 NEXT LINE character.
	checked := strings.TrimFunc(value, func(r rune) bool { return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r) })
	if checked == "" {
		return "", ErrInvalid
	}
	for i := 0; i < len(checked); i++ {
		if checked[i] < '!' || checked[i] > '~' {
			return "", ErrInvalid
		}
	}
	return checked, nil
}

const MissingCredential = "MISSING_CREDENTIAL"
const InvalidCredential = "INVALID_CREDENTIAL"

// ModelAccess distinguishes an absent source from a malformed candidate. A bad
// reference is a configuration error. A missing value belongs to the attempt.
func ModelAccess(ref string, lookup func(string) string) (string, string, error) {
	if ref == "" {
		ref = DefaultRef
	}
	if !ModelRefAllowed(ref, lookup("DSH_MODEL_KEY_REFS")) {
		return "", "", ErrName
	}
	raw := lookup(ref)
	if raw == "" {
		return "", MissingCredential, nil
	}
	value, err := Normalize(raw)
	if err != nil {
		return "", InvalidCredential, nil
	}
	return value, "", nil
}

// ModelKey takes the same validated snapshot for Messages and Files.
func ModelKey(ref string, lookup func(string) string) (string, error) {
	if ref == "" {
		ref = DefaultRef
	}
	if !ModelRefAllowed(ref, lookup("DSH_MODEL_KEY_REFS")) {
		return "", ErrName
	}
	return Normalize(lookup(ref))
}
