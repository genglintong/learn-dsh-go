import { Failure } from './errors.js';
import { object, type SDKEvent } from './sdk-timeline.js';
import { isTokenCount } from './token-usage.js';

const textTokens = (value: string) => Math.ceil(value.length / 4);
const wrappedSurfaceTypes = new Set(['assistant/message', 'system/message', 'developer/message', 'tool/result']);

export type ShadowPrice = { start: number; end: number; tokens: number };

export function shadowPrice(data: SDKEvent['data']): ShadowPrice {
  const { shadowedRange: range, shadowedTokenCount: tokens } = data;
  // These endpoints follow the surface's order after replacements, not sequence order.
  if (!object(range) || !isTokenCount(range.start) || !isTokenCount(range.end) || !isTokenCount(tokens)) {
    throw new Failure('session_corrupt');
  }
  return { start: range.start, end: range.end, tokens };
}

export function canPriceSurfaceEvent(type: string): boolean {
  return type === 'user/message' || wrappedSurfaceTypes.has(type);
}

/** Fixed structural price of the original event, before request routing and image offload. */
export function surfaceMessageTokens(event: SDKEvent): number {
  const message = event.type === 'user/message' ? event.data : event.data.message;
  if (!object(message) || !Array.isArray(message.content) || !message.content.every(object)) throw new Failure('session_corrupt');
  const blocks = message.content;
  if (message.role === 'system') {
    const text = blocks.map(block => {
      if (block.type !== 'text') return JSON.stringify(block);
      if (typeof block.text !== 'string') throw new Failure('session_corrupt');
      return block.text.trim();
    }).filter(Boolean).join('\n\n');
    return text ? 4 + textTokens(text) : 0;
  }
  if (!blocks.length && (event.type === 'assistant/message' || event.type === 'developer/message' || event.type === 'system/message')) return 0;
  return blocks.reduce((total, block) => total + contentBlockTokens(block), 4);
}

export function contentBlockTokens(block: SDKEvent['data']): number {
  switch (block.type) {
    case 'text':
    case 'reasoning':
      if (typeof block.text !== 'string') throw new Failure('session_corrupt');
      return 4 + textTokens(block.text);
    case 'tool-call':
      if (typeof block.name !== 'string' || typeof block.arguments !== 'string') throw new Failure('session_corrupt');
      return 4 + textTokens(block.name) + textTokens(block.arguments);
    case 'image': {
      const { offloaded: _offloaded, ...reference } = block;
      return 4 + textTokens(JSON.stringify(reference));
    }
    default:
      return 4 + textTokens(JSON.stringify(block));
  }
}
