package learn

import (
	"context"
	"dsh-lesson/harness"
)

// Exchange retains structural evidence, never prompt text or tool arguments.
type Exchange struct {
	Roles    []string `json:"roles"`
	Tools    []string `json:"tools"`
	Requests []string `json:"requests"`
}

type Recorder struct {
	Inner harness.Model
	Steps []Exchange
}

// One recorder per sequential conversation. Copy just what the observer needs.
func (r *Recorder) Complete(ctx context.Context, in []harness.Message, defs []harness.ToolDefinition) (harness.Message, error) {
	step := Exchange{}
	for _, m := range in {
		role := m.Role
		if m.ToolCallID != "" {
			role += " · " + m.ToolCallID
		}
		step.Roles = append(step.Roles, role)
	}
	for _, d := range defs {
		step.Tools = append(step.Tools, d.Function.Name)
	}
	out, err := r.Inner.Complete(ctx, in, defs)
	for _, c := range out.ToolCalls {
		step.Requests = append(step.Requests, c.ID+" · "+c.Function.Name)
	}
	r.Steps = append(r.Steps, step)
	return out, err
}
