package skills

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf16"
)

const (
	CatalogKind    = "skill-catalog"
	InvocationKind = "skill-invocation"
)

type Entry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}
type Catalog struct {
	Kind       string  `json:"kind"`
	Form       string  `json:"form"`
	Update     bool    `json:"update,omitempty"`
	Incomplete bool    `json:"incomplete,omitempty"`
	Entries    []Entry `json:"entries"`
}

func (c Catalog) Fields() map[string]any {
	b, _ := json.Marshal(c)
	var fields map[string]any
	_ = json.Unmarshal(b, &fields)
	return fields
}

func ParseCatalog(fields map[string]any) (Catalog, bool) {
	raw, err := json.Marshal(fields)
	var c Catalog
	if err != nil || json.Unmarshal(raw, &c) != nil || c.Kind != CatalogKind || c.Form != "catalog" || c.Entries == nil {
		return c, false
	}
	for _, item := range c.Entries {
		if !skillName.MatchString(item.Name) {
			return c, false
		}
	}
	return c, true
}

func ValidInvocation(fields map[string]any) bool {
	name, _ := fields["name"].(string)
	return fields["kind"] == InvocationKind && fields["form"] == "instructions" && skillName.MatchString(name)
}

func summary(text string, limit int) string {
	normalized := strings.Join(strings.Fields(text), " ")
	// DSH measures catalog descriptions in UTF-16 code units.
	units := utf16.Encode([]rune(normalized))
	if len(units) <= limit {
		return normalized
	}
	return string(utf16.Decode(units[:max(0, limit-3)])) + "..."
}

func (r *Registry) Catalog(s Snapshot, visible *Catalog, published bool) *Catalog {
	names := make([]string, 0, len(s.selected))
	for key, d := range s.selected {
		if d.Model && !r.Config.Exclude[key] {
			names = append(names, key)
		}
	}
	slices.Sort(names)
	c := Catalog{Kind: CatalogKind, Form: "catalog", Incomplete: !s.Complete, Update: published, Entries: []Entry{}}
	for _, name := range names {
		d := s.selected[name]
		c.Entries = append(c.Entries, Entry{name, summary(d.Description, r.Config.DescriptionLimit)})
	}
	if visible != nil && visible.Incomplete == c.Incomplete && slices.Equal(visible.Entries, c.Entries) {
		return nil
	}
	if !published && len(c.Entries) == 0 && s.Complete {
		return nil
	}
	return &c
}

var escapes = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// Exact, user-visible protocol strings match the MIT upstream (THIRD_PARTY.md).
func (d Load) Text() string {
	base := "Base directory for this skill: " + escapes.Replace(d.Directory)
	how := "Resolve relative paths mentioned by this skill against the base directory before using them. Load referenced resources only as needed."
	if d.Provider != "" {
		base = "Resources for this skill are managed by provider \"" + escapes.Replace(d.Provider) + "\"."
		how = "Load referenced resources only as needed."
	}
	return strings.Join([]string{
		"<skill_content name=\"" + d.Name + "\">",
		"<skill_resources>",
		base, how,
		"</skill_resources>", "", "<skill_instructions>", d.Body, "</skill_instructions>", "</skill_content>",
	}, "\n")
}
func (c Catalog) Text() string {
	intro := "A skill is a reusable set of task-specific instructions. The following skills are available in this session:"
	task := "If the user names a skill, or the task clearly matches a skill's description, call the `skill` tool with the exact skill name before taking task actions. Load all applicable skills, then follow their full instructions. This catalog contains summaries only; do not infer or follow a skill's instructions until it has been loaded."
	user := "A user may also invoke a skill directly; its <skill_content> block then appears in this conversation. Follow it, and do not call the `skill` tool again for that skill."
	if c.Update {
		intro = "The available skill catalog changed. This complete catalog replaces every earlier available-skills list in this session:"
		if c.Incomplete {
			intro = "Skill discovery is incomplete. This catalog of currently available skills replaces every earlier available-skills list in this session:"
		}
		task = "Use only names in this replacement catalog. If the user names a listed skill, or the task clearly matches its description, call the `skill` tool with the exact name before acting."
		if len(c.Entries) == 0 {
			task = "No skills are currently available through the `skill` tool. Do not use names from earlier skill catalogs."
			if c.Incomplete {
				task = "No skills could be confirmed in this discovery attempt. Do not use names from earlier skill catalogs."
			}
			user = "A user may still invoke a skill directly; its <skill_content> block then appears in this conversation. Follow it, and do not call the `skill` tool for it."
		}
	} else if len(c.Entries) == 0 {
		intro = "No skills could be confirmed in this discovery attempt."
		task = "Wait for an updated catalog before calling the `skill` tool. Do not infer skill instructions from an empty catalog."
	}
	parts := []string{"<system-reminder>", intro, "", "<available_skills>"}
	for _, e := range c.Entries {
		parts = append(parts, "- `"+e.Name+"`: "+escapes.Replace(e.Description))
	}
	parts = append(parts, "</available_skills>", "")
	if c.Incomplete {
		parts = append(parts, "Some skills could not be checked. Only confirmed skills are listed; a lower-priority definition of the same name may be selected when a preferred source is unavailable. Discovery will be retried on the next request.", "")
	}
	return strings.Join(append(parts, task, user, "</system-reminder>"), "\n")
}
