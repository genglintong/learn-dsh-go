package launcher

import (
	"encoding/json"
	"fmt"
	"strings"

	"dsh-lesson/internal/profile"
)

type Origin struct {
	Source  string
	Changed []string
}
type Warning struct{ Label, Message string }
type Tree struct {
	Entries  []Row
	Origins  []Origin
	Warnings []Warning
}

// A top-level entry keeps its position. Its group children may be replaced,
// so remember detached values at layer boundaries rather than pointers.
func track(origins []Origin, before []string, items []Row, label string) ([]Origin, []string) {
	next := make([]string, len(items))
	for i, row := range items {
		raw, _ := json.Marshal(row)
		next[i] = string(raw)
		if i >= len(before) {
			origins = append(origins, Origin{Source: label})
		} else if before[i] != next[i] {
			origins[i].Changed = append(origins[i].Changed, label)
		}
	}
	return origins, next
}

func Compose(layers []Layer) (tree Tree) {
	patches := make([][]Row, len(layers))
	for i, l := range layers {
		patches[i] = l.Patches
	}
	var previous []string
	tree.Entries = profile.Observe(patches, func(i int, items []Row) {
		tree.Origins, previous = track(tree.Origins, previous, items, layers[i].Label)
	}, func(i int, message string) {
		tree.Warnings = append(tree.Warnings, Warning{layers[i].Label, message})
	})
	return
}

func (o Origin) Label() string {
	if len(o.Changed) == 0 {
		return o.Source
	}
	return o.Source + ", patched by " + strings.Join(o.Changed, ", ")
}

// Never substitute an environment value into an expression. Literal fields
// that usually hold credentials are also masked in the printable copy.
func printable(value any) any {
	switch v := value.(type) {
	case Row:
		m := Row{}
		for k, x := range v {
			normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(k))
			switch normalized {
			case "apikey", "token", "accesstoken", "refreshtoken", "authorization", "cookie", "password", "secret", "clientsecret", "privatekey":
				if x != nil {
					m[k] = "[redacted]"
					continue
				}
			}
			m[k] = printable(x)
		}
		return m
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = printable(x)
		}
		return out
	}
	return value
}

func renderGroups(tree Tree) (string, error) {
	if len(tree.Entries) != len(tree.Origins) {
		return "", invalid
	}
	var output strings.Builder
	for i := 0; i < len(tree.Entries); {
		label := tree.Origins[i].Label()
		var run []Row
		for i < len(tree.Entries) && tree.Origins[i].Label() == label {
			run = append(run, printable(tree.Entries[i]).(Row))
			i++
		}
		data, e := profile.MarshalRows(run)
		if e != nil {
			return "", invalid
		}
		fmt.Fprintf(&output, "# == %s\n%s", label, data)
	}
	if output.Len() == 0 {
		return "\n", nil
	}
	return output.String(), nil
}
