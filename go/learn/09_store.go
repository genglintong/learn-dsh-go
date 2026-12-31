package learn

import "dsh-lesson/harness"

func Open(root string) (harness.App, error) {
	registry, err := harness.NewRegistry("")
	if err != nil {
		return harness.App{}, err
	}
	return harness.App{
		Model: harness.Scripted{}, Registry: registry, Rounds: 2, Session: "demo",
		Journal: harness.Journal{Root: root},
	}, nil
}
