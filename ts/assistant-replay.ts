import type { AssistantBlock, Message } from './runtime.js';

type ReplayBlock = { type: AssistantBlock['type']; signature?: string };
export type AssistantReplay = { model: string; blocks: ReplayBlock[] };
export type ReplayIndex = Map<number, (AssistantReplay | undefined)[]>;

export function assistantReplay(message: Message): AssistantReplay | undefined {
  const { assistant_replay_model: model, assistant_blocks: blocks } = message;
  if (model === undefined || !blocks) return undefined;
  return { model, blocks: blocks.map(block => ({
    type: block.type, ...(block.type === 'reasoning' && block.signature !== undefined ? { signature: block.signature } : {}),
  })) };
}

// The timeline owns replay metadata. The journal owns the committed content.
export function journalMessages(messages: readonly Message[], timeline: (AssistantReplay | undefined)[] = []): Message[] {
  let ordinal = 0;
  return messages.map(message => {
    if (message.role !== 'assistant') return message;
    const replay = timeline[ordinal++];
    const { assistant_replay_model: _cachedModel, assistant_blocks: blocks, usage: _usage, maxTokensReached: _capped, stream: _stream, ...content } = message;
    if (!blocks) return content;
    const aligned = replay && replay.blocks.length === blocks.length &&
      blocks.every((block, index) => block.type === replay.blocks[index].type) ? replay : undefined;
    return {
      ...content,
      ...(aligned ? { assistant_replay_model: aligned.model } : {}),
      assistant_blocks: blocks.map((block, index) => {
        if (block.type !== 'reasoning') return block;
        const signature = aligned?.blocks[index].signature;
        return { type: 'reasoning', text: block.text ?? '', ...(signature === undefined ? {} : { signature }) };
      }),
    };
  });
}
