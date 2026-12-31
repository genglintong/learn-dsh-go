import { usingMessages } from './account-provider.js';
import type { ProviderFacts } from './errors.js';
import { Failure } from './errors.js';
import { object, type SDKEvent } from './sdk-timeline.js';

const codes = ['EMPTY_RESPONSE', 'INVALID_TOOL_ARGUMENTS', 'RATE_LIMIT', 'SERVER', 'TIMEOUT', 'TRANSPORT'];
export const maxRetries = 5;
const initialDelay = 500;
const maximumDelay = 10_000;
const jitter = 0.1;
export const retryPolicyKey = JSON.stringify(['normal', maxRetries, codes, initialDelay, maximumDelay, jitter]);

export function retryDelay(failure: ProviderFacts, retry: number): number | undefined {
  if (retry > maxRetries || !codes.includes(failure.code)) return undefined;
  const declared = failure.providerRetryAfterMs;
  if (declared !== undefined) return declared <= maximumDelay ? declared : undefined;
  return Math.min(initialDelay * 2 ** (retry - 1) * (1 - jitter + 2 * jitter * Math.random()), maximumDelay);
}

export type RetryProgress = { id: string; count: number; waiting: boolean };

export function restoreRetry(event: SDKEvent, previous?: RetryProgress): RetryProgress {
  const { retryId, retry, failure, maxRetries: limit, delayMs, provider, mode, policyKey } = event.data;
  const corrupt = () => new Failure('session_corrupt');
  if (event.surfaceOp || event.sourceEventSeqs?.length || typeof retryId !== 'string' || !retryId ||
      typeof retry !== 'number' || !Number.isSafeInteger(retry) || retry < 1 || retry > maxRetries) throw corrupt();
  if (event.type === 'llm/retry-started') {
    if (!previous?.waiting || previous.id !== retryId || previous.count !== retry) throw corrupt();
    return { ...previous, waiting: false };
  }
  if (previous?.waiting || previous && previous.id !== retryId || retry !== (previous?.count ?? 0) + 1 ||
      !usingMessages(provider) || mode !== 'normal' || policyKey !== retryPolicyKey || limit !== maxRetries ||
      typeof delayMs !== 'number' || !(delayMs > 0 && delayMs <= maximumDelay) || !object(failure) ||
      typeof failure.code !== 'string' || !codes.includes(failure.code) || typeof failure.message !== 'string' ||
      (failure.providerRetryAfterMs !== undefined && failure.providerRetryAfterMs !== delayMs)) throw corrupt();
  return { id: retryId, count: retry, waiting: true };
}
