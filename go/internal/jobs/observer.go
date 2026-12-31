package jobs

import (
	"context"
	"errors"
	"slices"
	"time"
)

var (
	ErrMissing = errors.New("JOB_NOT_FOUND")
	ErrForeign = errors.New("JOB_FOREIGN_SESSION")
	ErrActive  = errors.New("cannot remove a running job")
	ErrOffset  = errors.New("offset must be a non-negative safe integer")
)

type OutputView struct {
	Total    int64 `json:"total"`
	Earliest int64 `json:"earliest"`
}
type JobView struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Label      string     `json:"label"`
	Owner      string     `json:"owner,omitempty"`
	Status     string     `json:"status"`
	Progress   string     `json:"progress,omitempty"`
	Detail     string     `json:"detail,omitempty"`
	StartedAt  int64      `json:"startedAt"`
	FinishedAt int64      `json:"finishedAt,omitempty"`
	Output     OutputView `json:"output"`
}
type JobRead struct {
	OutputRead
	Result string  `json:"result,omitempty"`
	Job    JobView `json:"job"`
}

func (j *job) view() JobView {
	return JobView{ID: j.id, Kind: j.kind, Label: j.label, Owner: j.owner.ID, Status: j.status, Progress: j.progress, Detail: j.detail, StartedAt: j.started, FinishedAt: j.finished, Output: OutputView{j.ring.total, j.ring.earliest}}
}
func (r *Registry) accessible(caller, id string) (*job, error) {
	j := r.jobs[id]
	if j == nil || !j.tracked {
		return nil, ErrMissing
	}
	if j.owner.ID != "" && j.owner.ID != caller {
		return nil, ErrForeign
	}
	return j, nil
}
func (r *Registry) View(caller, id string) (JobView, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	j, err := r.accessible(caller, id)
	if err != nil {
		return JobView{}, err
	}
	return j.view(), nil
}
func (r *Registry) Snapshots(caller string) []JobView {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []JobView{}
	for _, id := range r.trackedIDs {
		if j, e := r.accessible(caller, id); e == nil {
			out = append(out, j.view())
		}
	}
	return out
}

// ReadAt belongs to a viewer. It cannot acknowledge a notice or change the
// model's cursor. Offsets are byte positions representable by both runtimes.
func (r *Registry) ReadAt(caller, id string, offset int64) (OutputRead, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	j, err := r.accessible(caller, id)
	if err != nil {
		return OutputRead{}, err
	}
	if offset < 0 || offset > 1<<53-1 {
		return OutputRead{}, ErrOffset
	}
	return j.ring.readFrom(offset), nil
}

// Consume is the low-level consuming read. Model-facing tools additionally
// arbitrate their pending notices through Registry.Read.
func (r *Registry) Consume(caller, id string) (JobRead, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	j, err := r.accessible(caller, id)
	if err != nil {
		return JobRead{}, err
	}
	data := j.ring.readFrom(j.cursor)
	value := j.result
	j.read()
	return JobRead{data, value, j.view()}, nil
}

func (r *Registry) Wait(ctx context.Context, caller, id string, limit time.Duration) (JobView, error) {
	r.mu.Lock()
	j, err := r.accessible(caller, id)
	if err != nil {
		r.mu.Unlock()
		return JobView{}, err
	}
	if !j.active() || limit <= 0 {
		v := j.view()
		r.mu.Unlock()
		return v, nil
	}
	j.waiters++
	r.mu.Unlock()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	case <-j.done:
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	j.waiters--
	if ctx.Err() != nil {
		return JobView{}, ctx.Err()
	}
	return j.view(), nil
}
func (r *Registry) Remove(caller, id string) error {
	r.mu.Lock()
	defer r.flush()
	j, err := r.accessible(caller, id)
	if err != nil {
		return err
	}
	if j.active() {
		return ErrActive
	}
	r.forget(j)
	return nil
}
func (r *Registry) forget(j *job) {
	delete(r.jobs, j.id)
	r.order = slices.DeleteFunc(r.order, func(id string) bool { return id == j.id })
	r.trackedIDs = slices.DeleteFunc(r.trackedIDs, func(id string) bool { return id == j.id })
	r.publish(j, "removed")
}
func (r *Registry) report(j *job, c Chunk) {
	if j.ring.append(c, r.cfg.Retain) {
		r.publish(j, "output")
	}
}
func (r *Registry) registered(j *job, seed Seed) {
	j.owner.Scopes = slices.Clone(j.owner.Scopes)
	j.settledLimit = r.cfg.SettledRetain
	j.progress = seed.Progress
	for _, c := range seed.Chunks {
		j.ring.append(c, r.cfg.Retain)
		if c.Channel != "log" {
			j.buffer.push(c.Channel == "stderr", []byte(c.Text), r.cfg.Retain)
		}
	}
	if j.tracked {
		r.trackedIDs = append(r.trackedIDs, j.id)
	}
	r.publish(j, "registered")
}
