package mcp

import "dsh-lesson/internal/toolinput"

var Specs = []toolinput.Spec{
	{Name: "list_mcp_resource_templates", Description: "List parameterized resource URI templates from an MCP server.", Parallel: true, Fields: []toolinput.Field{
		{Name: "server", Kind: "string", Description: "Configured MCP server name.", Required: true},
		{Name: "cursor", Kind: "string", Description: "Continuation cursor returned by this server."},
	}},
	{Name: "list_mcp_resources", Description: "List resources available from an MCP server.", Parallel: true, Fields: []toolinput.Field{
		{Name: "server", Kind: "string", Description: "Configured MCP server name.", Required: true},
		{Name: "cursor", Kind: "string", Description: "Continuation cursor returned by this server."},
	}},
	{Name: "read_mcp_resource", Description: "Read an MCP resource by URI from the named server. Use a listed URI or an expanded resource template.", Parallel: true, Fields: []toolinput.Field{
		{Name: "server", Kind: "string", Description: "Configured MCP server name.", Required: true},
		{Name: "uri", Kind: "string", Description: "Resource URI to read.", Required: true},
	}},
}
