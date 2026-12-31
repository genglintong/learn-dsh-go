package plugin

import (
	"testing"
)

func TestDeep307Sources(t *testing.T) {
	prompt := notice("@[预装](dsh-plugin:fruit)")
	prompt["source"] = Fields{"kind": "plugin-reference"}
	user := notice("@[树](dsh-plugin:fruit) @[架](dsh-plugin:stock)")
	user["content"] = append(user["content"].([]any), Fields{"type": "tool_result", "text": "@[赠品](dsh-plugin:gift)"})
	duplicate := notice("@[梨](dsh-plugin:fruit)")
	same(t, UniqueReferences([]Fields{prompt, user, duplicate}), []Reference{{"fruit", "树"}, {"stock", "架"}})
}
