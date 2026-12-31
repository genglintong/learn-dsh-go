package instructions

// Section is an already discovered and deduplicated body in display order.
// Preview shares the real renderer without any access to a reader's filesystem.
type Section struct {
	Directory, Path, Text string
}

type Measurement struct {
	Size     int
	Retained map[string]int
}

func Preview(files []Section, maxBytes int) Measurement {
	var docs []file
	for _, doc := range files {
		docs = append(docs, file{location: location{directory: doc.Directory, path: doc.Path}, text: doc.Text, action: "set"})
	}
	if len(docs) == 0 {
		return Measurement{}
	}
	result := render(docs, maxBytes, false, false)
	retained := map[string]int{}
	for _, section := range result.sections {
		retained[section.path] = len(section.body)
	}
	return Measurement{Size: len(result.text), Retained: retained}
}
