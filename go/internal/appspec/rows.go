package appspec

// ApplicationRow identifies data-only controls supported by the desktop SDK.
// An unknown row must still pass the ordinary launcher checks.
func ApplicationRow(id string) bool {
	switch id {
	case "time-context", "action-cards", "creation-recommendations", "plugin-recommendations",
		"present", "tool-cordis", "cordis-host-runner", "tool-ask-user", "tool-plugin-manager",
		"file-reference-local", "deliverable-file-references", "skill-office", "tool-document",
		"tool-schedule", "schedule":
		return true
	}
	return false
}

// A disable edit is independent of the row's configuration. Configuration
// replacement must never implicitly reactivate a disabled plugin.
type Disabled map[string]bool

func (d Disabled) AllowsSkill(name string, cards bool) bool {
	switch name {
	case "office":
		return !d["skill-office"]
	case "official-plugins":
		return cards && !d["action-cards"] && !d["plugin-recommendations"]
	case "personalized-pages":
		return cards && !d["action-cards"] && !d["creation-recommendations"]
	}
	return true
}

func (d Disabled) Sections(all map[string]string) map[string]string {
	active := make(map[string]string, len(all))
	for k, v := range all {
		switch k {
		case "context:file-reference":
			if d["file-reference-local"] {
				continue
			}
		case "tool:schedule":
			if d["tool-schedule"] || d["schedule"] {
				continue
			}
		case "ui:deliverable-file-references":
			if d["deliverable-file-references"] {
				continue
			}
		}
		active[k] = v
	}
	return active
}
