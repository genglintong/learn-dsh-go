package main

import (
	"context"
	"dsh-lesson/harness"
	"dsh-lesson/internal/jobs"
	"dsh-lesson/internal/workflow"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Only this activation gets a schema and caller delivery. The child catalog
// is still continuable, but reopening it must not resubmit an old result.
type workflowMember struct {
	route            sdkRequestContext
	ctx              context.Context
	child            *sdkSession
	schema, captured workflow.Schema
}

func (s *sdkSession) activeContext() sdkRequestContext {
	if s.child != nil && s.child.flow != nil {
		return s.child.flow.route
	}
	if c := s.choice.Load(); c != nil {
		return c.route
	}
	return s.runtime.requestContext
}
func (s *sdkSession) activeModel() string {
	if s.child != nil && s.child.flow != nil {
		return s.child.flow.route.Model
	}
	if c := s.choice.Load(); c != nil {
		return c.route.Model
	}
	return s.runtime.model
}

func (s *sdkSession) structuredMember() *workflowMember {
	if s.child == nil || s.child.flow == nil || s.child.flow.schema == nil {
		return nil
	}
	return s.child.flow
}
func (m *workflowMember) tool() harness.Tool { return workflow.Capture(m.schema) }
func (s *sdkSession) structuredGate(prior harness.SDKToolGate, pending func() bool) harness.SDKToolGate {
	m := s.structuredMember()
	if m == nil {
		return prior
	}
	return func(ctx context.Context, call harness.ToolCall, args map[string]any) (*harness.ToolOutput, error) {
		if m.captured != nil || (pending != nil && pending()) {
			return &harness.ToolOutput{Text: "Error: structured output already recorded: the run is complete, so `" + call.Function.Name + "` is not executed", IsError: true}, nil
		}
		if prior != nil {
			return prior(ctx, call, args)
		}
		return nil, nil
	}
}
func (s *sdkSession) captureStructured(call harness.ToolCall, msg harness.Message, detail *harness.ToolOutput) {
	m := s.structuredMember()
	if m == nil || m.captured != nil || msg.IsError || detail == nil || !detail.ConcludeTurn || detail.Structured == nil {
		return
	}
	if (call.Function.Name == "structured_output" || s.programsEnabled()) && workflow.Check(m.schema, detail.Structured, "") == "" {
		m.captured = detail.Structured
	}
}
func (m *workflowMember) wait(ctx context.Context) workflow.Report {
	c := m.child.child
	select {
	case <-ctx.Done():
		<-c.settled
		return workflow.Report{}
	case <-c.settled:
	}
	if c.reason != "completed" {
		return workflow.Report{}
	}
	if m.schema != nil {
		return workflow.Report{Completed: m.captured != nil, Value: m.captured}
	}
	return workflow.Report{Completed: true, Value: c.answer}
}
func (s *sdkSession) startWorkflowChild(ctx context.Context, name string, req workflow.Request) (workflow.Child, error) {
	target := s.activeModel()
	if req.Model != nil {
		target = *req.Model
	}
	route, err := requestContext(s.routeOwner().provider, target)
	if err != nil || strings.TrimSpace(target) == "" {
		return workflow.Child{}, errors.New("invalid model selection")
	}
	if s.routeOwner().provider == "deepseek-account" {
		s.routeOwner().accountContext(&route)
	} else if s.routeOwner().official != nil {
		s.routeOwner().officialContext(&route)
	}
	member := &workflowMember{ctx: ctx, schema: req.Schema, route: route}
	task := harness.ChildTask{Label: fmt.Sprintf("%s child %d", name, req.Seq), Prompt: req.Prompt}
	if req.Provider != nil && *req.Provider != s.routeOwner().provider {
		return workflow.Child{}, errors.New("requested model route is unavailable")
	}
	out := s.spawnOwned(ctx, task, "spawn", member)
	if out.Code != "" || member.child == nil {
		return workflow.Child{}, errors.New(string(out.Code))
	}
	return workflow.Child{ID: member.child.id, Wait: member.wait}, nil
}

type workflowRecord struct {
	session *sdkSession
	id      string
	active  bool
}

func (s *sdkSession) recordWorkflow(run *workflow.Run, nested bool) *workflowRecord {
	rec := &workflowRecord{session: s, id: sdkRequestUUID(), active: !nested}
	rec.write("run-start", map[string]any{"name": run.Input.Name})
	return rec
}
func (r *workflowRecord) write(kind string, data map[string]any) {
	if r.active {
		data["runId"] = r.id
		if r.session.event("tool-workflow/"+kind, data) != nil {
			r.active = false
		}
	}
}
func (r *workflowRecord) execute(ctx context.Context, run *workflow.Run, log func(string, bool)) workflow.Result {
	h := workflow.Hooks{Start: func(ctx context.Context, req workflow.Request) (workflow.Child, error) {
		return r.session.startWorkflowChild(ctx, run.Input.Name, req)
	}, Event: func(kind string, row map[string]any) {
		r.write(kind, row)
		if log == nil {
			return
		}
		if kind == "agent-start" {
			log(fmt.Sprintf("agent #%v %v started", row["seq"], row["label"]), false)
		}
		if kind == "agent-end" {
			log(fmt.Sprintf("agent #%v %v", row["seq"], row["outcome"]), false)
		}
	}, Log: log}
	result := run.Drive(ctx, h)
	run.Close()
	r.write("run-end", map[string]any{"stopReason": result.Reason})
	return result
}

func (s *sdkSession) scheduleWorkflow(ctx context.Context, run *workflow.Run, id string) harness.ToolOutput {
	name := run.Input.Name
	owner := jobs.Owner{ID: s.id, Record: s.event, Deliver: s.sendJobNotice, Withdraw: s.withdrawJobNotice, UserInput: s.jobInput}
	var rec *workflowRecord
	root, nested := ctx.Value(programParent{}).(string)
	if !nested {
		root = id
	}
	job, issue := s.runtime.jobs.Start(s.runtime.ctx, owner, jobs.Task{
		ID: id, RootID: root, Kind: "workflow", Label: name,
		Open: func() { rec = s.recordWorkflow(run, nested) },
		Run: func(ctx context.Context, log func(string, bool)) jobs.Outcome {
			result := rec.execute(ctx, run, log)
			switch result.Reason {
			case "completed":
				return jobs.Outcome{Status: "completed", Detail: workflow.Count(result.Count), Result: workflow.Render(name, result.Count, result.Rendered, s.runtime.workflow.MaxResultChars)}
			case "cancelled":
				return jobs.Outcome{Status: "killed"}
			default:
				return jobs.Outcome{Status: "failed", Detail: result.Error}
			}
		},
	})
	if issue.Code != "" {
		run.Close()
		return issue
	}
	return harness.ToolOutput{ProgramValue: workflow.Schema{"kind": "background", "jobId": job, "runId": rec.id}, Text: "workflow \"" + name + "\" started in the background as job " + job + ". Its return value arrives with the completion notice; check on it with job_output, stop it with job_kill."}
}

func (s *sdkSession) workflowTool() harness.Tool {
	cfg := s.runtime.workflow
	return harness.Tool{Definition: cfg.Definition(), RunCallContent: func(ctx context.Context, values map[string]any, id string) harness.ToolOutput {
		run, err := workflow.Prepare(cfg, values)
		if run == nil {
			return err
		}
		if run.Input.Background {
			return s.scheduleWorkflow(ctx, run, id)
		}
		_, nested := ctx.Value(programParent{}).(string)
		rec := s.recordWorkflow(run, nested)
		result := rec.execute(ctx, run, nil)
		out := result.Output(run.Input.Name, cfg.MaxResultChars)
		if nested && result.Reason == "completed" {
			out.ProgramValue = workflow.Schema{"kind": "foreground", "runId": rec.id, "agentsStarted": result.Count, "result": json.RawMessage(result.Rendered)}
		}
		return out
	}}
}
