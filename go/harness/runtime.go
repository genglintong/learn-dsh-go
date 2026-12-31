package harness

import (
	"context"
	"slices"
	"strconv"
	"strings"
)

type Code string

func (code Code) Error() string { return string(code) }

type ProviderError struct {
	Code         string
	Detail       string
	Status       int
	RetryAfterMs float64
}

func (failure *ProviderError) Error() string { return failure.Detail }

type Message struct {
	Role                  string                  `json:"role"`
	Content               string                  `json:"content"`
	ToolCalls             []ToolCall              `json:"tool_calls,omitempty"`
	ToolCallID            string                  `json:"tool_call_id,omitempty"`
	IsError               bool                    `json:"is_error,omitempty"`
	Blocks                []AssistantBlock        `json:"assistant_blocks,omitempty"`
	ReplayModel           string                  `json:"assistant_replay_model,omitempty"`
	SDKContext            bool                    `json:"sdk_context,omitempty"`
	SDKUnsupportedContent string                  `json:"-"`
	UserBlocks            []string                `json:"user_text_blocks,omitempty"`
	UserContent           []UserBlock             `json:"user_content_blocks,omitempty"`
	ToolContent           []UserBlock             `json:"tool_content_blocks,omitempty"`
	OffloadedImages       []int                   `json:"-"`
	SystemSeq             int                     `json:"-"`
	Developer             *DeveloperMessage       `json:"-"`
	Usage                 *TokenUsage             `json:"-"`
	MaxTokensReached      bool                    `json:"-"`
	Stream                []AssistantStreamRecord `json:"-"`
}

// AssistantBlock retains native provider ordering, while the loop still reads
// text and tool calls through their existing projections.
type AssistantBlock struct {
	Type      string  `json:"type"`
	Text      string  `json:"text,omitempty"`
	CallID    string  `json:"call_id,omitempty"`
	Signature *string `json:"signature,omitempty"`
}

type Event struct {
	Seq        int         `json:"seq"`
	Type       string      `json:"type"`
	Round      int         `json:"round,omitempty"`
	Tool       string      `json:"tool,omitempty"`
	CallID     string      `json:"callId,omitempty"`
	Text       string      `json:"text,omitempty"`
	Code       Code        `json:"code,omitempty"`
	ToolOutput *ToolOutput `json:"-"`
}

func (message Message) InputBlocks() []UserBlock {
	if message.Role == "tool" {
		return message.ToolContent
	}
	return message.UserContent
}

type Result struct {
	Text   string  `json:"text"`
	Events []Event `json:"events"`
}

type Model interface {
	Complete(context.Context, []Message, []ToolDefinition) (Message, error)
}

func MaxRounds(value string) (int, error) {
	if value == "" {
		return 4, nil
	}
	if strings.Trim(value, "0123456789") != "" {
		return 0, Code("invalid_config")
	}
	rounds, err := strconv.Atoi(value)
	if err != nil || rounds < 1 || rounds > 20 {
		return 0, Code("invalid_config")
	}
	return rounds, nil
}

type Draft struct {
	Result
	Messages []Message
}

type Observer func(Event) error

func Run(ctx context.Context, model Model, registry Registry, history []Message, prompt string, maxRounds int) (Draft, error) {
	return runObserved(ctx, model, registry, history, prompt, maxRounds, nil, nil, 0, nil)
}

type SDKStepInput struct {
	// A new step may adopt a pending selection. Attempts within the step
	// keep the same adapter, including retries after a transport failure.
	Model        Model
	BeforePrompt []Message
	AfterPrompt  []Message
	Prompt       *Message
	History      []Message
	SystemEdits  []SystemEdit
	Registry     *Registry
}

type SystemEdit struct {
	Target  int
	Message Message
}

type SDKRequestInput struct {
	ToolHistory ToolHistory
	Developer   *Message
}

func runObserved(ctx context.Context, model Model, registry Registry, history []Message, prompt string, maxRounds int, observe Observer, assistant func(int, Message) error, toolParallelism int, sdk *SDKTurn) (Draft, error) {
	if sdk == nil && strings.TrimSpace(prompt) == "" {
		return Draft{}, Code("invalid_prompt")
	}
	messages := append([]Message(nil), history...)
	// Compaction can replace the request history while this turn is still open.
	var turnMessages []Message
	appendMessages := func(added ...Message) {
		messages = append(messages, added...)
		turnMessages = append(turnMessages, added...)
	}
	var events []Event
	emit := func(event Event) error {
		event.Seq = len(events) + 1
		if observe != nil {
			if err := observe(event); err != nil {
				return err
			}
		}
		events = append(events, event)
		return nil
	}
	if err := emit(Event{Type: "turn.started"}); err != nil {
		return Draft{}, err
	}
	// A stopping listener can steer the current turn. Check the inbox on
	// both sides: an earlier message already owns the next step.
	continueTurn := func(lastRound bool) (bool, error) {
		if sdk == nil || sdk.PendingStepInput == nil {
			return false, nil
		}
		if sdk.PendingStepInput() {
			return true, nil
		}
		if sdk.TurnStopping != nil {
			if err := sdk.TurnStopping(lastRound); err != nil {
				return false, err
			}
			return sdk.PendingStepInput(), nil
		}
		return false, nil
	}
	for round := 1; round <= maxRounds; round++ {
		if err := emit(Event{Type: "model.request", Round: round}); err != nil {
			return Draft{}, err
		}
		var input SDKStepInput
		if sdk != nil && sdk.StepInput != nil {
			input = sdk.StepInput()
		}
		if input.Model != nil {
			model = input.Model
		}
		if input.History != nil {
			messages = input.History
		}
		for _, edit := range input.SystemEdits {
			index := slices.IndexFunc(messages, func(message Message) bool {
				return message.Role == "system" && message.SystemSeq == edit.Target
			})
			if index < 0 {
				return Draft{}, Code("session_corrupt")
			}
			messages[index] = edit.Message
		}
		appendMessages(input.BeforePrompt...)
		if round == 1 {
			if input.Prompt == nil {
				if strings.TrimSpace(prompt) == "" {
					return Draft{}, Code("invalid_prompt")
				}
				input.Prompt = &Message{Role: "user", Content: prompt}
			}
			appendMessages(*input.Prompt)
		}
		appendMessages(input.AfterPrompt...)
		stepRegistry := registry
		if input.Registry != nil {
			stepRegistry = *input.Registry
		}
		var developer *Message
		complete := model.Complete
		if sdk != nil && sdk.BeforeModel != nil {
			complete = func(ctx context.Context, requestMessages []Message, tools []ToolDefinition) (Message, error) {
				input, err := sdk.BeforeModel(tools)
				if err != nil {
					return Message{}, err
				}
				if input.Developer != nil {
					developer = input.Developer
				}
				if developer != nil {
					requestMessages = append(slices.Clone(requestMessages), *developer)
				}
				return BindMessagesToolHistory(model, input.ToolHistory).Complete(ctx, requestMessages, tools)
			}
		}
		var answer Message
		definitions := stepRegistry.Definitions()
		for {
			var err error
			answer, err = complete(ctx, messages, definitions)
			if err == nil {
				break
			}
			if sdk == nil || sdk.RetryModel == nil {
				return Draft{}, err
			}
			action, retryErr := sdk.RetryModel(err)
			if retryErr != nil {
				return Draft{}, retryErr
			}
			if !action.Retry {
				return Draft{}, err
			}
			if action.History != nil {
				messages = action.History
				developer = nil
			}
		}
		if (round < maxRounds || assistant != nil) && !validCalls(answer.ToolCalls) {
			return Draft{}, Code("invalid_model_response")
		}
		if assistant != nil {
			if err := assistant(round, answer); err != nil {
				return Draft{}, err
			}
		}
		if developer != nil {
			messages = append(messages, *developer)
		}
		appendMessages(answer)
		if len(answer.ToolCalls) == 0 {
			if more, err := continueTurn(round == maxRounds); err != nil {
				return Draft{}, err
			} else if more && round < maxRounds {
				continue
			}
			if err := emit(Event{Type: "turn.completed"}); err != nil {
				return Draft{}, err
			}
			return Draft{Result{Text: answer.Content, Events: events}, turnMessages}, nil
		}
		if round == maxRounds {
			break
		}
		start := func(call ToolCall) error {
			return emit(Event{Type: "tool.request", Round: round, Tool: call.Function.Name, CallID: call.ID})
		}
		concluded := false
		type postResult struct {
			call   ToolCall
			code   Code
			failed bool
			hints  []string
		}
		var contexts []postResult
		settle := func(call ToolCall, result toolOutcome) error {
			var hints []string
			// The incoming result owns repeat detection, even if review replaces the receipt.
			observed := postResult{call: call, code: result.code, failed: result.code != "" || result.detail != nil && result.detail.IsError}
			accepted := true
			// Only the coordinator commits results. Even if bodies finish out of
			// order, each decision and its context belong to the matching call.
			if sdk != nil && sdk.AfterTool != nil && ctx.Err() == nil {
				text := result.text
				if result.detail != nil && result.detail.Blocks != nil {
					var projected strings.Builder
					for _, b := range result.detail.Blocks {
						if b.Type == "text" && b.Text != nil {
							projected.WriteString(*b.Text)
						}
					}
					text = projected.String()
				}
				review, err := sdk.AfterTool(ctx, call, text)
				if err != nil {
					return err
				}
				if out := review.Replacement; out != nil {
					accepted = false
					result = toolOutcome{text: out.Text, code: out.Code, detail: out}
				}
				hints = review.Context
				if ctx.Err() != nil {
					result = result.onCancel()
				}
			}
			// Both the journal and next model request see the same accepted
			// content. Post-tool refusals must not create recovery files.
			if accepted && sdk != nil && sdk.FormatTool != nil && ctx.Err() == nil {
				out := ToolOutput{Text: result.text, Code: result.code}
				if result.detail != nil {
					out = *result.detail
				}
				out = sdk.FormatTool(call, out)
				out.Page = nil
				result = toolOutcome{text: out.Text, code: out.Code, detail: &out}
				if ctx.Err() != nil {
					result = result.onCancel()
				}
			}

			event := Event{Type: "tool.result", Round: round, Tool: call.Function.Name, CallID: call.ID, Text: result.text, Code: result.code,
				ToolOutput: result.detail}
			if err := emit(event); err != nil {
				return err
			}
			if len(hints) != 0 || sdk != nil && sdk.ObserveTool != nil {
				observed.hints = slices.Clone(hints)
				contexts = append(contexts, observed)
			}
			message := Message{Role: "tool", Content: result.text, ToolCallID: call.ID, IsError: result.code != ""}
			if result.detail != nil {
				message.ToolContent = result.detail.Blocks
				message.IsError = message.IsError || result.detail.IsError
				concluded = concluded || result.detail.ConcludeTurn
			}
			appendMessages(message)
			return nil
		}
		if toolParallelism != 0 {
			err := executeToolBatch(ctx, stepRegistry, answer.ToolCalls, toolParallelism, start, settle, sdk.BeforeTool)
			// Never allow a hint to precede a later result from this batch.
			for _, res := range contexts {
				if sdk.ObserveTool != nil {
					if queueErr := sdk.ObserveTool(res.call, res.code, res.failed); queueErr != nil {
						return Draft{}, queueErr
					}
				}
				if sdk.ToolContext != nil && len(res.hints) > 0 {
					if queueErr := sdk.ToolContext(res.hints); queueErr != nil {
						return Draft{}, queueErr
					}
				}
			}
			if err != nil {
				return Draft{}, err
			}
		} else {
			for _, call := range answer.ToolCalls {
				if err := start(call); err != nil {
					return Draft{}, err
				}
				text, code := stepRegistry.Dispatch(call)
				if err := settle(call, toolOutcome{text: text, code: code}); err != nil {
					return Draft{}, err
				}
			}
		}
		if concluded {
			if more, err := continueTurn(false); err != nil {
				return Draft{}, err
			} else if more {
				continue
			}
			if err := emit(Event{Type: "turn.completed"}); err != nil {
				return Draft{}, err
			}
			return Draft{Result{Text: answer.Content, Events: events}, turnMessages}, nil
		}
	}
	return Draft{}, Code("round_limit")
}

func validCalls(calls []ToolCall) bool {
	seen := make(map[string]bool, len(calls))
	for _, call := range calls {
		if call.ID == "" || call.Function.Name == "" || call.Type != "function" || seen[call.ID] {
			return false
		}
		seen[call.ID] = true
	}
	return true
}
