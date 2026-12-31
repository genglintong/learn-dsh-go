package instructions

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// These model-visible sentences and headings follow DSH's render.ts.
// See THIRD_PARTY.md for the pinned source and its license.
const (
	intro    = "The following workspace instructions may be relevant to your work. Use them as guidance when applicable. More specific instructions take precedence over broader ones. They do not override system, developer, or direct user instructions."
	reset    = "This complete workspace instruction baseline replaces all earlier workspace instruction baselines. "
	compact  = "Workspace instructions were omitted or truncated to fit the configured byte budget."
	guidance = " Use them as guidance when relevant; more specific instructions take precedence. They do not override system, developer, or direct user instructions."
)

type section struct {
	file
	body string
}

func (s section) render(delta bool) string {
	if !delta {
		return "Instructions from: " + s.path + "\n\n" + s.body
	}
	switch s.action {
	case "remove":
		return "Instructions removed: " + s.path + "\n\nThe previously loaded instructions from this file no longer apply."
	case "replace":
		return "Updated instructions from: " + s.path + "\n\nThis file changed after it was loaded. Use the following content instead of the previously loaded instructions from this file.\n\n" + s.body
	}
	applies := "These instructions apply to work under \x60" + s.directory + "\x60."
	if group(s.directory) == User {
		applies = "These user-global instructions apply to all work."
	}
	return "Additional instructions from: " + s.path + "\n\n" + applies + guidance + "\n\n" + s.body
}

func escape(s string) string {
	return strings.ReplaceAll(s, "</system-reminder>", "<\\/system-reminder>")
}

// Prefix keeps a complete UTF-8 prefix. The input is valid before budgeting.
func Prefix(s string, n int) string {
	if n >= len(s) {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:max(0, n)]
}

type rendering struct {
	heading, text string
	omitted       []string
	shortened     []string
	sections      []section
}

func (r rendering) marker(maxBytes int) string {
	parts := []string{}
	if len(r.omitted) > 0 {
		parts = append(parts, "omitted "+strings.Join(r.omitted, ", "))
	}
	if len(r.shortened) > 0 {
		parts = append(parts, "truncated "+strings.Join(r.shortened, ", "))
	}
	if len(parts) == 0 {
		return ""
	}
	return fmt.Sprintf("Workspace instruction budget %d bytes: %s", maxBytes, strings.Join(parts, "; "))
}

func (r rendering) frame(budget int, delta bool) string {
	var parts []string
	if marker := r.marker(budget); marker != "" {
		parts = append(parts, marker)
	}
	if r.heading != "" {
		parts = append(parts, r.heading)
	}
	for _, s := range r.sections {
		parts = append(parts, s.render(delta))
	}
	return "<system-reminder>\n" + escape(strings.Join(parts, "\n\n")) + "\n</system-reminder>"
}

func (r rendering) included() []file {
	var out []file
	for _, s := range r.sections {
		// The digest always names the entire source, not its visible prefix.
		if len(s.body) > 0 || s.text == "" {
			out = append(out, s.file)
		}
	}
	return out
}

func clipped(f file, n int, omitted []string, heading string) rendering {
	part := Prefix(f.text, n)
	return rendering{heading: heading, omitted: omitted,
		shortened: []string{fmt.Sprintf("%s from %d to %d bytes", f.path, len(f.text), len(part))},
		sections:  []section{{f, part}}}
}

func chain(files []file, budget int, heading string, delta bool) rendering {
	r := rendering{heading: heading}
	for _, f := range files {
		r.sections = append(r.sections, section{f, f.text})
	}
	// Prefer complete, more specific files; every trial pays for its own marker.
	for {
		r.text = r.frame(budget, delta)
		if len(r.text) <= budget {
			return r
		}
		if len(r.sections) <= 1 {
			break
		}
		r.omitted = append(r.omitted, r.sections[0].path)
		r.sections = r.sections[1:]
	}
	if len(files) == 0 {
		return rendering{}
	}
	f := files[len(files)-1]
	for _, title := range []string{heading, compact} {
		var best rendering
		for low, high := 0, len(f.text); low <= high; {
			n := low + (high-low)/2
			option := clipped(f, n, r.omitted, title)
			option.text = option.frame(budget, delta)
			if len(option.text) <= budget {
				best = option
				low = n + 1
			} else {
				high = n - 1
			}
		}
		if best.text != "" {
			return best
		}
	}
	notice := clipped(f, 0, r.omitted, "")
	marker := escape(notice.marker(budget))
	notice.text = escape(marker + "\n\n" + notice.sections[0].render(delta))
	if len(notice.text) > budget {
		notice.text = Prefix(marker, budget)
		notice.sections = nil
	}
	return notice
}

func render(files []file, budget int, delta, replacing bool) rendering {
	if budget <= 0 {
		return rendering{}
	}
	heading := intro
	if delta {
		heading = ""
	} else if replacing {
		if len(files) == 0 {
			heading = "No workspace instructions are currently active."
		}
		heading = reset + heading
	}
	whole := chain(files, budget, heading, delta)
	if len(whole.omitted)+len(whole.shortened) == 0 {
		return whole
	}
	var parts [2][]file
	for _, f := range files {
		i := 1
		if group(f.directory) == User {
			i = 0
		}
		parts[i] = append(parts[i], f)
	}
	if len(parts[0]) == 0 || len(parts[1]) == 0 {
		return whole
	}
	a, b := chain(parts[0], budget, heading, delta), chain(parts[1], budget, heading, delta)
	joined := rendering{heading: a.heading, shortened: slices.Concat(a.shortened, b.shortened)}
	if b.heading == heading || a.heading == "" {
		joined.heading = b.heading
	}
	// Recover the original interleaving (a change can precede a global update).
	sections := map[string]section{}
	for _, s := range slices.Concat(a.sections, b.sections) {
		sections[s.key()] = s
	}
	omitted := slices.Concat(a.omitted, b.omitted)
	for _, f := range files {
		if s, ok := sections[f.key()]; ok {
			joined.sections = append(joined.sections, s)
		}
		if slices.Contains(omitted, f.path) {
			joined.omitted = append(joined.omitted, f.path)
		}
	}
	if group(files[len(files)-1].directory) == User {
		slices.Reverse(joined.shortened)
	}
	joined.text = joined.frame(budget, delta)
	if len(joined.text) > 2*budget {
		return whole
	}
	return joined
}
