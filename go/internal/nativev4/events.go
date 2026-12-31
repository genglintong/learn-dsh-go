// Package nativev4 holds the released event vocabulary shared by read-only queries and SDK replay.
package nativev4

// Released V3 has a fixed vocabulary. Later V4 names cannot acquire a
// meaning when they happen to have been used by a historical plugin.
var nativeV3EventTypes = map[string]struct{}{
	"agent-preset/selected":                  {},
	"agent/inbox/spliced":                    {},
	"approval/asked":                         {},
	"approval/decided":                       {},
	"approval/policy":                        {},
	"assistant/attempt":                      {},
	"assistant/message":                      {},
	"command/done":                           {},
	"command/run":                            {},
	"compaction/end":                         {},
	"compaction/prune":                       {},
	"compaction/start":                       {},
	"compaction/summary":                     {},
	"deliverables/presented":                 {},
	"feedback/message-delete":                {},
	"feedback/message-put":                   {},
	"feedback/record":                        {},
	"goal/change":                            {},
	"hook/invoked":                           {},
	"hook/result":                            {},
	"image/offload":                          {},
	"llm/retry":                              {},
	"llm/retry-started":                      {},
	"model/selection":                        {},
	"permission/preset":                      {},
	"plan/mode":                              {},
	"request/context":                        {},
	"request/header":                         {},
	"sandbox/mode":                           {},
	"schedule/change":                        {},
	"session-log-deepseek/delivery-accepted": {},
	"session/end-seed":                       {},
	"session/title":                          {},
	"session/title-llm-request":              {},
	"step/end":                               {},
	"step/start":                             {},
	"subagent/catalog":                       {},
	"subagent/descriptor":                    {},
	"subagent/model-selection-policy":        {},
	"system/message":                         {},
	"team/member":                            {},
	"team/message/delivered":                 {},
	"team/message/queued":                    {},
	"team/task":                              {},
	"todo/write":                             {},
	"tool-workflow/agent-end":                {},
	"tool-workflow/agent-start":              {},
	"tool-workflow/run-end":                  {},
	"tool-workflow/run-start":                {},
	"tool/call":                              {},
	"tool/ptc-dispatch":                      {},
	"tool/ptc-dispatch-start":                {},
	"tool/result":                            {},
	"turn/end":                               {},
	"turn/start":                             {},
	"user/message":                           {},
	"web/deepseek-search-llm-request":        {},
	"workspace/changes":                      {},
}

var additionalNativeV4EventTypes = map[string]struct{}{
	"action-cards/decision":    {},
	"developer/message":        {},
	"job/registered":           {},
	"job/settled":              {},
	"team/mode":                {},
	"working-directory/change": {},
	"workspace-root/change":    {},
}

func Known(kind string, historical bool) bool {
	if _, ok := nativeV3EventTypes[kind]; ok {
		return true
	}
	_, current := additionalNativeV4EventTypes[kind]
	return !historical && current
}

const (
	NotStarted     = "The tool call was interrupted before the Harness recorded it as started. Retry it if it is still needed."
	OutcomeUnknown = "The tool call was interrupted after it was recorded, but no result was durably recorded. Its outcome is unknown. Decide whether to retry from the tool semantics: retry only if the operation is read-only or idempotent; if it may have side effects, first verify external state or ask the user. Do not retry blindly."
)
