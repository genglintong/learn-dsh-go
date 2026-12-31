// Package search runs the native ripgrep program for the SDK glob and grep
// tools. It does not invoke a shell. Only arguments come from the model.
package search

import (
	"fmt"
	"regexp"
	"strings"
)

type Config struct {
	SaveResults                               bool
	ArchiveDir                                func(string) string
	Sample                                    bool
	Paths, Matches, LineBytes, MetaBytes      int
	RawBytes, GraceMS, StderrBytes, TimeoutMS int
}

func Defaults() Config {
	return Config{Paths: 100, Matches: 250, LineBytes: 2000, MetaBytes: 65536, RawBytes: 20_000_000, GraceMS: 3000, StderrBytes: 65536, TimeoutMS: 30000}
}

type Input struct{ Pattern, Path, Include string }

func validateInclude(include string) string {
	if include == "" {
		return ""
	}
	if strings.TrimSpace(include) == "" {
		return "include must be a non-empty glob when given"
	}
	if strings.HasPrefix(include, "!") {
		return "include must be a positive glob filter; negated patterns (\"!…\") are not supported"
	}
	depth := 0
	for _, ch := range include {
		switch ch {
		case '{':
			depth++
		case '}':
			depth = max(0, depth-1)
		case ',':
			if depth == 0 {
				return "include must be one glob, not a comma-separated list (use {a,b} alternation instead)"
			}
		}
	}
	return ""
}

func Parse(tool string, args map[string]any) (Input, string) {
	var in Input
	fields := []string{"pattern", "path"}
	if tool == "grep" {
		fields = append(fields, "include")
	}
	for _, key := range fields {
		raw, ok := args[key]
		if !ok {
			if key == "pattern" {
				return in, "missing required property \"pattern\""
			}
			continue
		}
		v, ok := raw.(string)
		if !ok {
			return in, fmt.Sprintf("%q must be a string", key)
		}
		switch key {
		case "pattern":
			in.Pattern = v
		case "path":
			in.Path = v
		case "include":
			in.Include = v
		}
	}
	if in.Pattern == "" || tool == "glob" && strings.TrimSpace(in.Pattern) == "" {
		return in, "pattern must be a non-empty string"
	}
	if _, ok := args["path"]; ok && strings.TrimSpace(in.Path) == "" {
		return in, "path must be a non-empty string when given"
	}
	return in, validateInclude(in.Include)
}

var literalDir = regexp.MustCompile("^[a-zA-Z0-9_ .-]+$")
var vcs = []string{".git", ".svn", ".hg", ".bzr", ".jj", ".sl"}

// Restrict traversal only when every directory segment is unambiguous. A
// basename, an explicit path, and a recursive pattern need the normal walk.
func prune(in Input) []string {
	if in.Path != "" {
		return nil
	}
	if !strings.Contains(in.Pattern, "/") {
		return nil
	}
	parts := strings.Split(in.Pattern, "/")
	seen := map[string]bool{}
	var keep []string
	for _, part := range parts[:len(parts)-1] {
		if part == "." || part == ".." || !literalDir.MatchString(part) {
			return nil
		}
		for _, reserved := range vcs {
			if part == reserved {
				return nil
			}
		}
		if !seen[part] {
			seen[part] = true
			keep = append(keep, part)
		}
	}
	dirGlob := "--glob={" + strings.Join(keep, ",") + "}/"
	if len(dirGlob)+len("--glob=!**")+2 > 8192 {
		return nil
	}
	return []string{"--glob=!**", dirGlob}
}

// Args includes the wrapper's --no-config. The value of path must always
// come after --, even when it looks like a ripgrep option.
func Args(tool string, in Input) []string {
	args := []string{"--no-config"}
	if tool == "glob" {
		args = append(args, "--files")
		args = append(args, prune(in)...)
		args = append(args, "--glob="+in.Pattern, "--sort=modified", "--no-ignore", "--hidden")
		for _, name := range vcs {
			args = append(args, "--glob=!**/"+name, "--glob=!**/"+name+"/**")
		}
	} else {
		args = append(args, "--json", "--regexp="+in.Pattern)
		if in.Include != "" {
			args = append(args, "--glob="+in.Include)
		}
	}
	if in.Path != "" {
		args = append(args, "--", in.Path)
	}
	return args
}
