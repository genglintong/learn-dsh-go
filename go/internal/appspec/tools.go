// Package appspec contains public model-facing declarations only. A schema
// never registers a tool, chooses a policy, or grants access to a resource.
package appspec

import (
	_ "embed"
	"encoding/json"
	"sync"

	"dsh-lesson/harness"
)

//go:embed tools.json
var data []byte

var catalog = sync.OnceValue(func() map[string]json.RawMessage {
	var schemas map[string]json.RawMessage
	if err := json.Unmarshal(data, &schemas); err != nil {
		panic(err)
	}
	return schemas
})

func Definition(name string) harness.ToolDefinition {
	var f harness.ToolSchema
	if err := json.Unmarshal(catalog()[name], &f); err != nil || f.Name != name {
		panic("missing application schema: " + name)
	}
	return harness.ToolDefinition{Type: "function", Function: f}
}
func FilePermissions() map[string]any {
	var fields map[string]any
	if err := json.Unmarshal(catalog()["filePermissions"], &fields); err != nil {
		panic(err)
	}
	return fields
}
