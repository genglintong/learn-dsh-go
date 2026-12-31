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

type Tool = { definition: ToolDefinition; run: (args: Record<string, unknown>) => string | undefined };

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
  {
    definition: definition('catalog_total', 'Calculate the total for quantity', {
      quantity: { type: 'integer', minimum: 1, maximum: 100 },
    }, ['quantity']),
    run(args) {
      const quantity = args.quantity;
      if (Object.keys(args).length !== 1 || typeof quantity !== 'number' ||
          !Number.isInteger(quantity) || quantity < 1 || quantity > 100) return undefined;
      return 'total:' + quantity * 7;
    },
  },
];

export class Registry {
  constructor(private readonly profile = '') {
    if (profile !== '' && profile !== 'default' && profile !== 'status-only') {
      throw new Failure('invalid_config');
    }
  }

  private allowed(name: string): boolean {
    return this.profile !== 'status-only' || name === 'catalog_status';
  }

  definitions(): ToolDefinition[] {
    return catalogTools.map(tool => tool.definition).filter(({ function: { name } }) => this.allowed(name));
  }

  dispatch(call: ToolCall): { text: string; code?: string } {
    const name = call.function.name;
    const tool = catalogTools.find(tool => tool.definition.function.name === name);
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
