package learn

import "strings"

type ToolReceipt struct {
	CallID, Code, Class, Text string
	IsError                   bool
}

// Keep the SDK classification separate from the model-visible text.
// Only the special program-binding refusal supplies callable names.
func UnknownReceipt(callID, name string, callable []string) ToolReceipt {
	text := `Error: unknown tool "` + name + `"`
	if len(callable) > 0 {
		text += "; tools you can call directly: " + strings.Join(callable, ", ")
	}
	return ToolReceipt{CallID: callID, Code: "UNKNOWN_TOOL", Class: "ToolNotFoundError", Text: text, IsError: true}
}
