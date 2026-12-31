package jobs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dsh-lesson/harness"
	"dsh-lesson/internal/timer"
)

// Hooks run in registry order. The host must never enter the registry
// while holding its session lock. A notification is allowed to wake a new
// turn, but cannot execute that turn synchronously.
type Owner struct {
	Scopes    []string
	ID        string
	Record    func(string, any) error
	Deliver   func(Notice) (id string, err error)
	Withdraw  func(id string) bool
	UserInput func() (<-chan struct{}, bool)
}

type Registry struct {
	hub        observerHub
	trackedIDs []string
	mu         sync.Mutex
	groups     sync.WaitGroup // A canceled group can outlive its direct shell.
	cfg        Config
	jobs       map[string]*job
	order      []string
	closed     bool
}

func New(c Config) *Registry { return &Registry{cfg: c, jobs: map[string]*job{}} }

type job struct {
	taskCancel                            context.CancelFunc
	rootID, result                        string
	progress                              string
	ring                                  outputRing
	cursor, finished                      int64
	settledLimit                          int
	timers                                timer.Scope
	owner                                 Owner
	id, kind, label, callID               string
	cmd                                   *exec.Cmd
	started                               int64
	status, cause, detail, reason, signal string
	exit                                  int
	background, inline, muted, tracked    bool
	waiters                               int
	done                                  chan struct{}
	out, err                              stream
	buffer                                delta
	held, noticeID                        string
	failure                               bool
}

func (j *job) active() bool { return j.status == "running" || j.status == "stopping" }
func (j *job) record() error {
	if !j.tracked || j.owner.Record == nil {
		return nil
	}
	root := j.rootID
	if root == "" {
		root = j.callID
	}
	event := "job/registered"
	data := map[string]any{"jobId": j.id, "owner": j.owner.ID, "kind": j.kind, "label": j.label, "startedAt": j.started,
		"toolCall": map[string]string{"callId": j.callID, "rootCallId": root}}
	if !j.active() {
		event = "job/settled"
		data["finishedAt"] = j.finished
		data["status"] = j.status
		data["cause"] = j.cause
		data["producerReported"] = true
		if j.detail != "" {
			data["detail"] = j.detail
		}
	}
	return j.owner.Record(event, data)
}

type writer struct {
	registry *Registry
	j        *job
	stderr   bool
}

func (w writer) Write(data []byte) (int, error) {
	r, j := w.registry, w.j
	r.mu.Lock()
	defer r.flush()
	if w.stderr {
		j.err.append(data, r.cfg)
	} else {
		j.out.append(data, r.cfg)
	}
	return len(data), nil
}

func (r *Registry) pump(j *job, final bool) {
	if !j.tracked {
		return
	}
	for index, s := range []*stream{&j.out, &j.err} {
		data, gap := s.pull(&j.buffer, index != 0, r.cfg.Retain, final)
		if len(data) != 0 {
			channel := "stdout"
			if index != 0 {
				channel = "stderr"
			}
			r.report(j, Chunk{Text: string(data), Channel: channel, GapBefore: gap})
		}
	}
}

func (r *Registry) watch(j *job) {
	j.timers.Interval(time.Duration(r.cfg.Poll)*time.Millisecond, func() {
		r.mu.Lock()
		defer r.flush()
		if j.active() {
			r.pump(j, false)
		}
	})
}

type Command struct {
	Owner                         Owner
	ID, Label, Cwd, Kind, Program string
	Args, Env                     []string
	Background                    bool
	Timeout                       int
}

func failed(code, name, text string) harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: " + text, Code: harness.Code(code), ErrorName: name, OmitErrorReason: true}
}
func jobError(code, text string) harness.ToolOutput { return failed(code, "JobError", text) }
func aborted() harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: tool call aborted", Code: "ABORTED"}
}
func registeredID(kind string) string {
	var raw [8]byte
	_, _ = rand.Read(raw[:])
	return kind + "-" + hex.EncodeToString(raw[:])
}

// admit runs under the registry lock, immediately before registration.
// A detached process cannot exist without a controller and a slot.
func (r *Registry) admit(c Command) (bool, *harness.ToolOutput) {
	count := 0
	for _, j := range r.jobs {
		if j.tracked && j.owner.ID == c.Owner.ID && j.active() {
			count++
		}
	}
	// Explicit detachment needs a slot. An ordinary foreground command
	// may still run, but loses promotion and must stop on its deadline.
	if c.Background && !r.cfg.Controls {
		out := jobError("JOB_CONTROLLER_UNAVAILABLE", "background jobs unavailable: no job controller serves this agent (load @deepseek-ai/dsh-tool-jobs in its composition)")
		return false, &out
	}
	tracked := c.Background || r.cfg.Controls && r.cfg.Promotes() && count < r.cfg.Limit
	if c.Background && count >= r.cfg.Limit {
		out := jobError("JOB_LIMIT_REACHED", fmt.Sprintf("background job limit reached for this owner (limit: %d); use job_kill to stop an unneeded job, wait for it to finish, then retry", r.cfg.Limit))
		return false, &out
	}
	return tracked, nil
}

func (r *Registry) register(c Command) (*job, *harness.ToolOutput) {
	r.mu.Lock()
	defer r.flush()
	if r.closed {
		o := aborted()
		return nil, &o
	}
	tracked, issue := r.admit(c)
	if issue != nil {
		return nil, issue
	}
	id := registeredID(c.Kind)
	for r.jobs[id] != nil {
		id = registeredID(c.Kind)
	}
	cmd := exec.Command(c.Program, c.Args...)
	cmd.Dir = c.Cwd
	cmd.Env = c.Env
	cmd.WaitDelay = time.Duration(max(100, r.cfg.Grace)) * time.Millisecond
	isolate(cmd)
	j := &job{owner: c.Owner, id: id, kind: c.Kind, label: c.Label, callID: c.ID, cmd: cmd, status: "running", started: time.Now().UnixMilli(), done: make(chan struct{}), background: c.Background, tracked: tracked}
	cmd.Stdout = writer{r, j, false}
	cmd.Stderr = writer{r, j, true}
	if err := j.record(); err != nil {
		out := jobError("JOB_START_FAILED", "job registration failed")
		return nil, &out
	}
	r.jobs[id] = j
	r.registered(j, Seed{})
	if c.Background {
		r.order = append(r.order, id)
	}
	if err := cmd.Start(); err != nil {
		j.failure = true
		r.settle(j)
	} else {
		if j.tracked {
			r.watch(j)
		}
		go func() {
			err := cmd.Wait()
			r.mu.Lock()
			defer r.flush()
			j.failure = err != nil && cmd.ProcessState == nil
			r.settle(j)
		}()
	}
	return j, nil
}

// Settle writes a terminal record before releasing readers and makes the
// notification decision against the current, not historical, waiter set.
func (r *Registry) settle(j *job) {
	j.timers.Close()
	r.pump(j, true)
	j.out.close()
	j.err.close()
	if j.cause == "" {
		j.cause = "producer"
	}
	j.signal = exitSignal(j.cmd)
	switch {
	case j.failure:
		j.status, j.detail = "killed", "killed before exit"
	case j.signal != "":
		j.status, j.detail = "killed", "signal: "+j.signal
	default:
		j.exit = j.cmd.ProcessState.ExitCode()
		j.status, j.detail = "completed", fmt.Sprintf("exit code: %d", j.exit)
	}
	if j.status == "killed" && j.reason != "" {
		j.detail += "; " + j.reason
	}
	r.finish(j)
}
func (r *Registry) finish(j *job) {
	j.finished = time.Now().UnixMilli()
	j.progress = ""
	j.retainForReader()
	if err := j.record(); err != nil {
		j.muted = true
	}
	if j.background {
		if !j.muted && j.waiters == 0 && j.cause != "teardown" && !r.closed && j.owner.Deliver != nil {
			note := j.notice(r.cfg.Inline)
			key, err := j.owner.Deliver(note)
			if err == nil {
				j.noticeID = key
			} else {
				j.inline = false
			}
		}
		j.out.tail, j.err.tail = nil, nil
	}
	j.cmd = nil
	close(j.done)
	r.publish(j, "settled")
	r.publish(j, "output")
	if !j.background {
		r.forget(j)
	}
}
func (r *Registry) cancel(j *job, cause, reason string) {
	if j.status != "running" {
		return
	}
	j.status, j.cause, j.reason = "stopping", cause, reason
	r.publish(j, "stopping")
	if j.taskCancel != nil {
		j.taskCancel()
		return
	}
	r.terminate(j.cmd)
}

func (r *Registry) Run(ctx context.Context, c Command) harness.ToolOutput {
	if ctx.Err() != nil {
		return aborted()
	}
	j, issue := r.register(c)
	if issue != nil {
		return *issue
	}
	out := harness.ToolOutput{Meta: map[string]any{"cwd": c.Cwd}}
	if c.Background {
		out.Text = "started background job " + j.id
		return out
	}
	timer := time.NewTimer(time.Duration(c.Timeout) * time.Millisecond)
	defer timer.Stop()
	timed := false
	select {
	case <-j.done:
	case <-ctx.Done():
		r.mu.Lock()
		r.cancel(j, "teardown", "")
		r.flush()
		<-j.done
		return aborted()
	case <-timer.C:
		r.mu.Lock()
		if j.active() && j.tracked && r.cfg.Promotes() {
			j.background = true
			r.order = append(r.order, j.id)
			out.Text = line(j.read(), fmt.Sprintf("[still running after %dms; moved to background job %s]", c.Timeout, j.id))
			r.flush()
			return out
		}
		timed = j.active()
		if timed {
			r.cancel(j, "kill", "")
		}
		r.flush()
		<-j.done
	}
	if j.failure {
		return failed("SUBPROCESS_SPAWN_NOT_FOUND", "SubprocessError", fmt.Sprintf("cannot start %q: the program or the working directory does not exist (spawn %s ENOENT)", c.Kind, filepath.Base(c.Program)))
	}
	out.Text = j.foreground(timed, c.Timeout)
	return out
}

func (r *Registry) List(owner string) string {
	r.mu.Lock()
	defer r.flush()
	var rows []string
	for _, id := range r.order {
		j := r.jobs[id]
		if j != nil && (j.owner.ID == "" || j.owner.ID == owner) {
			rows = append(rows, fmt.Sprintf("%s [%s] %s — %s", j.id, j.kind, j.status, j.label))
		}
	}
	if len(rows) == 0 {
		return "(no background jobs)"
	}
	return strings.Join(rows, "\n")
}
func (r *Registry) lookup(owner, id string) (*job, harness.ToolOutput) {
	j := r.jobs[id]
	if j == nil || !j.background {
		return nil, jobError("JOB_NOT_FOUND", "unknown job "+id)
	}
	if j.owner.ID != "" && j.owner.ID != owner {
		return nil, jobError("JOB_FOREIGN_SESSION", "job "+id+" belongs to another session")
	}
	return j, harness.ToolOutput{}
}
func (r *Registry) Kill(owner, id, reason string) harness.ToolOutput {
	r.mu.Lock()
	defer r.flush()
	j, out := r.lookup(owner, id)
	if j == nil {
		return out
	}
	if !j.active() {
		out.Text = "job " + id + " had already finished " + j.statusLine()
		return out
	}
	j.muted = true
	r.cancel(j, "kill", reason)
	out.Text = "requested cancellation of job " + id
	return out
}

func (r *Registry) Read(ctx context.Context, owner, id string, waitMS int) harness.ToolOutput {
	r.mu.Lock()
	defer r.flush()
	j, out := r.lookup(owner, id)
	if j == nil {
		return out
	}
	released := false
	if waitMS > 0 && j.active() {
		j.waiters++
		timer := time.NewTimer(time.Duration(waitMS) * time.Millisecond)
		waiting := true
		for waiting && j.active() {
			var input <-chan struct{}
			if j.owner.UserInput != nil {
				input, released = j.owner.UserInput()
				if released {
					break
				}
			}
			r.flush()
			select {
			case <-j.done:
				waiting = false
			case <-timer.C:
				waiting = false
			case <-ctx.Done():
				waiting = false
			case <-input:
			}
			r.mu.Lock()
		}
		timer.Stop()
		j.waiters--
		if ctx.Err() != nil {
			return aborted()
		}
	}
	body := j.read()
	if j.noticeID != "" || j.held != "" {
		removed := j.noticeID == "" || j.owner.Withdraw != nil && j.owner.Withdraw(j.noticeID)
		if removed || !j.inline {
			body = j.held + body
		}
		j.noticeID, j.held = "", ""
	}
	if body == "" {
		body = "(no new output)"
	}
	status := j.statusLine()
	if released && j.active() {
		status = "[status: " + j.status + ", user steered]"
	}
	out.Text = line(body, status)
	return out
}

func (r *Registry) Close() {
	r.mu.Lock()
	r.closed = true
	var wait []<-chan struct{}
	for _, j := range r.jobs {
		if j.active() {
			r.cancel(j, "teardown", "")
			wait = append(wait, j.done)
		}
	}
	r.flush()
	for _, done := range wait {
		<-done
	}
	// Closing the job drains its output, not necessarily its workers.
	// cancel starts every group observer under mu, before the wait above.
	r.groups.Wait()
	// Announce removals before releasing listeners so a live view cannot
	// retain dead rows through a reload. forget shortens the table.
	r.mu.Lock()
	for len(r.trackedIDs) > 0 {
		r.forget(r.jobs[r.trackedIDs[0]])
	}
	r.hub.subs = nil
	r.flush()
}

var _ io.Writer = writer{}
