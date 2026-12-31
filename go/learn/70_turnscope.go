package learn

// Visible and Open distinguish the short-lived list on screen from the
// unfinished list held by the reminder, here reduced to two booleans.
type TodoClock struct {
	Visible, Open bool
	Replies       int
}

func (c TodoClock) Advance(kind string) TodoClock {
	switch kind {
	case "write-open":
		c = TodoClock{Visible: true, Open: true}
	case "write-done":
		c = TodoClock{Visible: true}
	case "turn/start":
		c.Visible = false
	case "assistant/message":
		if c.Open {
			c.Replies++
		}
	case "todo-reminder":
		c.Replies = 0
	}
	return c
}
