package learn

import (
	"fmt"
	"strings"
)

// A catalog row survives a process. A lease belongs to a running process.
type Member struct {
	ID, Name, Label string
	CreatedAt       int64
}
type Roster struct {
	RootID  string
	Limit   int
	Catalog []Member
	Live    map[string]bool // key present: a lease exists. value: a turn is running.
}

type Capacity struct {
	Running, Limit int
	Lines          []string
}

// Inspect takes a snapshot owned by the caller. It must not wake a child or
// count the root against the child quota.
func (r Roster) Inspect(rootBusy bool) Capacity {
	view := Capacity{Running: len(r.Live), Limit: r.Limit}
	add := func(name, label string, busy bool) {
		status := "inactive"
		if busy {
			status = "running"
		}
		line := fmt.Sprintf("%s [%s]", name, status)
		if label != "" {
			line += " — " + label
		}
		view.Lines = append(view.Lines, line)
	}
	add("lead", "root agent", rootBusy)
	for _, member := range r.Catalog {
		add(member.Name, member.Label, r.Live[member.ID])
	}
	return view
}

func (c Capacity) Available() bool { return c.Running < c.Limit }
func (c Capacity) String() string {
	return fmt.Sprintf("Subagent capacity: running=%d, limit=%d\n%s", c.Running, c.Limit, strings.Join(c.Lines, "\n"))
}
