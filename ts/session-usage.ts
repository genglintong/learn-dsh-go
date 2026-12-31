import { Failure } from './errors.js';
import { isTokenCount, reportedUsageSample } from './token-usage.js';
import type { TurnUsageEvent } from './turn-usage.js';

export type SessionTokenUsage = { uncachedInputTokens: number; outputTokens: number; cacheReadTokens: number; cacheWriteTokens: number };
type Attempt = { turn: number; step: number; buckets: SessionTokenUsage };

export type UsageCheckpoint = { totals: SessionTokenUsage; last: Attempt | null };

const zeroBuckets = (): SessionTokenUsage => ({ uncachedInputTokens: 0, outputTokens: 0, cacheReadTokens: 0, cacheWriteTokens: 0 });

function usageBuckets(sample: unknown): SessionTokenUsage {
  if (!sample || typeof sample !== 'object' || Array.isArray(sample)) throw new Failure('session_corrupt');
  const { inputTokens, outputTokens, cacheReadTokens, cacheWriteTokens } = sample as Record<string, unknown>;
  const read = cacheReadTokens ?? 0, written = cacheWriteTokens ?? 0;
  if (!isTokenCount(inputTokens) || !isTokenCount(outputTokens) || !isTokenCount(read) || !isTokenCount(written)) {
    throw new Failure('session_corrupt');
  }
  return { uncachedInputTokens: inputTokens, outputTokens, cacheReadTokens: read, cacheWriteTokens: written };
}

/** Four durable counters, including settled attempts within the current open turn. */
export class SessionUsageProjection {
  private current = zeroBuckets();
  private last?: Attempt;

  constructor(state?: UsageCheckpoint) {
    if (!state) return;
    this.current = { ...state.totals };
    this.last = state.last ? structuredClone(state.last) : undefined;
  }

  checkpoint(): UsageCheckpoint {
    return { totals: this.totals, last: this.last ? structuredClone(this.last) : null };
  }

  get totals(): SessionTokenUsage { return { ...this.current }; }

  apply({ type, data }: TurnUsageEvent): void {
    if (type !== 'assistant/message' && type !== 'assistant/attempt' && type !== 'llm/retry-started') return;
    const { turn, step } = data;
    const matching = this.last && this.last.turn === turn && this.last.step === step ? this.last : undefined;
    if (type === 'llm/retry-started') {
      if (matching) this.last = undefined;
      return;
    }
    const sample = reportedUsageSample(type, data);
    if (sample === undefined) return;
    if (!isTokenCount(turn) || !isTokenCount(step)) throw new Failure('session_corrupt');
    const buckets = usageBuckets(sample);
    const previous = matching?.buckets ?? zeroBuckets();
    const next: SessionTokenUsage = {
      uncachedInputTokens: this.current.uncachedInputTokens - previous.uncachedInputTokens + buckets.uncachedInputTokens,
      outputTokens: this.current.outputTokens - previous.outputTokens + buckets.outputTokens,
      cacheReadTokens: this.current.cacheReadTokens - previous.cacheReadTokens + buckets.cacheReadTokens,
      cacheWriteTokens: this.current.cacheWriteTokens - previous.cacheWriteTokens + buckets.cacheWriteTokens,
    };
    if (!Object.values(next).every(isTokenCount)) throw new Failure('session_corrupt');
    this.current = next;
    this.last = { turn, step, buckets };
  }
}
