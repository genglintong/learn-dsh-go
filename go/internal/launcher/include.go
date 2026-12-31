package launcher

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"dsh-lesson/internal/profile"
)

const maxEntries = 4096

func rowList(v any) ([]Row, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]Row, len(list))
	for i, entry := range list {
		item, ok := entry.(Row)
		if !ok {
			return nil, false
		}
		out[i] = item
	}
	return out, true
}

// Include checks the entire source before applying its local patches. A
// malformed group member invalidates this file, never its parent's siblings.
func validMembers(rows []Row, depth int) bool {
	if depth > 32 || len(rows) > maxEntries {
		return false
	}
	for _, row := range rows {
		if row == nil {
			return false
		}
		if children, list := row["config"].([]any); row["group"] == true && list {
			nested, ok := rowList(children)
			if !ok || !validMembers(nested, depth+1) {
				return false
			}
		}
	}
	return true
}

func validPatch(p Row) bool {
	if _, expr := p["__jsExpr"]; expr {
		return false
	}
	for _, field := range []string{"name", "id"} {
		if v, exists := p[field]; exists {
			if _, ok := v.(string); !ok {
				return false
			}
		}
	}
	if _, ok := p["group"].(bool); !ok && p["group"] != nil {
		return false
	}
	if v, found := p["insert"]; found {
		incoming, ok := rowList(v)
		return ok && validMembers(incoming, 0)
	}
	return true
}

// A nested include owns a separate tree and patch index. Paths stay within
// the selected profile. Refuse links even if an earlier segment is missing.
func includeFile(root, base, text string) (string, error) {
	u, err := url.Parse(text)
	if err != nil || u.Scheme != "" && u.Scheme != "file" || u.Host != "" || u.Opaque != "" {
		return "", invalid
	}
	name := filepath.FromSlash(u.Path)
	if !filepath.IsAbs(name) {
		name = filepath.Join(base, name)
	}
	name = filepath.Clean(name)
	rel, e := filepath.Rel(root, name)
	if e != nil || !filepath.IsLocal(rel) {
		return "", invalid
	}
	switch filepath.Ext(name) {
	case ".json", ".yml", ".yaml":
	default:
		return "", invalid
	}
	path := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		path = filepath.Join(path, part)
		info, e := os.Lstat(path)
		if os.IsNotExist(e) {
			break
		}
		if e != nil || info.Mode()&os.ModeSymlink != 0 {
			return "", invalid
		}
	}
	return name, nil
}

func (c *collection) visitInclude(config any, base, path string, depth int) error {
	cfg, ok := config.(Row)
	if !ok || cfg["__jsExpr"] != nil {
		return invalid
	}
	literal, ok := cfg["path"].(string)
	if !ok {
		return invalid
	}
	file, err := includeFile(c.root, base, literal)
	if err != nil {
		return invalid
	}
	if c.ancestors[file] {
		return errors.New("include cycle")
	}
	raw, e := readFile(file, true)
	if e != nil {
		return invalid
	}
	var rows []Row
	if raw == nil {
		if rows, ok = rowList(cfg["initial"]); !ok {
			return errors.New("include file not found or missing initial")
		}
	} else if filepath.Ext(file) == ".json" {
		if json.Unmarshal(raw, &rows) != nil || rows == nil {
			return invalid
		}
	} else if rows, e = profile.LayerRows(raw); e != nil {
		return invalid
	}
	if !validMembers(rows, depth) {
		return errors.New("include has an entry that is not a mapping or exceeds collection limits")
	}
	var patches []Row
	if value, exists := cfg["patches"]; exists {
		if patches, ok = rowList(value); !ok {
			return invalid
		}
		for _, p := range patches {
			if !validPatch(p) {
				return invalid
			}
		}
	}
	layers := [][]Row{{{"insert": rows}}, patches}
	children := profile.Observe(layers, nil, func(_ int, msg string) { c.report("warning", path, msg) })
	c.ancestors[file] = true
	defer delete(c.ancestors, file)
	c.walk(children, filepath.Dir(file), path+"/include", false, depth+1)
	return nil
}

func (c *collection) walk(rows []Row, base, pointer string, targetable bool, depth int) {
	if depth > 32 {
		c.report("error", pointer, "include depth exceeded")
		return
	}
	for i, row := range rows {
		if len(c.entries) >= maxEntries {
			c.report("error", pointer, "entry limit exceeded")
			return
		}
		path := pointer + "/" + strconv.Itoa(i)
		name, named := row["name"].(string)
		id, identified := row["id"].(string)
		entry := Row{"path": path, "status": "error", "configRef": "#/$defs/unknownConfig"}
		if named {
			entry["name"] = name
		}
		if identified {
			entry["id"] = id
		}
		c.entries = append(c.entries, entry)
		// The visible id belongs to the last occurrence even when that
		// occurrence has invalid metadata. Never fall back to a stale rule.
		if targetable && id != "" && (!named || !validGroup(row)) {
			delete(c.targets, id)
			c.ids = slices.DeleteFunc(c.ids, func(s string) bool { return s == id })
		}
		if !named {
			c.report("error", path, "each entry must be a mapping with a literal plugin name")
			continue
		}
		if _, exists := row["id"]; exists && !identified {
			c.report("error", path, "id must be a literal string")
			continue
		}
		if !validGroup(row) {
			c.report("error", path, "group must be a literal boolean or null")
			continue
		}
		if targetable && id != "" {
			if _, seen := c.targets[id]; !seen {
				c.ids = append(c.ids, id)
			}
			c.targets[id] = name
		}
		key, status, carrier := c.register(name, path)
		entry["status"] = status
		entry["configRef"] = "#/$defs/" + key
		if carrier == "" {
			continue
		}
		entry["tree"] = carrier
		config, exists := row["config"]
		disabled, _ := row["disabled"].(Row)
		if !exists && row["group"] != true && (row["disabled"] == true || disabled["__jsExpr"] != nil) {
			continue
		}
		if carrier == "group" {
			children, ok := rowList(config)
			if !ok {
				c.report("error", path, "expected a literal entry list")
				continue
			}
			c.walk(children, base, path+"/config", targetable && row["group"] == true, depth+1)
		} else if e := c.visitInclude(config, base, path, depth); e != nil {
			c.report("error", path, e.Error())
		}
	}
}

func validGroup(row Row) bool {
	_, boolean := row["group"].(bool)
	return row["group"] == nil || boolean
}

func buildSchema(name, home, cwd string, s Selection, tree Tree, skipped []string) (Row, []Diagnostic, bool, error) {
	c, vocab, err := newCollection(s.Dir, home, cwd)
	if err != nil {
		return nil, nil, false, err
	}
	for range skipped {
		c.report("error", "", "selected profile bundle could not be loaded")
	}
	for _, w := range tree.Warnings {
		c.report("warning", "", w.Message)
	}
	c.walk(tree.Entries, s.Dir, "", true, 0)
	return c.document(name, vocab), c.notes, c.complete, nil
}
