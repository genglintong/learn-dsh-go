package learn

import (
	"regexp"
	"strings"
)

type SkillInput struct {
	Source string
	Blocks []string
}

var slashSkill = regexp.MustCompile("^/([a-z0-9]+(-[a-z0-9]+)*)$")

func GestureNames(batch []SkillInput) []string {
	seen := map[string]bool{}
	var order []string
	for _, m := range batch {
		if m.Source != "user" {
			continue
		}
		for _, block := range m.Blocks {
			for _, word := range strings.Fields(block) {
				match := slashSkill.FindStringSubmatch(word)
				if match == nil || seen[match[1]] {
					continue
				}
				seen[match[1]] = true
				order = append(order, match[1])
			}
		}
	}
	return order
}
