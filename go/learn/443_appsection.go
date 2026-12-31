package learn

func SelectGuides(off map[string]bool) []string {
	var out []string
	if !off["file-reference-local"] {
		out = append(out, "引用")
	}
	if !off["tool-schedule"] && !off["schedule"] {
		out = append(out, "计划")
	}
	if !off["deliverable-file-references"] {
		out = append(out, "交付")
	}
	return out
}
