package learn

import "dsh-lesson/harness"

type Evidence struct {
	Committed int
	Failed    int
	Open      int
}

// A single attempt may emit turn.completed and still lose a commit race.
// Use the journal-backed inspection, not an event count, as the authority.
func Inspect(app harness.App, session string) (Evidence, error) {
	attempts, err := app.Attempts(session)
	if err != nil {
		return Evidence{}, err
	}
	var view Evidence
	for _, a := range attempts {
		switch a.Status {
		case "committed":
			view.Committed++
		case "failed":
			view.Failed++
		default:
			view.Open++
		}
	}
	return view, nil
}
