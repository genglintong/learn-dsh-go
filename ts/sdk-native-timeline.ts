import { createHash, randomUUID } from 'node:crypto';
import { link, lstat, mkdir, open, readdir, unlink } from 'node:fs/promises';
import { homedir } from 'node:os';
import { basename, dirname, join, resolve, toNamespacedPath } from 'node:path';
import { descriptorPosition } from './sdk-child-fork.js';
import { Failure } from './errors.js';
import { knownNativeEventType } from './sdk-native-event-types.js';
import { supportsNativeV2 } from './sdk-native-v2.js';
import { canPriceSurfaceEvent } from './sdk-surface-tokens.js';
import { acquireSessionLease } from './sdk-lock.js';
import { object, type Fields, type SDKEvent, type SDKEventRow } from './sdk-timeline.js';
import { validDirectory } from './sdk-directory.js';
import { configuredDshHome } from './deepseek-upload-index.js';
import { syncDirectory } from './attachments.js';
import { supportsNativeZstd } from './sdk-native-zstd.js';

const nativeLogName = /^session(?:\.v([1-9][0-9]*))?\.jsonl(?:\.zstd)?$/;
export const currentLogName = 'session.v4.jsonl';
const utf8 = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });
const corrupt = (): never => { throw new Failure('session_corrupt'); };

async function directoryEntries(path: string) {
  try {
    return await readdir(path, { withFileTypes: true });
  } catch (error) {
    const code = (error as NodeJS.ErrnoException).code;
    if (code === 'ENOENT' || code === 'ENOTDIR') return [];
    throw new Failure('session_io');
  }
}

export type SDKSessionPatch = { root?: string; compression?: 'none' | 'zstd' };

export type NativeHeader = { id:string; cwd:string; createdAt:number; origin?:string };
// Reading a header is a listing hint. Only SDKTimeline.open under the
// writer lease authorizes adoption of the session and its workspace.
export async function nativeHeaders(storage: SDKSessionStorage): Promise<NativeHeader[]> {
  if (!storage.root) return [];
  const { readNativeHeader } = await import('./sdk-native-catalog.js');
  const zipped = storage.compression === 'zstd';
  const results: NativeHeader[] = [];
  for (const project of await directoryEntries(storage.root)) {
    if (!project.isDirectory()) continue;
    const root = join(storage.root, project.name);
    for (const session of await directoryEntries(root)) {
      if (!session.isDirectory()) continue;
      const dir = join(root, session.name);
      const entries = (await directoryEntries(dir)).flatMap(file => {
        const m = file.isFile() && nativeLogName.exec(file.name);
        return m && file.name.endsWith('.zstd') === zipped ? [{ file:file.name, version:Number(m[1] ?? 0) }] : [];
      });
      if (!entries.length) continue;
      const chosen = entries.sort((a,b)=>b.version-a.version)[0];
      const h = await readNativeHeader(join(dir, chosen.file), zipped).catch(()=>undefined);
      if (object(h) && h.type === 'session' && typeof h.id === 'string' && h.id && encodeNativeSegment(h.id) === session.name &&
        typeof h.cwd === 'string' && typeof h.createdAt === 'number' && Number.isSafeInteger(h.createdAt) && h.createdAt >= 0)
        results.push({id:h.id, cwd:h.cwd, createdAt:h.createdAt, origin:typeof h.origin === 'string' ? h.origin : undefined});
    }
  }
  return results;
}
type SDKCompression = NonNullable<SDKSessionPatch['compression']>;
export type SDKSessionStorage = { root?: string; create: boolean; configured: boolean; compression: SDKCompression; checkEncoding(): Promise<void> };

export function resolveNativeSessionStorage(patch: SDKSessionPatch | undefined): SDKSessionStorage {
  const home = configuredDshHome() ?? (patch ? join(homedir(), '.dsh') : undefined);
  const configuredRoot = patch?.root ?? (home === undefined ? undefined : join(home, 'sessions'));
  const root = configuredRoot === undefined ? undefined : resolve(configuredRoot);
  const compression = patch?.compression ?? 'none';
  if (compression === 'zstd' && !supportsNativeZstd) throw new Failure('session_format_unsupported');
  let checked: Promise<void> | undefined;
  return { root, create: !!patch || !!home && !process.env.DSH_STORE, configured: !!patch, compression,
    checkEncoding: () => checked ??= validateNativeEncoding(root, compression) };
}

const encodeUnit = (unit: string): string => /^[A-Za-z0-9._-]$/.test(unit) ? unit
  : '~' + unit.charCodeAt(0).toString(16).toUpperCase().padStart(4, '0');

export function encodeNativeSegment(id: string): string {
  if (id === '.' || id === '..') return '~002E'.repeat(id.length);
  return id.split('').map(encodeUnit).join('');
}

export const nativeLogFilename = (compression: SDKCompression) => currentLogName + (compression === 'zstd' ? '.zstd' : '');
const wrongEncoding = (name: string, compression: SDKCompression) => name.endsWith('.zstd') !== (compression === 'zstd');

async function validateNativeEncoding(root: string | undefined, compression: SDKCompression): Promise<void> {
  if (!root) return;
  for (const project of await directoryEntries(root)) {
    if (!project.isDirectory()) continue;
    const path = join(root, project.name);
    for (const session of await directoryEntries(path)) {
      if (!session.isDirectory()) {
        if (session.isFile() && /\.jsonl(?:\.zstd)?$/.test(session.name)) throw new Failure('session_format_unsupported');
        continue;
      }
      const entries = await directoryEntries(join(path, session.name));
      if (entries.some(entry => nativeLogName.test(entry.name) && wrongEncoding(entry.name, compression))) {
        throw new Failure('session_format_unsupported');
      }
    }
  }
}

export function nativeSDKLogPath(root: string, id: string, cwd: string, compression: SDKCompression): string {
  const key = cwd.replace(/[\\/:]+/g, '-').split('').map(encodeUnit).join('').replace(/^-+/, '') || 'root';
  return join(root, '--' + key.slice(0, 251) + '--', encodeNativeSegment(id), nativeLogFilename(compression));
}

export async function findNativeSDKLog(root: string | undefined, id: string, compression: SDKCompression): Promise<string | undefined> {
  if (!root) return;
  const segment = encodeNativeSegment(id);
  let selected: string | undefined;
  for (const project of await directoryEntries(root)) {
    if (!project.isDirectory()) continue;
    const path = join(root, project.name, segment);
    const session = await lstat(path).catch(error => {
      if (error.code === 'ENOENT' || error.code === 'ENOTDIR') return;
      throw new Failure('session_io');
    });
    if (!session?.isDirectory()) continue;
    const artifacts = (await directoryEntries(path)).flatMap(entry => {
      const match = entry.isFile() && nativeLogName.exec(entry.name);
      if (match && wrongEncoding(entry.name, compression)) throw new Failure('session_format_unsupported');
      return match ? [{ name: entry.name, version: Number(match[1] ?? 0) }] : [];
    });
    if (!artifacts.length) continue;
    artifacts.sort((a, b) => b.version - a.version || b.name.localeCompare(a.name));
    if (selected) return corrupt();
    selected = join(path, artifacts[0].name);
  }
  if (selected && ![0, 1, 2, 3, 4].some(version =>
    nativeLogFilename(compression).replace('.v4.', version === 0 ? '.' : '.v' + version + '.') === basename(selected))) {
    throw new Failure('session_format_unsupported');
  }
  return selected;
}

export async function acquireNativeSDKLease(path: string): Promise<() => Promise<void>> {
  if (process.platform !== 'win32') return acquireSessionLease(path);
  const { default: koffi } = await import('koffi');
  const kernel = koffi.load('kernel32.dll');
  const create = kernel.func('__stdcall', 'CreateSemaphoreW', 'intptr_t', ['void *', 'int', 'int', 'str16']);
  const wait = kernel.func('__stdcall', 'WaitForSingleObject', 'uint32', ['intptr_t', 'uint32']);
  const release = kernel.func('__stdcall', 'ReleaseSemaphore', 'int', ['intptr_t', 'int', 'void *']);
  const close = kernel.func('__stdcall', 'CloseHandle', 'int', ['intptr_t']);
  const digest = createHash('sha256').update(resolve(path).toLowerCase()).digest('hex');
  const handle = create(null, 1, 1, 'Local\\dsh-session-lock-' + digest);
  if (!handle) throw new Failure('session_io');
  const result = wait(handle, 0);
  if (result !== 0) {
    close(handle);
    throw new Failure(result === 258 ? 'session_already_open' : 'session_io');
  }
  return async () => {
    release(handle, 1, null);
    close(handle);
  };
}

export class NativeCreationConflict extends Failure {}

export async function ensureNativeDirectories(root: string, path: string): Promise<void> {
  await mkdir(root, { recursive: true, mode: 0o700 });
  await syncDirectory(dirname(root));
  const directory = dirname(path);
  for (const current of [dirname(directory), directory]) {
    await mkdir(current, { mode: 0o700 }).catch(error => { if (error.code !== 'EEXIST') throw error; });
    if (!(await lstat(current)).isDirectory()) throw new Failure('session_io');
    await syncDirectory(dirname(current));
  }
}

async function publishNativeFile(source: string, destination: string): Promise<void> {
  if (process.platform !== 'win32') return link(source, destination);
  const { default: koffi } = await import('koffi');
  const kernel = koffi.load('kernel32.dll');
  const move = kernel.func('__stdcall', 'MoveFileExW', 'int', ['str16', 'str16', 'uint32']);
  if (!move(toNamespacedPath(source), toNamespacedPath(destination), 0x8)) {
    const code = kernel.func('__stdcall', 'GetLastError', 'uint32', [])();
    if (code === 80 || code === 183) throw Object.assign(new Error('already exists'), { code: 'EEXIST' });
    throw new Failure('session_io');
  }
}

export async function publishNativeLog(path: string, content: Buffer | string, conflict: NativeCreationConflict): Promise<void> {
  const temp = join(dirname(path), 'session.v4.' + randomUUID() + '.tmp');
  const staging = await open(temp, 'wx', 0o600);
  try {
    try {
      await staging.writeFile(content);
      await staging.sync();
    } finally {
      await staging.close();
    }
    await publishNativeFile(temp, path).catch(error => {
      if (error.code === 'EEXIST') throw conflict;
      throw error;
    });
    await syncDirectory(dirname(path));
  } finally {
    await unlink(temp).catch(() => {});
  }
}

// Native V4 uses zero as an event coordinate. The course projections use one-based coordinates.
export function offsetSDKEvent(event: SDKEvent, offset: -1 | 1): SDKEvent {
  const ref = (value: unknown): number => {
    if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < (offset > 0 ? 0 : 1) ||
        value >= event.seq) return corrupt();
    return value + offset;
  };
  return remapSDKEvent(event, event.seq + offset, ref);
}

export function remapSDKEvent(event: SDKEvent, seq: number, ref: (value: unknown) => number): SDKEvent {
  if (event.nativeOpaque) return { ...event, seq };
  const refs = (items: unknown): number[] => Array.isArray(items) ? items.map(ref) : corrupt();
  const sameLog = event.sourceEventSeqs === undefined ? undefined : refs(event.sourceEventSeqs);
  if (sameLog && (!sameLog.length || new Set(sameLog).size !== sameLog.length)) return corrupt();
  let surfaceOp = event.surfaceOp;
  if (object(surfaceOp)) {
    surfaceOp = { op: 'replace', startSeq: ref(surfaceOp.startSeq), endSeq: ref(surfaceOp.endSeq) };
  }
  let data = event.data;
  switch (event.type) {
    case 'command/done':
      if (data.sourceEventSeq !== undefined) data = { ...data, sourceEventSeq: ref(data.sourceEventSeq) };
      break;
    case 'session/title':
    case 'session/title-llm-request':
      data = { ...data, messageSeqs: refs(data.messageSeqs) };
      break;
    case 'developer/message':
      if (data.headerSeq !== undefined) data = { ...data, headerSeq: ref(data.headerSeq) };
      break;
    case 'compaction/summary':
    case 'compaction/prune': {
      const span = data.shadowedRange;
      if (!object(span)) return corrupt();
      data = { ...data, shadowedRange: { ...span, start: ref(span.start), end: ref(span.end) }, shadowedSeqs: refs(data.shadowedSeqs) };
      break;
    }
    case 'image/offload': {
      if (!Array.isArray(data.targets)) return corrupt();
      data = { ...data, targets: data.targets.map(target => object(target) ? { ...target, seq: ref(target.seq) } : corrupt()) };
      break;
    }
  }
  return { ...event, seq, data, surfaceOp, sourceEventSeqs: sameLog };
}

export function expandSources(source: unknown, ordinal: number): number[] | undefined {
  if (source === undefined) return;
  if (!Array.isArray(source) || !source.length) return corrupt();
  const result: number[] = [];
  for (const entry of source) {
    const [start, end] = Array.isArray(entry) && entry.length === 2 ? entry : [entry, entry];
    if (!Number.isSafeInteger(start) || !Number.isSafeInteger(end) || start < 0 || end < start ||
        end >= ordinal || end - start + 1 > ordinal - result.length) return corrupt();
    for (let seq = start; seq <= end; seq++) result.push(seq);
  }
  return result;
}

export function parseNativeSDKLog(data: Buffer, id: string, version: 2 | 3 | 4 = 4,
  child?: { parent: string; createdAt: number; depth?: number }): { rows: SDKEventRow[]; origin: string } {
  try {
    if (!data.length) return corrupt();
    const [first, ...lines] = utf8.decode(data.subarray(0, -1)).split('\n');
    const header: unknown = JSON.parse(first);
    if (!object(header) || header.type !== 'session' || header.id !== id || header.version !== 4 ||
        typeof header.createdAt !== 'number' || !Number.isSafeInteger(header.createdAt) || header.createdAt <= 0 ||
        !validDirectory(header.cwd)) return corrupt();
    if (child) {
      if (version !== 4 || header.origin !== 'subagent' || header.parentSession !== child.parent ||
        header.createdAt !== child.createdAt || header.delegationDepth !== (child.depth ?? 1) || typeof header.isSeeded !== 'boolean') return corrupt();
    } else if (header.origin === 'subagent') throw new Failure('session_format_unsupported');
    let previousType: string | undefined;
    const events = lines.map((line, seq): SDKEvent => {
      const entry: unknown = JSON.parse(line);
      if (!object(entry) || entry.seq !== seq || typeof entry.time !== 'number' || !Number.isSafeInteger(entry.time) ||
          entry.time <= 0 || typeof entry.type !== 'string' || !entry.type || !Object.hasOwn(entry, 'data') ||
          (entry.ignorable !== undefined && entry.ignorable !== true)) return corrupt();
      const followsHeader = previousType === 'request/header';
      previousType = entry.type;
      if (version === 2 && !supportsNativeV2(entry.type)) throw new Failure('session_format_unsupported');
      const known = knownNativeEventType(entry.type, version < 4);
      if (!known && !entry.ignorable) throw new Failure('session_format_unsupported');
      if (known && !object(entry.data)) return corrupt();
      const sourceEventSeqs = expandSources(entry.sourceEventSeqs, seq);
      if (!known) {
        const type = version === 3 ? 'plugin:' + entry.type : entry.type;
        return { seq: seq + 1, time: entry.time, type, ignorable: true, data: {},
          nativeOpaque: { data: entry.data, surfaceOp: entry.surfaceOp, sourceEventSeqs } };
      }
      let surfaceOp = entry.surfaceOp;
      if (version === 2) {
        if (canPriceSurfaceEvent(entry.type) !== (surfaceOp !== undefined) ||
            surfaceOp === undefined && sourceEventSeqs !== undefined) return corrupt();
        if (object(surfaceOp)) {
          if (Object.keys(surfaceOp).length !== 3 || surfaceOp.op !== 'replace' ||
              !Object.hasOwn(surfaceOp, 'start') || !Object.hasOwn(surfaceOp, 'end')) return corrupt();
          surfaceOp = { op: 'replace', startSeq: surfaceOp.start, endSeq: surfaceOp.end };
        } else if (surfaceOp !== undefined && surfaceOp !== 'append') return corrupt();
      }
      let data = entry.data as Fields;
      // Earlier course writers stored this one reference in the internal coordinate system.
      if (version === 4 && entry.type === 'developer/message' && followsHeader && data.headerSeq === seq) {
        data = { ...data, headerSeq: seq - 1 };
      }
      return offsetSDKEvent({ ...entry, seq, time: entry.time, type: entry.type, data,
        sourceEventSeqs, surfaceOp } as SDKEvent, 1);
    });
    // Rebuild the logical rows that the shared surface projection validates.
    const rows: SDKEventRow[] = [];
    for (let index = 0; index < events.length; index++) {
      const event = events[index];
      const following = event.type === 'compaction/summary' ? 2 : event.type === 'compaction/prune' ? 1 : 0;
      if (index + following >= events.length) return corrupt();
      rows.push(following ? { event, afterUser: events.slice(index + 1, index + 1 + following) } : { event });
      index += following;
    }
    if (child && (descriptorPosition(rows) > 0) !== header.isSeeded) return corrupt();
    return { rows, origin: header.cwd };
  } catch (error) {
    if (error instanceof Failure) throw error;
    return corrupt();
  }
}
