import { readFile } from 'node:fs/promises';
import { isDeepStrictEqual } from 'node:util';
import { basename, dirname } from 'node:path';
import { Failure } from './errors.js';
import { offsetSDKEvent, parseNativeSDKLog, remapSDKEvent } from './sdk-native-timeline.js';
import { decodeNativeZstd, encodeNativeZstd } from './sdk-native-zstd.js';
import { collectNativeChildCatalog, completeNativeChildCatalog } from './sdk-native-catalog.js';
import { migrateV3MessageData } from './sdk-native-v3-message.js';
import { migrateNativeV2Prompts } from './sdk-native-v2.js';
import { migrateNativeV1CompletedStreams } from './sdk-native-v1.js';
import { object, rowEvents, type SDKEvent, type SDKEventRow } from './sdk-timeline.js';

const utf8 = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });
const corrupt = (): never => { throw new Failure('session_corrupt'); };

export type NativeMigration = { header: Buffer; physical: Buffer; rows: SDKEventRow[]; origin: string; validateSource(): Promise<void> };

function historicalPlaintext(original: Buffer, compressed: boolean): Buffer {
  return compressed ? decodeNativeZstd(original).plaintext : original.subarray(0, original.lastIndexOf(0x0a) + 1);
}

function migrateV3Restart(rows: SDKEventRow[], seeded: boolean): SDKEvent[] {
  const mapping: number[] = [0];
  const result: SDKEvent[] = [];
  let activeTurn: number | undefined;
  let openStep = false;
  let inputQueued = false;
  let hasSeedCut = false;
  for (const row of rows) {
    for (const event of rowEvents(row)) {
      if (event.seq !== mapping.length) return corrupt();
      if (event.nativeOpaque) {
        inputQueued = false;
        const seq = result.length + 1;
        mapping.push(seq);
        result.push({ ...event, seq });
        continue;
      }
      if (event.type === 'session/end-seed' && Object.hasOwn(event.data, 'inherited')) {
        if (!seeded || event.data.inherited !== true) return corrupt();
        hasSeedCut = true;
      }
      const { turn, target, inserted } = event.data;
      if (event.type === 'turn/start' && activeTurn !== undefined && !openStep && inputQueued && turn === activeTurn + 1) {
        result.push({ seq: result.length + 1, time: event.time, type: 'turn/end', data: { turn: activeTurn, reason: { kind: 'interrupted' } } });
      }
      switch (event.type) {
        case 'turn/start': activeTurn = typeof turn === 'number' ? turn : undefined; break;
        case 'turn/end': activeTurn = undefined; break;
        case 'step/start': openStep = true; break;
        case 'step/end': openStep = false; break;
      }
      inputQueued = event.type === 'agent/inbox/spliced' && target === 'next-turn' && Array.isArray(inserted) && inserted.length > 0;

      const seq = result.length + 1;
      const remapped = remapSDKEvent(event, seq, value => {
        if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < 1 || value >= mapping.length) return corrupt();
        return mapping[value];
      });
      mapping.push(seq);
      result.push({ ...remapped, data: migrateV3MessageData(remapped) });
    }
  }
  if (seeded && !hasSeedCut) return corrupt();
  return result;
}

export async function prepareNativeMigration(root: string, source: string, id: string, compressed: boolean): Promise<NativeMigration> {
  const original = await readFile(source);
  try {
    const raw = historicalPlaintext(original, compressed);
    const first = raw.indexOf(0x0a);
    if (first < 0) return corrupt();
    const stored: unknown = JSON.parse(utf8.decode(raw.subarray(0, first)));
    if (!object(stored) || stored.version !== 0 && stored.version !== 1 && stored.version !== 2 && stored.version !== 3 ||
        !basename(source).startsWith(stored.version === 0 ? 'session.jsonl' : 'session.v' + stored.version + '.') ||
        stored.version === 2 && !Object.hasOwn(stored, 'isSeeded')) return corrupt();
    if (stored.version <= 1 && (Object.hasOwn(stored, 'seedLength') || Object.hasOwn(stored, 'isSeeded'))) {
      throw new Failure('session_format_unsupported');
    }
    const seeded = stored.isSeeded === true;
    if (stored.isSeeded !== undefined && !seeded && stored.isSeeded !== false) return corrupt();
    if (stored.origin !== undefined || stored.inheritedEventCount !== undefined && stored.inheritedEventCount !== 0 ||
        seeded && stored.version !== 3) {
      throw new Failure('session_format_unsupported');
    }
    if (Object.hasOwn(stored, 'parentSession') && typeof stored.parentSession !== 'string') return corrupt();
    const children = await collectNativeChildCatalog(root, dirname(source), id, compressed);
    if (stored.version < 3 && children.length) throw new Failure('session_format_unsupported');
    if (typeof stored.createdAt !== 'number' || !Number.isSafeInteger(stored.createdAt)) return corrupt();
    const preset = stored.version <= 2 && stored.agentPreset === 'code' ? { agentPreset: 'ptc' } : {};
    const seed = stored.version <= 1 ? { isSeeded: false } : {};
    const header = Buffer.from(JSON.stringify({ ...stored, ...preset, ...seed, version: 4 }) + '\n');
    const oldBody = raw.subarray(first + 1);
    const bodyV2 = stored.version <= 1 ? migrateNativeV1CompletedStreams(oldBody, id, stored.version === 0) : oldBody;
    const { rows: historical } = parseNativeSDKLog(Buffer.concat([header, bodyV2]), id, stored.version === 3 ? 3 : 2);
    const events = migrateV3Restart(stored.version <= 2 ? migrateNativeV2Prompts(historical, id) : historical, seeded);
    completeNativeChildCatalog(events, children, stored.createdAt);
    const body = Buffer.from(events.map(event => {
      const { nativeOpaque, ...wire } = offsetSDKEvent(event, -1);
      return JSON.stringify({ ...wire, ...nativeOpaque }) + '\n';
    }).join(''));
    const plain = Buffer.concat([header, body]);
    const { rows, origin } = parseNativeSDKLog(plain, id);
    const physical = compressed
      ? Buffer.concat(body.length === 0 ? [encodeNativeZstd(header)] : [encodeNativeZstd(header), encodeNativeZstd(body)])
      : plain;
    return { rows, origin, header, physical, async validateSource() {
      if (!(await readFile(source)).equals(original)) throw new Failure('session_io');
      if (!isDeepStrictEqual(await collectNativeChildCatalog(root, dirname(source), id, compressed), children)) {
        throw new Failure('session_io');
      }
    } };
  } catch (error) {
    if (error instanceof SyntaxError || error instanceof TypeError) return corrupt();
    throw error;
  }
}
