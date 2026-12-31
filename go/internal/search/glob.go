package search

import (
	"fmt"
	"path/filepath"
	"strings"

	"dsh-lesson/harness"
)

type Page struct {
	Paths         []string
	Shown, Groups int
}

func topLevel(path, root string) string {
	sep := string(filepath.Separator)
	if root == "." {
		path = strings.TrimPrefix(path, "."+sep)
	} else {
		root = strings.TrimRight(root, sep)
		if path == root {
			return ""
		}
		path = strings.TrimPrefix(path, root+sep)
	}
	key, _, _ := strings.Cut(strings.TrimLeft(path, sep), sep)
	return key
}

// Allocate one slot per active top-level group per pass. Then present
// those slots together by first occurrence, not in round-robin order.
func Sample(paths []string, limit int, root string) Page {
	type bucket struct {
		all  []string
		kept int
	}
	byName := map[string]*bucket{}
	var groups []*bucket
	for _, path := range paths {
		key := topLevel(path, root)
		b := byName[key]
		if b == nil {
			b = &bucket{}
			byName[key] = b
			groups = append(groups, b)
		}
		b.all = append(b.all, path)
	}
	active := append([]*bucket(nil), groups...)
	for limit > 0 && len(active) > 0 {
		next := active[:0]
		for _, b := range active {
			if limit == 0 {
				break
			}
			limit--
			b.kept++
			if b.kept < len(b.all) {
				next = append(next, b)
			}
		}
		active = next
	}
	result := Page{Groups: len(groups), Paths: []string{}}
	for _, b := range groups {
		if b.kept == 0 {
			continue
		}
		result.Shown++
		result.Paths = append(result.Paths, b.all[:b.kept]...)
	}
	return result
}

func (c Config) glob(raw, cwd, path string) harness.ToolOutput {
	all := []string{}
	for line := range strings.SplitSeq(raw, "\n") {
		if line != "" {
			all = append(all, Display(line, cwd))
		}
	}
	if path == "" {
		path = "."
	}
	cut := len(all) > c.Paths
	page := all[:min(c.Paths, len(all))]
	basis := "."
	if cut && c.Sample {
		s := Sample(all, c.Paths, Display(path, cwd))
		page = s.Paths
		if s.Groups != len(all) {
			basis = fmt.Sprintf(", sampled across %d of the %d top-level entries this pattern matched instead of taken in modification-time order.", s.Shown, s.Groups)
			if s.Shown < s.Groups {
				basis += " Narrow path to inspect a specific subtree."
			}
		}
	}
	body := strings.Join(page, "\n")
	if len(all) == 0 {
		body = "No files found"
	}
	out := harness.ToolOutput{Text: body, Meta: metadata("paths", "paths", page, cut, len(all), c.MetaBytes)}
	if cut {
		prefix := fmt.Sprintf("%s\n\n(Showing %d of %d paths%s ", body, len(page), len(all), basis)
		out.Text = prefix + "The complete result could not be saved; narrow pattern or path to see more.)"
		if c.SaveResults {
			out.Page = &harness.ToolPage{
				Name: "glob-results.txt",
				Full: func() string { return strings.Join(all, "\n") },
				WithLocator: func(path, hint string) string {
					return prefix + "Full sorted result stored at: " + path + ". " + hint + ")"
				},
			}
		}
	}
	return out
}
