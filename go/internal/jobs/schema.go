package jobs

import "dsh-lesson/internal/toolinput"

const BashPolicy = "Check the [exit code: N] marker on every bash result; investigate failures before moving on."
const JobsPolicy = "Track every background job id you start. You are notified in-session when a job finishes — do not busy-poll or sleep on one; keep working on independent steps and do not duplicate a running job's work. Before giving a final answer, collect every still-relevant job with job_output (set wait: true only when you are genuinely blocked on it), and job_kill jobs that stopped mattering."

var Specs = []toolinput.Spec{
	{Name: "bash", Description: "Execute a bash command (`bash -c`) and return its stdout/stderr. Each call runs in a fresh shell; pass `workdir` instead of using `cd`. Managed `$DSH_*` variables expose current harness environment facts. Long output is truncated to its tail; the full output is saved to a file whose path is reported when available. Provide `description` before `command` in the arguments. Before any delete or move, verify that the resolved absolute target path is the intended one; never run it against a computed path you have not checked. An unset variable expands to an empty string, so guard variables in such paths with `${VAR:?}`. Commands may run under a file sandbox; a blocked file operation is reported as `[sandbox: file access denied under <mode> mode]`, a policy denial: do not retry another way.", Fields: []toolinput.Field{
		{Name: "description", Kind: "string", Description: "Clear, concise description of what this command does in active voice, 5-10 words (shown in the UI). Examples: \"ls\" → \"List files in current directory\"; \"git status\" → \"Show working tree status\"; \"npm install\" → \"Install package dependencies\".", Required: true},
		{Name: "command", Kind: "string", Description: "The bash command to execute.", Required: true},
		{Name: "timeoutMs", Kind: "number", Description: "Timeout in milliseconds. The executor applies its configured default and cap; on expiry the command moves to the background as a job instead of being killed."},
		{Name: "workdir", Kind: "string", Description: "Working directory for this command. Defaults to the session workspace; a relative path is resolved against it."},
		{Name: "run_in_background", Kind: "boolean", Description: "Run in the background and return a job id immediately (collect with job_output, stop with job_kill). No timeout applies."},
		{Name: "sandbox_permissions", Kind: "string", Description: "The narrowest wider sandbox mode for a one-shot retry of the exact command the sandbox just denied; the retry asks the user for approval.", Choices: []string{"workspace-write", "danger-full-access"}},
		{Name: "justification", Kind: "string", Description: "Required with sandbox_permissions: one sentence for the user explaining why this exact command needs the wider access. Use the language of the user’s current request."},
	}},
	{Name: "job_kill", Description: "Request cancellation of a running background job.", Fields: []toolinput.Field{
		{Name: "job_id", Kind: "string", Description: "Job id returned by the tool that started the background work.", Required: true},
		{Name: "reason", Kind: "string", Description: "Optional short reason, recorded in the log and forwarded to the job."},
	}},
	{Name: "job_list", Description: "List your background jobs (running and finished) with their ids, kinds, and statuses.", Parallel: true, Fields: []toolinput.Field{}},
	{Name: "job_output", Description: "Read a background job: output since the previous read for stream jobs, or the result of a finished final-output job.", Fields: []toolinput.Field{
		{Name: "job_id", Kind: "string", Description: "Job id returned by the tool that started the background work.", Required: true},
		{Name: "wait", Kind: "boolean", Description: "Block until the job finishes or the timeout expires; a timed-out wait leaves the job running. Defaults to false."},
		{Name: "timeout_ms", Kind: "number", Description: "Max wait in milliseconds with wait: true. Defaults to and is capped by configuration."},
	}},
}
