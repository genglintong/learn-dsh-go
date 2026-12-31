import type { Definition, ProjectionEvent } from './projection-cache.js';
import { object, type SDKEvent } from './sdk-timeline.js';
import { assistantStreamTokens } from './sdk-assistant-stream-price.js';
import { surfaceMessageTokens } from './sdk-surface-tokens.js';
import { isTokenCount } from './token-usage.js';
import { ContextPressureProjection, type PressureCheckpoint } from './sdk-context-pressure.js';
import { ContextBreakdownProjection, type BreakdownCheckpoint } from './sdk-context-breakdown.js';
import { SessionUsageProjection, type UsageCheckpoint } from './session-usage.js';

type Obj = Record<string, unknown>;
const numbers = (x: unknown, ...keys: string[]) => object(x) && keys.every((k) => isTokenCount(x[k]));
const prices = (x: unknown) => numbers(x, 'start', 'end', 'tokens');
const buckets = (x: unknown) =>
  numbers(x, 'uncachedInputTokens', 'outputTokens', 'cacheReadTokens', 'cacheWriteTokens');

function meter<T>(
  key: string,
  stateVersion: number,
  init: () => T,
  valid: (x: Obj) => boolean,
  step: (s: T, e: SDKEvent) => T,
  view?: (s: T) => unknown
): Definition {
  return {
    key,
    stateVersion,
    init,
    stateSchema: {
      parse(v) {
        if (!object(v) || !valid(v)) throw new Error('invalid meter');
        return v;
      },
    },
    apply: (v, e) => step(v as T, e as SDKEvent),
    ...(view ? { wire: { viewSchema: { parse: (v: unknown) => v }, view: (v: unknown) => view(v as T) } } : {}),
  };
}

function measure(s: Obj, e: ProjectionEvent): Obj {
  if (s.invalidSeq !== null) return s;
  const invalid = () => ({ ...s, invalidSeq: e.seq });
  switch (e.type) {
    case 'request/header':
      return { ...s, headerSeq: e.seq };
    case 'step/start':
      return s.stepStart !== null ? invalid() : { ...s, stepStart: { turn: e.data.turn, step: e.data.step } };
    case 'step/end':
    case 'assistant/message': {
      if (!object(s.stepStart) || s.stepStart.turn !== e.data.turn || s.stepStart.step !== e.data.step)
        return invalid();
      if (e.type === 'step/end') return { ...s, stepStart: null };
      try {
        const usage = s.headerSeq === null ? null : (e.data.usage ?? null);
        const assistantTokens =
          usage === null ? surfaceMessageTokens(e as SDKEvent) : assistantStreamTokens(e.data.stream);
        return { ...s, anchor: { headerSeq: s.headerSeq, assistantTokens, usage } };
      } catch {
        return invalid();
      }
    }
    default:
      return s;
  }
}
export function meterUnits(): Definition[] {
  return [
    meter<UsageCheckpoint>(
      'tokenUsage',
      2,
      () => new SessionUsageProjection().checkpoint(),
      (s) =>
        buckets(s.totals) &&
        (s.last === null || (object(s.last) && numbers(s.last, 'turn', 'step') && buckets(s.last.buckets))),
      (s, e) => {
        const p = new SessionUsageProjection(s);
        p.apply(e);
        return p.checkpoint();
      },
      (s) => s.totals
    ),
    meter<PressureCheckpoint>(
      'contextPressure',
      6,
      () => ({ surfaceTokens: 0 }),
      (s) =>
        numbers(s, 'surfaceTokens') &&
        ['contextWindow', 'pressureTokens', 'sampledSurfaceTokens'].every(
          (k) => s[k] === undefined || isTokenCount(s[k])
        ) &&
        (s.claim === undefined || prices(s.claim)),
      (s, e) => {
        const p = new ContextPressureProjection(s);
        p.apply(e);
        return p.checkpoint();
      },
      (s) => new ContextPressureProjection(s).view()
    ),
    meter<BreakdownCheckpoint>(
      'contextBreakdown',
      7,
      () => new ContextBreakdownProjection().checkpoint(),
      (s) =>
        numbers(s, 'surfaceTokens') &&
        numbers(s.breakdown, 'systemTokens', 'toolsTokens', 'messageTokens') &&
        Array.isArray(s.systems) &&
        s.systems.every((m) => numbers(m, 'seq', 'tokens')) &&
        (s.claim === undefined ||
          (object(s.claim) &&
            prices(s.claim) &&
            Array.isArray(s.claim.systemSeqs) &&
            s.claim.systemSeqs.every(isTokenCount))),
      (s, e) => {
        const p = new ContextBreakdownProjection(s);
        p.apply(e);
        return p.checkpoint();
      },
      (s) => s.breakdown
    ),
    meter<Obj>(
      'tokenMeasurement',
      2,
      () => ({ headerSeq: null, stepStart: null, anchor: null, invalidSeq: null }),
      (s) =>
        (s.invalidSeq === null || isTokenCount(s.invalidSeq)) &&
        (s.headerSeq === null || isTokenCount(s.headerSeq)) &&
        (s.stepStart === null || numbers(s.stepStart, 'turn', 'step')) &&
        (s.anchor === null || numbers(s.anchor, 'assistantTokens')),
      measure
    ),
  ];
}
