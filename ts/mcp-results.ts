import { Ajv, type ValidateFunction } from 'ajv';
import { toolDetails, type ToolResult } from './tools.js';
import { object, type Fields } from './sdk-timeline.js';
import { ProtocolError } from './mcp-wire.js';
import type { MCPConfig } from './mcp-config.js';

export const failure = (text: string, code = 'MCP_REQUEST_FAILED'): ToolResult => ({
  text: 'Error: ' + text,
  code,
  [toolDetails]: { errorName: 'McpToolError', omitErrorReason: true },
});
export function requestFailure(cfg: MCPConfig, label: string, err: unknown): ToolResult {
  if (err instanceof Error && err.name === 'AbortError')
    return { text: 'Error: tool call aborted', code: 'ABORTED' };
  const problem =
    err instanceof ProtocolError
      ? err
      : err instanceof Error && err.name === 'TimeoutError'
        ? new ProtocolError('REQUEST_TIMEOUT: Request timed out', 'MCP_TIMEOUT')
        : new ProtocolError('connection closed', 'MCP_CONNECTION_CLOSED');
  return failure('MCP ' + label + ' failed: ' + cfg.clean(problem.message), problem.code);
}

const order = [
  'ttlMs',
  'cacheScope',
  '_meta',
  'name',
  'title',
  'uri',
  'uriTemplate',
  'description',
  'mimeType',
  'annotations',
  'size',
  'icons',
  'text',
  'blob',
];
export function renderResource(server: string, value: unknown) {
  const json = JSON.stringify(value, (key, v) => {
    if (key === 'blob' && typeof v === 'string')
      return '[binary resource: ' + v.length + ' base64 characters; available to programmatic callers]';
    if (!object(v)) return v;
    const rest = Object.keys(v)
      .filter((k) => !order.includes(k))
      .sort();
    return Object.fromEntries([...order, ...rest].filter((k) => Object.hasOwn(v, k)).map((k) => [k, v[k]]));
  });
  return { text: 'MCP server: ' + server + '\n' + json };
}
function project(name: string, items: unknown[]) {
  const lines: string[] = [];
  for (const block of items) {
    if (!object(block)) {
      lines.push('[unsupported MCP content block: expected an object]');
      continue;
    }
    const media = typeof block.mimeType === 'string' ? block.mimeType : 'unknown media type';
    switch (block.type) {
      case 'text':
        if (typeof block.text === 'string') lines.push(block.text);
        break;
      case 'image':
        lines.push(
          '[image unavailable: ' +
            media +
            '; this result was not admitted to durable model context; raw image data remains available to programmatic callers]'
        );
        break;
      case 'audio':
        lines.push(
          '[audio result unsupported: ' + media + '; raw audio data remains available to programmatic callers]'
        );
        break;
      case 'resource':
        lines.push('[embedded resource unsupported; raw resource data remains available to programmatic callers]');
        break;
      case 'resource_link':
        lines.push(
          typeof block.name === 'string' && typeof block.uri === 'string'
            ? 'Resource link: ' + block.name + ' (' + block.uri + ')'
            : '[resource link unavailable: the MCP block is missing its name or URI]'
        );
        break;
      default:
        lines.push('[unsupported MCP content type: ' + block.type + ']');
    }
  }
  return lines.length ? lines.join('\n') : '(' + name + ' returned no model-visible content)';
}

// Compile synchronously with no URL loader. Each tool gets a separate schema namespace.
export function validator(schema: unknown): ValidateFunction | false | undefined {
  if (schema === undefined) return;
  if (!object(schema)) return false;
  try {
    const ajv = new Ajv({ strict: false, validateFormats: false, ownProperties: true });
    const check = ajv.compile(schema);
    return '$async' in check && check.$async ? false : check;
  } catch {
    return false;
  }
}
export function invalidTool(name: string, reason: string) {
  return failure('Tool "' + name + '" returned an invalid MCP result: ' + reason, 'MCP_INVALID_RESULT');
}
export function projectTool(cfg: MCPConfig, name: string, result: Fields, check?: ValidateFunction): ToolResult {
  if (!Array.isArray(result.content)) return invalidTool(name, 'missing content');
  const text = project(name, result.content);
  if (result.isError === true) return failure(cfg.clean(text), 'MCP_TOOL_ERROR');
  if (check) {
    if (result.structuredContent === undefined)
      return invalidTool(name, 'the tool has an output schema but returned no structured content');
    if (!check(result.structuredContent)) {
      const issue = check.errors?.[0];
      return invalidTool(
        name,
        'structured content does not match the output schema: data' +
          (issue?.instancePath ?? '') +
          ' ' +
          (issue?.message ?? 'does not match the schema')
      );
    }
  }
  return { text };
}
