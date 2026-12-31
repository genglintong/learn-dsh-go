import { toolDetails, type Tool, type ToolResult } from './tools.js';
import type { Fields } from './sdk-timeline.js';

export type ToolField = {
  type: 'string' | 'integer' | 'number' | 'boolean' | 'array';
  description: string;
  enum?: readonly string[];
  items?: { type: 'string' };
};
export type ToolSpec = {
  name: string;
  description: string;
  properties: Record<string, ToolField>;
  required?: string[];
  parallel?: boolean;
};

export function invalidArgs(message: string): ToolResult {
  return {
    code: 'INVALID_ARGS',
    text: 'Error: invalid arguments: ' + message,
    [toolDetails]: { errorName: 'ToolArgsError', omitErrorReason: true },
  };
}

function issues(spec: ToolSpec, input: Fields): string {
  const errors: string[] = [];
  for (const key of spec.required ?? [])
    if (!Object.hasOwn(input, key)) errors.push('missing required property "' + key + '"');
  for (const [key, field] of Object.entries(spec.properties)) {
    if (!Object.hasOwn(input, key)) continue;
    const value = input[key],
      label = JSON.stringify(key);
    if (field.type === 'array') {
      if (!Array.isArray(value)) errors.push(label + ' must be an array');
      else
        for (const [i, x] of value.entries())
          if (typeof x !== 'string') errors.push('"' + key + '[' + i + ']" must be a string');
    } else if (field.type === 'integer') {
      if (!Number.isInteger(value)) errors.push(label + ' must be an integer');
    } else if (typeof value !== field.type) errors.push(label + ' must be a ' + field.type);
    else if (field.enum && !field.enum.includes(value as string))
      errors.push(label + ' must be one of ' + JSON.stringify(field.enum));
  }
  return errors.join('; ');
}

export function checkedTool(
  spec: ToolSpec,
  run: (args: Fields, signal: AbortSignal, callId: string) => Promise<ToolResult>
): Tool {
  const { name, description, properties, required } = spec;
  return {
    definition: {
      type: 'function',
      function: {
        name,
        description,
        parameters: { type: 'object', properties, ...(required ? { required } : {}) },
      },
    },
    concurrencySafe: spec.parallel ? true : undefined,
    run: () => undefined,
    async runContext(input, signal, callId) {
      const problem = issues(spec, input);
      if (problem) return invalidArgs(problem);
      if (signal.aborted) return { text: 'Error: tool call aborted', code: 'ABORTED' };
      return run(input, signal, callId);
    },
  };
}
