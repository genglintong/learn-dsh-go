package web

import (
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

const omittedHTML = "[HTML content omitted: unable to convert safely.]"

var (
	space     = regexp.MustCompile("[ \t\r\n\f]+")
	blanks    = regexp.MustCompile(`\n{3,}`)
	pipes     = regexp.MustCompile(`\|+`)
	important = regexp.MustCompile(`\s*!important\s*$`)
)

func attr(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val, true
		}
	}
	return "", false
}
func style(n *html.Node, key string) string {
	raw, _ := attr(n, "style")
	for _, declaration := range strings.Split(strings.ToLower(raw), ";") {
		k, v, ok := strings.Cut(declaration, ":")
		if ok && strings.TrimSpace(k) == key {
			return important.ReplaceAllString(strings.TrimSpace(v), "")
		}
	}
	return ""
}
func hidden(n *html.Node) bool {
	switch n.Data {
	case "script", "style", "noscript", "template", "iframe", "object", "embed":
		return true
	case "input":
		kind, _ := attr(n, "type")
		if strings.EqualFold(kind, "hidden") {
			return true
		}
	}
	if _, ok := attr(n, "hidden"); ok {
		return true
	}
	if v, _ := attr(n, "aria-hidden"); strings.EqualFold(v, "true") {
		return true
	}
	visibility := style(n, "visibility")
	return style(n, "display") == "none" || visibility == "hidden" || visibility == "collapse"
}

func markdown(raw string) string {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return omittedHTML
	}
	text, ok := renderNode(doc, 0, false)
	if !ok {
		return omittedHTML
	}
	return strings.TrimSpace(blanks.ReplaceAllString(text, "\n\n"))
}

func children(n *html.Node, depth int, pre bool) (string, bool) {
	var b strings.Builder
	pendingSpace := false
	for child := n.FirstChild; child != nil; child = child.NextSibling {
		text, ok := renderNode(child, depth+1, pre)
		if !ok {
			return "", false
		}
		if !pre {
			if pendingSpace && !strings.HasPrefix(text, "\n") && !strings.HasPrefix(text, " ") {
				b.WriteByte(' ')
			}
			if strings.HasSuffix(b.String(), "\n") {
				text = strings.TrimLeft(text, " ")
			}
			pendingSpace = strings.HasSuffix(text, " ")
			if pendingSpace {
				text = strings.TrimSuffix(text, " ")
			}
		}
		b.WriteString(text)
	}
	if pendingSpace {
		b.WriteByte(' ')
	}
	return b.String(), true
}

var literal = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "*", "\\*", "_", "\\_", "`", "\\`")

func block(s string) string {
	if s == "" {
		return ""
	}
	return "\n\n" + s + "\n\n"
}

func renderNode(n *html.Node, depth int, pre bool) (string, bool) {
	if depth > 515 {
		return "", false
	}
	if n.Type == html.TextNode {
		if pre {
			return n.Data, true
		}
		text := space.ReplaceAllString(n.Data, " ")
		if n.Parent != nil && n.Parent.Data == "code" {
			return text, true
		}
		return literal.Replace(text), true
	}
	if n.Type == html.DocumentNode {
		return children(n, depth, false)
	}
	if n.Type != html.ElementNode || hidden(n) {
		return "", true
	}
	if n.Data == "table" {
		return table(n, depth)
	}
	if n.Data == "ul" || n.Data == "ol" {
		return list(n, depth)
	}
	inner, ok := children(n, depth, pre || n.Data == "pre")
	if !ok || pre {
		return inner, ok
	}
	text := strings.TrimSpace(inner)
	switch n.Data {
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return block(strings.Repeat("#", int(n.Data[1]-'0')) + " " + text), true
	case "p", "div", "section", "aside", "article", "nav", "header", "footer", "main", "figure", "figcaption", "address", "details", "summary", "form", "dl", "dt", "dd":
		return block(text), true
	case "strong", "b":
		return "**" + text + "**", true
	case "i", "em":
		return "_" + text + "_", true
	case "s", "del", "strike":
		return "~~" + text + "~~", true
	case "br":
		return "  \n", true
	case "hr":
		return block("* * *"), true
	case "blockquote":
		return block("> " + strings.ReplaceAll(text, "\n", "\n> ")), true
	case "a", "img":
		prefix, key := "", "href"
		if n.Data == "img" {
			prefix = "!"
			key = "src"
			text, _ = attr(n, "alt")
		}
		if target, ok := attr(n, key); ok {
			if title, _ := attr(n, "title"); title != "" {
				target += " \"" + title + "\""
			}
			return prefix + "[" + text + "](" + target + ")", true
		}
	case "code":
		ticks := "`"
		for strings.Contains(inner, ticks) {
			ticks += "`"
		}
		if strings.HasPrefix(inner, "`") || strings.HasSuffix(inner, "`") {
			inner = " " + inner + " "
		}
		return ticks + inner + ticks, true
	case "pre":
		fence := "```"
		for strings.Contains(inner, fence) {
			fence += "`"
		}
		lang := ""
		if code := n.FirstChild; code != nil && code.Data == "code" {
			v, _ := attr(code, "class")
			for _, c := range strings.Fields(v) {
				if strings.HasPrefix(c, "language-") {
					lang = strings.TrimPrefix(c, "language-")
					break
				}
			}
		}
		return block(fence + lang + "\n" + strings.TrimSuffix(inner, "\n") + "\n" + fence), true
	}
	return inner, true
}

func list(n *html.Node, depth int) (string, bool) {
	var lines []string
	start, _ := attr(n, "start")
	index, err := strconv.Atoi(start)
	if err != nil {
		index = 1
	}
	for li := n.FirstChild; li != nil; li = li.NextSibling {
		if li.Type != html.ElementNode || li.Data != "li" || hidden(li) {
			continue
		}
		text, ok := children(li, depth+1, false)
		if !ok {
			return "", false
		}
		prefix := "-   "
		if n.Data == "ol" {
			prefix = strconv.Itoa(index) + ".  "
			index++
		}
		lines = append(lines, prefix+strings.ReplaceAll(strings.TrimSpace(text), "\n", "\n    "))
	}
	return block(strings.Join(lines, "\n")), true
}

func table(n *html.Node, depth int) (string, bool) {
	var rows []*html.Node
	for section := n.FirstChild; section != nil; section = section.NextSibling {
		if section.Type != html.ElementNode || hidden(section) {
			continue
		}
		if section.Data == "tr" {
			rows = append(rows, section)
			continue
		}
		for row := section.FirstChild; row != nil; row = row.NextSibling {
			if row.Data == "tr" && row.Type == html.ElementNode && !hidden(row) {
				rows = append(rows, row)
			}
		}
	}
	var lines []string
	for i, row := range rows {
		var cells, rule []string
		header := i == 0 || row.Parent.Data == "thead"
		for cell := row.FirstChild; cell != nil; cell = cell.NextSibling {
			if cell.Type != html.ElementNode || (cell.Data != "td" && cell.Data != "th") || hidden(cell) {
				continue
			}
			text, ok := children(cell, depth+3, false)
			if !ok {
				return "", false
			}
			text = pipes.ReplaceAllString(strings.ReplaceAll(strings.TrimSpace(text), "\n", "<br>"), "\\|")
			cells = append(cells, text+strings.Repeat(" ", max(0, 3-units(text))))
			header = header && cell.Data == "th"
			align, _ := attr(cell, "align")
			if align == "" {
				align = style(cell, "text-align")
			}
			bar := "---"
			switch strings.ToLower(align) {
			case "left":
				bar = ":---"
			case "right":
				bar = "---:"
			case "center":
				bar = ":---:"
			}
			rule = append(rule, bar)
		}
		if len(cells) == 0 {
			continue
		}
		if !header && i == 0 {
			lines = append(lines, "|"+strings.Repeat("     |", len(cells)), "| "+strings.Join(rule, " | ")+" |")
		}
		lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
		if header {
			lines = append(lines, "| "+strings.Join(rule, " | ")+" |")
		}
	}
	return block(strings.Join(lines, "\n")), true
}
