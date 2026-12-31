import { isAbsolute, join } from 'node:path';
import { configuredDshHome } from './deepseek-upload-index.js';
import { Failure } from './errors.js';
import {
  type CacheConfig,
  type Definition,
  type ProjectionEvent,
  type ProjectionHeader,
  ProjectionCache,
} from './projection-cache.js';
import { meterUnits } from './sdk-projection-meter.js';
import { object } from './sdk-timeline.js';
import { isTokenCount } from './token-usage.js';

type Obj = Record<string, unknown>;
const identity = (v: unknown) => v;
const nonempty = (v: unknown) => typeof v === 'string' && !!v;
const route = (v: unknown) => v === null || (object(v) && nonempty(v.provider) && nonempty(v.model));
const string = (v: unknown) => v === null || nonempty(v);
const natural = (v: unknown) => v === null || isTokenCount(v);
const nullable = () => null;
function unit<T>(
  key: string,
  stateVersion: number,
  init: (h: ProjectionHeader) => T,
  valid: (v: unknown) => boolean,
  apply: (v: T, e: ProjectionEvent) => unknown,
  view?: (v: T) => unknown
): Definition {
  return {
    key,
    stateVersion,
    init,
    stateSchema: {
      parse(v) {
        if (!valid(v)) throw new Error('invalid projection');
        return v;
      },
    },
    apply: (v, e) => apply(v as T, e),
    ...(view ? { wire: { viewSchema: { parse: identity }, view: (v: unknown) => view(v as T) } } : {}),
  };
}
function cell(
  key: string,
  stateVersion: number,
  init: () => Obj,
  valid: (v: Obj) => boolean,
  apply: (v: Obj, e: ProjectionEvent) => unknown,
  view?: (s: Obj) => unknown
) {
  return unit(key, stateVersion, init, (v) => object(v) && valid(v), apply, view);
}
const assign = (type: string, key: string) => (v: unknown, e: ProjectionEvent) =>
  e.type === type ? e.data[key] : v;

function boundary(s: Obj, e: ProjectionEvent) {
  switch (e.type) {
    case 'turn/start':
      return { ...s, openTurnStartSeq: e.seq, lastTurn: e.data.turn };
    case 'turn/end':
      return { ...s, openTurnStartSeq: null };
    case 'step/start':
      return { ...s, lastStepStartSeq: e.seq, lastStepBoundary: { kind: 'start', seq: e.seq } };
    case 'step/end':
      return { ...s, lastStepBoundary: { kind: 'end', seq: e.seq } };
    default:
      return s;
  }
}
function titleInput(s: Obj, e: ProjectionEvent) {
  const { source, content } = e.data;
  if (e.type !== 'user/message' || !object(source) || source.kind !== 'user' || !Array.isArray(content)) return s;
  const text = content
    .filter((b) => b.type === 'text' && typeof b.text === 'string')
    .map((b) => b.text)
    .join('\n');
  if (!text.trim()) return s;
  return { first: s.first ?? { seq: e.seq, text }, count: Number(s.count) + 1, lastSeq: e.seq };
}
function selection(s: Obj, e: ProjectionEvent) {
  if (e.type === 'model/selection') return { ...s, pending: e.data };
  if (e.type !== 'request/header') return s;
  const h = e.data.header;
  if (!object(h) || !object(h.config)) throw new Error('missing header');
  const { provider, model } = h.config;
  const effort =
    object(h.adapterDefaults) && h.adapterDefaults.reasoningEffort === true ? undefined : h.config.reasoningEffort;
  const lastUsed = { provider, model, ...(effort === undefined ? {} : { reasoningEffort: effort }) };
  const p = s.pending;
  const match = object(p) && p.provider === provider && p.model === model && p.reasoningEffort === effort;
  return { lastUsed, pending: match ? null : p };
}

function sections(s: Obj, e: ProjectionEvent) {
  if (e.type === 'compaction/summary') return { ...s, needsRebuild: true };
  if (e.type !== 'system/message') return s;
  const msg = e.data.message,
    source = object(msg) ? msg.source : undefined;
  if (!object(msg) || !object(source) || !Array.isArray(source.sections) || !Array.isArray(msg.content)) {
    return { sections: [], complete: false, needsRebuild: true };
  }
  if (!source.reset && !source.sections.length) return s;
  const next = new Map((source.reset ? [] : (s.sections as Obj[])).map((item) => [item.name, item]));
  for (const item of source.sections) {
    if (item.state === 'retired') next.delete(item.name);
    else next.set(item.name, { name: item.name, order: item.order, text: msg.content[item.contentIndex].text });
  }
  return {
    sections: [...next.values()],
    complete: source.complete === true,
    needsRebuild: source.reset ? false : s.needsRebuild,
  };
}

type Inbox = { queues: Record<'next-turn' | 'next-step', Obj[]>; claim: { pending: Obj[]; interrupted: Obj[] } };
function validInbox(v: unknown) {
  if (!object(v) || !object(v.queues) || !object(v.claim)) return false;
  return [v.queues['next-turn'], v.queues['next-step'], v.claim.pending, v.claim.interrupted].every(
    (list) => Array.isArray(list) && list.every((m) => object(m) && nonempty(m.id))
  );
}
function inbox(s: Inbox, e: ProjectionEvent) {
  const { queues, claim } = s;
  switch (e.type) {
    case 'agent/inbox/spliced': {
      const { target, start, removedCount = 0, inserted, outcome } = e.data;
      if (
        (target !== 'next-turn' && target !== 'next-step') ||
        !isTokenCount(start) ||
        !isTokenCount(removedCount) ||
        start + removedCount > queues[target].length ||
        !Array.isArray(inserted)
      )
        throw new Error('invalid splice');
      const removed = queues[target].splice(start, removedCount, ...inserted);
      const ids = [...queues['next-step'], ...queues['next-turn']].map((m) => m.id);
      if (new Set(ids).size !== ids.length || !ids.every(nonempty)) throw new Error('duplicate message');
      if (outcome !== 'canceled') {
        claim.pending.push(...removed);
        break;
      }
      const discarded = new Set(removed.map((m) => m.id));
      for (const m of inserted) discarded.delete(m.id);
      claim.pending = claim.pending.filter((m) => !discarded.has(m.id));
      claim.interrupted = claim.interrupted.filter((m) => !discarded.has(m.id));
      break;
    }
    case 'step/start':
      claim.pending = [];
      break;
    case 'turn/end':
      claim.interrupted = object(e.data.reason) && e.data.reason.kind === 'interrupted' ? claim.pending : [];
      claim.pending = [];
      break;
    case 'session/end-seed':
      if (e.data.inherited === true) s.claim = { pending: [], interrupted: [] };
  }
  return s;
}
export function sdkProjectionUnits(): Definition[] {
  return [
    unit<unknown>('title', 1, nullable, string, assign('session/title', 'title'), identity),
    unit<unknown>(
      'workingDirectory',
      3,
      (h) => h.cwd ?? null,
      (v) => v === null || (typeof v === 'string' && isAbsolute(v)),
      assign('workspace-root/change', 'cwd'),
      identity
    ),
    unit<unknown>(
      'sandboxMode',
      1,
      nullable,
      (v) => v === null || v === 'read-only' || v === 'workspace-write' || v === 'danger-full-access',
      assign('sandbox/mode', 'mode')
    ),
    cell(
      'turnBoundary',
      2,
      () => ({ openTurnStartSeq: null, lastStepStartSeq: null, lastStepBoundary: null, lastTurn: 0 }),
      (v) =>
        natural(v.openTurnStartSeq) &&
        natural(v.lastStepStartSeq) &&
        isTokenCount(v.lastTurn) &&
        (v.lastStepBoundary === null ||
          (object(v.lastStepBoundary) &&
            ['start', 'end'].includes(String(v.lastStepBoundary.kind)) &&
            isTokenCount(v.lastStepBoundary.seq))),
      boundary
    ),
    cell(
      'titleInput',
      3,
      () => ({ first: null, count: 0, lastSeq: null }),
      (v) =>
        isTokenCount(v.count) &&
        natural(v.lastSeq) &&
        (v.first === null || (object(v.first) && nonempty(v.first.text) && isTokenCount(v.first.seq))),
      titleInput
    ),
    cell(
      'modelSelection',
      3,
      () => ({ lastUsed: null, pending: null }),
      (s) => route(s.lastUsed) && route(s.pending),
      selection,
      (s) => ({ lastUsed: s.lastUsed, next: s.pending ?? s.lastUsed })
    ),
    unit<unknown>('compactionAnsweredRoute', 1, nullable, route, (v, e) => {
      if (e.type !== 'assistant/message') return v;
      const msg = e.data.message;
      if (!object(msg) || !object(msg.source)) throw new Error('missing source');
      return { provider: msg.source.provider, model: msg.source.model };
    }),
    cell(
      'llmRetry',
      1,
      () => ({}),
      (s) => Object.values(s).every((v) => object(v) && isTokenCount(v.retry) && typeof v.retryId === 'string'),
      (s, e) => {
        if (e.type === 'step/start' || e.type === 'turn/end') return {};
        if (e.type === 'llm/retry') {
          const { provider, policyKey, retry, retryId } = e.data;
          return { ...s, [JSON.stringify([provider, policyKey])]: { retry, retryId } };
        }
        return s;
      }
    ),
    cell(
      'systemSections',
      4,
      () => ({ sections: [], complete: false, needsRebuild: false }),
      (s) =>
        Array.isArray(s.sections) &&
        s.sections.every(
          (row) =>
            object(row) &&
            typeof row.name === 'string' &&
            Number.isFinite(row.order) &&
            typeof row.text === 'string'
        ) &&
        typeof s.complete === 'boolean' &&
        typeof s.needsRebuild === 'boolean',
      sections
    ),
    unit<Inbox>(
      'inbox',
      3,
      () => ({ queues: { 'next-step': [], 'next-turn': [] }, claim: { pending: [], interrupted: [] } }),
      validInbox,
      inbox,
      (s) => s.queues
    ),
    ...meterUnits(),
  ];
}
export async function openProjectionCache(config?: CacheConfig) {
  if (!config) return;
  const home = configuredDshHome();
  if (!home) throw new Failure('invalid_config');
  try {
    return await ProjectionCache.open(join(home, 'storages'), sdkProjectionUnits(), config);
  } catch {
    throw new Failure('session_io');
  }
}
