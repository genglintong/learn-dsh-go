package learn

import (
	"encoding/json"
	"fmt"
)

type Execute func(Call) string

// Tool failures are observations. The model gets a chance to correct its arguments.
func Catalog(c Call) string {
	var fields map[string]json.RawMessage
	if json.Unmarshal(c.Args, &fields) != nil || fields == nil {
		return "invalid_arguments"
	}
	switch c.Name {
	case "catalog_status":
		if len(fields) == 0 {
			return "catalog:ok"
		}
	case "catalog_total":
		var qty float64
		if len(fields) == 1 && json.Unmarshal(fields["quantity"], &qty) == nil &&
			qty >= 1 && qty <= 100 && qty == float64(int(qty)) {
			return fmt.Sprintf("total:%d", int(qty)*7)
		}
	default:
		return "unknown_tool"
	}
	return "invalid_arguments"
}
