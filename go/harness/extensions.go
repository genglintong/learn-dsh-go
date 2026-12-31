package harness

import (
	"strconv"
	"strings"
)

func ConfiguredTools(config string) ([]Tool, error) {
	if config == "" {
		return nil, nil
	}
	var tools []Tool
	for _, name := range strings.Split(config, ",") {
		switch name {
		case "workbench":
			tools = append(tools, NewWorkbench().Tools()...)
		case "catalog-label":
			tools = append(tools, numberTool("catalog_label", "Label a catalog ID", "id",
				func(id int) string { return "label:" + strconv.Itoa(id) }))
		default:
			return nil, Code("invalid_config")
		}
	}
	return tools, nil
}
