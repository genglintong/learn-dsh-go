import { createHash } from 'node:crypto';
import { Failure } from './errors.js';
import { remapSDKEvent } from './sdk-native-timeline.js';
import { object, rowEvents, type SDKEvent, type SDKEventRow } from './sdk-timeline.js';

const supportedV2 = new Set([
  'agent/inbox/spliced', 'turn/start', 'turn/end', 'step/start', 'step/end',
  'user/message', 'assistant/message', 'assistant/attempt', 'tool/call', 'tool/result',
  'llm/retry', 'llm/retry-started', 'request/header', 'request/context', 'session/end-seed',
  'session/title', 'session/title-llm-request',
]);

export const supportsNativeV2 = (type: string): boolean => supportedV2.has(type);

const corrupt = (): never => { throw new Failure('session_corrupt'); };
const unsupported = (): never => { throw new Failure('session_format_unsupported'); };

export function migrateNativeV2Prompts(rows: SDKEventRow[], id: string): SDKEventRow[] {
  const result: SDKEventRow[] = [];
  const mapping: number[] = [0];
  const original = new Set<string>(), emitted = new Set<string>();
  let step: { turn: number; step: number } | undefined;
  let head: number | undefined;
  let prompt = '';

  const emitSystem = (anchor: SDKEvent, text: string): void => {
    if (!step) return unsupported();
    const identity = JSON.stringify(['session-format-v2-to-v3', id, anchor.seq - 1, anchor.type]);
    const messageId = 'v2-to-v3-system-' + createHash('sha256').update(identity).digest('hex');
    if (original.has(messageId) || emitted.has(messageId)) return unsupported();
    emitted.add(messageId);
    const event: SDKEvent = { seq: result.length + 1, time: anchor.time, type: 'system/message',
      data: { ...step, message: { id: messageId, role: 'system', content: text === '' ? [] : [{ type: 'text', text }],
        source: { kind: 'plugin', plugin: '@deepseek-ai/dsh-system-prompt' } } },
      ...(head === undefined ? { surfaceOp: 'append' }
        : { surfaceOp: { op: 'replace', startSeq: head, endSeq: head }, sourceEventSeqs: [head] }),
    };
    result.push({ event });
    head = event.seq;
    prompt = text;
  };

  for (const row of rows) {
    for (const source of rowEvents(row)) {
      if (source.seq !== mapping.length) return corrupt();
      let data = source.data;
      const messages = source.type === 'user/message' ? [data]
        : source.type === 'assistant/message' || source.type === 'tool/result' ? [data.message]
          : source.type === 'agent/inbox/spliced' ? data.inserted : source.type === 'session/title-llm-request' ? data.messages : [];
      if (!Array.isArray(messages)) return corrupt();
      for (const message of messages) {
        if (!object(message) || typeof message.id !== 'string' || !message.id) return corrupt();
        if (emitted.has(message.id)) return unsupported();
        original.add(message.id);
      }
      if (source.surfaceOp !== undefined && head === undefined) return unsupported();
      if (source.type === 'request/header') {
        if (!object(data.header)) return corrupt();
        const { system, ...header } = data.header;
        const text = typeof system === 'string' ? system : '';
        if (text !== prompt) emitSystem(source, text);
        if (Array.isArray(header.tools) && !header.tools.length) delete header.tools;
        if (object(header.adapterDefaults) && !Object.keys(header.adapterDefaults).length) delete header.adapterDefaults;
        data = { ...data, header };
      }
      const seq = result.length + 1;
      const event = remapSDKEvent({ ...source, data }, seq, reference => {
        if (typeof reference !== 'number' || !Number.isSafeInteger(reference) || reference < 1 || reference >= mapping.length) return corrupt();
        return mapping[reference];
      });
      mapping.push(seq);
      result.push({ event });
      if (source.type === 'step/start') {
        const { turn, step: number } = data;
        if (typeof turn !== 'number' || !Number.isSafeInteger(turn) || turn < 1 ||
            typeof number !== 'number' || !Number.isSafeInteger(number) || number < 1) return corrupt();
        step = { turn, step: number };
        if (head === undefined) emitSystem(source, '');
      } else if (source.type === 'step/end' || source.type === 'turn/end') step = undefined;
    }
  }
  return result;
}
