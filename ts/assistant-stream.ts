import { Failure, ProviderFailure, type ProviderFacts } from './errors.js';
import type { Message } from './runtime.js';
import type { TokenUsage } from './token-usage.js';

export type StreamBlock = { type: 'text' | 'reasoning'; text: string } |
  { type: 'tool-call'; id: string; name: string; arguments: string };
type ReplayBlock = { type: StreamBlock['type']; signature?: string };
type StreamReason = { kind: 'stop' | 'tool-calls' | 'max-tokens' } |
  { kind: 'error' | 'aborted'; failure: ProviderFacts };
export type StreamChunk = { type: 'block-start'; index: number; blockType: StreamBlock['type'] } |
  { type: 'text-delta' | 'reasoning-delta'; index: number; text: string } |
  { type: 'tool-call-delta'; index: number; id: string; name?: string; argumentsDelta: string } |
  { type: 'block-end'; index: number; block: StreamBlock } | { type: 'usage'; usage: TokenUsage } |
  { type: 'finish'; reason: StreamReason; replayState?: { response: { kind: 'deepseek-messages'; version: 1; model: string }; blocks: ReplayBlock[] } };
type DeltaRun = { time0: number; index: number; dt: number[] };
export type AssistantStreamRecord = { type: 'chunk'; time: number; chunk: StreamChunk } |
  (DeltaRun & { type: 'text-chunks' | 'reasoning-chunks'; texts: string[] }) |
  (DeltaRun & { type: 'tool-call-chunks'; id: string; name?: string; args: string[] });

export class AssistantStream {
  constructor(private readonly observe?: (chunk:StreamChunk)=>void) {}
  readonly records: AssistantStreamRecord[] = [];
  private lastTime = 0;

  push(chunk: StreamChunk): void {
    this.observe?.(chunk);
    const time = Date.now();
    const last = this.records.at(-1);
    const gap = time - this.lastTime;
    if (chunk.type === 'text-delta' || chunk.type === 'reasoning-delta') {
      const type = chunk.type === 'text-delta' ? 'text-chunks' : 'reasoning-chunks';
      if (last?.type === type && last.index === chunk.index) {
        last.dt.push(gap);
        last.texts.push(chunk.text);
      } else this.records.push({ type, time0: time, index: chunk.index, dt: [], texts: [chunk.text] });
    } else if (chunk.type === 'tool-call-delta') {
      if (last?.type === 'tool-call-chunks' && last.index === chunk.index && last.id === chunk.id && last.name === chunk.name) {
        last.dt.push(gap);
        last.args.push(chunk.argumentsDelta);
      } else this.records.push({ type: 'tool-call-chunks', time0: time, index: chunk.index, id: chunk.id,
        ...(chunk.name !== undefined ? { name: chunk.name } : {}), dt: [], args: [chunk.argumentsDelta] });
    } else this.records.push({ type: 'chunk', time, chunk });
    this.lastTime = time;
  }
}

export function providerFailure(reason: Error) {
  return { code: reason instanceof ProviderFailure ? reason.code : 'UNKNOWN', message: reason.message,
    ...(reason instanceof ProviderFailure ? reason.metadata : {}) };
}

export class AssistantStreamFailure extends Failure {
  constructor(readonly failure: Error, readonly stream: AssistantStreamRecord[], readonly partial?: Message) {
    super(failure.message);
  }
}

export function streamFailure(failure: Error, signal?: AbortSignal, stream = new AssistantStream(), partial?: Message): AssistantStreamFailure {
  if (!signal?.aborted) stream.push({ type: 'finish', reason: { kind: 'error', failure: providerFailure(failure) } });
  return new AssistantStreamFailure(failure, stream.records, partial);
}
