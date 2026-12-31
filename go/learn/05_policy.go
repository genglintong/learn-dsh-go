package learn

import "slices"

type Policy struct{ allowed []string }

func Permit(names ...string) Policy { return Policy{allowed: slices.Clone(names)} }

func (p Policy) Visible() []string { return slices.Clone(p.allowed) }

func (p Policy) Guard(next Execute) Execute {
	return func(c Call) string {
		if !slices.Contains(p.allowed, c.Name) {
			return "tool_denied"
		}
		return next(c)
	}
}
