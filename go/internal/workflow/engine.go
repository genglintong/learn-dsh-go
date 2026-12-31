package workflow

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"

	"dsh-lesson/harness"
	"github.com/fastschema/qjs"
	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/js"
)

//go:embed guest.js
var bootstrap string

var metaHeader = regexp.MustCompile(`^\s*export\s+const\s+meta\b`)

type Request struct {
	ticket                 int
	Seq                    int
	Label, Prompt          string
	Phase, Model, Provider *string
	Schema                 Schema
}
type Child struct {
	ID   string
	Wait func(context.Context) Report
}
type Report struct {
	Completed bool
	Value     any
}
type Hooks struct {
	Start func(context.Context, Request) (Child, error)
	Event func(string, map[string]any)
	Log   func(string, bool)
}
type Result struct {
	Count                         int
	Reason, Code, Error, Rendered string
}

func (r Result) Output(name string, limit int) harness.ToolOutput {
	if r.Reason == "cancelled" {
		return harness.ToolOutput{Text: "Error: tool call aborted", Code: harness.ToolAborted, ErrorName: "AbortError"}
	}
	if r.Code != "" {
		return Failure(r.Code, "workflow run failed: "+r.Error)
	}
	return harness.ToolOutput{Text: Render(name, r.Count, r.Rendered, limit)}
}
func abort() Result                 { return Result{Reason: "cancelled"} }
func fault(code, err string) Result { return Result{Reason: "error", Code: code, Error: err} }

type frame struct {
	Count    int
	Final    *struct{ Code, Error, Rendered string }
	Requests []Request
	Progress []struct {
		Text  string
		Phase bool
	}
}
type answer struct {
	member int
	Seq    int    `json:"seq"`
	Value  any    `json:"value"`
	Code   string `json:"code,omitempty"`
	Error  string `json:"error,omitempty"`
	Failed bool   `json:"-"`
}
type Run struct {
	Input   Input
	config  Config
	vm      *qjs.Runtime
	cancel  context.CancelFunc
	control *qjs.Value
}
type syntax struct{ modules bool }

func (s *syntax) Enter(n js.INode) js.IVisitor {
	switch x := n.(type) {
	case *js.ImportStmt, *js.ExportStmt, *js.ImportMetaExpr:
		s.modules = true
	case *js.LiteralExpr:
		if x.TokenType == js.ImportToken {
			s.modules = true
		}
	}
	return s
}
func (s *syntax) Exit(js.INode) {}

var unavailable = errors.New("workflow environment unavailable")

func Prepare(c Config, values map[string]any) (run *Run, problem harness.ToolOutput) {
	in, problem := c.Decode(values)
	if problem.Code != "" {
		return nil, problem
	}
	if metaHeader.MatchString(in.Script) {
		return nil, Failure("SCRIPT_PARSE", "workflow meta belongs in the meta request field, not the script")
	}
	parsed, err := js.Parse(parse.NewInputString(in.Script), js.Options{Inline: true})
	if err != nil {
		return nil, Failure("SCRIPT_PARSE", "workflow script does not parse: invalid JavaScript")
	}
	check := new(syntax)
	js.Walk(check, parsed)
	if check.modules {
		return nil, Failure("SCRIPT_PARSE", "workflow script does not parse: modules are unavailable")
	}
	if c.Provider == "" || c.Provider != strings.TrimSpace(c.Provider) {
		return nil, Failure("INVALID_ARGUMENT", "workflow subagentProvider must be a non-empty normalized string")
	}
	if c.Provider != "spawn" {
		return nil, Failure("AGENT_START", fmt.Sprintf("no subagent provider registered for %q", c.Provider))
	}
	ctx, cancel := context.WithCancel(context.Background())
	vm, err := qjs.New(qjs.Option{Context: ctx, CloseOnContextDone: true, DisableFilesystem: true, Stdout: io.Discard, Stderr: io.Discard, MemoryLimit: 64 << 20, MaxStackSize: 512 << 10})
	if err != nil {
		cancel()
		return nil, Failure("RUN_FAILED", unavailable.Error())
	}
	r := &Run{Input: in, config: c, cancel: cancel, vm: vm}
	defer func() {
		if recover() != nil {
			problem = Failure("SCRIPT_PARSE", "workflow script does not parse")
			run = nil
		}
		if run == nil {
			r.Close()
		}
	}()
	r.control, err = vm.Eval("workflow.js", qjs.Code(bootstrap))
	if err != nil {
		return nil, Failure("RUN_FAILED", unavailable.Error())
	}
	cfg := map[string]any{"script": in.Script, "items": c.MaxItems}
	if in.Args != nil {
		cfg["args"] = in.Args
	}
	if err := r.call("prepare", cfg); err != nil {
		return nil, Failure("SCRIPT_PARSE", "workflow script does not parse: invalid JavaScript")
	}
	return r, harness.ToolOutput{}
}

func (r *Run) Close() { r.vm.Close(); r.cancel() }
func (r *Run) call(method string, input any) error {
	raw, err := json.Marshal(input)
	if err != nil {
		return unavailable
	}
	arg := r.vm.Context().NewString(string(raw))
	defer arg.Free()
	value, err := r.control.InvokeJS(method, arg)
	if err != nil {
		return err
	}
	value.Free()
	return nil
}

// Only meter time spent running synchronous guest work. A model request may
// legitimately take much longer. The outer context governs the whole run.
func (r *Run) advance(a *answer) (f frame, err error) {
	timer := time.AfterFunc(time.Duration(r.config.SyncMS)*time.Millisecond, r.cancel)
	defer func() {
		if recover() != nil {
			err = unavailable
		}
		if !timer.Stop() {
			err = errors.New("workflow script execution timed out")
		}
	}()
	if a == nil {
		err = r.call("start", nil)
	} else {
		err = r.call("reply", a)
	}
	if err != nil {
		return f, unavailable
	}
	tick, err := r.vm.Eval("tick.js", qjs.Code("void 0"))
	if err != nil {
		return f, unavailable
	}
	tick.Free()
	v, err := r.control.InvokeJS("take")
	if err != nil {
		return f, unavailable
	}
	defer v.Free()
	raw := v.String()
	if len(raw) > 64<<20 || json.Unmarshal([]byte(raw), &f) != nil {
		return f, unavailable
	}
	return f, nil
}

// A rejected request still has a promise to settle, but it never gets a
// member number, a place in the FIFO or a share of the lifetime quota.
type admissions struct {
	seen, started, limit int
}

func (a *admissions) reserve(req Request) (Request, *answer) {
	a.seen++
	reject := func(code, why string) (Request, *answer) {
		return Request{}, &answer{Seq: req.Seq, Code: code, Error: why}
	}
	if req.Seq != a.seen || req.Prompt == "" {
		return reject("INVALID_ARGUMENT", "invalid child request")
	}
	if req.Schema != nil && !Supported(req.Schema) {
		return reject("UNSUPPORTED_SCHEMA", "agent() schema is outside the supported subset")
	}
	if a.started >= a.limit {
		return reject("AGENT_CAP", fmt.Sprintf("this run reached its total agent cap (%d)", a.limit))
	}
	a.started++
	req.ticket, req.Seq = req.Seq, a.started
	return req, nil
}

func (r *Run) Drive(parent context.Context, h Hooks) (out Result) {
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(ctx, r.cancel)
	slots := r.config.Slots()
	var queue []Request
	live := map[int]bool{}
	replies := make(chan answer)
	var childWG sync.WaitGroup
	emit := func(kind string, row map[string]any) {
		if h.Event != nil {
			h.Event(kind, row)
		}
	}
	end := func(seq int, status string) {
		delete(live, seq)
		emit("agent-end", map[string]any{"seq": seq, "outcome": status})
	}
	defer func() {
		stop()
		cancel()
		childWG.Wait()
		for seq := range live {
			end(seq, "cancelled")
		}
		if parent.Err() != nil {
			out = abort()
		}
	}()
	launch := func(req Request) *answer {
		reject := func(code, msg string) *answer { return &answer{Seq: req.ticket, Code: code, Error: msg} }
		if h.Start == nil {
			return reject("AGENT_START", "agent() could not start a child")
		}
		child, err := h.Start(ctx, req)
		if err != nil {
			return reject("AGENT_START", "agent() could not start a child: "+err.Error())
		}
		row := map[string]any{"seq": req.Seq, "childId": child.ID, "label": req.Label}
		if req.Phase != nil {
			row["phase"] = *req.Phase
		}
		live[req.Seq] = true
		emit("agent-start", row)
		childWG.Add(1)
		go func() {
			defer childWG.Done()
			result := child.Wait(ctx)
			message := answer{member: req.Seq, Seq: req.ticket, Value: result.Value, Failed: !result.Completed}
			if message.Failed {
				message.Value = nil
			}
			select {
			case replies <- message:
			case <-ctx.Done():
			}
		}()
		return nil
	}

	quota := admissions{limit: r.config.MaxTotal}
	var rejected []*answer
	var response *answer
	for ctx.Err() == nil {
		f, err := r.advance(response)
		if err != nil {
			return fault("RUN_FAILED", err.Error())
		}
		for _, p := range f.Progress {
			if h.Log != nil {
				h.Log(p.Text, p.Phase)
			}
		}
		for _, raw := range f.Requests {
			req, denial := quota.reserve(raw)
			if denial != nil {
				if denial.Code == "INVALID_ARGUMENT" {
					return fault(denial.Code, denial.Error)
				}
				rejected = append(rejected, denial)
				continue
			}
			queue = append(queue, req)
		}
		if f.Final != nil {
			if f.Final.Code != "" {
				return fault(f.Final.Code, f.Final.Error)
			}
			if f.Count != quota.seen || !json.Valid([]byte(f.Final.Rendered)) {
				return fault("RESULT_UNSERIALIZABLE", "workflow result is not JSON")
			}
			return Result{Reason: "completed", Count: quota.started, Rendered: f.Final.Rendered}
		}
		response = nil
		for len(queue) > 0 && len(live) < slots && ctx.Err() == nil {
			req := queue[0]
			queue = queue[1:]
			response = launch(req)
			if response != nil {
				break
			}
		}
		if response != nil {
			continue
		}
		if len(rejected) != 0 {
			response, rejected = rejected[0], rejected[1:]
			continue
		}
		select {
		case <-ctx.Done():
			return abort()
		case a := <-replies:
			if ctx.Err() != nil {
				return abort()
			}
			state := "completed"
			if a.Failed {
				state = "failed"
			}
			end(a.member, state)
			response = &a
		}
	}
	return abort()
}
