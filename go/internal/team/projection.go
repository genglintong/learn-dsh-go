package team

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
)

const maxSafe = 1<<53 - 1

var numericID = regexp.MustCompile(`^task-([0-9]+)$`)

func numericSuffix(id string) int64 {
	m := numericID.FindStringSubmatch(id)
	if m == nil {
		return 0
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil || n > maxSafe {
		return -1
	}
	return n
}

func validSnapshot(raw json.RawMessage, task Task) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) < 7 || task.ID == "" || numericSuffix(task.ID) < 0 || task.Revision < 1 || task.Revision > maxSafe {
		return false
	}
	for _, name := range []string{"id", "revision", "subject", "description", "status", "blockedBy", "writeScopes"} {
		if _, ok := fields[name]; !ok {
			return false
		}
	}
	for k, v := range fields {
		if bytes.Equal(v, []byte("null")) {
			return false
		}
		switch k {
		case "ownerId":
			if task.OwnerID == "" {
				return false
			}
		case "ownerName":
			if task.OwnerID == "" || task.OwnerName == "" {
				return false
			}
		case "blockedBy", "writeScopes":
			var items []*string
			if json.Unmarshal(v, &items) != nil || items == nil {
				return false
			}
			for _, item := range items {
				if item == nil || k == "blockedBy" && (*item == "" || numericSuffix(*item) < 0) {
					return false
				}
			}
		case "id", "revision", "subject", "description", "status":
		default:
			return false
		}
	}
	switch task.Status {
	case Pending, Running, Completed, Deleted:
		return true
	}
	return false
}

// Replay remembers corruption without inventing a valid empty board. The
// rest of the conversation remains readable. A foreign team's payload does
// not reserve a local ID. A saved false wins over the legacy auto-enable rule.
func (b *Board) Replay(kind string, raw json.RawMessage) {
	var row map[string]json.RawMessage
	if kind == "team/mode" {
		var enabled *bool
		if json.Unmarshal(raw, &row) != nil || len(row) != 1 || json.Unmarshal(row["enabled"], &enabled) != nil || enabled == nil {
			if b.failure == "" {
				b.failure = "persisted Agent Teams team/mode payload is invalid"
			}
			return
		}
		b.Enabled, b.Selected = *enabled, true
		return
	}
	if kind != "team/task" || b.failure != "" {
		return
	}
	invalid := "persisted Agent Teams team/task payload is invalid"
	var version *int64
	var id string
	if json.Unmarshal(raw, &row) != nil || json.Unmarshal(row["teamId"], &id) != nil || id == "" || json.Unmarshal(row["version"], &version) != nil || version == nil || *version < 0 || *version > maxSafe {
		b.failure = invalid
		return
	}
	if id != b.ID {
		return
	}
	if *version != 2 {
		b.failure = fmt.Sprintf("unsupported Agent Teams event version %d", *version)
		return
	}
	var task Task
	if len(row) != 3 || json.Unmarshal(row["task"], &task) != nil || !validSnapshot(row["task"], task) {
		b.failure = invalid
		return
	}
	prior := b.lookup(task.ID)
	if prior == nil && task.Revision != 1 {
		b.failure = fmt.Sprintf(`team task "%s" must begin at revision 1`, task.ID)
		return
	}
	if prior != nil && prior.Revision+1 != task.Revision {
		b.failure = fmt.Sprintf(`team task "%s" revision is not contiguous`, task.ID)
		return
	}
	if problem := b.CheckGraph(task); problem != nil {
		b.failure = problem.Text
		return
	}
	b.accept(task)
}

func (b *Board) accept(t Task) {
	if old := b.lookup(t.ID); old != nil {
		*old = t
	} else {
		b.tasks = append(b.tasks, t)
	}
	if !b.Selected {
		b.Selected, b.Enabled = true, true
	}
	if n := numericSuffix(t.ID); n >= b.next {
		b.next = min(n+1, maxSafe)
	}
}
