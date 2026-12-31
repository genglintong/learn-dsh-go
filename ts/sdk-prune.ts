import { isDeepStrictEqual } from 'node:util';
import { readUserContent, promptText, type UserContentBlock } from './attachments.js';
import { Failure } from './errors.js';
import { object, type Fields, type SDKEvent } from './sdk-timeline.js';

const marker = '\n\n[... tool result middle pruned ...]\n\n';
export type ToolPrunePolicy = { threshold: number; head: number; tail: number };

export function readToolPrunePolicy(): ToolPrunePolicy | undefined {
  const enabled = process.env.DSH_TOOL_RESULT_PRUNER ?? '';
  if (!enabled) return;
  if (enabled !== '1') throw new Failure('invalid_config');
  const chars = (name: string, fallback: number) => {
    const raw = process.env[name];
    if (raw === undefined) return fallback;
    const value = Number(raw);
    if (!/^\d+$/.test(raw) || !Number.isSafeInteger(value)) throw new Failure('invalid_config');
    return value;
  };
  const threshold = chars('DSH_TOOL_PRUNE_THRESHOLD_CHARS', 8192);
  const head = chars('DSH_TOOL_PRUNE_HEAD_CHARS', 4096);
  const tail = chars('DSH_TOOL_PRUNE_TAIL_CHARS', 1024);
  if (head + marker.length + tail > threshold) throw new Failure('invalid_config');
  return { threshold, head, tail };
}

function toolContent(data: Fields): UserContentBlock[] {
  if (!object(data.message) || !Array.isArray(data.message.content)) throw new Failure('session_corrupt');
  return data.message.content.map(value => {
    const block = readUserContent(value);
    if (!block) throw new Failure('session_corrupt');
    return block;
  });
}

function pruneContent(blocks: UserContentBlock[], count: number, head: number, tail: number): UserContentBlock[] {
  const result: UserContentBlock[] = [];
  let offset = 0;
  let marked = false;
  for (const block of blocks) {
    if (block.type !== 'text') {
      result.push(block);
      continue;
    }
    const points = Array.from(block.text);
    const end = offset + points.length;
    const insertMarker = !marked && offset < count - tail && end > head;
    const text = points.slice(0, Math.max(0, head - offset)).join('') +
      (insertMarker ? marker : '') + points.slice(Math.max(0, count - tail - offset)).join('');
    if (text) result.push({ ...block, text });
    if (insertMarker) marked = true;
    offset = end;
  }
  return result;
}

export function pruneToolResult(data: Fields, policy: ToolPrunePolicy): Fields | undefined {
  const blocks = toolContent(data);
  const count = Array.from(promptText(blocks)).length;
  if (count <= policy.threshold) return;
  return { ...data, message: { ...data.message as Fields, content: pruneContent(blocks, count, policy.head, policy.tail) } };
}

export function verifyToolPrune(markerEvent: SDKEvent, replacement: SDKEvent, source: Fields, seq: number, tokenPrices: readonly number[]): void {
  const { data, surfaceOp, sourceEventSeqs } = markerEvent;
  const op = replacement.surfaceOp;
  if (surfaceOp || sourceEventSeqs?.length || !object(op) || op.startSeq !== seq || op.endSeq !== seq ||
      !isDeepStrictEqual(replacement.sourceEventSeqs, [seq]) ||
      !tokenPrices.some(tokens => isDeepStrictEqual(data, { shadowedRange: { start: seq, end: seq }, shadowedSeqs: [seq], shadowedTokenCount: tokens }))) {
    throw new Failure('session_corrupt');
  }
  const original = toolContent(source);
  const shortened = toolContent(replacement.data);
  const originalText = promptText(original), shortenedText = promptText(shortened);
  const size = Array.from(originalText).length;
  const shortenedSize = Array.from(shortenedText).length;
  if (shortenedSize >= size) throw new Failure('session_corrupt');
  // Replay verifies the stored replacement even when pruning is disabled or budgets changed.
  for (let at = shortenedText.indexOf(marker); at >= 0; at = shortenedText.indexOf(marker, at + 1)) {
    const head = shortenedText.slice(0, at), tail = shortenedText.slice(at + marker.length);
    if (!originalText.startsWith(head) || !originalText.endsWith(tail)) continue;
    const content = pruneContent(original, size, Array.from(head).length, Array.from(tail).length);
    const expected = { ...source, message: { ...source.message as Fields, content } };
    if (isDeepStrictEqual(replacement.data, expected)) return;
  }
  throw new Failure('session_corrupt');
}
