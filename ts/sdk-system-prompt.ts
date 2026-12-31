import { mcpSection } from './mcp-config.js';
import type { TextBlock } from './attachments.js';
import { Failure } from './errors.js';
import type { Message } from './runtime.js';
import type { SurfaceNode } from './sdk-compact.js';
import { goalGuidance, type SDKGoalConfig } from './sdk-goal.js';
import { planPolicySection, planStatusSection } from './sdk-plan.js';
import { surfaceMessageTokens } from './sdk-surface-tokens.js';
import { object, rowEvents, sdkMessageID, type SDKEvent, type SDKEventRow } from './sdk-timeline.js';

const personaSection = 'deployment:persona-prefix';
const goalSection = 'tool:goal';
const childSection = 'tool:subagent';
const sectionOrders = { 'harness:identity': -1000, [personaSection]: 0, [planPolicySection]: 500, [planStatusSection]: 501, 'team:policy': 600, 'tools:ptc-only': 800, 'context:file-reference':900,'tool:schedule':2500,'ui:deliverable-file-references':9000, 'tools:sdk':5000, 'tool:bash': 1000, 'tool:pwsh': 1010, 'tool:read': 1100, 'tool:write': 1200, 'tool:edit': 1300, 'tool:apply_patch': 1350, 'tool:glob': 1400, 'tool:grep': 1500, 'tool:jobs': 1600, 'tool:web_search': 2000, 'tool:web_fetch': 2100, [goalSection]: 2400, 'tool:workflow':2600, [childSection]: 2800, 'tool:structured_output':9900 } as const;
const sectionNames = ['harness:identity', personaSection, planPolicySection, planStatusSection, 'team:policy', 'tools:ptc-only','context:file-reference', 'tool:bash', 'tool:pwsh', 'tool:read', 'tool:write', 'tool:edit', 'tool:apply_patch', 'tool:glob', 'tool:grep', 'tool:jobs', 'tool:web_search', 'tool:web_fetch', goalSection, 'tool:schedule','tool:workflow', childSection, 'tools:sdk','ui:deliverable-file-references','tool:structured_output'] as const;
const replacement = (name: SectionName) => `The following replaces the earlier instructions from ${name}.`;
const removal = `The earlier instructions from ${personaSection} no longer apply.`;
const defaultPersona = 'You are a helpful software engineer assistant.';

export function sdkSystemSections(goals: SDKGoalConfig): SectionTexts {
  return { [personaSection]: (process.env.DSH_SYSTEM_PROMPT ?? defaultPersona).trim(),
    ...(goals.tools ? { [goalSection]: goalGuidance(goals.blockedAfter) } : {}) };
}

export const hasSystemEvents = (rows: SDKEventRow[]) =>
  rows.some(row => rowEvents(row).some(event => event.type === 'system/message'));

export function nativeSystemHeadMissing(rows: SDKEventRow[]): boolean {
  for (const row of rows) {
    const first = rowEvents(row).find(event => event.surfaceOp === 'append');
    if (first) return first.type !== 'system/message';
  }
  return false;
}

type SectionName = typeof sectionNames[number] | `mcp:${string}` | 'mcp-resource-servers' | `tool:${string}`;
const isCustomTool=(name:unknown):name is `tool:${string}`=>typeof name==='string'&&/^tool:[\w-]{1,64}$/u.test(name)&&!(sectionNames as readonly string[]).includes(name);
const sectionOrder = (name: SectionName):number => mcpSection(name) ? 3100 : (sectionOrders as Record<string,number>)[name]??2600;
const orderedSections = (texts: SectionTexts):SectionName[] => {
  const extra=Object.keys(texts).filter(key=>mcpSection(key)||isCustomTool(key)).sort() as SectionName[];
  return [...sectionNames,...extra].sort((a,b)=>sectionOrder(a)-sectionOrder(b));
};
export type SectionTexts = Partial<Record<SectionName, string>>;
type Section = { name: SectionName; order: number; state: 'active'; contentIndex: number; noticeIndex?: number[] };
type SystemMessage = {
  id: string;
  role: 'system';
  content: TextBlock[];
  source: { kind: 'system-prompt'; sections?: Section[]; reset?: true };
};
type SystemData = { turn: number; step: number; message: SystemMessage };
export type SystemIntent = { message: SystemMessage; target?: number };

export type SystemState = { recorded: boolean; sections: SectionTexts; rebuild?: boolean; protectedHeadMissing?: boolean };

function systemMessage(id: string, texts: SectionTexts, notices: SectionTexts, reset = false): SystemMessage {
  const content: TextBlock[] = [];
  const sections: Section[] = [];
  for (const name of orderedSections(texts)) {
    const text = texts[name];
    if (text === undefined) continue;
    const notice = notices[name];
    const noticeIndex = content.length;
    if (notice) content.push({ type: 'text', text: notice });
    sections.push({ name, order: sectionOrder(name), state: 'active', contentIndex: content.length,
      ...(notice ? { noticeIndex: [noticeIndex] } : {}) });
    content.push({ type: 'text', text });
  }
  return { id, role: 'system', content, source: { kind: 'system-prompt', sections, ...(reset ? { reset: true } : {}) } };
}

export function systemIntents(state: SystemState, configured: SectionTexts, id: () => string, nodes: readonly SurfaceNode[] = []): SystemIntent[] {
  if (state.protectedHeadMissing) return [];
  const active = { ...configured };
  if (!active[personaSection] && state.sections[personaSection] === undefined) delete active[personaSection];
  if (state.rebuild) {
    const [head, ...additions] = nodes.filter(node => node.message.role === 'system');
    const clear = additions.filter(node => node.message.user_text_blocks?.length).map(node =>
      ({ message: systemMessage(id(), {}, {}), target: node.seq }));
    return [...clear, { message: systemMessage(id(), active, {}, true), target: head?.seq }];
  }
  const changes: SectionTexts = {}, notices: SectionTexts = {};
  for (const name of orderedSections(active)) {
    const text = active[name], previous = state.sections[name];
    if (text === undefined || text === previous) continue;
    changes[name] = text;
    if (previous !== undefined && name !== planStatusSection) notices[name] = text ? replacement(name) : removal;
  }
  if (state.recorded && !Object.keys(changes).length) return [];
  return [{ message: systemMessage(id(), changes, notices) }];
}

export function commitSystem(state: SystemState, message: SystemMessage): void {
  state.recorded = true;
  if (!message.source.sections) {
    state.sections = {};
    state.rebuild = true;
    return;
  }
  if (message.source.reset) {
    state.sections = {};
    state.rebuild = false;
  }
  for (const { name, contentIndex } of message.source.sections) state.sections[name] = message.content[contentIndex].text;
}

export function requestSystemMessage(message: SystemMessage, seq: number): Message {
  const texts = message.content.map(block => block.text);
  return { role: 'system', content: texts.filter(Boolean).join('\n\n'), systemSeq: seq,
    ...(texts.length ? { user_text_blocks: texts } : {}) };
}

const corrupt = (): never => { throw new Failure('session_corrupt'); };
const syncIndex = (value: unknown): value is number => typeof value === 'number' && Number.isSafeInteger(value) && value > 0;
const only = (record: object, keys: string[]) => Object.keys(record).every(key => keys.includes(key));

export function readSystemEvent(event: SDKEvent): SystemData {
  const { turn, step, message } = event.data;
  if (!only(event.data, ['turn', 'step', 'message']) || !syncIndex(turn) || !syncIndex(step) ||
      !object(message) || !only(message, ['id', 'role', 'content', 'source']) || message.role !== 'system' ||
      typeof message.id !== 'string' || !message.id) return corrupt();
  const { content, source } = message;
  if (!object(source) || !only(source, ['kind', 'sections', 'reset']) || source.kind !== 'system-prompt' ||
      (Object.hasOwn(source, 'reset') && source.reset !== true) ||
      !Array.isArray(content) || !content.every(block =>
        object(block) && only(block, ['type', 'text']) && block.type === 'text' && typeof block.text === 'string')) return corrupt();
  if (!Object.hasOwn(source, 'sections')) return { turn, step, message: message as SystemMessage };
  if (!sdkMessageID.test(message.id) || !Array.isArray(source.sections) ||
      content.some(block => block.text.trim() !== block.text)) return corrupt();
  let index = 0, previousOrder = -1001, previousName = '';
  for (const section of source.sections) {
    if (!object(section) || !only(section, ['name', 'order', 'state', 'contentIndex', 'noticeIndex']) ||
        (!sectionNames.some(name => name === section.name) && !mcpSection(section.name) && !isCustomTool(section.name)) || section.state !== 'active') return corrupt();
    const name = section.name as SectionName;
    const order = sectionOrder(name);
    if (section.order !== order || order < previousOrder || (order === previousOrder && (order !== 3100 || name <= previousName))) return corrupt();
    previousName = name;
    if (Object.hasOwn(section, 'noticeIndex')) {
      if (source.reset || !Array.isArray(section.noticeIndex) || section.noticeIndex.length !== 1 ||
          section.noticeIndex[0] !== index) return corrupt();
      const notice = content[index++]?.text;
      if (notice !== replacement(name) && !(name === personaSection && notice === removal)) return corrupt();
    }
    if (section.contentIndex !== index || index >= content.length || name !== personaSection && !content[index].text) return corrupt();
    index++;
    previousOrder = order;
  }
  if (index !== content.length) return corrupt();
  return { turn, step, message: message as SystemMessage };
}

export function projectSystem(nodes: SurfaceNode[], state: SystemState, event: SDKEvent, afterRevision: number): void {
  const { message } = readSystemEvent(event);
  const node = { seq: event.seq, afterRevision, message: requestSystemMessage(message, event.seq), structuralTokens: surfaceMessageTokens(event) };
  if (event.surfaceOp === 'append') {
    if (event.sourceEventSeqs?.length) return corrupt();
    nodes.push(node);
  } else {
    const target = event.sourceEventSeqs?.[0];
    if (!state.rebuild || !object(event.surfaceOp) || event.surfaceOp.op !== 'replace' || event.sourceEventSeqs?.length !== 1 ||
        event.surfaceOp.startSeq !== target || event.surfaceOp.endSeq !== target) return corrupt();
    const index = nodes.findIndex(item => item.seq === target && item.message.role === 'system');
    if (index < 0) return corrupt();
    node.afterRevision = nodes[index].afterRevision;
    nodes[index] = node;
  }
  commitSystem(state, message);
}
