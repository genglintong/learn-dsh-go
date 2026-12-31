package team

import "dsh-lesson/internal/toolinput"

const Policy = "Agent Teams is available in this session.\n\nThe Team Lead and all teammates share the same working directory and filesystem. Edits are immediately visible to every member. Split write work into disjoint scopes, record expected write scopes on shared tasks, and use task dependencies when work must be ordered. Write-scope overlap is advisory, not a lock.\n\nUse the names returned by subagent, subagent_fork, or list_agents as owner when assigning or filtering shared tasks. The root can reassign tasks to itself or any continuable descendant; other agents claim ready tasks themselves. Shared-task workflow is list, get, claim with the current revision, perform the work, then complete. Task readiness never starts an owner. The root agent must wait for required teammates before giving the final answer.\n\nTask changes do not end wait_agent calls, add inbox messages, or start idle agents. Use send_message when another agent needs to act on a task."

var Specs = []toolinput.Spec{
	{Name: "team_task_create", Description: "Create one unowned pending task on the shared Team task board.", Fields: []toolinput.Field{
		{Name: "subject", Kind: "string", Description: "Concise task title.", Required: true},
		{Name: "description", Kind: "string", Description: "Complete task details and acceptance criteria.", Required: true},
		{Name: "blocked_by", Kind: "strings", Description: "Task ids that must complete first."},
		{Name: "write_scopes", Kind: "strings", Description: "Advisory file or directory prefixes relative to the workspace root; no absolute paths or \"..\" segments. Omit or pass [] if no workspace files will be modified."},
	}},
	{Name: "team_task_get", Description: "Read the complete latest value of one shared task before changing or executing it.", Parallel: true, Fields: []toolinput.Field{
		{Name: "task_id", Kind: "string", Description: "Shared task id.", Required: true},
	}},
	{Name: "team_task_list", Description: "List shared tasks, including readiness, owner, revision, blockers, and write-scope warnings.", Parallel: true, Fields: []toolinput.Field{
		{Name: "status", Kind: "string", Description: "Optional exact status filter.", Choices: []string{"pending", "in_progress", "completed"}},
		{Name: "owner", Kind: "string", Description: "Optional owner agent name filter; cannot be combined with unowned."},
		{Name: "unowned", Kind: "boolean", Description: "Filter tasks by whether they have no owner; cannot be combined with owner."},
		{Name: "ready", Kind: "boolean", Description: "Optional readiness filter."},
		{Name: "cursor", Kind: "integer", Description: "Zero-based result offset. Defaults to 0."},
		{Name: "limit", Kind: "integer", Description: "Number of rows, 1 through 100. Defaults to 50."},
	}},
	{Name: "team_task_update", Description: "Compare-and-set a shared task action using the latest revision from team_task_get or team_task_list.", Fields: []toolinput.Field{
		{Name: "task_id", Kind: "string", Description: "Shared task id.", Required: true},
		{Name: "expected_revision", Kind: "integer", Description: "Current task revision used as the CAS precondition.", Required: true},
		{Name: "action", Kind: "string", Description: "Task transition to apply.", Required: true, Choices: []string{"claim", "release", "edit", "set_dependencies", "complete", "reopen", "reassign", "delete"}},
		{Name: "subject", Kind: "string", Description: "Replacement title for edit."},
		{Name: "description", Kind: "string", Description: "Replacement details for edit."},
		{Name: "blocked_by", Kind: "strings", Description: "Complete blocker list for set_dependencies."},
		{Name: "write_scopes", Kind: "strings", Description: "Replacement workspace-relative write scopes for edit. Omit to keep current scopes; [] clears them."},
		{Name: "owner", Kind: "string", Description: "Agent name of the root or any continuable descendant for root-only reassign; omit to unassign."},
	}},
}
