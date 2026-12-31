package learn

type SecretSlot struct {
	Path string
	Set  bool
}

func SecretSlots(visits []SecretSlot) []SecretSlot {
	indices := map[string]int{}
	var out []SecretSlot
	for _, v := range visits {
		if i, ok := indices[v.Path]; ok {
			out[i].Set = out[i].Set || v.Set
			continue
		}
		indices[v.Path] = len(out)
		out = append(out, v)
	}
	return out
}
