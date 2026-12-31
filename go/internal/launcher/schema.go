package launcher

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"dsh-lesson/profiles"
)

type Diagnostic struct {
	Level   string `json:"level"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

type declaration struct {
	Schema   any
	Required bool
	Notes    []Diagnostic
}

// The release declares these two defaults relative to the process. Resolve
// only the two typed markers in the trusted catalog, never user expressions.
func projectDefault(value any, home, cwd string) any {
	switch x := value.(type) {
	case Row:
		if len(x) == 1 {
			switch x["$dshDefault"] {
			case "cwd":
				return cwd
			case "office":
				return filepath.Join(home, "office-kit", "outputs")
			}
		}
		for k, v := range x {
			x[k] = projectDefault(v, home, cwd)
		}
	case []any:
		for i, v := range x {
			x[i] = projectDefault(v, home, cwd)
		}
	}
	return value
}
func ref(key string) Row                   { return Row{"$ref": "#/$defs/" + key} }
func required(field string) Row            { return Row{"required": []string{field}} }
func properties(name string, rule Row) Row { return Row{"properties": Row{name: rule}} }

// Disabled non-group carriers need not declare children. A group: true
// entry always requires an entry list, even if its plugin is disabled.
func entryRule(name, key string, needsConfig bool) Row {
	condition := properties("name", Row{"const": name})
	condition["required"] = []string{"name"}
	validated := properties("config", Row{"anyOf": []Row{ref(key)}})
	var then Row = validated
	if needsConfig {
		dormant := Row{"required": []string{"disabled"}, "properties": Row{
			"disabled": Row{"anyOf": []Row{{"const": true}, ref("loaderExpression")}},
			"group":    Row{"not": Row{"const": true}},
		}}
		then = Row{"if": dormant, "else": Row{"properties": validated["properties"], "required": []string{"config"}}}
		if key != "entryList" && key != "includeConfig" {
			then["then"] = validated
		}
	}
	return Row{"if": condition, "then": then}
}

// The name in an update is an assertion, not a rename. If it disagrees
// or this is an insertion, the existing row's Config is irrelevant.
func patchRule(id, name, key string) Row {
	match := properties("id", Row{"const": id})
	match["required"] = []string{"id"}
	match["allOf"] = []Row{
		{"not": required("insert")},
		{"anyOf": []Row{{"not": required("name")}, properties("name", Row{"enum": []string{"", name}})}},
	}
	return Row{"if": match, "then": properties("config", ref(key))}
}

type collection struct {
	root, home, cwd string
	catalog         map[string]declaration
	defs            Row
	references      map[string]string
	names, ids      []string
	targets         map[string]string
	entries         []Row
	notes           []Diagnostic
	ancestors       map[string]bool
	projected       int
	complete        bool
}

func newCollection(root, home, cwd string) (*collection, Row, error) {
	data, err := profiles.Catalog.ReadFile("catalog/declarations.json")
	if err != nil {
		return nil, nil, err
	}
	c := &collection{root: root, home: home, cwd: cwd, entries: []Row{}, notes: []Diagnostic{}, complete: true,
		references: map[string]string{"cordis:group": "entryList", "cordis:include": "includeConfig"},
		names:      []string{"cordis:group", "cordis:include"}, targets: map[string]string{}, ancestors: map[string]bool{}}
	if json.Unmarshal(data, &c.catalog) != nil {
		return nil, nil, invalid
	}
	data, err = profiles.Catalog.ReadFile("catalog/structure.json")
	var vocab Row
	if err != nil || json.Unmarshal(data, &vocab) != nil {
		return nil, nil, invalid
	}
	c.defs = vocab["definitions"].(Row)
	return c, vocab, nil
}
func (c *collection) report(level, path, message string) {
	c.notes = append(c.notes, Diagnostic{level, path, message})
	if level == "error" {
		c.complete = false
	}
}

func (c *collection) register(name, path string) (key, status, carrier string) {
	key, exists := c.references[name]
	if !exists {
		key = "unknownConfig"
		if d := c.catalog[name]; d.Schema != nil {
			key = fmt.Sprintf("config%d", c.projected)
			c.projected++
			c.defs[key] = projectDefault(d.Schema, c.home, c.cwd)
		}
		c.references[name] = key
		c.names = append(c.names, name)
	}
	if name == "cordis:group" || name == "@deepseek-ai/cordis-plugin-group" {
		c.references[name] = "entryList"
		return "entryList", "absent", "group"
	}
	if name == "cordis:include" || name == "@deepseek-ai/cordis-plugin-include" {
		c.references[name] = "includeConfig"
		return "includeConfig", "absent", "include"
	}
	decl, ok := c.catalog[name]
	if !ok {
		message := "no trusted Config declaration for this plugin"
		if strings.HasPrefix(name, "cordis:") {
			message = "unknown Cordis builtin"
		}
		c.report("error", path, message)
		return key, "error", ""
	}
	status = "absent"
	if decl.Schema != nil {
		status = "schema"
	}
	for _, note := range decl.Notes {
		c.report(note.Level, path, note.Message)
		if note.Level == "warning" {
			status = "partial"
			c.complete = false
		}
	}
	return key, status, ""
}

func (c *collection) document(name string, vocab Row) Row {
	group := properties("group", Row{"const": true})
	group["required"] = []string{"group"}
	child := properties("config", ref("entryList"))
	child["required"] = []string{"config"}
	entryRules := []Row{ref("entryMetadata"), {"if": group, "then": child}}
	for _, n := range c.names {
		key := c.references[n]
		entryRules = append(entryRules, entryRule(n, key, key == "entryList" || key == "includeConfig" || c.catalog[n].Required))
	}
	c.defs["entry"] = Row{"type": "object", "required": []string{"name"}, "allOf": entryRules, "description": vocab["entryDescription"]}
	updates := []Row{ref("entryMetadata")}
	for _, id := range c.ids {
		target := c.targets[id]
		updates = append(updates, patchRule(id, target, c.references[target]))
	}
	patch := Row{}
	for k, v := range c.defs["includePatch"].(Row) {
		patch[k] = v
	}
	patch["allOf"] = updates
	c.defs["patch"] = patch
	return Row{"$schema": vocab["$schema"], "title": "Cordis configuration for profile " + name, "description": vocab["description"], "$comment": vocab["$comment"],
		"type": "array", "items": ref("entry"), "$defs": c.defs, "x-cordis": Row{"profile": name, "complete": c.complete, "entries": c.entries, "diagnostics": c.notes, "patchSchema": "#/$defs/patchList"}}
}
