package skills

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const MaxFileSize = 1 << 20

type Local struct {
	Provider     string   `json:"providerName"`
	DefaultRoots bool     `json:"includeDefaultRoots"`
	DSHHome      string   `json:"dshHome"`
	AgentsHome   string   `json:"agentsHome"`
	Custom       []string `json:"customSkillDirs"`
	Bundled      string   `json:"bundledSkillDir"`
	Watch        bool     `json:"watch"`
}
type Config struct {
	Available        bool
	Local            *Local
	Tool             bool
	CacheLimit       int
	DescriptionLimit int
	Exclude          map[string]bool
}

func decodeFields(values map[string]any, destination any, allowed ...string) bool {
	valid := map[string]bool{}
	for _, s := range allowed {
		valid[s] = true
	}
	for key, v := range values {
		if !valid[key] || v == nil {
			return false
		}
		if items, ok := v.([]any); ok {
			for _, entry := range items {
				if _, ok := entry.(string); !ok {
					return false
				}
			}
		}
	}
	if values == nil {
		return true
	}
	raw, err := json.Marshal(values)
	return err == nil && json.Unmarshal(raw, destination) == nil
}

func (c *Config) Insert(id string, fields map[string]any) bool {
	switch id {
	case "skill":
		opts := struct {
			Limit int `json:"collectCacheMaxEntries"`
		}{128}
		if !decodeFields(fields, &opts, "collectCacheMaxEntries") || opts.Limit <= 0 {
			return false
		}
		c.Available = true
		c.CacheLimit = opts.Limit
	case "skill-filesystem":
		fs := &Local{Provider: "filesystem", DefaultRoots: true, Watch: true}
		if !decodeFields(fields, fs, "providerName", "includeDefaultRoots", "dshHome", "agentsHome", "customSkillDirs", "bundledSkillDir", "watch") || fs.Provider == "" {
			return false
		}
		if fs.DefaultRoots {
			if fs.DSHHome == "" {
				fs.DSHHome = os.Getenv("DSH_HOME")
			}
			if fs.AgentsHome == "" {
				fs.AgentsHome = os.Getenv("DSH_AGENTS_HOME")
			}
			if fs.Bundled == "" {
				fs.Bundled = os.Getenv("DSH_BUNDLED_SKILL_DIR")
			}
		}
		for _, path := range fs.Custom {
			if path == "" {
				return false
			}
		}
		c.Local = fs
	case "tool-skill":
		opts := struct {
			Max     int      `json:"catalogDescriptionMaxLength"`
			Exclude []string `json:"excludedSkills"`
		}{Max: 500}
		if !decodeFields(fields, &opts, "catalogDescriptionMaxLength", "excludedSkills") || opts.Max < 3 {
			return false
		}
		c.Tool = true
		c.DescriptionLimit = opts.Max
		c.Exclude = map[string]bool{}
		for _, n := range opts.Exclude {
			if !skillName.MatchString(n) {
				return false
			}
			c.Exclude[n] = true
		}
	default:
		return false
	}
	return true
}

func (c Config) Valid() bool { return c.Available || c.Local == nil && !c.Tool }

type root struct {
	base, sub  string
	skipSystem bool
}

// The owner of a root is part of its trust boundary. In particular a
// .dsh/skills symlink may not quietly redirect to an unrelated directory.
func (r root) directory() string { return filepath.Join(r.base, r.sub) }
func projectRoot(cwd string) string {
	for here := cwd; ; here = filepath.Dir(here) {
		if _, err := os.Stat(filepath.Join(here, ".git")); err == nil {
			return here
		}
		if here == filepath.Dir(here) {
			return cwd
		}
	}
}
func absolute(s string) string {
	if s == "~" || strings.HasPrefix(s, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			s = filepath.Join(home, strings.TrimPrefix(s, "~"))
		}
	}
	result, _ := filepath.Abs(s)
	return result
}
func (fs *Local) roots(cwd string) []root {
	if fs == nil {
		return nil
	}
	var roots []root
	if fs.DefaultRoots {
		base := projectRoot(cwd)
		roots = append(roots, root{base, ".dsh/skills", false}, root{base, ".agents/skills", false})
	}
	for _, custom := range fs.Custom {
		roots = append(roots, root{absolute(custom), ".", false})
	}
	if fs.DefaultRoots {
		if fs.DSHHome != "" {
			roots = append(roots, root{absolute(fs.DSHHome), "skills", true})
		}
		if fs.AgentsHome != "" {
			roots = append(roots, root{absolute(fs.AgentsHome), "skills", false})
		}
	}
	if fs.Bundled != "" {
		roots = append(roots, root{absolute(fs.Bundled), ".", false})
	}
	return roots
}
