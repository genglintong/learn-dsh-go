type Input = { hint: string; attachments?: true };
export type CommandDescriptor = { definitionId?: string; name: string; description: string; input?: Input };
type Definition = CommandDescriptor & { action: string; hideInput?: boolean };
export type ResolvedCommand = Definition & { args: string };

const builtins: CommandDescriptor[] = [
  {
    definitionId: '@deepseek-ai/dsh-command-compact',
    name: 'compact',
    description: 'Compact older conversation history',
  },
  {
    definitionId: '@deepseek-ai/dsh-session-log-export',
    name: 'export',
    description: 'Download this Session log as a ZIP archive',
  },
  {
    definitionId: '@deepseek-ai/dsh-command-feedback',
    name: 'feedback',
    description: 'Record feedback about this session',
    input: { hint: '<text>' },
  },
  {
    definitionId: '@deepseek-ai/dsh-command-goal',
    name: 'goal',
    description: 'Set or view the goal for a long-running task',
    input: { hint: '[<objective>|clear|edit <objective>|pause|resume]', attachments: true },
  },
  {
    definitionId: '@deepseek-ai/dsh-permission-presets',
    name: 'permission',
    description: 'Switch the permission preset (sandbox mode + approval policy)',
    input: { hint: '<preset>' },
  },
  {
    definitionId: '@deepseek-ai/dsh-plan-mode',
    name: 'plan',
    description: 'Enter or leave plan mode',
    input: { hint: '[off|message]', attachments: true },
  },
];
const aliases = new Map(
  Object.entries({
    goal: '目标',
    plan: '计划',
    compact: '压缩',
    permission: '权限',
    feedback: '反馈',
    export: '导出',
  })
);
function builtin(d: CommandDescriptor) {
  return builtins.find((b) => d.definitionId === b.definitionId)?.name;
}

export class CommandRegistry {
  private readonly layers = new Map<string, Map<string, Definition>>();
  constructor(enabled: Record<string, boolean | undefined> = {}) {
    for (const item of builtins) {
      if (enabled[item.name])
        this.register('', { ...item, action: item.name, hideInput: item.name === 'feedback' });
    }
  }
  register(scope: string, definition: Definition) {
    if (
      !/^[a-z][a-z0-9_-]*$/u.test(definition.name) ||
      !definition.description.trim() ||
      !definition.action ||
      (definition.input !== undefined &&
        (!definition.input.hint.trim() ||
          (definition.input.attachments !== undefined && typeof definition.input.attachments !== 'boolean')))
    )
      throw new TypeError('invalid command definition');
    const entry = Object.freeze({
      ...definition,
      ...(definition.input ? { input: Object.freeze({ ...definition.input }) } : {}),
    });
    const layer = this.layers.get(scope) ?? new Map<string, Definition>();
    if (layer.has(entry.name)) throw new TypeError('duplicate command');
    layer.set(entry.name, entry);
    this.layers.set(scope, layer);
    return () => {
      if (layer.get(entry.name) !== entry) return;
      layer.delete(entry.name);
      if (!layer.size) this.layers.delete(scope);
    };
  }
  private view(scope: string) {
    const entries = new Map(this.layers.get(''));
    for (const [name, entry] of this.layers.get(scope) ?? []) entries.set(name, entry);
    return [...entries.values()].sort((a, b) => (a.name < b.name ? -1 : 1));
  }
  list(scope: string): CommandDescriptor[] {
    return this.view(scope).map(({ name, description, input, definitionId }) => ({
      name,
      description,
      ...(definitionId === undefined ? {} : { definitionId }),
      ...(input ? { input: { ...input } } : {}),
    }));
  }
  raw(scope: string, line: string): ResolvedCommand | undefined {
    const match = /^\/([a-z][a-z0-9_-]*)(?=$|[ \t\r\n])/u.exec(line);
    if (!match) return;
    const entry = this.view(scope).find((d) => d.name === match[1]);
    if (entry) return { ...entry, args: line.slice(match[0].length) };
  }
  query(scope: string, text: string): ResolvedCommand | undefined {
    const match = /^\/(\S+)(.*)$/su.exec(text.trim());
    if (!match) return;
    const [, word, tail] = match;
    const entries = this.view(scope);
    const entry =
      entries.find((d) => d.name === word) ??
      entries.find((d) => {
        const name = builtin(d);
        return name !== undefined && (name === word || aliases.get(name) === word);
      });
    if (!entry) return;
    switch (builtin(entry)) {
      case 'compact':
        if (tail) return;
        break;
      case 'permission':
        if (!tail) return;
        break;
      case 'goal':
      case 'plan':
        break;
      default:
        return;
    }
    return { ...entry, args: tail!.replace(/^[^\S \t\r\n]/u, ' ') };
  }
}

export const feedbackCategories = new Set([
  'task-result',
  'instruction-following',
  'product-interaction',
  'service-stability',
  'resource-cost',
  'security-privacy-permission',
  'other',
]);
export function feedback(text?: string, category?: string) {
  return { ...(text?.trim() ? { text: text.trim() } : {}), ...(category ? { category } : {}) };
}
