// Package harness implements the course runtime. A delegated run owns a
// fresh, one-level set of children. All children are joined before returning.
package harness

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const MaxChildren = 4

var childName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// One ChildNames belongs to one live parent. Absence means free, false
// means reserved during startup, true means published in that parent.
type ChildNames struct {
	mu   sync.Mutex
	used map[string]bool
}

// Reserve includes outstanding admissions in the uniqueness check. Call
// finish(true) on publication, finish(false) on rollback. It is idempotent.
func (n *ChildNames) Reserve(want *string) (string, func(bool), Code) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.used == nil {
		n.used = make(map[string]bool)
	}
	var name string
	if want != nil {
		name = *want
		if !childName.MatchString(name) || name == "lead" {
			return "", nil, "INVALID_AGENT_NAME"
		}
		if _, taken := n.used[name]; taken {
			return "", nil, "DUPLICATE_AGENT_NAME"
		}
	} else {
		for i := 1; ; i++ {
			name = "agent-" + strconv.Itoa(i)
			if _, taken := n.used[name]; !taken {
				break
			}
		}
	}
	n.used[name] = false
	var once sync.Once
	finish := func(publish bool) {
		once.Do(func() {
			n.mu.Lock()
			defer n.mu.Unlock()
			if publish {
				n.used[name] = true
			} else {
				delete(n.used, name)
			}
		})
	}
	return name, finish, ""
}

type Activation struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}
type SettlementSource struct {
	Kind            string `json:"kind"`
	Form            string `json:"form"`
	SenderSessionID string `json:"senderSessionId"`
	StopReason      string `json:"stopReason"`
	Summary         string `json:"summary"`
}
type ClosingBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}
type Settlement struct {
	Source  SettlementSource `json:"source"`
	Content []ClosingBlock   `json:"content"`
}
type Delegation struct {
	Text        string       `json:"text"`
	Activations []Activation `json:"activations"`
	Notices     []Settlement `json:"notices"`
}

// NewSettlement makes a notice the host can inspect and render in a later
// lead turn. Only a successful final text crosses this boundary. No draft,
// intermediate tool result or provider error body is forwarded.
func NewSettlement(name, answer string, err error) Settlement {
	reason := "completed"
	summary := "Background subagent " + name + " finished. It cannot receive follow-up messages."
	if err != nil {
		reason = "error"
		summary = "Background subagent " + name + " failed before it finished."
		answer = ""
	}
	out := Settlement{
		Source:  SettlementSource{Kind: "subagent-settled", Form: "notice", SenderSessionID: "child-" + name, StopReason: reason, Summary: summary},
		Content: []ClosingBlock{{"text", summary}},
	}
	if answer == "" {
		out.Content = append(out.Content, ClosingBlock{"text", "It left no closing message."})
	} else {
		out.Content = append(out.Content, ClosingBlock{"text", "Its closing message:"}, ClosingBlock{"text", answer})
	}
	return out
}

func (s Settlement) Text() string {
	var lines []string
	for _, block := range s.Content {
		lines = append(lines, block.Text)
	}
	return strings.Join(lines, "\n")
}

// ChildTask is the validated input to a local subagent admission. A nil
// Name asks the owner to choose the next available sibling name.
type ChildTask struct {
	Label  string
	Prompt string
	Name   *string
}

func parseChildTask(args map[string]any) (ChildTask, bool) {
	description, _ := args["description"].(string)
	prompt, _ := args["prompt"].(string)
	if strings.TrimSpace(prompt) == "" || len(prompt) > 4096 || strings.TrimSpace(description) == "" || len(description) > 256 {
		return ChildTask{}, false
	}
	task := ChildTask{Prompt: prompt, Label: description}
	if value, ok := args["name"]; ok {
		name, ok := value.(string)
		if !ok {
			return ChildTask{}, false
		}
		task.Name = &name
		return task, len(args) == 3
	}
	return task, len(args) == 2
}

// Only the parent's tool loop registers children. Only the owning goroutine
// updates activations. The others have immutable inputs and a bounded outbox.
type childGroup struct {
	ctx         context.Context
	worker      Model
	registry    Registry
	rounds      int
	names       ChildNames
	activations []Activation
	done        chan Settlement
	running     sync.WaitGroup
}

// ChildTool shares the input contract without coupling the CLI's batched
// execution to the SDK's per-session queue and persistence.
func ChildTool(description string, start func(context.Context, ChildTask) ToolOutput) Tool {
	return Tool{
		Definition: definition("subagent", description, map[string]any{
			"description": map[string]string{"type": "string", "description": "Short display label"},
			"prompt":      map[string]string{"type": "string", "description": "Task visible to the child"},
			"name":        map[string]string{"type": "string", "description": "Optional unique lower-case name other than lead"},
		}, "description", "prompt"),
		RunContent: func(ctx context.Context, args map[string]any) ToolOutput {
			task, ok := parseChildTask(args)
			if !ok {
				return ToolOutput{Text: "invalid_arguments", Code: "invalid_arguments"}
			}
			return start(ctx, task)
		},
	}
}

func (g *childGroup) tool() Tool {
	const description = "Start a fresh child to query the catalog. Supply a self-contained prompt. The tool returns a receipt. End this turn to receive the child's closing message."
	return ChildTool(description, func(_ context.Context, task ChildTask) ToolOutput {
		if len(g.activations) >= MaxChildren {
			return ToolOutput{Text: "subagent_limit", Code: "subagent_limit"}
		}
		name, finish, code := g.names.Reserve(task.Name)
		if code != "" {
			return ToolOutput{Text: string(code), Code: code}
		}
		defer finish(false)
		if g.ctx.Err() != nil {
			return ToolOutput{Text: "ABORTED", Code: "ABORTED"}
		}
		g.activations = append(g.activations, Activation{"activation", name})
		finish(true)
		g.running.Go(func() {
			draft, err := Run(g.ctx, g.worker, g.registry, nil, task.Prompt, g.rounds)
			// Capacity is MaxChildren and each admission has just one terminal
			// send. Even if the parent exits early, the sender cannot block.
			g.done <- NewSettlement(name, draft.Text, err)
		})
		return ToolOutput{Text: "started subagent " + name}
	})
}

// Delegate runs one admission turn. Each settlement triggers one new lead
// turn in arrival order with delegation disabled. Models must support the
// concurrent calls they receive. The run has no ambient journal or tools.
func Delegate(ctx context.Context, lead, worker Model, prompt string, rounds int) (Delegation, error) {
	if err := ctx.Err(); err != nil {
		return Delegation{}, err
	}
	ctx, cancel := context.WithCancel(ctx)
	children, _ := NewRegistry("")
	g := &childGroup{ctx: ctx, worker: worker, registry: children, rounds: rounds, activations: []Activation{}, done: make(chan Settlement, MaxChildren)}
	defer func() { cancel(); g.running.Wait() }()
	launch, _ := NewSDKRegistry("", g.tool())
	first, err := Run(ctx, lead, launch, nil, prompt, rounds)
	if err != nil {
		return Delegation{}, err
	}
	result := Delegation{Text: first.Text, Activations: g.activations, Notices: []Settlement{}}
	history := first.Messages
	readonly, _ := NewSDKRegistry("")
	for range g.activations {
		var notice Settlement
		select {
		case <-ctx.Done():
			return Delegation{}, ctx.Err()
		case notice = <-g.done:
		}
		if err := ctx.Err(); err != nil {
			return Delegation{}, err
		}
		result.Notices = append(result.Notices, notice)
		turn, err := Run(ctx, lead, readonly, history, notice.Text(), rounds)
		if err != nil {
			return Delegation{}, err
		}
		history = append(history, turn.Messages...)
		result.Text = turn.Text
	}
	return result, nil
}

// ScriptedLead makes the two turns visible even without a model endpoint.
// A worker uses the ordinary Scripted catalog model.
type ScriptedLead struct{}

func (ScriptedLead) Complete(_ context.Context, messages []Message, _ []ToolDefinition) (Message, error) {
	last := messages[len(messages)-1]
	if len(messages) == 1 {
		args, _ := json.Marshal(map[string]string{"name": "price", "description": "Check the price", "prompt": last.Content})
		return assistantCalls(toolCall("delegate-1", "subagent", string(args))), nil
	}
	if last.Role == "tool" {
		return Message{Role: "assistant", Content: last.Content}, nil
	}
	summary, rest, _ := strings.Cut(last.Content, "\n")
	answer, ok := strings.CutPrefix(rest, "Its closing message:\n")
	if !ok {
		answer = summary
	}
	return Message{Role: "assistant", Content: answer}, nil
}
