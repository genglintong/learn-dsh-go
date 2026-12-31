import { Failure, ProviderFailure } from './errors.js';

export type TokenCounts = { inputTokens: number; outputTokens: number; cacheReadTokens?: number; cacheWriteTokens?: number };
export type TokenUsage = TokenCounts & { totalTokens: number };

const fields = {
  input_tokens: 'inputTokens', output_tokens: 'outputTokens',
  cache_read_input_tokens: 'cacheReadTokens', cache_creation_input_tokens: 'cacheWriteTokens',
} as const;

const record = (value: unknown): value is Record<string, unknown> => !!value && typeof value === 'object' && !Array.isArray(value);
export const isTokenCount = (value: unknown): value is number => typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;

export function lastStreamUsage(stream: unknown): unknown {
  if (!Array.isArray(stream)) return;
  for (let index = stream.length - 1; index >= 0; index--) {
    const item: unknown = stream[index];
    if (record(item) && item.type === 'chunk' && record(item.chunk) && item.chunk.type === 'usage') return item.chunk.usage;
  }
}

export function reportedUsageSample(type: string, data: Record<string, unknown>): unknown {
  if (type === 'assistant/message' && data.usage !== undefined) return data.usage;
  if (type === 'assistant/message' || type === 'assistant/attempt') return lastStreamUsage(data.stream);
}

export function updateTokenCounts(target: TokenCounts, raw: unknown): void {
  if (!record(raw)) throw new ProviderFailure('MALFORMED_RESPONSE', 'DeepSeek Messages expected a JSON object');
  for (const [wire, local] of Object.entries(fields)) {
    const value = raw[wire];
    if (value === undefined) continue;
    if (!isTokenCount(value)) throw new ProviderFailure('MALFORMED_RESPONSE', `DeepSeek Messages stream: invalid ${wire}`);
    target[local] = value;
  }
}

export function totalUsage(usage: TokenCounts): TokenUsage {
  const { inputTokens, outputTokens, cacheReadTokens, cacheWriteTokens } = usage;
  return { ...usage, totalTokens: inputTokens + outputTokens + (cacheReadTokens ?? 0) + (cacheWriteTokens ?? 0) };
}

export function validateStoredUsage(value: unknown): void {
  if (value === undefined) return;
  if (!record(value) || !isTokenCount(value.inputTokens) || !isTokenCount(value.outputTokens) ||
      (value.cacheReadTokens !== undefined && !isTokenCount(value.cacheReadTokens)) ||
      (value.cacheWriteTokens !== undefined && !isTokenCount(value.cacheWriteTokens)) ||
      value.totalTokens !== totalUsage(value as TokenCounts).totalTokens) throw new Failure('session_corrupt');
}
