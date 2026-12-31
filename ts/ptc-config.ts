import { Failure } from './errors.js';
import type { ToolDefinition } from './tools.js';
import type { ToolSpec } from './tool-input.js';
import { ptcSpecs } from './ptc-schema.js';

type Fields = Record<string, unknown>;
const bad = () => new Failure('invalid_config');
export class ProgramConfig {
  runtime = false;
  registry = false;
  nativeDisabled = false;
  executionMode = 'persistent-in-memory';
  scriptPersistence = false;
  timeoutMs = 120000;
  maxTimeoutMs = 600000;
  maxOutputBytes = 64 << 20;
  maxMessageBytes = 128 << 20;
  maxPendingCalls = 128;
  maxSubCallsPerMinute = 1024;
  maxParallelSubCalls = 10;
  maxOldGenerationSizeMb = 64;
  patch(id: string, fields: Fields) {
    const isRuntime = id === 'ptc-runtime';
    if (isRuntime) this.runtime = true;
    else this.registry = true;
    const keys = isRuntime
      ? [
          'timeoutMs',
          'maxTimeoutMs',
          'maxOutputBytes',
          'maxMessageBytes',
          'maxPendingCalls',
          'maxOldGenerationSizeMb',
        ]
      : ['maxSubCallsPerMinute', 'maxParallelSubCalls'];
    for (const [key, v] of Object.entries(fields)) {
      if (
        isRuntime &&
        key === 'executionMode' &&
        typeof v === 'string' &&
        ['persistent-in-memory', 'per-call', 'vm-script'].includes(v)
      )
        this.executionMode = v;
      else if (isRuntime && key === 'scriptPersistence' && typeof v === 'boolean') this.scriptPersistence = v;
      else if (isRuntime && key === 'replScoped' && v === true) continue;
      else if (!keys.includes(key) || typeof v !== 'number' || !Number.isSafeInteger(v) || v < 1 || v > 1 << 30)
        throw bad();
      else Object.assign(this, { [key]: v });
    }
    if ('replScoped' in fields && this.executionMode !== 'persistent-in-memory') throw bad();
  }
  validate() {
    if (
      this.nativeDisabled !== this.registry ||
      (this.registry && !this.runtime) ||
      (this.scriptPersistence && this.executionMode !== 'vm-script') ||
      this.maxOutputBytes < 4
    )
      throw bad();
  }
  get retains() {
    return this.executionMode === 'persistent-in-memory' || this.scriptPersistence;
  }
  spec(): ToolSpec {
    const spec = structuredClone(ptcSpecs[0]);
    spec.description +=
      ' ' +
      (this.executionMode === 'per-call'
        ? 'This is a fresh async function body. Nothing is retained after this call.'
        : this.executionMode === 'vm-script'
          ? 'Run a script without a top-level return.'
          : 'Statements copy earlier top-level bindings. Captured objects remain shared. Top-level return is not allowed.');
    spec.properties.timeoutMs.description =
      'Positive elapsed-time budget in milliseconds, including nested tool and approval waits. Default ' +
      Math.min(this.timeoutMs, this.maxTimeoutMs) +
      '; capped at ' +
      this.maxTimeoutMs +
      '. Zero does not disable the deadline.';
    return spec;
  }
}
const key = (name: string) => (/^[a-zA-Z_$][\w$]*$/u.test(name) ? name : JSON.stringify(name));
function typeOf(value: unknown, depth = 0): string {
  if (!value || typeof value !== 'object' || depth > 8) return 'JsonValue';
  const schema = value as Fields;
  if (Array.isArray(schema.enum) && schema.enum.length)
    return schema.enum.map((v) => JSON.stringify(v)).join(' | ');
  switch (schema.type) {
    case 'string':
    case 'null':
    case 'boolean':
      return schema.type;
    case 'number':
    case 'integer':
      return 'number';
    case 'array':
      return 'Array<' + typeOf(schema.items, depth + 1) + '>';
    case 'object': {
      const required = new Set(Array.isArray(schema.required) ? schema.required : []);
      const properties = (schema.properties ?? {}) as Fields;
      return (
        '{ ' +
        Object.keys(properties)
          .sort()
          .map((k) => key(k) + (required.has(k) ? '' : '?') + ': ' + typeOf(properties[k], depth + 1))
          .join('; ') +
        ' }'
      );
    }
    default:
      return 'JsonValue';
  }
}
export function declarations(definitions: ToolDefinition[]): string {
  const args: string[] = [],
    returns: string[] = [];
  for (const { function: tool } of definitions) {
    const name = key(tool.name),
      desc = tool.description.replace(/\s+/gu, ' ').trim().replaceAll('*/', '* /').replaceAll('`', "'");
    args.push('  /** ' + desc + ' */\n  ' + name + ': ' + typeOf(tool.parameters) + ';');
    const type =
      tool.name === 'read'
        ? '{ path: string; offset: number; lines: { number: number; text: string }[]; totalLines: number }'
        : tool.name === 'read_image'
          ? 'Image'
          : ['bash', 'pwsh'].includes(tool.name)
            ? 'string'
            : 'JsonValue';
    returns.push('  ' + name + ': ' + type + ';');
  }
  return [
    '## Writing code for run_code',
    '',
    'Call await tools.name(args). Only inspected values reach the next model step. A ToolCallError includes toolName.',
    '',
    '```ts',
    'type JsonValue = string | number | boolean | null | JsonValue[] | { [k: string]: JsonValue };',
    'interface Image { attachmentId: string; width: number; height: number }',
    'declare function inspect(...values: unknown[]): void;',
    'interface ToolArgsMap {',
    ...args,
    '}',
    '',
    'interface ToolOutputMap {',
    ...returns,
    '}',
    'type ToolName = keyof ToolOutputMap;',
    'declare class ToolCallError extends Error { readonly toolName: ToolName }',
    'declare const tools: { [K in ToolName]: (args: ToolArgsMap[K]) => Promise<ToolOutputMap[K]> };',
    '```',
  ].join('\n');
}
