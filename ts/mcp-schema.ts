import type { ToolSpec } from './tool-input.js';

export const mcpSpecs: ToolSpec[] = [
  {
    name: 'list_mcp_resource_templates',
    description: 'List parameterized resource URI templates from an MCP server.',
    properties: {
      server: {
        type: 'string',
        description: 'Configured MCP server name.',
      },
      cursor: {
        type: 'string',
        description: 'Continuation cursor returned by this server.',
      },
    },
    required: ['server'],
    parallel: true,
  },
  {
    name: 'list_mcp_resources',
    description: 'List resources available from an MCP server.',
    properties: {
      server: {
        type: 'string',
        description: 'Configured MCP server name.',
      },
      cursor: {
        type: 'string',
        description: 'Continuation cursor returned by this server.',
      },
    },
    required: ['server'],
    parallel: true,
  },
  {
    name: 'read_mcp_resource',
    description:
      'Read an MCP resource by URI from the named server. Use a listed URI or an expanded resource template.',
    properties: {
      server: {
        type: 'string',
        description: 'Configured MCP server name.',
      },
      uri: {
        type: 'string',
        description: 'Resource URI to read.',
      },
    },
    required: ['server', 'uri'],
    parallel: true,
  },
];
