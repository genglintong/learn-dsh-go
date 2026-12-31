import { invalidArgs } from './tool-input.js';
import { type Tool, toolDetails } from './tools.js';
import { structuredText } from './workflow-schema.js';

export type ObjectValue = Record<string, unknown>;
export const record = (v: unknown): v is ObjectValue => typeof v === 'object' && v !== null && !Array.isArray(v);
const scalar = (kind: unknown, value: unknown) =>
  kind === 'null'
    ? value === null
    : kind === 'integer'
      ? Number.isInteger(value)
      : kind === 'number'
        ? Number.isFinite(value)
        : typeof value === kind;

// Keep the accepted language separate from validation of model replies.
export function supported(schema: unknown): schema is ObjectValue {
  function accepts(node: unknown, depth: number): boolean {
    if (!record(node) || depth > 128) return false;
    if (
      (typeof node.title !== 'string' && node.title !== undefined) ||
      (typeof node.description !== 'string' && node.description !== undefined)
    )
      return false;
    const remaining = Object.keys(node).filter(
      (k) => !['description', 'title', 'examples', 'default', 'type'].includes(k)
    );
    const kind = node.type;
    if ('oneOf' in node)
      return (
        kind === undefined &&
        remaining.length === 1 &&
        Array.isArray(node.oneOf) &&
        node.oneOf.length >= 2 &&
        node.oneOf.every((child) => accepts(child, depth + 1))
      );
    if (!Object.hasOwn(node, 'type')) return remaining.length === 0;
    const { properties: props = {}, required = [], additionalProperties: extra = true } = node;
    if (kind === 'object') {
      if (
        remaining.some((k) => !['properties', 'required', 'additionalProperties'].includes(k)) ||
        !record(props) ||
        typeof extra !== 'boolean'
      )
        return false;
      return (
        Array.isArray(required) &&
        required.every((k) => typeof k === 'string' && Object.hasOwn(props, k)) &&
        Object.values(props).every((child) => accepts(child, depth + 1))
      );
    }
    if (kind === 'array')
      return remaining.every((k) => k === 'items') && (!('items' in node) || accepts(node.items, depth + 1));
    if (
      typeof kind !== 'string' ||
      !['string', 'number', 'integer', 'boolean', 'null'].includes(kind) ||
      remaining.some((k) => k !== 'const' && k !== 'enum')
    )
      return false;
    if (
      'enum' in node &&
      (!Array.isArray(node.enum) ||
        !node.enum.length ||
        !node.enum.every((x) => scalar(kind, x)) ||
        ('const' in node && !node.enum.includes(node.const)))
    )
      return false;
    return !('const' in node) || scalar(kind, node.const);
  }
  return record(schema) && schema.type === 'object' && accepts(schema, 0);
}

export function check(node: ObjectValue, value: unknown, path = ''): string {
  if (Array.isArray(node.oneOf)) {
    const n = node.oneOf.filter((child) => !check(child, value, path)).length;
    return n === 1 ? '' : '"' + path + '" must match exactly one oneOf branch (matched ' + n + ')';
  }
  if (!Object.hasOwn(node, 'type')) return '';
  if (node.type === 'object' && record(value)) {
    const keys = (node.properties ?? {}) as Record<string, ObjectValue>;
    const errors: string[] = [];
    const prefix = path ? path + '.' : '';
    for (const k of (node.required ?? []) as string[])
      if (!Object.hasOwn(value, k)) errors.push('missing required property "' + prefix + k + '"');
    for (const [k, v] of Object.entries(value)) {
      if (Object.hasOwn(keys, k)) errors.push(check(keys[k], v, prefix + k));
      else if (node.additionalProperties === false)
        errors.push('"' + prefix + k + '" is not a declared property (additionalProperties: false)');
    }
    return errors.filter(Boolean).join('; ');
  }
  if (node.type === 'array' && Array.isArray(value))
    return !node.items
      ? ''
      : (value.map((v, i) => check(node.items as ObjectValue, v, path + '[' + i + ']')).find(Boolean) ?? '');
  if (node.type === 'object' || node.type === 'array' || !scalar(node.type, value))
    return (
      '"' +
      path +
      '" must be ' +
      (node.type === 'null' ? '' : /^[aio]/.test(String(node.type)) ? 'an ' : 'a ') +
      node.type
    );
  if (Array.isArray(node.enum) && !node.enum.includes(value)) return '"' + path + '" is not an allowed value';
  return 'const' in node && node.const !== value ? '"' + path + '" has the wrong fixed value' : '';
}

export function capture(schema: ObjectValue): Tool {
  return {
    definition: {
      type: 'function',
      function: { name: 'structured_output', description: structuredText, parameters: schema },
    },
    run(args) {
      const err = check(schema, args);
      if (err) return invalidArgs(err);
      return {
        text: 'Structured output recorded.',
        [toolDetails]: { concludeTurn: true, structured: args, programValue: { recorded: true } },
      };
    },
  };
}
