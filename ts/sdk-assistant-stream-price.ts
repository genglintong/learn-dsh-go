import { Failure } from './errors.js';
import { contentBlockTokens } from './sdk-surface-tokens.js';
import { object, type Fields } from './sdk-timeline.js';
import { isTokenCount } from './token-usage.js';

type PartialBlock = { kind: string; text: string[]; name: string; args: string[]; closed?: Fields };
const corrupt = (): never => { throw new Failure('session_corrupt'); };

function fragments(value: unknown): string {
  if (!Array.isArray(value) || !value.every(fragment => typeof fragment === 'string')) return corrupt();
  return value.join('');
}

function unpack(record: unknown): Fields {
  if (!object(record)) return corrupt();
  const { index } = record;
  switch (record.type) {
    case 'chunk': return object(record.chunk) ? record.chunk : corrupt();
    case 'text-chunks': return { type: 'text-delta', index, text: fragments(record.texts) };
    case 'reasoning-chunks': return { type: 'reasoning-delta', index, text: fragments(record.texts) };
    case 'tool-call-chunks': return { type: 'tool-call-delta', index, name: record.name, argumentsDelta: fragments(record.args) };
    default: return corrupt();
  }
}

/** Price the assembled provider output before any rewrite of the durable reply. */
export function assistantStreamTokens(stream: unknown): number {
  if (!Array.isArray(stream)) return corrupt();
  const partials = new Map<number, PartialBlock>();
  let truncated = false;
  for (const record of stream) {
    const chunk = unpack(record);
    if (chunk.type === 'usage') continue;
    if (chunk.type === 'finish') {
      if (!object(chunk.reason)) return corrupt();
      truncated = chunk.reason.kind === 'max-tokens';
      continue;
    }
    const { index } = chunk;
    if (!isTokenCount(index)) return corrupt();
    let partial = partials.get(index);
    if (!partial) {
      partial = { kind: '', text: [], name: '', args: [] };
      partials.set(index, partial);
    }
    if (partial.closed) continue; // The first block-end is authoritative.
    switch (chunk.type) {
      case 'block-start':
        if (typeof chunk.blockType !== 'string') return corrupt();
        partial.kind ||= chunk.blockType;
        break;
      case 'block-end':
        if (!object(chunk.block)) return corrupt();
        partial.closed = chunk.block;
        break;
      case 'text-delta':
      case 'reasoning-delta':
        if (typeof chunk.text !== 'string') return corrupt();
        partial.kind ||= chunk.type === 'text-delta' ? 'text' : 'reasoning';
        partial.text.push(chunk.text);
        break;
      case 'tool-call-delta':
        if (typeof chunk.argumentsDelta !== 'string') return corrupt();
        partial.kind ||= 'tool-call';
        if (typeof chunk.name === 'string' && chunk.name) partial.name = chunk.name;
        partial.args.push(chunk.argumentsDelta);
        break;
      default: return corrupt();
    }
  }
  let tokens = 0;
  for (const partial of partials.values()) {
    const type = partial.closed?.type ?? partial.kind;
    if (type === 'tool-call' && truncated) continue;
    if (partial.closed) tokens += contentBlockTokens(partial.closed);
    else if (type === 'tool-call') tokens += contentBlockTokens({ type, name: partial.name, arguments: partial.args.join('') });
    else if (type === 'text' || type === 'reasoning') tokens += contentBlockTokens({ type, text: partial.text.join('') });
    else return corrupt();
  }
  return tokens ? 4 + tokens : 0;
}
