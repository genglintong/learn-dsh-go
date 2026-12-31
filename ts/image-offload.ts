import { AssistantStreamFailure } from './assistant-stream.js';
import { Failure, ProviderFailure } from './errors.js';
import type { UserContentBlock } from './attachments.js';
import type { Message } from './runtime.js';

export const offloadedImages = Symbol('offloaded images');

export class ImageOffloadRequired extends ProviderFailure {
  constructor(readonly count: number, representation: 'raw' | 'base64') {
    super('IMAGE_OFFLOAD_REQUIRED', `DeepSeek Messages ${representation} request images exceed the route budget; ` +
      `${count} more oldest occurrence(s) must be offloaded.`, { offloadImages: count });
  }
}

type ImageBudget = { count: number; countQuantum: number; inlineBytes: number; inlineQuantum: number };

export function readImageBudget(): ImageBudget {
  function limit(name: string, fallback: number, maximum: number): number {
    const raw = process.env[name];
    if (raw === undefined) return fallback;
    const parsed = Number(raw);
    if (!/^[1-9]\d*$/.test(raw) || !Number.isSafeInteger(parsed) || parsed > maximum) throw new Failure('invalid_config');
    return parsed;
  }
  const count = limit('DSH_MAX_IMAGES_PER_REQUEST', 600, 600);
  const countQuantum = limit('DSH_IMAGE_OFFLOAD_COUNT_QUANTUM', 20, 600);
  const inlineBytes = limit('DSH_MAX_INLINE_REQUEST_IMAGE_BYTES', 20 * 1024 ** 2, 20 * 1024 ** 2);
  const inlineQuantum = limit('DSH_INLINE_IMAGE_OFFLOAD_BYTE_QUANTUM', 10 * 1024 ** 2, 20 * 1024 ** 2);
  if (countQuantum > count || inlineQuantum > inlineBytes) throw new Failure('invalid_config');
  return { count, countQuantum, inlineBytes, inlineQuantum };
}

export function imageBudgetFailure(lengths: readonly number[], budget: ImageBudget, inline: boolean): ImageOffloadRequired | undefined {
  if (!lengths.length) return;
  const maxBytes = inline ? budget.inlineBytes : 128 * 1024 ** 2;
  const byteQuantum = inline ? budget.inlineQuantum : 64 * 1024 ** 2;
  const total = lengths.reduce((bytes, length) => bytes + length, 0);
  const roundUp = (excess: number, quantum: number) => Math.ceil(Math.max(0, excess) / quantum) * quantum;
  const removeCount = roundUp(lengths.length - budget.count, budget.countQuantum);
  const removeBytes = roundUp(total - maxBytes, byteQuantum);
  const representation = inline ? 'base64' : 'raw';
  let removed = 0;
  for (const [count, length] of lengths.entries()) {
    if (count >= removeCount && (!removeBytes || removed > removeBytes || (byteQuantum === 1 && removed === removeBytes))) {
      if (count) return new ImageOffloadRequired(count, representation);
      return;
    }
    removed += length;
  }
  return new ImageOffloadRequired(lengths.length, representation);
}

export function imageInputBlocks(message: Message): readonly UserContentBlock[] | undefined {
  return message.role === 'tool' ? message.tool_content_blocks : message.user_content_blocks;
}

export function selectImages(message: Message, limit: number): number[] {
  const indexes: number[] = [];
  if (message.role === 'assistant' || limit <= 0) return indexes;
  let ordinal = 0;
  for (const block of imageInputBlocks(message) ?? []) {
    if (block.type !== 'image') continue;
    if (!message[offloadedImages]?.includes(ordinal)) {
      indexes.push(ordinal);
      if (indexes.length === limit) break;
    }
    ordinal++;
  }
  return indexes;
}

export function applyImageOffload(message: Message, indexes: readonly number[]): Message {
  const available = new Set(selectImages(message, imageInputBlocks(message)?.length ?? 0));
  let previous = -1;
  for (const index of indexes) {
    if (!Number.isSafeInteger(index) || Object.is(index, -0) || index <= previous || !available.has(index)) {
      throw new Failure('session_corrupt');
    }
    previous = index;
  }
  return { ...message, [offloadedImages]: [...message[offloadedImages] ?? [], ...indexes].sort((a, b) => a - b) };
}

// The caller owns the request array. Only projected message copies are changed.
export async function completeWithImageOffload(
  messages: Message[], complete: () => Promise<Message>, record?: (count: number) => Promise<void>, signal?: AbortSignal,
): Promise<Message> {
  for (;;) {
    try {
      return await complete();
    } catch (error) {
      const failure = error instanceof AssistantStreamFailure ? error.failure : error;
      if (!record || signal?.aborted || !(failure instanceof ImageOffloadRequired) || failure.count <= 0) throw error;
      const next = [...messages];
      let count = 0;
      for (const [position, message] of messages.entries()) {
        const indexes = selectImages(message, failure.count - count);
        if (!indexes.length) continue;
        next[position] = applyImageOffload(message, indexes);
        count += indexes.length;
        if (count === failure.count) break;
      }
      if (!count) throw error;
      await record(count);
      if (signal?.aborted) throw new Failure('provider_transport');
      for (const [position, message] of next.entries()) messages[position] = message;
    }
  }
}
