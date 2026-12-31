package learn

type FormDefault struct {
	Hidden, Required, Live bool
	Default                *string
	Children               []FormDefault
}

func PublicDefaults(input FormDefault) FormDefault {
	out := input
	out.Live = false
	if out.Hidden {
		out.Default = nil
		out.Required = false
	}
	out.Children = make([]FormDefault, len(input.Children))
	for i, v := range input.Children {
		out.Children[i] = PublicDefaults(v)
	}
	return out
}
