import { isTokenCount, lastStreamUsage } from './token-usage.js';

export type TurnUsageEvent = { type: string; data: Record<string, unknown> };
type UsageRoute = { provider: string; model: string };
type UsageCounts = {
  uncachedInputTokens: number;
  outputTokens: number;
  totalTokens: number;
  cacheReadTokens?: number;
  cacheWriteTokens?: number;
  reasoningTokens?: number;
};
type AttemptUsage = UsageCounts & { route?: UsageRoute };
export type TurnTokenUsage = UsageCounts & { routes?: UsageRoute[] };

const object = (value: unknown): value is Record<string, unknown> =>
  value !== null && typeof value === 'object' && !Array.isArray(value);

const optionalCounts = ['cacheReadTokens', 'cacheWriteTokens', 'reasoningTokens'] as const;

function attributedRoute(message: unknown): UsageRoute | undefined {
  if (!object(message) || !object(message.source)) return;
  const { provider, model } = message.source;
  if (typeof provider === 'string' && provider && typeof model === 'string' && model) return { provider, model };
}

function accountAttempt(raw: unknown, route?: UsageRoute): AttemptUsage | undefined {
  if (!object(raw)) return;
  const { inputTokens, outputTokens, totalTokens, cacheReadTokens, cacheWriteTokens, reasoningTokens } = raw;
  if (!isTokenCount(inputTokens) || !isTokenCount(outputTokens) ||
      optionalCounts.some(key => raw[key] !== undefined && !isTokenCount(raw[key]))) return;
  if (isTokenCount(reasoningTokens) && reasoningTokens > outputTokens) return;
  const hasBothCaches = cacheReadTokens !== undefined && cacheWriteTokens !== undefined;
  const knownInput = inputTokens + Number(cacheReadTokens ?? 0) + Number(cacheWriteTokens ?? 0);
  if (!isTokenCount(knownInput)) return;
  const exact = totalTokens === undefined && hasBothCaches ? knownInput + outputTokens : totalTokens;
  if (!isTokenCount(exact) || exact - outputTokens < knownInput ||
      (hasBothCaches && exact - outputTokens !== knownInput)) return;
  const attempt: AttemptUsage = { uncachedInputTokens: inputTokens, outputTokens, totalTokens: exact, route };
  for (const field of optionalCounts) {
    if (isTokenCount(raw[field])) attempt[field] = raw[field];
  }
  return attempt;
}

function aggregate(attempts: readonly AttemptUsage[]): TurnTokenUsage | undefined {
  if (!attempts.length) return;
  const totals: TurnTokenUsage = { uncachedInputTokens: 0, outputTokens: 0, totalTokens: 0,
    cacheReadTokens: 0, cacheWriteTokens: 0, reasoningTokens: 0 };
  const routes = new Map<string, UsageRoute>();
  for (const attempt of attempts) {
    totals.uncachedInputTokens += attempt.uncachedInputTokens;
    totals.outputTokens += attempt.outputTokens;
    totals.totalTokens += attempt.totalTokens;
    if (!isTokenCount(totals.totalTokens)) return;
    for (const field of optionalCounts) {
      const sum = totals[field], count = attempt[field];
      if (sum === undefined || count === undefined) delete totals[field];
      else totals[field] = sum + count;
    }
    if (attempt.route) routes.set(`${attempt.route.provider}\0${attempt.route.model}`, attempt.route);
  }
  // Each component is bounded by the exact total of its attempt.
  if (attempts.every(attempt => attempt.route !== undefined)) totals.routes = [...routes.values()];
  return totals;
}

/** Project exact usage for one closed turn, using the persisted attempt boundaries. */
export function deriveTurnTokenUsage(events: readonly TurnUsageEvent[]): TurnTokenUsage | undefined {
  const start = events[0];
  const turn = start?.data.turn;
  if (start?.type !== 'turn/start' || !isTokenCount(turn) || turn === 0) return;
  const attempts: AttemptUsage[] = [];
  let state: 'idle' | 'open' | 'failed' | 'answered' | 'retry' = 'idle';
  let step: number | undefined;
  for (let index = 1; index < events.length; index++) {
    const { type, data } = events[index];
    switch (type) {
      case 'turn/start': return;
      case 'turn/end':
        if (data.turn === turn && state === 'idle' && index === events.length - 1) return aggregate(attempts);
        return;
      case 'step/start':
        if (data.turn !== turn || state !== 'idle' || !isTokenCount(data.step) || data.step === 0) return;
        step = data.step;
        state = 'open';
        break;
      case 'assistant/message':
      case 'assistant/attempt': {
        if (data.turn !== turn || data.step !== step || state !== 'open') return;
        const final = type === 'assistant/message';
        const usage = (final ? data.usage : undefined) ?? lastStreamUsage(data.stream);
        const attempt = accountAttempt(usage, final ? attributedRoute(data.message) : undefined);
        if (!attempt) return;
        attempts.push(attempt);
        state = final ? 'answered' : 'failed';
        break;
      }
      case 'llm/retry':
        if (data.turn !== turn || data.step !== step || state !== 'failed') return;
        state = 'retry';
        break;
      case 'llm/retry-started':
        if (data.turn !== turn || data.step !== step || state !== 'retry') return;
        state = 'open';
        break;
      case 'step/end':
        if (data.turn !== turn || data.step !== step || state === 'open' || state === 'idle') return;
        state = 'idle';
        break;
    }
  }
}
