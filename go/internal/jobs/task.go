package jobs

import (
	"context"
	"dsh-lesson/harness"
	"time"
)

// Task decouples the job controller from an OS subprocess. Open runs exactly
// once after admission. Run owns all its children until cleanup completes.
type Task struct {
	Seed                    Seed
	Produce                 func(context.Context, Handle) Outcome
	ID, RootID, Kind, Label string
	Open                    func()
	Run                     func(context.Context, func(string, bool)) Outcome
}
type Outcome struct{ Status, Detail, Result string }

func (r *Registry) Start(parent context.Context, owner Owner, t Task) (string, harness.ToolOutput) {
	r.mu.Lock()
	defer r.flush()
	if r.closed || parent.Err() != nil {
		return "", aborted()
	}
	if t.Kind == "" || t.Label == "" || (t.Run == nil) == (t.Produce == nil) {
		return "", jobError("JOB_START_FAILED", "invalid job producer")
	}
	if _, issue := r.admit(Command{Owner: owner, Background: true}); issue != nil {
		return "", *issue
	}
	id := registeredID(t.Kind)
	for r.jobs[id] != nil {
		id = registeredID(t.Kind)
	}
	ctx, cancel := context.WithCancel(parent)
	j := &job{owner: owner, id: id, kind: t.Kind, label: t.Label, callID: t.ID, rootID: t.RootID, taskCancel: cancel, status: "running", started: time.Now().UnixMilli(), done: make(chan struct{}), background: true, tracked: true}
	if t.Open != nil {
		t.Open()
	}
	if err := j.record(); err != nil {
		cancel()
		return "", jobError("JOB_START_FAILED", "job registration failed")
	}
	r.jobs[id] = j
	r.registered(j, t.Seed)
	r.order = append(r.order, id)
	go r.executeTask(ctx, j, t)
	return id, harness.ToolOutput{}
}

// Seed contains output written while opening. It belongs to the first
// snapshot and must not cause progress or output before registration.
type Seed struct {
	Progress string
	Chunks   []Chunk
}
type Handle struct {
	registry *Registry
	job      *job
}

func (h Handle) UpdateProgress(line string) {
	r, j := h.registry, h.job
	r.mu.Lock()
	defer r.flush()
	if !j.active() {
		return
	}
	j.progress = line
	r.publish(j, "progress")
}
func (h Handle) Append(text, channel string) {
	r, j := h.registry, h.job
	r.mu.Lock()
	defer r.flush()
	if !j.active() || text == "" {
		return
	}
	if channel != "log" {
		j.buffer.push(channel == "stderr", []byte(text), r.cfg.Retain)
	}
	r.report(j, Chunk{Text: text, Channel: channel})
}
func (h Handle) Log(text string, phase bool) {
	if phase {
		h.UpdateProgress(text)
		text = "▸ " + text
	}
	h.Append(text+"\n", "log")
}
func (h Handle) produce(ctx context.Context, t Task) (out Outcome) {
	defer func() {
		if recover() != nil {
			out = Outcome{Status: "failed", Detail: "job producer failed"}
		}
	}()
	if t.Produce != nil {
		return t.Produce(ctx, h)
	}
	return t.Run(ctx, h.Log)
}
func (r *Registry) executeTask(ctx context.Context, j *job, t Task) {
	out := (Handle{r, j}).produce(ctx, t)
	r.mu.Lock()
	defer r.flush()
	if j.cause == "" {
		j.cause = "producer"
	}
	if ctx.Err() != nil || out.Status == "killed" {
		j.status, j.detail = "killed", ""
	} else if out.Status == "completed" {
		j.status, j.detail = "completed", out.Detail
		j.result = out.Result
	} else {
		j.status, j.detail = "failed", out.Detail
	}
	j.taskCancel()
	r.finish(j)
}
