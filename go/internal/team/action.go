package team

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"dsh-lesson/internal/wiretext"
)

type Actor struct{ ID, Name string }
type Resolve func(string) (Actor, bool)
type Store func(Event) error

func bounded(s string, key string, limit int) (string, *Fault) {
	s = strings.TrimFunc(s, func(r rune) bool { return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r) })
	if s == "" {
		return "", fault("TEAM_INVALID_ARGUMENT", "%s must be non-empty", key)
	}
	if len(utf16.Encode([]rune(s))) > limit {
		return "", fault("TEAM_INVALID_ARGUMENT", "%s exceeds %d characters", key, limit)
	}
	return s, nil
}

// Normalize hints without path.Clean: repairing ".." would lose evidence
// that the caller supplied an invalid scope.
func NormalizeScope(raw string) (string, *Fault) {
	s := strings.TrimRight(strings.TrimPrefix(strings.ReplaceAll(raw, `\`, "/"), "./"), "/")
	drive := len(s) > 1 && s[1] == ':' && (s[0] >= 'A' && s[0] <= 'Z' || s[0] >= 'a' && s[0] <= 'z')
	for _, part := range strings.Split(s, "/") {
		if drive || part == "" || part == "." || part == ".." {
			return "", fault("TEAM_INVALID_WRITE_SCOPE", "invalid workspace-relative write scope %s", wiretext.JSON(raw))
		}
	}
	return s, nil
}
func scopes(raw any) ([]string, *Fault) {
	list, _ := raw.([]any)
	seen := map[string]bool{}
	out := []string{}
	for _, v := range list {
		s, err := NormalizeScope(v.(string))
		if err != nil {
			return nil, err
		}
		if !seen[s] {
			out = append(out, s)
			seen[s] = true
		}
	}
	return out, nil
}
func (b *Board) dependencies(raw any, self string) ([]string, *Fault) {
	list, _ := raw.([]any)
	seen := map[string]bool{}
	out := []string{}
	for _, v := range list {
		id := v.(string)
		if self != "" && id == self {
			return nil, fault("TEAM_TASK_DEPENDENCY_CYCLE", "a team task cannot block itself")
		}
		if seen[id] {
			return nil, fault("TEAM_INVALID_ARGUMENT", `duplicate blocker "%s"`, id)
		}
		if t := b.lookup(id); t == nil || t.Status == Deleted {
			return nil, fault("TEAM_TASK_NOT_FOUND", `blocker task "%s" not found`, id)
		}
		out = append(out, id)
		seen[id] = true
	}
	return out, nil
}
func (b *Board) create(args map[string]any) (Task, *Fault) {
	active := 0
	for _, t := range b.tasks {
		if t.Status != Deleted {
			active++
		}
	}
	if active >= b.MaxTasks {
		return Task{}, fault("TEAM_TASK_LIMIT", "Team task limit %d reached", b.MaxTasks)
	}
	task := Task{ID: fmt.Sprintf("task-%d", b.next), Revision: 1, Status: Pending}
	if b.lookup(task.ID) != nil {
		return Task{}, fault("TEAM_TASK_LIMIT", "Team task id space exhausted")
	}
	var issue *Fault
	if task.Subject, issue = bounded(args["subject"].(string), "subject", 200); issue != nil {
		return Task{}, issue
	}
	if task.Description, issue = bounded(args["description"].(string), "description", 16384); issue != nil {
		return Task{}, issue
	}
	if task.BlockedBy, issue = b.dependencies(args["blocked_by"], ""); issue != nil {
		return Task{}, issue
	}
	if task.WriteScopes, issue = scopes(args["write_scopes"]); issue != nil {
		return Task{}, issue
	}
	return task, nil
}
func (t *Task) setOwner(actor Actor) {
	t.Status, t.OwnerID, t.OwnerName = Running, actor.ID, actor.Name
	if t.OwnerName == t.OwnerID {
		t.OwnerName = ""
	}
}
func (t *Task) clearOwner() { t.Status, t.OwnerID, t.OwnerName = Pending, "", "" }

func (b *Board) update(actor Actor, args map[string]any, resolve Resolve) (Task, *Fault) {
	id := args["task_id"].(string)
	saved := b.lookup(id)
	if saved == nil {
		return Task{}, missing(id)
	}
	expected := args["expected_revision"].(float64)
	if float64(saved.Revision) != expected {
		return Task{}, fault("TEAM_TASK_STALE_REVISION", `stale team task "%s" revision %s; current revision is %d`, id, wiretext.JSON(expected), saved.Revision)
	}
	if saved.Status == Deleted {
		return Task{}, fault("TEAM_TASK_DELETED", `team task "%s" is deleted`, id)
	}
	action := args["action"].(string)
	lead := actor.ID == b.ID
	if !lead && actor.ID != saved.OwnerID && action != "claim" && action != "reassign" {
		return Task{}, fault("TEAM_TASK_UNAUTHORIZED", "task mutation requires its owner or Team Lead")
	}
	// Copy before editing. No slice from the prior snapshot is mutated.
	next := *saved
	var issue *Fault
	switch action {
	case "claim":
		if next.OwnerID != "" && actor.ID != next.OwnerID {
			return Task{}, fault("TEAM_TASK_ALREADY_CLAIMED", `team task "%s" is owned by another member`, id)
		}
		if next.Status != Pending {
			return Task{}, fault("TEAM_TASK_BLOCKED", `team task "%s" is %s; claim requires pending`, id, next.Status)
		}
		if !b.unblocked(next) {
			return Task{}, fault("TEAM_TASK_BLOCKED", `team task "%s" has unfinished dependencies; complete them before claiming`, id)
		}
		next.setOwner(actor)
	case "release":
		if next.Status != Running {
			return Task{}, invalidTransition("only an in-progress task can be released")
		}
		next.clearOwner()
	case "edit":
		if args["subject"] == nil && args["description"] == nil && args["write_scopes"] == nil {
			return Task{}, fault("TEAM_INVALID_ARGUMENT", "task edit requires subject, description, or write_scopes")
		}
		if v, ok := args["subject"].(string); ok {
			if next.Subject, issue = bounded(v, "subject", 200); issue != nil {
				return Task{}, issue
			}
		}
		if v, ok := args["description"].(string); ok {
			if next.Description, issue = bounded(v, "description", 16384); issue != nil {
				return Task{}, issue
			}
		}
		if v, ok := args["write_scopes"]; ok {
			if next.WriteScopes, issue = scopes(v); issue != nil {
				return Task{}, issue
			}
		}
	case "set_dependencies":
		if args["blocked_by"] == nil {
			return Task{}, fault("TEAM_INVALID_ARGUMENT", "set_dependencies requires blocked_by")
		}
		if next.BlockedBy, issue = b.dependencies(args["blocked_by"], id); issue != nil {
			return Task{}, issue
		}
	case "complete":
		if next.Status != Running {
			return Task{}, invalidTransition("only an in-progress task can complete")
		}
		next.Status = Completed
	case "reopen":
		if next.Status != Completed {
			return Task{}, invalidTransition("only a completed task can reopen")
		}
		next.clearOwner()
	case "reassign":
		if !lead {
			return Task{}, fault("TEAM_LEAD_REQUIRED", "only the Team Lead can reassign tasks")
		}
		if next.Status != Pending && next.Status != Running {
			return Task{}, invalidTransition("only a pending or in-progress task can be reassigned")
		}
		if name, ok := args["owner"].(string); ok {
			if !b.unblocked(next) {
				return Task{}, fault("TEAM_TASK_BLOCKED", `team task "%s" is blocked`, id)
			}
			owner, ok := resolve(name)
			if !ok {
				return Task{}, fault("TEAM_MEMBER_NOT_FOUND", `agent "%s" is not a continuable descendant of this task board's root`, name)
			}
			next.setOwner(owner)
		} else {
			next.clearOwner()
		}
	case "delete":
		for _, t := range b.tasks {
			if t.ID != id && t.Status != Deleted && slices.Contains(t.BlockedBy, id) {
				return Task{}, fault("TEAM_TASK_HAS_DEPENDENTS", `team task "%s" still blocks "%s"`, id, t.ID)
			}
		}
		next.Status = Deleted
	default:
		return Task{}, fault("TEAM_INVALID_ARGUMENT", "unsupported task action %s", action)
	}
	next.Revision++
	return next, nil
}

func missing(id string) *Fault             { return fault("TEAM_TASK_NOT_FOUND", `team task "%s" not found`, id) }
func invalidTransition(text string) *Fault { return &Fault{"TEAM_TASK_INVALID_TRANSITION", text} }
