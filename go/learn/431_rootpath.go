package learn

// Decide the route before asking for permission. A binding is registered
// for a program, but not offered as a direct call to the model.
func RootPath(name string, direct, bindings []string) string {
	for _, entry := range direct {
		if entry == name {
			return "direct"
		}
	}
	for _, entry := range bindings {
		if entry == name {
			return "binding"
		}
	}
	return "unknown"
}
