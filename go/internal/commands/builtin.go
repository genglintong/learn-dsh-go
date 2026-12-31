package commands

import "strings"

var aliases = map[string]string{"goal": "目标", "plan": "计划", "permission": "权限", "compact": "压缩", "feedback": "反馈", "export": "导出"}

var builtins = []Descriptor{
	{"@deepseek-ai/dsh-command-compact", "compact", "Compact older conversation history", nil},
	{"@deepseek-ai/dsh-session-log-export", "export", "Download this Session log as a ZIP archive", nil},
	{"@deepseek-ai/dsh-command-feedback", "feedback", "Record feedback about this session", &Input{Hint: "<text>"}},
	{"@deepseek-ai/dsh-command-goal", "goal", "Set or view the goal for a long-running task", &Input{"[<objective>|clear|edit <objective>|pause|resume]", true}},
	{"@deepseek-ai/dsh-permission-presets", "permission", "Switch the permission preset (sandbox mode + approval policy)", &Input{Hint: "<preset>"}},
	{"@deepseek-ai/dsh-plan-mode", "plan", "Enter or leave plan mode", &Input{"[off|message]", true}},
}

func builtinName(id string) string {
	for _, d := range builtins {
		if d.DefinitionID == id {
			return d.Name
		}
	}
	return ""
}
func New(enabled map[string]bool) *Registry {
	r := new(Registry)
	for _, d := range builtins {
		if enabled[d.Name] {
			if _, err := r.Register("", Definition{d, d.Name, d.Name == "feedback"}); err != nil {
				panic(err)
			}
		}
	}
	return r
}

func ValidCategory(value string) bool {
	switch value {
	case "task-result", "instruction-following", "product-interaction", "service-stability", "resource-cost", "security-privacy-permission", "other":
		return true
	}
	return false
}

func Feedback(text, category string) map[string]string {
	entry := map[string]string{}
	if text = strings.TrimFunc(text, Space); text != "" {
		entry["text"] = text
	}
	if category != "" {
		entry["category"] = category
	}
	return entry
}
