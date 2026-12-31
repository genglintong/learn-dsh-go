import { isDeepStrictEqual } from 'node:util';
import { Failure } from './errors.js';
import { assistantStreamTokens } from './sdk-assistant-stream-price.js';
import { buildSDKSurface, type SurfaceNode } from './sdk-compact.js';
import type { RequestHeader } from './sdk-request-header.js';
import { type SDKEventRow } from './sdk-timeline.js';
import { validateStoredUsage, type TokenUsage } from './token-usage.js';

export type PressurePolicy = { thresholdRatio: number; retainTokens?: number };

export function readPressurePolicy(): PressurePolicy {
  const ratio = process.env.DSH_COMPACTION_THRESHOLD_RATIO ?? '0.8';
  const retain = process.env.DSH_COMPACTION_RETAIN_TOKENS;
  const thresholdRatio = Number(ratio);
  const retainTokens = retain === undefined ? undefined : Number(retain);
  if (!/^\d+(?:\.\d+)?$/.test(ratio) || !(thresholdRatio > 0 && thresholdRatio <= 1) ||
      (retain === undefined ? thresholdRatio <= 0.16 : !/^\d+$/.test(retain) || !Number.isSafeInteger(retainTokens))) {
    throw new Failure('invalid_config');
  }
  return { thresholdRatio, retainTokens };
}

export function pressureBudget(policy: PressurePolicy, capacity: number, maxTokens: number) {
  const inputBudget = capacity - maxTokens;
  const threshold = Math.floor(Math.min(capacity * policy.thresholdRatio, inputBudget - 65_536));
  const retain = policy.retainTokens ?? Math.floor(inputBudget * 0.16);
  return threshold > 0 && retain < threshold ? { threshold, retain } : undefined;
}

export function measurePressure(rows: SDKEventRow[], header: RequestHeader, nodes: SurfaceNode[], price: (node: SurfaceNode) => number): number {
  const tools = header.tools?.length ? 4 + Math.ceil(JSON.stringify(header.tools).length / 4) : 0;
  const estimate = (items: SurfaceNode[]) => tools + items.reduce((sum, item) => sum + price(item), 0);
  const current = estimate(nodes);
  const assistant = rows.findLastIndex(row => row.event.type === 'assistant/message');
  if (assistant < 0) return current;
  const prefix = rows.slice(0, assistant);
  const request = prefix.findLast(row => row.event.type === 'request/header');
  if (!isDeepStrictEqual(request?.event.data.header, header)) return current;
  const { usage, stream } = rows[assistant].event.data;
  if (usage === undefined) return current;
  validateStoredUsage(usage);
  // Compare to the pre-assistant surface plus the assembled original provider reply.
  const anchor = estimate(buildSDKSurface(prefix).nodes) + assistantStreamTokens(stream);
  return current + Math.max(0, (usage as TokenUsage).totalTokens - anchor);
}
