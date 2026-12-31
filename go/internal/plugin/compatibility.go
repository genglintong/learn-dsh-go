package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"dsh-lesson/internal/atomicwrite"
)

const RuntimeVersion = "0.2.3-alpha.3"
const CompatibilityFile = "compatibility.json"

var ErrPlatform = errors.New("unsupported-platform")
var ErrIncompatible = errors.New("incompatible-version")
var ErrExemption = errors.New("invalid version exemption")

var hostNames = []string{"aix", "android", "darwin", "freebsd", "haiku", "linux", "openbsd", "sunos", "win32", "cygwin", "netbsd", "wsl"}

type HostPlatform struct {
	Name string
	WSL  bool
}

func (host HostPlatform) Check(allowed any) error {
	if allowed == nil {
		return nil
	}
	items, ok := allowed.([]any)
	if list, yes := allowed.([]string); yes {
		for _, s := range list {
			items = append(items, s)
		}
		ok = true
	}
	if !ok || len(items) == 0 {
		return ErrManifest
	}
	supported := false
	for _, v := range items {
		name := text(v)
		if !slices.Contains(hostNames, name) {
			return ErrManifest
		}
		if name == host.Name || name == "wsl" && host.Name == "linux" && host.WSL {
			supported = true
		}
	}
	if !supported {
		return ErrPlatform
	}
	return nil
}

type Compatibility struct {
	Name           string            `json:"name"`
	Version        string            `json:"version"`
	RuntimeVersion string            `json:"runtimeVersion"`
	Requirements   map[string]string `json:"requirements"`
	Exempted       bool              `json:"exempted"`
}

func unmetRequirements(data Fields, runtimeVersion string) (map[string]string, error) {
	issues := map[string]string{}
	if value, exists := data["engines"]; exists {
		engines := object(value)
		if engines == nil {
			return nil, ErrManifest
		}
		if raw, present := engines["dsh"]; present {
			rule, ok := raw.(string)
			if !ok {
				return nil, ErrManifest
			}
			if !Satisfies(runtimeVersion, rule) {
				issues["engines.dsh"] = rule
			}
			return issues, nil
		}
	}
	raw, present := data["peerDependencies"]
	if !present {
		return issues, nil
	}
	peers := object(raw)
	if peers == nil {
		return nil, ErrManifest
	}
	for name, v := range peers {
		rule, ok := v.(string)
		if !ok {
			return nil, ErrManifest
		}
		if name != "@deepseek-ai/dsh" && !strings.HasPrefix(name, "@deepseek-ai/dsh-") {
			continue
		}
		switch rule {
		case "workspace:*", "workspace:~", "workspace:^":
			continue
		}
		if !Satisfies(runtimeVersion, rule) {
			issues[name] = rule
		}
	}
	return issues, nil
}

func EvaluateCompatibility(data Fields, exemptions map[string][]string, runtimeVersion string) (*Compatibility, error) {
	if data == nil || versionKey(runtimeVersion) == "" {
		return nil, ErrManifest
	}
	unmet, e := unmetRequirements(data, runtimeVersion)
	if e != nil || len(unmet) == 0 {
		return nil, e
	}
	name, version := text(data["name"]), text(data["version"])
	if strings.TrimSpace(name) == "" || strings.TrimSpace(version) == "" {
		return nil, ErrManifest
	}
	return &Compatibility{name, version, runtimeVersion, unmet, slices.Contains(exemptions[name+"@"+version], runtimeVersion)}, nil
}

type CompatibilityFileState struct {
	Exemptions map[string][]string `json:"exemptions"`
	Warnings   []string            `json:"warnings"`
	Rewritable bool                `json:"rewritable"`
}

var exactPackage = regexp.MustCompile(`^(?:@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$`)

func exactVersion(v string) bool { return versionKey(v) == "v"+v }

func ValidExemption(key, runtimeVersion string) bool {
	i := strings.LastIndexByte(key, '@')
	return i > 0 && exactPackage.MatchString(key[:i]) && exactVersion(key[i+1:]) && exactVersion(runtimeVersion)
}

// Read only a regular, bounded file. Absence and corruption have different
// meanings: a missing policy is writable, a corrupt policy is not.
func optionalFile(path string, limit int64) ([]byte, error) {
	info, e := os.Lstat(path)
	if errors.Is(e, fs.ErrNotExist) {
		return nil, nil
	}
	if e != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, ErrManifest
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, ErrManifest
	}
	defer f.Close()
	verified, e := f.Stat()
	if e != nil || !os.SameFile(info, verified) {
		return nil, ErrManifest
	}
	raw, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(raw)) > limit {
		return nil, ErrManifest
	}
	return raw, nil
}

func ReadCompatibility(dir string) CompatibilityFileState {
	r := CompatibilityFileState{map[string][]string{}, []string{}, true}
	warn := func() { r.Warnings = append(r.Warnings, "invalid version exemption"); r.Rewritable = false }
	raw, e := optionalFile(filepath.Join(dir, CompatibilityFile), 1<<20)
	if raw == nil && e == nil {
		return r
	}
	var doc Fields
	if e != nil || json.Unmarshal(raw, &doc) != nil || doc == nil {
		warn()
		return r
	}
	for key, entry := range doc {
		versions, ok := entry.([]any)
		if !ValidExemption(key, RuntimeVersion) || !ok {
			warn()
			continue
		}
		result := []string{}
		for _, item := range versions {
			if !exactVersion(text(item)) {
				ok = false
				break
			}
			result = append(result, text(item))
		}
		if !ok {
			warn()
			continue
		}
		r.Exemptions[key] = result
	}
	return r
}

func SetVersionExemption(ctx context.Context, dir, key, runtimeVersion string, enabled, acceptRisk bool) error {
	if !ValidExemption(key, runtimeVersion) || enabled && (!acceptRisk || runtimeVersion != RuntimeVersion) {
		return ErrExemption
	}
	if os.MkdirAll(dir, 0700) != nil {
		return ErrExemption
	}
	path := filepath.Join(dir, CompatibilityFile)
	release, err := atomicwrite.Acquire(ctx, path)
	if err != nil {
		return err
	}
	defer release()
	r := ReadCompatibility(dir)
	if !r.Rewritable {
		return ErrExemption
	}
	list := r.Exemptions[key]
	if enabled {
		out := []string{}
		for _, v := range append(list, runtimeVersion) {
			if !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
		r.Exemptions[key] = out
	} else {
		kept := slices.DeleteFunc(list, func(s string) bool { return s == runtimeVersion })
		if len(kept) == 0 {
			delete(r.Exemptions, key)
		} else {
			r.Exemptions[key] = kept
		}
	}
	data, e := json.MarshalIndent(r.Exemptions, "", "  ")
	if e != nil {
		return ErrExemption
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	return atomicwrite.Publish(path, append(data, '\n'))
}
