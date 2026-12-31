package learn

type FreshMention struct {
	New             bool
	Source, Package string
}

func FreshReferences(items []FreshMention) []string {
	var out []string
	seen := map[string]bool{}
	for _, v := range items {
		if !v.New || v.Source != "user" || seen[v.Package] {
			continue
		}
		seen[v.Package] = true
		out = append(out, v.Package)
	}
	return out
}
