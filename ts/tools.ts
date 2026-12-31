export type ToolCall = {
  id: string;
  type: 'function';
  function: { name: string; arguments: string };
};

type Tool = { name: string; run: (args: Record<string, unknown>) => string | undefined };

const catalogTools: Tool[] = [
  {
    name: 'catalog_status',
    run: args => Object.keys(args).length === 0 ? 'catalog:ok' : undefined,
  },
  {
    name: 'catalog_total',
    run(args) {
      const quantity = args.quantity;
      if (Object.keys(args).length !== 1 || typeof quantity !== 'number' ||
          !Number.isInteger(quantity) || quantity < 1 || quantity > 100) return undefined;
      return 'total:' + quantity * 7;
    },
  },
];

export function dispatch(call: ToolCall): { text: string; code?: string } {
  const tool = catalogTools.find(({ name }) => name === call.function.name);
  if (!tool) return { text: 'unknown_tool', code: 'unknown_tool' };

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
