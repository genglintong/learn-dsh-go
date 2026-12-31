package appspec

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"sync"

	"dsh-lesson/profiles"
)

// Resolve only the deployment conditions declared by the shipped profile.
// No executable loader expression is evaluated by the catalog reader.
func inactive(row Fields) bool {
	if row["id"] == "session-telemetry-otel" && os.Getenv("DSH_TELEMETRY_DISABLED") != "" {
		return true
	}
	switch v := row["disabled"].(type) {
	case bool:
		return v
	case Fields:
		switch v["__jsExpr"] {
		case "process.platform === 'win32'":
			return runtime.GOOS == "windows"
		case "process.platform !== 'win32'":
			return runtime.GOOS != "windows"
		case "!process.env.DSH_PRIMARY_RUNTIME":
			return os.Getenv("DSH_PRIMARY_RUNTIME") == ""
		}
	}
	return false
}

var loaderExpression = sync.OnceValue(func() Fields {
	data, err := profiles.Catalog.ReadFile("catalog/structure.json")
	var spec struct{ Definitions map[string]Fields }
	if err != nil || json.Unmarshal(data, &spec) != nil {
		panic("missing profile structure")
	}
	return spec.Definitions["loaderExpression"]
})

// Keep machine-local dynamic defaults out of the public description.
func publicSchema(value any) any {
	switch x := value.(type) {
	case Fields:
		copy := Fields{}
		for key, item := range x {
			if marker, ok := item.(Fields); ok && key == "default" && marker["$dshDefault"] != nil {
				continue
			}
			copy[key] = publicSchema(item)
		}
		return copy
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = publicSchema(item)
		}
		return out
	}
	return value
}

func describe(item Fields) Fields {
	if item["status"] != "schema" {
		return item
	}
	decl := declarations()[item["name"].(string)]
	schema := publicSchema(decl["schema"]).(Fields)
	schema["$schema"] = "https://json-schema.org/draft/2020-12/schema"
	schema["$defs"] = Fields{"loaderExpression": loaderExpression()}
	notes, _ := decl["notes"].([]any)
	limits := []string{}
	for _, note := range notes {
		row, _ := note.(Fields)
		if message, ok := row["message"].(string); ok {
			limits = append(limits, message)
		}
	}
	item["schema"], item["limitations"] = schema, limits
	item["acceptsMissing"] = decl["required"] != true
	if len(limits) > 0 {
		item["acceptsMissing"] = "unknown"
	}
	return item
}

// An exact entry lookup and a directory page share validation. Neither
// returns the live config, a package directory or the effective secrets.
func configs(input Fields, rows []Fields) (any, error) {
	offset, limit := 0, 25
	if v, ok := input["offset"].(float64); ok {
		if v < 0 || v != float64(int(v)) {
			return nil, invalid("offset must be a non-negative integer")
		}
		offset = int(v)
	}
	if v, ok := input["limit"].(float64); ok {
		if v < 1 || v > 100 || v != float64(int(v)) {
			return nil, invalid("limit must be an integer from 1 to 100")
		}
		limit = int(v)
	}
	for _, field := range []string{"entry", "name"} {
		if input[field] == "" {
			return nil, invalid(field + " must be a non-empty string")
		}
	}
	filter, _ := input["name"].(string)
	key, _ := input["entry"].(string)
	items := []Fields{{"id": "include", "patchId": "include", "name": "cordis:include", "status": "tree"}}
	for _, row := range rows {
		id, _ := row["id"].(string)
		name, _ := row["name"].(string)
		if id == "" || name == "" {
			continue
		}
		state := "absent"
		switch {
		case row["group"] == true:
			state = "tree"
		case inactive(row):
			state = "inactive"
		case declarations()[name]["schema"] != nil:
			state = "schema"
		}
		items = append(items, Fields{"id": "include:" + id, "patchId": id, "name": name, "status": state})
	}
	entries := []Fields{}
	for _, item := range items {
		if key != "" && key == item["id"] {
			return describe(item), nil
		}
		if filter == "" || item["name"] == filter {
			entries = append(entries, item)
		}
	}
	if key != "" {
		return nil, failed("INSPECT_TARGET_NOT_FOUND", fmt.Sprintf("unknown entry id %q", key))
	}
	offset = min(offset, len(entries))
	end := min(offset+limit, len(entries))
	var next any
	if end < len(entries) {
		next = end
	}
	return Fields{"entries": entries[offset:end], "total": len(entries), "nextOffset": next}, nil
}
