package appspec

import (
	"dsh-lesson/internal/workflow"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"dsh-lesson/harness"
	"dsh-lesson/internal/plugin"
	"dsh-lesson/profiles"
)

type Fields = map[string]any

//go:embed directory.json
var directory []byte

//go:embed api.json
var catalogJSON []byte

type publicAPI struct {
	Services []struct {
		Key, Summary, Description string
		Methods                   []Fields
	} `json:"SERVICE_API"`
	Events []struct {
		Name, Summary, Description, Signature, Mode string
		Parameters                                  []Fields
	} `json:"EVENT_API"`
	Types []struct {
		Name        string `json:"name"`
		Declaration string `json:"declaration"`
	} `json:"TYPE_API"`
}

var public = sync.OnceValue(func() *publicAPI {
	var a publicAPI
	if err := json.Unmarshal(catalogJSON, &a); err != nil {
		panic(err)
	}
	return &a
})
var words = regexp.MustCompile("[a-zA-Z0-9_]+")
var identifier = regexp.MustCompile("^[a-zA-Z_$][a-zA-Z0-9_$]*$")

// Follow references transitively, retaining the catalog order even for
// declarations that refer to each other.
func (a *publicAPI) dependencies(signatures []string) []Fields {
	keys := map[string]int{}
	for i, item := range a.Types {
		keys[item.Name] = i
	}
	seen := map[int]bool{}
	for len(signatures) > 0 {
		text := signatures[0]
		signatures = signatures[1:]
		for _, name := range words.FindAllString(text, -1) {
			if i, ok := keys[name]; ok && !seen[i] {
				seen[i] = true
				signatures = append(signatures, a.Types[i].Declaration)
			}
		}
	}
	result := []Fields{}
	for i, item := range a.Types {
		if seen[i] {
			result = append(result, Fields{"name": item.Name, "declaration": item.Declaration})
		}
	}
	return result
}

func (a *publicAPI) services(key string) (any, error) {
	items := []Fields{}
	for _, entry := range a.Services {
		if key != "" && key != entry.Key {
			continue
		}
		methods := []Fields{}
		var signatures []string
		for _, method := range entry.Methods {
			signature, _ := method["signature"].(string)
			signatures = append(signatures, signature)
			methods = append(methods, Fields{"signature": signature})
		}
		if key == "" {
			items = append(items, Fields{"key": entry.Key, "description": entry.Summary, "methods": methods})
			continue
		}
		expression := fmt.Sprintf("ctx[%q]", key)
		if identifier.MatchString(key) {
			expression = "ctx." + key
		}
		access := Fields{"optional": Fields{"expression": fmt.Sprintf("ctx.get(%q)", key), "requiresUndefinedCheck": true},
			"hardDependency": Fields{"inject": []string{key}, "expression": expression}}
		return Fields{"mode": "service", "service": Fields{"key": key, "description": entry.Description, "methods": entry.Methods, "access": access}, "referencedTypes": a.dependencies(signatures)}, nil
	}
	if key != "" {
		return nil, fmt.Errorf("no catalogued Service named %q", key)
	}
	return Fields{"mode": "catalog", "services": items}, nil
}

func (a *publicAPI) events(key string) (any, error) {
	items := []Fields{}
	for _, e := range a.Events {
		if key != "" && key != e.Name {
			continue
		}
		row := Fields{"name": e.Name, "description": e.Summary, "mode": e.Mode, "signature": e.Signature}
		if key == "" {
			items = append(items, row)
			continue
		}
		row["description"], row["parameters"] = e.Description, e.Parameters
		return Fields{"mode": "event", "event": row, "referencedTypes": a.dependencies([]string{e.Signature})}, nil
	}
	if key != "" {
		return nil, fmt.Errorf("no catalogued Event named %q", key)
	}
	return Fields{"mode": "catalog", "events": items}, nil
}

var declarations = sync.OnceValue(func() map[string]Fields {
	data, e := profiles.Catalog.ReadFile("catalog/declarations.json")
	var result map[string]Fields
	if e != nil || json.Unmarshal(data, &result) != nil {
		panic("missing profile declarations")
	}
	return result
})

type InspectError struct {
	Code    harness.Code
	Message string
}

func (e *InspectError) Error() string { return e.Message }
func failed(code harness.Code, message string) *InspectError {
	return &InspectError{Code: code, Message: message}
}
func invalid(message string) *InspectError { return failed("INVALID_ARGS", message) }

var manifests = sync.OnceValue(func() map[string]map[string]Fields {
	var spec struct {
		Providers []struct {
			ID      string
			Methods []struct {
				Name        string
				InputSchema Fields
			}
		}
	}
	if json.Unmarshal(directory, &spec) != nil {
		panic("invalid inspection directory")
	}
	catalog := map[string]map[string]Fields{}
	for _, provider := range spec.Providers {
		methods := map[string]Fields{}
		for _, method := range provider.Methods {
			methods[method.Name] = method.InputSchema
		}
		catalog[provider.ID] = methods
	}
	return catalog
})

func Inspect(args Fields, tools []harness.ToolSchema, rows []Fields) (any, error) {
	raw, exists := args["query"]
	if !exists {
		return json.RawMessage(directory), nil
	}
	query, ok := raw.(Fields)
	if !ok {
		return nil, invalid("invalid inspect query")
	}
	platform, _ := query["platform"].(string)
	provider, _ := query["provider"].(string)
	method, _ := query["method"].(string)
	methods := manifests()[provider]
	if platform != "host" || methods == nil {
		label := "Host"
		if platform == "client" {
			label = "Client"
		}
		return nil, failed("INSPECT_PROVIDER_NOT_FOUND", fmt.Sprintf("%s Cordis inspect provider %q is not registered", label, provider))
	}
	schema := methods[method]
	if schema == nil {
		return nil, failed("INSPECT_METHOD_NOT_FOUND", fmt.Sprintf("Cordis inspect provider %q has no method %q", provider, method))
	}
	params := query["input"]
	if params == nil {
		params = Fields{}
	}
	prefix := "Host Cordis inspect " + provider + "." + method
	if reason := workflow.Check(schema, params, "input"); reason != "" {
		return nil, failed("INSPECT_INVALID_INPUT", prefix+" rejected input: "+reason)
	}
	input := params.(Fields)
	var data any
	var err error
	switch provider {
	case "Runtime":
		data = Fields{"version": plugin.RuntimeVersion}
	case "Tool":
		data = Fields{"tools": tools}
	case "Config":
		data, err = configs(input, rows)
	case "Service", "Event":
		key := strings.ToLower(provider)
		name, exact := input[key].(string)
		if exact && name == "" {
			err = fmt.Errorf("no catalogued %s named %q", provider, name)
		} else if provider == "Service" {
			data, err = public().services(name)
		} else {
			data, err = public().events(name)
		}
	}
	if err != nil {
		if _, ok := err.(*InspectError); ok {
			return nil, err
		}
		return nil, failed("INSPECT_FAILED", prefix+" failed: "+err.Error())
	}
	return Fields{"platform": platform, "provider": provider, "method": method, "data": data}, nil
}
