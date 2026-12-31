// Package team models a root session's durable shared task board. All reads,
// validation and commits run under the root's event lock.
package team

import (
	"fmt"
	"slices"
	"strings"
)

const (
	Pending   = "pending"
	Running   = "in_progress"
	Completed = "completed"
	Deleted   = "deleted"
)

// Task is the stored snapshot. The durable owner is the session ID, even if
// the display name is reused outside this root.
type Task struct {
	ID          string   `json:"id"`
	Revision    int64    `json:"revision"`
	Subject     string   `json:"subject"`
	Description string   `json:"description"`
	Status      string   `json:"status"`
	BlockedBy   []string `json:"blockedBy"`
	WriteScopes []string `json:"writeScopes"`
	OwnerID     string   `json:"ownerId,omitempty"`
	OwnerName   string   `json:"ownerName,omitempty"`
}
type Event struct {
	Version int    `json:"version"`
	TeamID  string `json:"teamId"`
	Task    Task   `json:"task"`
}

type Board struct {
	ID                string
	MaxTasks          int
	Enabled, Selected bool
	tasks             []Task
	next              int64
	failure           string
}

func New(id string, limit int) *Board { return &Board{ID: id, MaxTasks: limit, next: 1} }

type Fault struct{ Code, Text string }

func fault(code, message string, args ...any) *Fault {
	return &Fault{code, fmt.Sprintf(message, args...)}
}
func (b *Board) lookup(id string) *Task {
	for i := range b.tasks {
		if b.tasks[i].ID == id {
			return &b.tasks[i]
		}
	}
	return nil
}

// Check the candidate in place of its previous revision, but leave the
// published board untouched. A deleted task cannot satisfy another edge.
func (b *Board) CheckGraph(candidate Task) *Fault {
	index := make(map[string]Task, len(b.tasks)+1)
	order := make([]string, 0, len(b.tasks)+1)
	for _, t := range b.tasks {
		index[t.ID] = t
		order = append(order, t.ID)
	}
	if _, found := index[candidate.ID]; !found {
		order = append(order, candidate.ID)
	}
	index[candidate.ID] = candidate
	for _, id := range order {
		t := index[id]
		if t.Status == Deleted {
			continue
		}
		seen := map[string]bool{}
		for _, dep := range t.BlockedBy {
			if dep == id {
				return fault("TEAM_TASK_DEPENDENCY_CYCLE", `team task "%s" cannot block itself`, id)
			}
			if seen[dep] {
				return fault("TEAM_INVALID_ARGUMENT", `team task "%s" repeats blocker "%s"`, id, dep)
			}
			seen[dep] = true
			if other, ok := index[dep]; !ok || other.Status == Deleted {
				return fault("TEAM_TASK_NOT_FOUND", `blocker task "%s" for "%s" is missing or deleted`, dep, id)
			}
		}
	}
	const (
		visiting = 1
		visited  = 2
	)
	color := make(map[string]int, len(order))
	var visit func(string) *Fault
	visit = func(id string) *Fault {
		if color[id] == visiting {
			return fault("TEAM_TASK_DEPENDENCY_CYCLE", `task dependency cycle includes "%s"`, id)
		}
		if color[id] == visited || index[id].Status == Deleted {
			return nil
		}
		color[id] = visiting
		for _, dep := range index[id].BlockedBy {
			if problem := visit(dep); problem != nil {
				return problem
			}
		}
		color[id] = visited
		return nil
	}
	for _, id := range order {
		if problem := visit(id); problem != nil {
			return problem
		}
	}
	return nil
}

func (b *Board) unblocked(t Task) bool {
	for _, id := range t.BlockedBy {
		if dep := b.lookup(id); dep == nil || dep.Status != Completed {
			return false
		}
	}
	return true
}

// Only the presentation has readiness, overlap warnings and a public owner.
// Recompute them on every read: task A can change the view of B without
// advancing B's revision.
type View struct {
	Task
	Ready    bool     `json:"ready"`
	Warnings []string `json:"writeScopeWarnings"`
	Owner    string   `json:"owner,omitempty"`
}

func Overlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}
func (b *Board) View(t Task) View {
	v := View{Task: t, Ready: t.Status == Pending && b.unblocked(t), Warnings: []string{}, Owner: t.OwnerName}
	if v.Owner == "" {
		v.Owner = t.OwnerID
	}
	v.OwnerID, v.OwnerName = "", ""
	v.BlockedBy, v.WriteScopes = slices.Clone(t.BlockedBy), slices.Clone(t.WriteScopes)
	if t.Status != Pending && t.Status != Running {
		return v
	}
others:
	for _, other := range b.tasks {
		if other.ID == t.ID || other.Status != Running {
			continue
		}
		for _, a := range t.WriteScopes {
			for _, c := range other.WriteScopes {
				if Overlap(a, c) {
					v.Warnings = append(v.Warnings, "write scopes overlap with "+other.ID)
					continue others
				}
			}
		}
	}
	return v
}
