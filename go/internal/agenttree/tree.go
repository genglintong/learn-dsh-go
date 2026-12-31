// Package agenttree implements pure naming, depth and traversal rules.
// Live sessions and the single admission lock belong to the SDK root.
package agenttree

import "strings"

const Lead = "lead"

func ChildPath(parent, name string) string {
	if parent == "" || parent == Lead {
		return name
	}
	return parent + "/" + name
}
func ParentPath(path string) string {
	if i := strings.LastIndexByte(path, '/'); i > 0 {
		return path[:i]
	}
	return Lead
}
func Descendant(caller, target string) bool {
	if caller == Lead {
		return target != "" && target != Lead
	}
	return strings.HasPrefix(target, caller+"/")
}

// A nil depth follows the host. A provider-managed tool has no host limit.
type Policy struct {
	Shared *int
	Spawn  *int
	Fork   *int
}

func (p Policy) Max(provider string) int {
	override := p.Spawn
	if provider == "fork" {
		override = p.Fork
	}
	if override != nil {
		return *override
	}
	if p.Shared != nil {
		return *p.Shared
	}
	return 1
}
func (p Policy) Exceeded(provider string, current int) bool {
	n := p.Max(provider)
	return n >= 0 && current >= n
}

type Link struct{ ID, Parent string }

// Order emits registration order within each sibling set. Unreachable
// entries and repeated IDs never become extra addressable sessions.
func Order(root string, links []Link) []int {
	children := map[string][]int{}
	for i, e := range links {
		children[e.Parent] = append(children[e.Parent], i)
	}
	var stack, out []int
	push := func(parent string) {
		list := children[parent]
		for i := len(list) - 1; i >= 0; i-- {
			stack = append(stack, list[i])
		}
	}
	seen := map[string]bool{root: true}
	push(root)
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		id := links[i].ID
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, i)
		push(id)
	}
	return out
}
