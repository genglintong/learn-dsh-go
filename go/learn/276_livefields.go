package learn

type FormField struct {
	Name     string
	Live     bool
	Children []FormField
}

func EditableFields(fields []FormField) []string {
	var names []string
	for _, field := range fields {
		if field.Live {
			names = append(names, field.Name)
			continue
		}
		for _, child := range EditableFields(field.Children) {
			names = append(names, field.Name+"."+child)
		}
	}
	return names
}
