package learn

type ExportNode struct {
	ID, Origin string
	Children   []ExportNode
}

func ExportChildren(root ExportNode, include bool) []string {
	out := []string{root.ID}
	if !include {
		return out
	}
	seen := map[string]bool{root.ID: true}
	var visit func([]ExportNode)
	visit = func(group []ExportNode) {
		for _, n := range group {
			if n.Origin != "subagent" || seen[n.ID] {
				continue
			}
			seen[n.ID] = true
			out = append(out, n.ID)
			visit(n.Children)
		}
	}
	visit(root.Children)
	return out
}
