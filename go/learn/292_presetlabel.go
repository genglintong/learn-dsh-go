package learn

func PresetLabel(id, name string, translations map[string]string) string {
	if name != "" {
		return name
	}
	if title := translations[id]; title != "" {
		return title
	}
	return id
}
