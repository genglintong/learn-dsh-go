package learn

import (
	"encoding/json"
	"fmt"
	"strings"
)

type DeskPart struct{ Kind, Value, Name string }

func JoinDeskInput(rows []DeskPart, images bool) ([]DeskPart, bool) {
	var out []DeskPart
	var text strings.Builder
	visible := false
	flush := func() {
		if text.Len() == 0 {
			return
		}
		str := text.String()
		visible = visible || strings.TrimSpace(str) != ""
		out = append(out, DeskPart{Kind: "text", Value: str})
		text.Reset()
	}
	for _, b := range rows {
		switch b.Kind {
		case "text":
			text.WriteString(b.Value)
		case "resource_link":
			name, _ := json.Marshal(b.Name)
			uri, _ := json.Marshal(b.Value)
			fmt.Fprintf(&text, "\n[resource_link name=%s uri=%s]\n", name, uri)
		case "image":
			if !images || b.Value == "" {
				return nil, false
			}
			flush()
			out = append(out, b)
			visible = true
		default:
			return nil, false
		}
	}
	flush()
	if !visible {
		return nil, false
	}
	return out, true
}
