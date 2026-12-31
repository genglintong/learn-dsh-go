import type { Message } from './runtime.js';
import type { ToolDefinition } from './tools.js';

export type ToolSchema = ToolDefinition['function'];
export type ToolChange = { type: 'tool-addition' | 'tool-removal'; toolName: string };
export type ToolHistory = { tools: readonly ToolSchema[]; updates: readonly { id: string; additions: ToolSchema[] }[] };

/** A route may retain all changes, additions only, or just the active prefix. */
export function projectMessageTools(mode: 'in-history'|'addition-only'|undefined, messages: readonly Message[], active: readonly ToolDefinition[], history?: ToolHistory) {
  const developers = new Map(messages.flatMap(message => message.developer ? [[message.developer.id, message.developer] as const] : []));
  if (!mode || !history || history.updates.some(update => !developers.has(update.id))) {
    return { messages: messages.filter(message => message.role !== 'developer'), tools: mode ? active : active.map(({deferLoading: _loading, ...tool})=>tool) };
  }

  const available = new Map(history.tools.map(tool => [tool.name, tool]));
  let baseline = history.tools;
  let retainedFrom = 0;
  for (const [index, update] of history.updates.entries()) {
    const changes = developers.get(update.id)!.changes;
    const reset = (!available.size && update.additions.length > 0) || changes.some(change => change.type === 'tool-removal');
    for (const tool of update.additions) available.set(tool.name, tool);
    for (const change of changes) if (change.type === 'tool-removal') available.delete(change.toolName);
    if (reset && mode === 'addition-only') {
      baseline = [...available.values()];
      retainedFrom = index + 1;
    }
  }

  const offered = new Set(baseline.map(tool => tool.name));
  const declarations = new Map<string, ToolDefinition>(baseline.map(tool => [tool.name, { type: 'function', function: tool }]));
  const retained = new Set<string>();
  for (const update of history.updates.slice(retainedFrom)) {
    retained.add(update.id);
    for (const tool of update.additions) if (!declarations.has(tool.name)) {
      declarations.set(tool.name, { type: 'function', function: tool, deferLoading: true });
    }
  }
  const projected = messages.flatMap(message => {
    if (message.role !== 'developer') return [message];
    const developer = message.developer;
    if (!developer || !retained.has(developer.id)) return [];
    const changes = developer.changes.filter(change => {
      if (change.type === 'tool-removal') return mode === 'in-history' && offered.delete(change.toolName);
      if (change.type !== 'tool-addition' || !declarations.has(change.toolName) || offered.has(change.toolName)) return false;
      offered.add(change.toolName);
      return true;
    });
    return changes.length ? [{ ...message, developer: { ...developer, changes } }] : [];
  });
  return { messages: projected, tools: [...declarations.values()] };
}
