package harness

import "slices"

type ToolChange struct {
	Type     string `json:"type"`
	ToolName string `json:"toolName"`
}

type DeveloperMessage struct {
	ID      string
	Changes []ToolChange
}

type ToolUpdate struct {
	ID        string
	Additions []ToolSchema
}

type ToolHistory struct {
	Tools   []ToolSchema
	Updates []ToolUpdate
}

func toolPosition(tools []ToolSchema, name string) int {
	return slices.IndexFunc(tools, func(tool ToolSchema) bool { return tool.Name == name })
}

// projectMessageTools applies the selected route to a copy of recorded changes.
func projectMessageTools(mode string, messages []Message, active []ToolDefinition, history *ToolHistory) ([]Message, []ToolDefinition) {
	developers := make(map[string]*DeveloperMessage)
	var plain []Message
	for _, message := range messages {
		if message.Role != "developer" {
			plain = append(plain, message)
		} else if message.Developer != nil {
			developers[message.Developer.ID] = message.Developer
		}
	}
	if mode == "" {
		tools := slices.Clone(active)
		for i := range tools {
			tools[i].DeferLoading = false
		}
		return plain, tools
	}
	if history == nil {
		return plain, active
	}
	for _, update := range history.Updates {
		if developers[update.ID] == nil {
			return plain, active
		}
	}

	available := slices.Clone(history.Tools)
	baseline, retainedFrom := history.Tools, 0
	for i, update := range history.Updates {
		reset := len(available) == 0 && len(update.Additions) > 0
		for _, tool := range update.Additions {
			if index := toolPosition(available, tool.Name); index >= 0 {
				available[index] = tool
			} else {
				available = append(available, tool)
			}
		}
		for _, change := range developers[update.ID].Changes {
			if change.Type == "tool-removal" {
				reset = true
				if index := toolPosition(available, change.ToolName); index >= 0 {
					available = slices.Delete(available, index, index+1)
				}
			}
		}
		if reset && mode == "addition-only" {
			baseline, retainedFrom = slices.Clone(available), i+1
		}
	}

	var tools []ToolDefinition
	offered, declared, retained := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, tool := range baseline {
		tools = append(tools, ToolDefinition{Type: "function", Function: tool})
		offered[tool.Name], declared[tool.Name] = true, true
	}
	for _, update := range history.Updates[retainedFrom:] {
		retained[update.ID] = true
		for _, tool := range update.Additions {
			if !declared[tool.Name] {
				tools = append(tools, ToolDefinition{Type: "function", Function: tool, DeferLoading: true})
				declared[tool.Name] = true
			}
		}
	}
	if len(retained) == 0 {
		return plain, tools
	}
	projected := make([]Message, 0, len(messages))
	for _, message := range messages {
		if message.Role != "developer" {
			projected = append(projected, message)
			continue
		}
		if message.Developer == nil || !retained[message.Developer.ID] {
			continue
		}
		var changes []ToolChange
		for _, change := range message.Developer.Changes {
			if mode == "in-history" && change.Type == "tool-removal" && offered[change.ToolName] {
				changes = append(changes, change)
				delete(offered, change.ToolName)
			}
			if change.Type == "tool-addition" && declared[change.ToolName] && !offered[change.ToolName] {
				changes = append(changes, change)
				offered[change.ToolName] = true
			}
		}
		if len(changes) > 0 {
			message.Developer = &DeveloperMessage{ID: message.Developer.ID, Changes: changes}
			projected = append(projected, message)
		}
	}
	return projected, tools
}
