import { Script } from 'node:vm';
import { availableParallelism } from 'node:os';
import { Failure } from './errors.js';
import { definition, policy } from './workflow-schema.js';
import { record, type ObjectValue } from './workflow-structured.js';
import { toolDetails, type ToolDefinition, type ToolResult } from './tools.js';
import { invalidArgs } from './tool-input.js';

const invalid = () => new Failure('invalid_config');
export class WorkflowConfig {
  installed = false;
  enabled = false;
  toolName = 'workflow';
  provider = 'spawn';
  enableRunInBackground = true;
  maxConcurrentAgents = 0;
  maxItemsPerCall = 4096;
  maxTotalAgents = 1000;
  syncTimeoutMs = 5000;
  maxResultChars = 50000;
  patch(id: string, fields: ObjectValue) {
    const engine = id === 'workflow-ptc';
    if (engine) this.installed = true;
    else this.enabled = true;
    for (const [k, v] of Object.entries(fields)) {
      if (engine && k === 'provider' && typeof v === 'string') {
        this.provider = v;
        continue;
      }
      if (!engine && k === 'toolName' && typeof v === 'string' && /^[\w-]{1,64}$/u.test(v)) {
        this.toolName = v;
        continue;
      }
      if (!engine && k === 'enableRunInBackground' && typeof v === 'boolean') {
        this.enableRunInBackground = v;
        continue;
      }
      if (
        !(
          engine
            ? ['maxConcurrentAgents', 'maxItemsPerCall', 'maxTotalAgents', 'syncTimeoutMs']
            : ['maxResultChars']
        ).includes(k) ||
        typeof v !== 'number' ||
        !Number.isInteger(v) ||
        v > 2 ** 31 - 1 ||
        v < (k === 'maxConcurrentAgents' ? 0 : 1)
      )
        throw invalid();
      Object.assign(this, { [k]: v });
    }
  }
  get slots() {
    return this.maxConcurrentAgents || Math.max(1, Math.min(16, availableParallelism() - 2));
  }
  get description() {
    return policy.replace('the workflow tool', 'the ' + this.toolName + ' tool');
  }
  spec(): ToolDefinition {
    const parameters = structuredClone(definition.input_schema);
    if (!this.enableRunInBackground) Reflect.deleteProperty(parameters.properties, 'run_in_background');
    return { type: 'function', function: { name: this.toolName, parameters, description: definition.description } };
  }
}
export function failure(code: string, reason: string): ToolResult {
  return { text: 'Error: ' + reason, code, [toolDetails]: { errorName: 'WorkflowError', omitErrorReason: true } };
}
export type WorkflowInput = { name: string; source: string; args?: ObjectValue; background: boolean };
function checkFields(fields: ObjectValue, spec: ObjectValue, path: string, issues: string[]) {
  const properties = spec.properties as Record<string, ObjectValue>;
  const required = (spec.required as string[]) ?? [];
  for (const [name, rule] of Object.entries(properties)) {
    const value = fields[name];
    const key = path + name;
    if (value === undefined) {
      if (required.includes(name)) issues.push('missing required property "' + key + '"');
      continue;
    }
    if (rule.type === 'array' && Array.isArray(value)) {
      value.forEach((entry, i) => {
        if (!record(entry)) issues.push('"' + key + '[' + i + ']" must be an object');
        else checkFields(entry, rule.items as ObjectValue, key + '[' + i + '].', issues);
      });
    } else if (rule.type === 'object' && record(value)) {
      if (rule.properties) checkFields(value, rule, key + '.', issues);
    } else if (rule.type === 'object' || rule.type === 'array' || typeof value !== rule.type) {
      issues.push(
        '"' + key + '" must be ' + (['array', 'object'].includes(String(rule.type)) ? 'an ' : 'a ') + rule.type
      );
    }
  }
}

export function decode(c: WorkflowConfig, input: ObjectValue): ToolResult | WorkflowInput {
  const issues: string[] = [];
  checkFields(input, definition.input_schema, '', issues);
  if (issues.length) return invalidArgs(issues.join('; '));
  if (input.run_in_background === true && !c.enableRunInBackground)
    return invalidArgs('run_in_background is disabled for this tool');
  const meta = input.meta as ObjectValue;
  for (const k of Object.keys(meta))
    if (!['name', 'description', 'whenToUse', 'phases'].includes(k))
      issues.push('meta.' + k + ' is not a recognized field (name/description/whenToUse/phases)');
  for (const k of ['name', 'description']) if (!meta[k]) issues.push('meta.' + k + ' must be a non-empty string');
  if (Array.isArray(meta.phases))
    meta.phases.forEach((p, i) => {
      const prefix = 'meta.phases[' + i + '].';
      for (const k of Object.keys(p))
        if (!['title', 'detail', 'provider', 'model'].includes(k))
          issues.push(prefix + k + ' is not a recognized field');
      if (!p.title) issues.push(prefix + 'title must be a non-empty string');
    });
  if (issues.length) return failure('META_INVALID', 'invalid meta: ' + issues.join('; '));
  const source = input.script as string;
  if (/^\s*export\s+const\s+meta\b/u.test(source))
    return failure('SCRIPT_PARSE', 'workflow meta belongs in the meta request field, not the script');
  // Parse in the host, never evaluate there. Execution uses an isolated worker.
  try {
    new Script('(async()=>{\n' + source + '\n})()');
  } catch {
    return failure('SCRIPT_PARSE', 'workflow script does not parse: invalid JavaScript');
  }
  if (!c.provider || c.provider !== c.provider.trim())
    return failure('INVALID_ARGUMENT', 'workflow subagentProvider must be a non-empty normalized string');
  if (c.provider !== 'spawn')
    return failure('AGENT_START', 'no subagent provider registered for "' + c.provider + '"');
  return {
    name: meta.name as string,
    source,
    args: input.args as ObjectValue | undefined,
    background: input.run_in_background === true,
  };
}

export const countText = (count: number) => count + ' agent' + (count === 1 ? '' : 's');
export function render(name: string, count: number, value: string, limit: number) {
  const view =
    value.length <= limit
      ? value
      : value.slice(0, limit) + '\n… [truncated: ' + (value.length - limit) + ' more characters]';
  return 'workflow "' + name + '" completed (' + countText(count) + ').\nReturn value:\n' + view;
}
