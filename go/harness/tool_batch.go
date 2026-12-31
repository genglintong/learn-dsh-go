package harness

import (
	"context"
	"strconv"
)

const defaultToolParallelism = 10

const (
	ToolAborted               Code = "ABORTED"
	ToolAbortedBeforeDispatch Code = "ABORTED_BEFORE_DISPATCH"
)

var abortedBeforeDispatch = toolOutcome{text: "Error: tool call aborted before dispatch", code: ToolAbortedBeforeDispatch}

// Cancellation may arrive between body completion and ordered publication,
// including while an external reviewer is running. Keep tool-owned failures.
func (out toolOutcome) onCancel() toolOutcome {
	if out.code != "" || out.detail != nil && out.detail.IsError {
		return out
	}
	return toolOutcome{text: "Error: tool call aborted", code: ToolAborted}
}

func SDKToolParallelism(value string) (int, error) {
	if value == "" {
		return defaultToolParallelism, nil
	}
	limit, err := strconv.ParseUint(value, 10, 53)
	if err != nil || limit == 0 {
		return 0, Code("invalid_config")
	}
	maxInt := int(^uint(0) >> 1)
	if limit > uint64(maxInt) {
		return maxInt, nil
	}
	return int(limit), nil
}

type toolSlot struct {
	index int
	value toolOutcome
	ready bool
}

// executeToolBatch overlaps only tool bodies. The coordinator owns admission and
// settlement, including all callbacks that persist events or mutate history.
func executeToolBatch(ctx context.Context, registry Registry, calls []ToolCall, limit int,
	start func(ToolCall) error, settle func(ToolCall, toolOutcome) error, before SDKToolGate,
) error {
	if limit <= 0 {
		limit = defaultToolParallelism
	}
	slots := make([]toolSlot, len(calls))
	done := make(chan toolSlot, min(limit, len(calls)))
	var next, committed, active int
	var exclusive bool
	defer func() {
		// A failure to persist an event stops admissions but cannot abandon tools.
		for ; active > 0; active-- {
			<-done
		}
	}()
	commitReady := func() error {
		for committed < len(slots) && slots[committed].ready {
			outcome := slots[committed].value
			if ctx.Err() != nil {
				outcome = outcome.onCancel()
			}
			if err := settle(calls[committed], outcome); err != nil {
				return err
			}
			committed++
		}
		return nil
	}
	complete := func(result toolSlot) error {
		active--
		exclusive = false
		if result.value.err != nil {
			return result.value.err
		}
		slots[result.index] = result
		return commitReady()
	}
	commitCompleted := func() error {
		for active > 0 {
			select {
			case result := <-done:
				if err := complete(result); err != nil {
					return err
				}
			default:
				return nil
			}
		}
		return nil
	}
	for next < len(calls) || active > 0 {
		for next < len(calls) && active < limit && !exclusive && ctx.Err() == nil {
			call := calls[next]
			parallel := registry.parallel(call)
			if !parallel && active != 0 {
				break
			}
			if err := start(call); err != nil {
				return err
			}
			if call.Function.Arguments == "" {
				call.Function.Arguments = "{}"
			}
			run, result := registry.prepare(call, before)
			if ctx.Err() != nil {
				run, result = nil, abortedBeforeDispatch
			}
			if run == nil {
				slots[next] = toolSlot{value: result, ready: true}
				if err := commitReady(); err != nil {
					return err
				}
			} else {
				active++
				exclusive = !parallel
				go runDispatchedTool(ctx, next, run, done)
			}
			next++
			// Preparation and event persistence may have let another body finish.
			// Apply those model-ordered results before admitting a later call.
			if err := commitCompleted(); err != nil {
				return err
			}
		}
		if active == 0 {
			break // Either the batch is settled or only cancelled calls remain.
		}
		if err := complete(<-done); err != nil {
			return err
		}
	}
	for ; next < len(calls); next++ {
		// A graceful abort writes a paired start and skipped result, even
		// though the tool body is never invoked.
		if err := start(calls[next]); err != nil {
			return err
		}
		if err := settle(calls[next], abortedBeforeDispatch); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func runDispatchedTool(ctx context.Context, index int, run func(context.Context) toolOutcome, done chan<- toolSlot) {
	result := toolSlot{index: index, ready: true}
	defer func() {
		if recover() != nil {
			result.value = failedTool("tool_execution_failed")
		}
		done <- result
	}()
	if ctx.Err() != nil {
		result.value = abortedBeforeDispatch
		return
	}
	result.value = run(ctx)
}

// RunSubcalls keeps program bindings on the same scheduler as model calls.
// A nested result is committed to the binding, not to the model's turn.
func (r Registry) RunSubcalls(ctx context.Context, calls []ToolCall, limit int, start func(ToolCall) error, commit func(ToolCall, ToolOutput) error, before SDKToolGate) error {
	return executeToolBatch(ctx, r, calls, limit, start, func(call ToolCall, value toolOutcome) error {
		var output ToolOutput
		if value.detail != nil {
			output = *value.detail
		}
		output.Code, output.Text = value.code, value.text
		return commit(call, output)
	}, before)
}
