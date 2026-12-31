package learn

func BindingType(name, kind string, required bool) string {
	if kind == "integer" {
		kind = "number"
	}
	if kind != "number" && kind != "string" && kind != "boolean" {
		kind = "JsonValue"
	}
	if !required {
		name += "?"
	}
	return name + ": " + kind
}
