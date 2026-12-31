package ptc

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"dsh-lesson/harness"
	"dsh-lesson/internal/toolinput"
)

type Call struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Args any    `json:"args"`
}
type Reply struct {
	ID         int               `json:"id"`
	Value      any               `json:"value"`
	Error      string            `json:"error,omitempty"`
	Display    string            `json:"display,omitempty"`
	Image      string            `json:"image,omitempty"`
	Attachment *harness.ImageRef `json:"-"`
}
type Dispatch func(ctx context.Context, calls []Call) ([]Reply, error)
type Owner struct {
	mu      sync.Mutex
	current *realm
}

func (o *Owner) drop() {
	if o.current != nil {
		r := o.current
		o.current = nil
		r.close()
	}
}
func (o *Owner) Close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.drop()
}

// Scope lasts for one outer execution. It must never live on the retained VM.
type Scope struct {
	RootID  string
	Pending map[string]any
}

func (o *Owner) Tool(cfg Config, defs []harness.ToolDefinition, dispatch func(context.Context, *Scope, []Call) ([]Reply, error)) harness.Tool {
	names := make([]string, 0, len(defs))
	for _, d := range defs {
		names = append(names, d.Function.Name)
	}
	return harness.Tool{Definition: cfg.Definition(), RunCallContent: func(ctx context.Context, args map[string]any, id string) harness.ToolOutput {
		scope := &Scope{RootID: id}
		out := o.Run(ctx, cfg, names, args, func(ctx context.Context, calls []Call) ([]Reply, error) { return dispatch(ctx, scope, calls) })
		if scope.Pending != nil && out.Code == "" && !out.IsError && ctx.Err() == nil {
			out.ConcludeTurn = true
			out.Structured = scope.Pending
		}
		return out
	}}
}

func escalation(message string) harness.ToolOutput {
	return harness.ToolOutput{Code: "SANDBOX_ESCALATION_INVALID_ARGUMENT", ErrorName: "SandboxEscalationError", Text: "Error: invalid escalation: " + message, OmitErrorReason: true}
}
func allowance(cfg Config, budget float64) int {
	if budget <= 0 || math.IsNaN(budget) {
		return 0
	}
	return int(math.Floor(min(budget, float64(cfg.MaxTimeoutMS)) / 60000 * float64(cfg.PerMinute)))
}

func (o *Owner) Run(parent context.Context, cfg Config, names []string, args map[string]any, dispatch Dispatch) (out harness.ToolOutput) {
	if issues := Specs[0].Issues(args); issues != "" {
		return toolinput.Invalid(issues)
	}
	if strings.TrimSpace(args["description"].(string)) == "" {
		return toolinput.Invalid("invalid description: expected a non-empty string")
	}
	mode, has := args["sandbox_permissions"].(string)
	why, reason := args["justification"].(string)
	if has && strings.TrimSpace(why) == "" {
		return escalation("sandbox_permissions requires a justification")
	}
	if !has && reason {
		return escalation("justification is only valid together with sandbox_permissions")
	}
	if mode != "" {
		return escalation("the lesson runtime cannot grant wider access")
	}
	budget := float64(min(cfg.TimeoutMS, cfg.MaxTimeoutMS))
	if v, ok := args["timeoutMs"].(float64); ok {
		budget = min(v, float64(cfg.MaxTimeoutMS))
	}
	if budget <= 0 || math.IsNaN(budget) {
		return toolinput.Invalid("invalid timeoutMs: expected a positive finite number")
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	ctx, cancel := context.WithTimeout(parent, time.Duration(math.Ceil(budget))*time.Millisecond)
	defer cancel()
	// An interrupted WASM call invalidates its memory. A later call must never
	// get a half-updated environment or replay work to reconstruct local state.
	keep := false
	defer func() {
		if recover() != nil {
			out = fail("exception", broken.Error())
			keep = false
		}
		if ctx.Err() != nil {
			keep = false
			out = fail("timeout", "execution timed out; retained variables were cleared")
			if parent.Err() != nil {
				out = harness.ToolOutput{Text: "Error: tool call aborted", Code: "ABORTED", ErrorName: "AbortError"}
			}
		}
		if !cfg.Retains() || !keep {
			o.drop()
		}
	}()
	var prior []string
	if o.current != nil {
		prior = o.current.keys
	}
	source, err := compile(args["code"].(string), cfg, prior)
	if err != nil {
		keep = true
		return fail("exception", err.Error())
	}
	if ctx.Err() != nil {
		return
	}
	if o.current == nil {
		o.current, err = newRealm(cfg)
		if err != nil {
			return fail("exception", err.Error())
		}
	}
	r := o.current
	stop := context.AfterFunc(ctx, r.cancel)
	defer stop()
	if ctx.Err() != nil {
		return
	}
	if err := r.start(source, names, cfg); err != nil {
		return fail("exception", err.Error())
	}
	declared := map[string]bool{}
	for _, name := range names {
		declared[name] = true
	}
	limit := allowance(cfg, budget)
	count := 0
	log := ledger{left: cfg.MaxOutputBytes - 2}
	for ctx.Err() == nil {
		f, err := r.poll(cfg.MaxMessageBytes, source)
		if err != nil {
			return log.result("exception", broken.Error())
		}
		for _, part := range f.Output {
			log.add(part, r.images)
		}
		log.truncated = log.truncated || f.Truncated
		if f.Done {
			keep = true
			if f.Error != "" {
				return log.result("exception", f.Error)
			}
			return log.result("", "")
		}
		if len(f.Queue) == 0 {
			// No timers or implicit IO are exposed. An unresolved Promise has no
			// producer until the host cancels or the deadline expires.
			<-ctx.Done()
			return
		}
		if len(f.Queue) > cfg.Pending {
			return log.result("exception", "too many pending calls")
		}
		for i, call := range f.Queue {
			if call.ID != count+i+1 || !declared[call.Name] || dispatch == nil {
				return log.result("exception", "invalid program binding")
			}
		}
		take := min(limit-count, len(f.Queue))
		var replies []Reply
		if take > 0 {
			replies, err = dispatch(ctx, f.Queue[:take])
			if err != nil || len(replies) != take || size(replies) > cfg.MaxMessageBytes {
				return log.result("abort", "tool dispatch failed")
			}
			for i, reply := range replies {
				if reply.ID != count+i+1 {
					return log.result("abort", "invalid tool reply")
				}
				if reply.Attachment != nil && reply.Image != "" {
					r.images[reply.Image] = reply.Attachment
				}
			}
		}
		if take < len(f.Queue) {
			// Refusal is cooperative. Capture initialized locals without resolving
			// or replaying the refused call. An interrupted VM is handled separately.
			if cfg.Retains() && r.invoke("stop", nil, nil) == nil {
				saved, err := r.poll(cfg.MaxMessageBytes, source)
				keep = err == nil && saved.Done
			}
			return log.result("abort", fmt.Sprintf("run_code exceeded its limit of %d tool calls (%d per minute of its timeout); call %d was not dispatched. The run_code program may contain an infinite loop. Check loop termination or split the work into smaller run_code calls.", limit, cfg.PerMinute, limit+1))
		}
		count += take
		if err := r.invoke("settle", replies, nil); err != nil {
			return log.result("exception", broken.Error())
		}
	}
	return
}
