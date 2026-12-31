import { isDeepStrictEqual } from 'node:util';
import { Failure } from './errors.js';
import type { Message } from './runtime.js';
import { object, sdkMessageID, type SDKEvent } from './sdk-timeline.js';
import type { ToolChange, ToolHistory, ToolSchema } from './tool-history.js';

const corrupt = (): never => { throw new Failure('session_corrupt'); };
const positive = (value: unknown): value is number => Number.isSafeInteger(value) && Number(value) > 0;
const only = (value: object, keys: string[]) => Object.keys(value).every(key => keys.includes(key));

export function toolChanges(previous: readonly ToolSchema[], current: readonly ToolSchema[]): ToolChange[] {
  const before = new Set(previous.map(tool => tool.name)), after = new Set(current.map(tool => tool.name));
  return [
    ...current.filter(tool => !before.has(tool.name)).map(({ name }) => ({ type: 'tool-addition' as const, toolName: name })),
    ...previous.filter(tool => !after.has(tool.name)).map(({ name }) => ({ type: 'tool-removal' as const, toolName: name })),
  ];
}

export function readDeveloper(event: SDKEvent) {
  const { turn, step, headerSeq, message } = event.data;
  if (!only(event.data, ['turn', 'step', 'headerSeq', 'message']) || !positive(turn) || !positive(step) ||
      (Object.hasOwn(event.data, 'headerSeq') && !positive(headerSeq)) || event.surfaceOp !== 'append' || event.sourceEventSeqs?.length ||
      !object(message) || !only(message, ['id', 'role', 'content', 'source']) || message.role !== 'developer' ||
      typeof message.id !== 'string' || !sdkMessageID.test(message.id) ||
      !isDeepStrictEqual(message.source, { kind: 'tool-registry' }) || !Array.isArray(message.content) || !message.content.length) return corrupt();
  const names = new Set<string>();
  const changes: ToolChange[] = [];
  for (const block of message.content) {
    if (!object(block) || !only(block, ['type', 'toolName']) || (block.type !== 'tool-addition' && block.type !== 'tool-removal') ||
        typeof block.toolName !== 'string' || !block.toolName || names.has(block.toolName)) return corrupt();
    names.add(block.toolName);
    changes.push({ type: block.type, toolName: block.toolName });
  }
  const projected: Message = { role: 'developer', content: '', developer: { id: message.id, changes } };
  return { turn, step, headerSeq, message: projected, id: message.id, changes };
}

export class SDKToolHistory {
  private headerSeq = 0;
  private active: readonly ToolSchema[] = [];
  private expected: ToolChange[] = [];
  private declared = new Map<string, ToolSchema>();
  private available = new Set<string>();
  private history: ToolHistory = { tools: [], updates: [] };

  header(seq: number, tools: readonly ToolSchema[], reset: boolean): void {
    const redeclared = tools.some(tool => this.declared.has(tool.name) && !isDeepStrictEqual(this.declared.get(tool.name), tool));
    this.expected = this.headerSeq ? toolChanges(this.active, tools) : [];
    if (!this.headerSeq || reset || redeclared) {
      this.declared = new Map(tools.map(tool => [tool.name, tool]));
      this.available = new Set(tools.map(tool => tool.name));
      this.history = { tools, updates: [] };
    }
    this.headerSeq = seq;
    this.active = tools;
  }

  admit(event: SDKEvent, entry: ReturnType<typeof readDeveloper>): void {
    const added = entry.changes.filter(change => change.type === 'tool-addition');
    if (event.seq !== this.headerSeq + 1 || !isDeepStrictEqual(entry.changes, this.expected) ||
        entry.headerSeq !== (added.length ? this.headerSeq : undefined)) return corrupt();
    const additions = added.map(change => this.active.find(tool => tool.name === change.toolName) ?? corrupt());
    for (const tool of additions) {
      this.declared.set(tool.name, tool);
      this.available.add(tool.name);
    }
    for (const change of entry.changes) if (change.type === 'tool-removal') this.available.delete(change.toolName);
    this.history = { tools: this.history.tools, updates: [...this.history.updates, { id: entry.id, additions }] };
  }

  snapshot(): ToolHistory {
    if (this.active.length !== this.available.size || this.active.some(tool => !this.available.has(tool.name))) {
      return { tools: this.active, updates: [] };
    }
    return this.history;
  }
}
