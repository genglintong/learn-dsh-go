package team

type Page struct {
	Tasks []View `json:"tasks"`
	Next  int    `json:"nextCursor,omitempty"`
}

func (b *Board) list(args map[string]any, resolve Resolve) (Page, *Fault) {
	cursor, _ := args["cursor"].(float64)
	limit, ok := args["limit"].(float64)
	if !ok {
		limit = 50
	}
	if cursor < 0 || cursor > maxSafe {
		return Page{}, fault("INVALID_ARGS", "cursor must be a non-negative safe integer")
	}
	if limit < 1 || limit > 100 {
		return Page{}, fault("INVALID_ARGS", "limit must be an integer from 1 through 100")
	}
	name, hasOwner := args["owner"].(string)
	if hasOwner && args["unowned"] != nil {
		return Page{}, fault("INVALID_ARGS", "owner and unowned filters cannot be combined")
	}
	owner := name
	if hasOwner {
		if member, found := resolve(name); found {
			owner = member.ID
		}
	}
	page := Page{Tasks: []View{}}
	count := 0
	for _, t := range b.tasks {
		if t.Status == Deleted || args["status"] != nil && args["status"] != t.Status || hasOwner && (t.OwnerID == "" || t.OwnerID != owner) {
			continue
		}
		if unowned, ok := args["unowned"].(bool); ok && unowned != (t.OwnerID == "") {
			continue
		}
		if ready, ok := args["ready"].(bool); ok && ready != (t.Status == Pending && b.unblocked(t)) {
			continue
		}
		count++
		if float64(count) <= cursor {
			continue
		}
		if len(page.Tasks) == int(limit) {
			page.Next = count - 1
			break
		}
		page.Tasks = append(page.Tasks, b.View(t))
	}
	return page, nil
}

// Execute consumes checked tool arguments. The caller must hold the same
// lock through checking the revision, publishing the event and accepting it.
func (b *Board) Execute(actor Actor, name string, args map[string]any, resolve Resolve, store Store) (any, *Fault) {
	if b.failure != "" {
		return nil, &Fault{"TEAM_STATE_CORRUPT", b.failure}
	}
	if !b.Enabled {
		return nil, fault("TEAM_DISABLED", "enable Agent Teams for this Session before using the task board")
	}
	var t Task
	var issue *Fault
	switch name {
	case "team_task_get":
		id := args["task_id"].(string)
		saved := b.lookup(id)
		if saved == nil {
			return nil, missing(id)
		}
		return b.View(*saved), nil
	case "team_task_list":
		return b.list(args, resolve)
	case "team_task_create":
		t, issue = b.create(args)
	case "team_task_update":
		t, issue = b.update(actor, args, resolve)
	default:
		return nil, fault("TEAM_INVALID_ARGUMENT", "unknown task operation")
	}
	if issue != nil {
		return nil, issue
	}
	if p := b.CheckGraph(t); p != nil {
		return nil, p
	}
	if err := store(Event{Version: 2, TeamID: b.ID, Task: t}); err != nil {
		return nil, fault("TEAM_TASK_PERSISTENCE_UNCONFIRMED", `task "%s" revision %d could not be saved; read the task before retrying`, t.ID, t.Revision)
	}
	b.accept(t)
	return b.View(t), nil
}
