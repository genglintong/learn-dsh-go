package learn

import "strings"

type WebNode struct {
	Name, Text string
	Hidden     bool
	Children   []WebNode
}

func VisibleWebText(root WebNode) string {
	if root.Hidden || root.Name == "script" || root.Name == "style" {
		return ""
	}
	var b strings.Builder
	b.WriteString(root.Text)
	for _, child := range root.Children {
		b.WriteString(VisibleWebText(child))
	}
	return b.String()
}
