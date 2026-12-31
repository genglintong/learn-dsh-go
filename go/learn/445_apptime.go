package learn

type DeskClock struct{ Message, Sample, InTurn int }
type DeskFact struct {
	Kind string
	At   int
}

func WatchDeskClock(c DeskClock, events []DeskFact) DeskClock {
	for _, e := range events {
		switch e.Kind {
		case "start", "end":
			c.InTurn = 0
		case "user", "clock":
			c.Message = e.At
			if e.Kind == "clock" {
				c.Sample, c.InTurn = e.At, e.At
			}
		case "answer", "result":
			c.Message = e.At
		}
	}
	return c
}
