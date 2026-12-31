package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"dsh-lesson/harness"
	"dsh-lesson/internal/wiretext"
	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// Render recursively redacts nested binary fields and orders the standard
// resource keys the same way as the upstream schema decoder.
func Render(server string, value any) string { return "MCP server: " + server + "\n" + render(value) }

var resourceFields = []string{"_meta", "ttlMs", "cacheScope", "name", "title", "uri", "uriTemplate", "description", "mimeType", "annotations", "size", "icons", "text", "blob"}

func render(value any) string {
	switch obj := value.(type) {
	case []any:
		parts := make([]string, len(obj))
		for i, v := range obj {
			parts[i] = render(v)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case fields:
		keys, other := []string{}, []string{}
		for _, k := range resourceFields {
			if _, ok := obj[k]; ok {
				keys = append(keys, k)
			}
		}
		for k := range obj {
			if !slices.Contains(resourceFields, k) {
				other = append(other, k)
			}
		}
		slices.Sort(other)
		parts := make([]string, 0, len(obj))
		for _, k := range append(keys, other...) {
			v := obj[k]
			if raw, ok := v.(string); k == "blob" && ok {
				v = fmt.Sprintf("[binary resource: %d base64 characters; available to programmatic callers]", len(utf16.Encode([]rune(raw))))
			}
			parts = append(parts, wiretext.JSON(k)+":"+render(v))
		}
		return "{" + strings.Join(parts, ",") + "}"
	default:
		return wiretext.JSON(value)
	}
}

func failure(code, message string) harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: " + message, Code: harness.Code(code), ErrorName: "McpToolError", OmitErrorReason: true}
}
func (s *server) problem(label string, err error) harness.ToolOutput {
	code := "MCP_REQUEST_FAILED"
	switch {
	case errors.Is(err, context.Canceled):
		return harness.ToolOutput{Text: "Error: tool call aborted", Code: "ABORTED"}
	case errors.Is(err, context.DeadlineExceeded):
		return failure("MCP_TIMEOUT", "MCP "+label+" failed: REQUEST_TIMEOUT: Request timed out")
	case errors.Is(err, errExpired):
		code = "MCP_SERVER_UNAVAILABLE"
	case errors.Is(err, errClosed):
		code = "MCP_CONNECTION_CLOSED"
	case errors.Is(err, errInvalid):
		code = "MCP_INVALID_RESULT"
	}
	return failure(code, "MCP "+label+" failed: "+s.cfg.clean(err.Error()))
}

func textBlocks(name string, items []any) string {
	var parts []string
	for _, item := range items {
		block, ok := item.(fields)
		if !ok {
			parts = append(parts, "[unsupported MCP content block: expected an object]")
			continue
		}
		typ, _ := block["type"].(string)
		media, _ := block["mimeType"].(string)
		if media == "" {
			media = "unknown media type"
		}
		switch typ {
		case "text":
			if v, ok := block["text"].(string); ok {
				parts = append(parts, v)
			}
		case "resource_link":
			caption, a := block["name"].(string)
			uri, b := block["uri"].(string)
			if a && b {
				parts = append(parts, "Resource link: "+caption+" ("+uri+")")
			} else {
				parts = append(parts, "[resource link unavailable: the MCP block is missing its name or URI]")
			}
		case "image":
			parts = append(parts, "[image unavailable: "+media+"; this result was not admitted to durable model context; raw image data remains available to programmatic callers]")
		case "audio":
			parts = append(parts, "[audio result unsupported: "+media+"; raw audio data remains available to programmatic callers]")
		case "resource":
			parts = append(parts, "[embedded resource unsupported; raw resource data remains available to programmatic callers]")
		default:
			parts = append(parts, "[unsupported MCP content type: "+typ+"]")
		}
	}
	if len(parts) == 0 {
		return "(" + name + " returned no model-visible content)"
	}
	return strings.Join(parts, "\n")
}

type validator func(any) string

func outputCheck(schema any) (validator, error) {
	if schema == nil {
		return nil, nil
	}
	c := jsonschema.NewCompiler()
	c.UseLoader(jsonschema.SchemeURLLoader{}) // A remote schema cannot open local files or fetch its own URL.
	c.DefaultDraft(jsonschema.Draft7)
	const location = "https://schema.invalid/output"
	if c.AddResource(location, schema) != nil {
		return nil, errInvalid
	}
	compiled, err := c.Compile(location)
	if err != nil {
		return nil, errInvalid
	}
	return func(obj any) string {
		if obj == nil {
			return "the tool has an output schema but returned no structured content"
		}
		err := compiled.Validate(obj)
		if err == nil {
			return ""
		}
		var detail *jsonschema.ValidationError
		if !errors.As(err, &detail) {
			return "structured content could not be validated"
		}
		for len(detail.Causes) > 0 {
			detail = detail.Causes[0]
		}
		path := "data"
		for _, part := range detail.InstanceLocation {
			path += "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(part)
		}
		reason := "does not match the schema"
		switch k := detail.ErrorKind.(type) {
		case *kind.Type:
			reason = "must be " + strings.Join(k.Want, ",")
		case *kind.Required:
			if len(k.Missing) > 0 {
				reason = "must have required property '" + k.Missing[0] + "'"
			}
		case *kind.AdditionalProperties:
			reason = "must NOT have additional properties"
		case *kind.Enum:
			reason = "must be equal to one of the allowed values"
		}
		return "structured content does not match the output schema: " + path + " " + reason
	}, nil
}
func (t remoteTool) invalid(reason string) harness.ToolOutput {
	return failure("MCP_INVALID_RESULT", `Tool "`+t.raw+`" returned an invalid MCP result: `+reason)
}
func (t remoteTool) project(result fields) harness.ToolOutput {
	blocks, ok := result["content"].([]any)
	if !ok {
		return t.invalid("missing content")
	}
	text := textBlocks(t.raw, blocks)
	if result["isError"] == true {
		return failure("MCP_TOOL_ERROR", text)
	}
	if t.check != nil {
		if why := t.check(result["structuredContent"]); why != "" {
			return t.invalid(why)
		}
	}
	return harness.ToolOutput{Text: text}
}
