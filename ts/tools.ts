import { runWithDeadline } from './deadline.js';
import { Failure } from './errors.js';
import type { UserContentBlock } from './attachments.js';

export type ToolCall = {
  id: string;
  type: 'function';
  function: { name: string; arguments: string };
};

export type ToolDefinition = {
  type: 'function';
  function: { name: string; description: string; parameters: Record<string, unknown> };
  deferLoading?: true;
};

type ToolArguments = Record<string, unknown>;
type ToolOutput = string | ToolResult | undefined;
export type Tool = {
  timeoutMs?: number;
  definition: ToolDefinition;
  // Mutable sources compare the captured entry to the live one. A new
  // definition with identical schema and name cannot answer an old step.
  current?: () => boolean;
  concurrencySafe?: true | ((rawArgs: unknown) => boolean);
  run: (args: ToolArguments) => ToolOutput;
  runContext?: (args: ToolArguments, signal: AbortSignal, callId: string) => ToolOutput | Promise<ToolOutput>;
};

export const toolDetails = Symbol('SDK tool result details');
export type ToolPage = {name:string; full:()=>string; withLocator:(path:string,hint:string)=>string};
export type ToolFormatter = (call: ToolCall, result: ToolResult) => Promise<ToolResult>;
export type ToolDetails = { page?: ToolPage; meta?: Record<string, unknown>; activation?: import('./delegate.js').Activation; blocks?: UserContentBlock[]; path?: string; errorName?: string; omitErrorReason?: true; isError?: true; concludeTurn?: true; programValue?: Record<string, unknown>; structured?: Record<string, unknown> };
export type ToolResult = { text: string; code?: string; [toolDetails]?: ToolDetails };
export type SDKToolGate = (call: ToolCall, args: ToolArguments, signal: AbortSignal) => Promise<ToolResult | undefined>;
export type SDKToolReviewer = (call: ToolCall, text: string, signal: AbortSignal) =>
  Promise<{ replacement?: ToolResult; context?: string[] } | undefined>;
type PreparedCall = { tool: Tool | undefined; args: ToolArguments } | ToolResult;

const invalidArguments: ToolResult = { text: 'invalid_arguments', code: 'invalid_arguments' };
const result = (output: ToolOutput): ToolResult =>
  output === undefined ? invalidArguments : typeof output === 'string' ? { text: output } : output;
export const toolAborted = { text: 'Error: tool call aborted', code: 'ABORTED' } as const;
export const cancelledResult = (result: ToolResult) =>
  result.code || result[toolDetails]?.isError ? result : toolAborted;
export const toolSkipped = { text: 'Error: tool call aborted before dispatch', code: 'ABORTED_BEFORE_DISPATCH' } as const;

export function definition(name: string, description: string, properties: Record<string, unknown>, required?: string[]): ToolDefinition {
  return { type: 'function', function: {
    name, description, parameters: { type: 'object', properties, additionalProperties: false, ...(required ? { required } : {}) },
  } };
}

const catalogTools: Tool[] = [
  {
    definition: definition('catalog_status', 'Read the catalog status', {}),
    concurrencySafe: true,
    run: args => Object.keys(args).length === 0 ? 'catalog:ok' : undefined,
  },
  {
    ...numberTool('catalog_total', 'Calculate the total for quantity', 'quantity', quantity => 'total:' + quantity * 7),
    concurrencySafe: true,
  },
];

export function numberTool(name: string, description: string, field: string, apply: (n: number) => string): Tool {
  return {
    definition: definition(name, description, {
      [field]: { type: 'integer', minimum: 1, maximum: 100 },
    }, [field]),
    run(args) {
      const n = args[field];
      if (Object.keys(args).length !== 1 || typeof n !== 'number' ||
          !Number.isInteger(n) || n < 1 || n > 100) return undefined;
      return apply(n);
    },
  };
}

export class Registry {
  private readonly tools: Tool[];

  constructor(private readonly profile = '', extensions: Tool[] = [], private readonly teaching = true,
    private readonly timed = false, private readonly bindings?: Registry) {
    if (profile !== '' && profile !== 'default' && profile !== 'status-only') {
      throw new Failure('invalid_config');
    }
    this.tools = teaching ? [...catalogTools, ...extensions] : [...extensions];
    const names = new Set(this.tools.map(tool => tool.definition.function.name));
    if (names.size !== this.tools.length) throw new Failure('duplicate_tool');
  }

  private allowed(name: string): boolean {
    return this.profile !== 'status-only' || name === 'catalog_status';
  }

  definitions(byName = false): ToolDefinition[] {
    const definitions = this.tools.map(tool => tool.definition).filter(({ function: { name } }) => this.allowed(name));
    if (byName) definitions.sort((a, b) => a.function.name < b.function.name ? -1 : a.function.name > b.function.name ? 1 : 0);
    return definitions;
  }

  withTools(tools: readonly Tool[], timed = this.timed): Registry {
    const additions = tools.filter(tool => !this.find(tool.definition.function.name));
    if (!additions.length && timed === this.timed) return this;
    const extensions = this.tools.slice(this.teaching ? catalogTools.length : 0);
    return new Registry(this.profile, [...extensions, ...additions], this.teaching, timed, this.bindings);
  }

  restrict(names: readonly string[]): Registry {
    const allowed = this.tools.filter(tool => names.includes(tool.definition.function.name));
    return new Registry(this.profile, allowed, false, this.timed, this.bindings);
  }

  private find(name: string): Tool | undefined {
    return this.tools.find(tool => tool.definition.function.name === name);
  }

  parallel(call: ToolCall): boolean {
    const { name, arguments: raw } = call.function;
    if (!this.allowed(name)) return false;
    try {
      const tool = this.find(name);
      if (tool?.current && !tool.current()) return false;
      const declaration = tool?.concurrencySafe;
      if (typeof declaration !== 'function') return declaration === true;
      let args: unknown;
      try {
        args = raw ? JSON.parse(raw) : {};
      } catch {
        args = raw;
      }
      return declaration.call(tool, args) === true;
    } catch {
      return false;
    }
  }

  private unknown(name: string, sdk: boolean, callable: string[] = []): ToolResult {
    const hint = callable.length ? '; tools you can call directly: ' + callable.join(', ') : '';
    if (sdk && !this.teaching) return { text: 'Error: unknown tool "' + name + '"' + hint, code:'UNKNOWN_TOOL',
      [toolDetails]: { errorName:'ToolNotFoundError', omitErrorReason:true } };
    return { text: 'unknown_tool', code: 'unknown_tool' };
  }

  private rejectBinding(name: string, sdk: boolean): ToolResult | undefined {
    const binding = this.bindings?.find(name);
    if (!binding || (binding.current && !binding.current())) return;
    const direct = this.tools.filter(t => this.allowed(t.definition.function.name) && (!t.current || t.current()));
    return this.unknown(name, sdk, direct.map(t => t.definition.function.name));
  }

  private prepare(call: ToolCall, sdk = false, reviewUnknown = false): PreparedCall {
    const name = call.function.name;
    let tool = this.find(name);
    if (!tool || (tool.current && !tool.current())) {
      const refusal = this.rejectBinding(name, sdk);
      if (refusal) return refusal;
      if (!sdk || this.teaching || !reviewUnknown) return this.unknown(name, sdk);
      tool = undefined;
    }
    if (!this.allowed(name)) return { text: 'tool_denied', code: 'tool_denied' };

    let args: unknown;
    try {
      const raw = call.function.arguments;
      args = sdk && raw === '' ? {} : JSON.parse(raw);
    } catch {
      return invalidArguments;
    }
    if (typeof args === 'object' && args !== null && !Array.isArray(args)) {
      return { tool, args: args as ToolArguments };
    }
    return invalidArguments;
  }

  dispatch(call: ToolCall): ToolResult {
    const prepared = this.prepare(call);
    if ('text' in prepared) return prepared;
    if (!prepared.tool) return this.unknown(call.function.name, false);
    return result(prepared.tool.run(prepared.args));
  }

  async dispatchSDK(call: ToolCall, signal: AbortSignal, before?: SDKToolGate): Promise<ToolResult> {
    const prepared = this.prepare(call, true, before !== undefined);
    if ('text' in prepared) return prepared;
    const { tool, args } = prepared;
    if (before) {
      const denied = await before(call, args, signal);
      if (denied) return denied;
      if (signal.aborted) return toolSkipped;
    }
    if (!tool) return this.unknown(call.function.name, true);
    try {
      const run = async (active: AbortSignal) => {
        if (tool.current && !tool.current()) return this.unknown(call.function.name, true);
        return result(tool.runContext ? await tool.runContext(args, active, call.id) : tool.run(args));
      };
      return await runWithDeadline<ToolResult>(signal, this.timed ? tool.timeoutMs : undefined, run, ms => ({
        text: 'Error: tool call timed out after ' + ms + 'ms', code: 'TOOL_TIMEOUT',
        [toolDetails]: { errorName: 'ToolTimeoutError', omitErrorReason: true },
      }));
    } catch (error) {
      if (signal.aborted && (error === signal.reason || (error instanceof Error && error.name === 'AbortError'))) {
        return toolAborted;
      }
      return { text: 'tool_execution_failed', code: 'tool_execution_failed' };
    }
  }
}
