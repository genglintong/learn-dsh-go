import { Failure } from './errors.js';

export type ToolCall = {
  id: string;
  type: 'function';
  function: { name: string; arguments: string };
};

export type ToolDefinition = {
  type: 'function';
  function: { name: string; description: string; parameters: Record<string, unknown> };
};

export type Tool = { definition: ToolDefinition; run: (args: Record<string, unknown>) => string | undefined };

function definition(name: string, description: string, properties: Record<string, unknown>, required?: string[]): ToolDefinition {
  return { type: 'function', function: {
    name, description, parameters: { type: 'object', properties, additionalProperties: false, required },
  } };
}

const catalogTools: Tool[] = [
  {
    definition: definition('catalog_status', 'Read the catalog status', {}),
    run: args => Object.keys(args).length === 0 ? 'catalog:ok' : undefined,
  },
  numberTool('catalog_total', 'Calculate the total for quantity', 'quantity', quantity => 'total:' + quantity * 7),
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

  constructor(private readonly profile = '', extensions: Tool[] = []) {
    if (profile !== '' && profile !== 'default' && profile !== 'status-only') {
      throw new Failure('invalid_config');
    }
    this.tools = [...catalogTools, ...extensions];
    const names = new Set(this.tools.map(tool => tool.definition.function.name));
    if (names.size !== this.tools.length) throw new Failure('duplicate_tool');
  }

  private allowed(name: string): boolean {
    return this.profile !== 'status-only' || name === 'catalog_status';
  }

  definitions(): ToolDefinition[] {
    return this.tools.map(tool => tool.definition).filter(({ function: { name } }) => this.allowed(name));
  }

  dispatch(call: ToolCall): { text: string; code?: string } {
    const name = call.function.name;
    const tool = this.tools.find(tool => tool.definition.function.name === name);
    if (!tool) return { text: 'unknown_tool', code: 'unknown_tool' };
    if (!this.allowed(name)) return { text: 'tool_denied', code: 'tool_denied' };

    let args: unknown;
    try {
      args = JSON.parse(call.function.arguments);
    } catch {
      return { text: 'invalid_arguments', code: 'invalid_arguments' };
    }
    if (typeof args === 'object' && args !== null && !Array.isArray(args)) {
      const text = tool.run(args as Record<string, unknown>);
      if (text !== undefined) return { text };
    }
    return { text: 'invalid_arguments', code: 'invalid_arguments' };
  }
}
