import { Failure } from './errors.js';
import { expandSources, remapSDKEvent } from './sdk-native-timeline.js';
import { supportsNativeV2 } from './sdk-native-v2.js';
import { normalizeNativeV0 } from './sdk-native-v0.js';
import { object, type Fields, type SDKEvent } from './sdk-timeline.js';

const utf8 = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });
const corrupt = (): never => { throw new Failure('session_corrupt'); };
const unsupported = (): never => { throw new Failure('session_format_unsupported'); };
const coordinate = (value: unknown): value is number =>
  typeof value === 'number' && Number.isSafeInteger(value) && value >= 0;

type PackedText = { type: 'text-chunks'; time0: number; index: number; dt: number[]; texts: string[] };
function packedTextEnd(record: PackedText): number {
  let current = record.time0;
  for (const gap of record.dt) {
    current += gap;
    if (!Number.isSafeInteger(current)) return corrupt();
  }
  return current;
}

function stepOf(data: Fields): { turn: number; step: number } {
  const { turn, step } = data;
  if (!coordinate(turn) || turn < 1 || !coordinate(step) || step < 1) return corrupt();
  return { turn, step };
}

export function migrateNativeV1CompletedStreams(input: Buffer, id: string, fromV0: boolean): Buffer {
  const mapping: number[] = [];
  const result: Fields[] = [];
  let pending: { turn: number; step: number; first: number; size: number; finished: boolean; stream: Fields[] } | undefined;

  const consume = (data: Fields, count: number, record: Fields, finished = false): void => {
    const at = stepOf(data);
    if (!pending) pending = { ...at, first: mapping.length, size: 0, finished: false, stream: [] };
    if (pending.turn !== at.turn || pending.step !== at.step || pending.finished) return unsupported();
    const prior = pending.stream.at(-1);
    if (prior?.type === 'text-chunks' && record.type === 'text-chunks' && prior.index === record.index) {
      const previous = prior as PackedText, next = record as PackedText;
      const gap = next.time0 - packedTextEnd(previous);
      if (!Number.isSafeInteger(gap)) return corrupt();
      previous.dt = previous.dt.concat([gap], next.dt);
      previous.texts = previous.texts.concat(next.texts);
    } else pending.stream.push(record);
    pending.finished = finished;
    pending.size += count;
    for (let n = 0; n < count; n++) mapping.push(-1);
  };

  for (const line of utf8.decode(input).split('\n').slice(0, -1)) {
    const row: unknown = JSON.parse(line);
    if (!object(row) || !object(row.data) || typeof row.type !== 'string') return corrupt();
    const { type } = row;
    if (type === 'text-chunks') {
      const data = row.data;
      const { seq0, time0 } = row;
      const { index, dt, texts } = data;
      if (Object.keys(row).length !== 4 || Object.keys(data).length !== 5 || seq0 !== mapping.length ||
          typeof time0 !== 'number' || !Number.isSafeInteger(time0) || !coordinate(index) ||
          !Array.isArray(texts) || !texts.length || !texts.every(text => typeof text === 'string') ||
          !Array.isArray(dt) || dt.length !== texts.length - 1 || !dt.every(Number.isSafeInteger)) return corrupt();
      const record: PackedText = { type, time0, index, dt, texts };
      packedTextEnd(record);
      consume(data, texts.length, record);
      continue;
    }
    if (type !== 'assistant/chunk' && !supportsNativeV2(type)) return unsupported();
    const { seq, time } = row;
    if (!coordinate(seq) || seq !== mapping.length || typeof time !== 'number' || !Number.isSafeInteger(time) ||
        (Object.hasOwn(row, 'ignorable') && row.ignorable !== true)) return corrupt();
    const data = fromV0 ? normalizeNativeV0(type, row.data, id, seq) : row.data;
    const sources = type === 'assistant/message' && Array.isArray(row.sourceEventSeqs) && !row.sourceEventSeqs.length
      ? [] : expandSources(row.sourceEventSeqs, seq);
    let surfaceOp: SDKEvent['surfaceOp'];
    if (row.surfaceOp === 'append') surfaceOp = 'append';
    else if (row.surfaceOp !== undefined) {
      if (!object(row.surfaceOp) || row.surfaceOp.op !== 'replace' || Object.keys(row.surfaceOp).length !== 3 ||
          !coordinate(row.surfaceOp.start) || !coordinate(row.surfaceOp.end) || row.surfaceOp.end < row.surfaceOp.start) return corrupt();
      surfaceOp = { op: 'replace', startSeq: row.surfaceOp.start, endSeq: row.surfaceOp.end };
    }
    if (type === 'assistant/chunk') {
      const { chunk } = data;
      if (!object(chunk) || typeof chunk.type !== 'string') return corrupt();
      if (chunk.type === 'text-delta') {
        if (!coordinate(chunk.index) || typeof chunk.text !== 'string') return corrupt();
        consume(data, 1, { type: 'text-chunks', time0: time, index: chunk.index, dt: [], texts: [chunk.text] });
      } else {
        if (!['finish', 'block-start', 'block-end', 'usage'].includes(chunk.type)) return unsupported();
        consume(data, 1, { type: 'chunk', time, chunk }, chunk.type === 'finish');
      }
      continue;
    }
    let eventData = data;
    if (type === 'assistant/message') {
      const at = stepOf(data);
      if (Object.hasOwn(data, 'stream')) return corrupt();
      if (pending && (!pending.finished || pending.turn !== at.turn || pending.step !== at.step) ||
          (sources?.length ?? 0) !== (pending?.size ?? 0) ||
          sources?.some((source, index) => source !== pending!.first + index)) return unsupported();
      eventData = { ...data, stream: pending?.stream ?? [] };
      pending = undefined;
    } else if (pending) return unsupported();

    const event: SDKEvent = { seq, time, type, data: eventData, surfaceOp, ignorable: row.ignorable === true ? true : undefined,
      sourceEventSeqs: type === 'assistant/message' ? undefined : sources };
    const mapped = remapSDKEvent(event, result.length, value => {
      if (!coordinate(value) || value >= mapping.length || mapping[value] < 0) return corrupt();
      return mapping[value];
    });
    mapping.push(mapped.seq);
    const operation = object(mapped.surfaceOp)
      ? { op: 'replace', start: mapped.surfaceOp.startSeq, end: mapped.surfaceOp.endSeq } : mapped.surfaceOp;
    result.push({ ...mapped, surfaceOp: operation });
  }
  if (pending) return unsupported();
  return Buffer.from(result.map(event => JSON.stringify(event) + '\n').join(''));
}
