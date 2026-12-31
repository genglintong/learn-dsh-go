package learn

type PluginWord struct{ Source, Name, Label string }

func FirstMentions(words []PluginWord) []PluginWord {
	seen := map[string]bool{}
	var out []PluginWord
	for _, w := range words {
		if w.Source != "user" || seen[w.Name] {
			continue
		}
		seen[w.Name] = true
		out = append(out, w)
	}
	return out
}
