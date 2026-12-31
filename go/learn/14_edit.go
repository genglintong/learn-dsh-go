package learn

import (
	"dsh-lesson/harness"
	"encoding/json"
)

// Patch uses the same registry and input envelope as a model tool call.
// Only the in-memory workbench can be edited.
func Patch(w *harness.Workbench, path, old, next string) error {
	reg, err := harness.NewSDKRegistry("", w.Tools()...)
	if err != nil {
		return err
	}
	args, err := json.Marshal(map[string]string{"file_path": path, "old_string": old, "new_string": next})
	if err != nil {
		return err
	}
	call := harness.ToolCall{ID: "patch", Type: "function", Function: harness.ToolFunction{Name: "edit", Arguments: string(args)}}
	_, code := reg.Dispatch(call)
	if code != "" {
		return code
	}
	return nil
}
