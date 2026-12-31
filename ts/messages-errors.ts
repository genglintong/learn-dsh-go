import { ProviderFailure } from './errors.js';
import { object } from './sdk-timeline.js';

const quota = /\binsufficient[\s_-]+(?:quota|balance|credits?)\b|\b(?:quota|usage[\s_-]+limit)[\s_-]+(?:exceeded|exhausted|reached)\b|\bexceed(?:ed|s)?[\s_-]+(?:(?:your|the)[\s_-]+)?(?:current[\s_-]+)?quota\b|\b(?:balance|credits?)[\s_-]+(?:exhausted|depleted)\b|\bout[\s_-]+of[\s_-]+(?:credits?|budget)\b/i;
const contextOverflow = [
  /(?:^|[^a-z0-9])context[\s_-](?:length|window)[\s_-](?:exceed(?:ed|s)?|overflow(?:ed)?|limit[\s_-]exceeded)(?:$|[^a-z0-9])/i,
  /\b(?:maximum|max)(?:\s+(?:allowed|supported))?\s+context\s+(?:length|window)\b/i,
  /\b(?:request|prompt|input|messages?)\s+(?:is\s+|are\s+)?too\s+(?:large|long)\s+for\s+(?:(?:this|the)\s+)?(?:model(?:'s)?\s+)?context(?:\s+window)?\b/i,
  /\b(?:input|prompt|request)\s+(?:is\s+)?too\s+(?:long|large)\s+for\s+(?:this|the)\s+model\b/i,
  /\b(?:input|prompt|request|messages?)\b.{0,40}\b(?:exceed(?:s|ed)?|overflows?|is\s+larger\s+than)\b.{0,40}\b(?:the\s+)?(?:model(?:'s)?\s+)?context(?:\s+(?:length|window))?\b/i,
];

export function providerErrorDetails(raw: unknown): { type: string; detail: string } {
  if (!object(raw) || !object(raw.error)) return { type: '', detail: '' };
  const { type, code, message } = raw.error;
  return { type: typeof type === 'string' ? type : '',
    detail: [code, type, message].filter((value): value is string => typeof value === 'string').join(' ') };
}

export function messagesFailure({ type, detail }: ReturnType<typeof providerErrorDetails>, status?: number, retryAfter?: string | null): ProviderFailure {
  let code: string;
  if (status === 401 || status === 403 || type === 'authentication_error' || type === 'permission_error') code = 'AUTH';
  else if (status === 402 || quota.test(detail)) code = 'QUOTA';
  else if (status === 429 || type === 'rate_limit_error') code = 'RATE_LIMIT';
  else if (contextOverflow.some(pattern => pattern.test(detail))) code = 'CONTEXT_WINDOW_EXCEEDED';
  else if (status === 400 || status === 413 || type === 'invalid_request_error') code = 'INVALID_REQUEST';
  else if (status === undefined || status >= 500 || type === 'api_error' || type === 'overloaded_error') code = 'SERVER';
  else code = `HTTP_${status}`;

  const delay = retryAfter == null ? NaN : /^\d+(?:\.\d+)?$/.test(retryAfter) ? Number(retryAfter) * 1000 : Date.parse(retryAfter) - Date.now();
  return new ProviderFailure(code, `DeepSeek Messages request failed (${status ?? 'stream error'})`, {
    ...(status === undefined ? {} : { status }),
    ...(Number.isFinite(delay) && delay > 0 ? { providerRetryAfterMs: delay } : {}),
  });
}
