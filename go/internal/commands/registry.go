// Package commands separates SDK query recognition from raw host dispatch.
package commands

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

type Input struct {
	Hint        string `json:"hint"`
	Attachments bool   `json:"attachments,omitempty"`
}
type Descriptor struct {
	DefinitionID string `json:"definitionId,omitempty"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Input        *Input `json:"input,omitempty"`
}
type Definition struct {
	Descriptor
	Action    string
	HideInput bool
}
type Command struct {
	Definition
	Args string
}

// RunData excludes hidden arguments instead of recording an empty string.
func (cmd Command) RunData(id string) map[string]any {
	data := map[string]any{"commandId": id, "name": cmd.Name, "source": map[string]string{"kind": "user"}}
	if !cmd.HideInput {
		data["args"] = cmd.Args
	}
	return data
}

func (d Definition) clone() Definition {
	if d.Input != nil {
		v := *d.Input
		d.Input = &v
	}
	return d
}

type Registry struct {
	mu     sync.RWMutex
	layers map[string]map[string]*Definition
}

var validName = regexp.MustCompile("^[a-z][a-z0-9_-]*$")

func (r *Registry) Register(scope string, d Definition) (func(), error) {
	if !validName.MatchString(d.Name) || strings.TrimFunc(d.Description, Space) == "" || d.Action == "" || d.Input != nil && strings.TrimFunc(d.Input.Hint, Space) == "" {
		return nil, errors.New("invalid command definition")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.layers == nil {
		r.layers = make(map[string]map[string]*Definition)
	}
	layer := r.layers[scope]
	if layer == nil {
		layer = make(map[string]*Definition)
		r.layers[scope] = layer
	}
	if layer[d.Name] != nil {
		return nil, errors.New("duplicate command")
	}
	owned := d.clone()
	layer[d.Name] = &owned
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if layer[d.Name] == &owned {
			delete(layer, d.Name)
			if len(layer) == 0 {
				delete(r.layers, scope)
			}
		}
	}, nil
}

func (r *Registry) view(scope string) map[string]Definition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := map[string]Definition{}
	for _, key := range []string{"", scope} {
		for name, d := range r.layers[key] {
			out[name] = d.clone()
		}
	}
	return out
}

func (r *Registry) List(scope string) []Descriptor {
	view := r.view(scope)
	out := make([]Descriptor, 0, len(view))
	for _, d := range view {
		out = append(out, d.Descriptor)
	}
	slices.SortFunc(out, func(a, b Descriptor) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func (r *Registry) Raw(scope, line string) (Command, bool) {
	name, args, ok := Parse(line)
	if !ok {
		return Command{}, false
	}
	d, found := r.view(scope)[name]
	return Command{d, args}, found
}

// Parse preserves the separator and trailing whitespace. Only four ASCII
// whitespace characters may terminate the registered name on this path.
func Parse(line string) (string, string, bool) {
	if !strings.HasPrefix(line, "/") {
		return "", "", false
	}
	token := line[1:]
	end := strings.IndexAny(token, " \t\r\n")
	if end < 0 {
		end = len(token)
	}
	name := token[:end]
	if !validName.MatchString(name) {
		return "", "", false
	}
	return name, token[end:], true
}

// Space follows JavaScript trim and \s, including BOM but excluding NEL.
func Space(r rune) bool { return r != 0x85 && unicode.IsSpace(r) || r == 0xfeff }

func (r *Registry) Query(scope, text string) (Command, bool) {
	line := strings.TrimFunc(text, Space)
	if !strings.HasPrefix(line, "/") {
		return Command{}, false
	}
	end := strings.IndexFunc(line, Space)
	if end < 0 {
		end = len(line)
	}
	d, ok := resolve(r.view(scope), line[1:end])
	if !ok {
		return Command{}, false
	}
	args := line[end:]
	if args != "" && !strings.ContainsRune(" \t\r\n", rune(args[0])) {
		_, size := utf8.DecodeRuneInString(args)
		args = " " + args[size:]
	}
	switch builtinName(d.DefinitionID) {
	case "compact":
		if args != "" {
			return Command{}, false
		}
	case "permission":
		if args == "" {
			return Command{}, false
		}
	case "plan", "goal":
	default:
		return Command{}, false
	}
	return Command{d, args}, true
}

func resolve(view map[string]Definition, token string) (Definition, bool) {
	if d, ok := view[token]; ok {
		return d, true
	}
	var selected Definition
	for _, d := range view {
		name := builtinName(d.DefinitionID)
		if name != "" && (token == name || token == aliases[name]) && (selected.Name == "" || d.Name < selected.Name) {
			selected = d
		}
	}
	return selected, selected.Name != ""
}
