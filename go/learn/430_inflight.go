package learn

type LabelEdition struct {
	Print  func() (int, bool)
	Render func(int) string
}

// Snapshot the result contract at dispatch. Replacing the active definition
// cannot cancel, reformat or repeat a print that has already started.
func FinishLabel(selected *LabelEdition, current func() *LabelEdition) (string, bool) {
	if selected == nil || current == nil || current() != selected || selected.Print == nil || selected.Render == nil {
		return "", false
	}
	render := selected.Render
	serial, ok := selected.Print()
	if !ok {
		return "", false
	}
	return render(serial), true
}
