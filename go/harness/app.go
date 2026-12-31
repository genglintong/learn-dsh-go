package harness

import (
	"context"
	"errors"
	"strings"
)

type App struct {
	Model                Model
	Registry             Registry
	Journal              Journal
	Session              string
	Rounds               int
	MaxParallelToolCalls int
	Audit                bool
}

func (app App) Run(ctx context.Context, prompt, session string) (Result, error) {
	return app.RunObserved(ctx, prompt, session, nil)
}

func (app App) RunObserved(ctx context.Context, prompt, session string, observe Observer) (Result, error) {
	return app.run(ctx, prompt, session, observe, nil)
}

type SDKHistoryInput struct {
	AfterRevision int
	Messages      []Message
}

type SDKTurn struct {
	MessageID        string
	History          []SDKHistoryInput
	Replay           map[int][]AssistantReplay
	CompactedHistory []SDKHistoryInput
	Observe          func(Event, int) error
	Assistant        func(int, Message) error
	StepInput        func() SDKStepInput
	PendingStepInput func() bool
	TurnStopping     func(lastRound bool) error
	BeforeModel      func([]ToolDefinition) (SDKRequestInput, error)
	RetryModel       func(error) (SDKRetryAction, error)
	BeforeTool       SDKToolGate
	AfterTool        SDKToolReviewer
	FormatTool       func(ToolCall, ToolOutput) ToolOutput
	ObserveTool      func(ToolCall, Code, bool) error
	ToolContext      func([]string) error
}

type SDKRetryAction struct {
	Retry   bool
	History []Message
}

// RunSDKObserved links a successful revision to the durable SDK user input.
func (app App) RunSDKObserved(ctx context.Context, prompt, session string, turn SDKTurn) (Result, error) {
	return app.run(ctx, prompt, session, nil, &turn)
}

func (app App) run(ctx context.Context, prompt, session string, observe Observer, sdk *SDKTurn) (Result, error) {
	if app.Audit && app.Journal.Root == "" {
		return Result{}, Code("invalid_config")
	}
	if session == "" {
		session = app.Session
	}
	if (sdk == nil || app.Journal.Root != "") && !sessionID.MatchString(session) {
		return Result{}, Code("invalid_session")
	}
	if sdk == nil && strings.TrimSpace(prompt) == "" {
		return Result{}, Code("invalid_prompt")
	}
	var history []Message
	var records []Record
	if app.Journal.Root != "" {
		var err error
		records, err = app.Journal.Load(session)
		if err != nil {
			return Result{}, err
		}
	}
	var inputs []SDKHistoryInput
	var assistant func(int, Message) error
	var toolParallelism int
	if sdk != nil {
		inputs = sdk.History
		if sdk.CompactedHistory != nil {
			inputs = sdk.CompactedHistory
		}
		assistant = sdk.Assistant
		toolParallelism = app.MaxParallelToolCalls
		if toolParallelism == 0 {
			toolParallelism = defaultToolParallelism
		}
		if sdk.Observe != nil {
			observe = func(event Event) error { return sdk.Observe(event, len(records)) }
		}
	}
	for i := 0; i <= len(records); i++ {
		for len(inputs) > 0 && inputs[0].AfterRevision == i {
			history = append(history, inputs[0].Messages...)
			inputs = inputs[1:]
		}
		if i < len(records) {
			if sdk == nil || sdk.CompactedHistory != nil && records[i].SDKMessageID == "" {
				history = append(history, records[i].Messages...)
			} else if sdk.CompactedHistory == nil {
				history = appendSDKRecord(history, records[i], sdk.Replay[records[i].Revision])
			}
		}
	}
	if len(inputs) > 0 {
		return Result{}, Code("session_corrupt")
	}
	var writer *attemptWriter
	if app.Audit {
		var err error
		writer, err = app.Journal.startAttempt(session)
		if err != nil {
			return Result{}, err
		}
		defer writer.file.Close()
		client := observe
		observe = func(event Event) error {
			if err := writer.append(AttemptEvent{Type: event.Type, Round: event.Round, Code: event.Code}); err != nil {
				return err
			}
			if client != nil {
				return client(event)
			}
			return nil
		}
	}

	draft, err := runObserved(ctx, app.Model, app.Registry, history, prompt, app.Rounds, observe, assistant, toolParallelism, sdk)
	if sdk != nil {
		if err == nil {
			err = ctx.Err()
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			err = Code("provider_transport")
		}
	}
	if err == nil && app.Journal.Root != "" {
		record := Record{Version: 1, Revision: len(records) + 1, Text: draft.Text, Events: draft.Events, Messages: draft.Messages}
		if sdk != nil {
			record.SDKMessageID = sdk.MessageID
			record.Messages = record.Messages[:0]
			for _, message := range draft.Messages {
				if message.Role != "system" && message.Role != "developer" {
					record.Messages = append(record.Messages, withoutReplay(message))
				}
			}
		}
		if writer != nil {
			record.AttemptID = writer.id
		}
		err = app.Journal.Commit(session, record)
	}
	if err != nil {
		if writer != nil && err != Code("audit_io") {
			code := Code("internal_error")
			var stable Code
			if errors.As(err, &stable) {
				code = stable
			}
			if auditErr := writer.append(AttemptEvent{Type: "attempt.failed", Code: code}); auditErr != nil {
				return Result{}, auditErr
			}
		}
		return Result{}, err
	}
	return draft.Result, nil
}

func (app App) Replay(session string) ([]Record, error) {
	if app.Journal.Root == "" {
		return nil, Code("store_disabled")
	}
	return app.Journal.Load(session)
}

func (app App) Attempts(session string) ([]Attempt, error) {
	records, err := app.Replay(session)
	if err != nil {
		return nil, err
	}
	return app.Journal.inspectAttempts(session, records)
}
