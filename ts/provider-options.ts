import { Failure } from './errors.js';
import type { Catalog } from './discovery.js';

const invalid = () => new Failure('invalid_config');
export function providerOptions(fields: Record<string, unknown>, cleanup = 0) {
  const o = {
    maxTokens: 256000,
    defaultContextWindow: 1000000,
    reasoningEffort: 'high',
    thinking: undefined as string | undefined,
    modelsTimeoutMs: 5000,
    modelsMaxAgeMs: 600000,
    fileQuotaCleanupBatch: cleanup,
  };
  for (const [k, v] of Object.entries(fields)) {
    if (k === 'thinking') {
      if (v !== 'enabled' && v !== 'disabled') throw invalid();
      o.thinking = v;
      continue;
    }
    if (k === 'reasoningEffort') {
      if (typeof v !== 'string' || !['off', 'low', 'high', 'max'].includes(v)) throw invalid();
      o.reasoningEffort = v;
      continue;
    }
    if (
      typeof v !== 'number' ||
      !Number.isFinite(v) ||
      v < 0 ||
      v > Number.MAX_SAFE_INTEGER ||
      (k !== 'modelsTimeoutMs' && !Number.isSafeInteger(v))
    )
      throw invalid();
    if (k === 'modelsTimeoutMs') {
      if (v === 0 || v > 2147483647) throw invalid();
    } else if (k === 'modelsMaxAgeMs') {
      if (v > 9223372036854) throw invalid();
    } else if (k === 'fileQuotaCleanupBatch') {
      if (v === 0 || v > 1000) throw invalid();
    } else if (k === 'maxTokens' || k === 'defaultContextWindow') {
      if (v === 0) throw invalid();
    } else throw invalid();
    o[k] = v;
  }
  if (o.thinking === 'disabled') {
    if (Object.hasOwn(fields, 'reasoningEffort') && o.reasoningEffort !== 'off') throw invalid();
    o.reasoningEffort = 'off';
  }
  return o;
}
export function publicRows(provider: string, catalog: Catalog, options: ReturnType<typeof providerOptions>) {
  return catalog.offered.map((m) => ({
    provider,
    id: m.id,
    name: m.name ?? m.id,
    description: m.description,
    inputModalities: m.inputModalities,
    context: { contextWindow: m.contextWindow ?? options.defaultContextWindow },
    defaultMaxTokens: m.maxTokens ?? options.maxTokens,
    defaultReasoningEffort: options.reasoningEffort,
    badge: catalog.badges.get(m.id),
    systemPromptUpdate: m.systemPromptUpdate,
    toolUpdate: m.toolUpdate,
  }));
}
