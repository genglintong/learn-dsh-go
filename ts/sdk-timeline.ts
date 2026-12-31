import type { ProjectionCache, ProjectionStream } from './projection-cache.js';

import { constants } from 'node:fs';
import { lstat, open, readFile, realpath, type FileHandle } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { Failure } from './errors.js';
import { readNativeHeader } from './sdk-native-catalog.js';
import { acquireSDKLock, sdkSessionDirectory } from './sdk-lock.js';
import { acquireNativeSDKLease, encodeNativeSegment, ensureNativeDirectories, findNativeSDKLog, nativeLogFilename, nativeSDKLogPath, NativeCreationConflict,
  offsetSDKEvent, parseNativeSDKLog, publishNativeLog, type SDKSessionStorage } from './sdk-native-timeline.js';
import { decodeNativeZstd, encodeNativeZstd } from './sdk-native-zstd.js';
import { prepareNativeMigration, type NativeMigration } from './sdk-native-migrate.js';

export type Fields = Record<string, unknown>;
export const sdkMessageID = /^(?:msg-[0-9a-f]{32}|[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})$/;
export type SDKReplacement = { op: 'replace'; startSeq: number; endSeq: number };
export type SDKEvent = {
  seq: number;
  time: number;
  type: string;
  data: Fields;
  surfaceOp?: 'append' | SDKReplacement;
  sourceEventSeqs?: number[];
  ignorable?: boolean;
  nativeOpaque?: { data: unknown; surfaceOp?: unknown; sourceEventSeqs?: number[] };
};
export type SDKEventRow = { event: SDKEvent; beforeUser?: SDKEvent[]; afterUser?: SDKEvent[] } & (
  { user?: undefined; afterRevision?: undefined } | { user: SDKEvent; afterRevision: number }
);

export function object(value: unknown): value is Fields {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function eventAt(value: unknown, seq: number): value is SDKEvent {
  return object(value) && value.seq === seq && typeof value.time === 'number' &&
    Number.isSafeInteger(value.time) && value.time > 0 && typeof value.type === 'string' &&
    object(value.data) && (value.surfaceOp == null || value.surfaceOp === 'append' ||
      object(value.surfaceOp) && value.surfaceOp.op === 'replace' &&
      Number.isSafeInteger(value.surfaceOp.startSeq) && Number.isSafeInteger(value.surfaceOp.endSeq)) &&
    (value.sourceEventSeqs == null || Array.isArray(value.sourceEventSeqs) && value.sourceEventSeqs.every(Number.isSafeInteger));
}

export function rowEvents(row: SDKEventRow): SDKEvent[] {
  return [row.event, ...(row.beforeUser ?? []), ...(row.user ? [row.user] : []), ...(row.afterUser ?? [])];
}

function parseRow(line: string, seq: number): SDKEventRow {
  const row: unknown = JSON.parse(line);
  if (!object(row) || !eventAt(row.event, seq)) throw new Failure('session_corrupt');
  const related = (value: unknown): SDKEvent[] => {
    if (value == null) return [];
    if (!Array.isArray(value) || !value.every(event => eventAt(event, ++seq))) throw new Failure('session_corrupt');
    return value;
  };
  const beforeUser = related(row.beforeUser);
  if (row.user == null && row.afterRevision == null) return { event: row.event, beforeUser, afterUser: related(row.afterUser) };
  if (row.event.type !== 'step/start' || !eventAt(row.user, ++seq) || row.user.type !== 'user/message' ||
      typeof row.afterRevision !== 'number' || !Number.isSafeInteger(row.afterRevision)) {
    throw new Failure('session_corrupt');
  }
  return { event: row.event, beforeUser, user: row.user, afterRevision: row.afterRevision, afterUser: related(row.afterUser) };
}

function parseTimeline(data: Buffer, end: number): SDKEventRow[] {
  if (end === 0) return [];
  let seq = 1;
  const lines = data.subarray(0, end - 1).toString('utf8').split('\n');
  return lines.map(line => {
    const row = parseRow(line, seq);
    seq += rowEvents(row).length;
    return row;
  });
}

/** Read complete rows without opening a writer or altering its possible partial row. */
export async function readSDKTimelineSnapshot(root: string, id: string): Promise<SDKEventRow[]> {
  try {
    const data = await readFile(join(sdkSessionDirectory(root, id), 'events.jsonl'));
    return parseTimeline(data, data.lastIndexOf(0x0a) + 1);
  } catch (error) {
    if ((error as NodeJS.ErrnoException | null)?.code === 'ENOENT') return [];
    if (error instanceof Failure) throw error;
    throw new Failure(error instanceof SyntaxError ? 'session_corrupt' : 'session_io');
  }
}

export class SDKTimeline {
  origin?: string;
  childOf?: string;
  childDepth = 1;
  deliveryHeader?: Fields;
  binding?: import('./preset.js').Binding;
  initialPreset?: string;
  private cache?: ProjectionCache;
  private stream?: ProjectionStream;
  private startup?: SDKEventRow[];
  private committed = 0;
  private tornTail = false;
  private recovered?: Buffer;
  private rejected?: NativeCreationConflict;
  private migration?: NativeMigration;
  private readonly pendingNative: SDKEvent[] = [];

  private constructor(private log: FileHandle | undefined, private readonly path: string, private release?: () => Promise<void>,
    private readonly nativeID?: string, private readonly nativeRoot?: string, readonly createdAt?: number) {}

  get native(): boolean { return this.nativeID !== undefined; }
  private get compressed(): boolean { return this.path.endsWith('.zstd'); }

  external(event: SDKEvent): SDKEvent {
    return this.native ? offsetSDKEvent(event, -1) : event;
  }

  static async open(root: string, id: string, cwd: string, resume: boolean, storage: SDKSessionStorage): Promise<SDKTimeline> {
    await storage.checkEncoding();
    const native = await findNativeSDKLog(storage.root, id, storage.compression);
    if (native) {
      if (!resume) throw new Failure('session_already_exists');
      const header = await readNativeHeader(native, storage.compression === 'zstd').catch(() => undefined);
      if (object(header) && header.type === 'session' && header.id === id && header.origin === 'subagent') {
        throw new Failure(`subagent session "${id}" cannot be resumed directly; resume its root session instead`);
      }
      const dir = dirname(native);
      const current = join(dir, nativeLogFilename(storage.compression));
      const release = await acquireNativeSDKLease(join(dir, 'session.lock'));
      if (native !== current) {
        try {
          const published = await lstat(current).catch(error => {
            if (error.code === 'ENOENT') return;
            throw error;
          });
          if (!published) {
            const prepared = await prepareNativeMigration(storage.root!, native, id, storage.compression === 'zstd');
            const timeline = new SDKTimeline(undefined, current, release, id);
            timeline.migration = prepared;
            return timeline;
          }
          if (!published.isFile()) throw new Failure('session_io');
        } catch (error) {
          await release().catch(() => {});
          throw error instanceof Failure ? error : new Failure('session_io');
        }
      }
      return this.openPublished(current, release, id);
    }
    if (!storage.configured && /^[A-Za-z0-9_-]{1,64}$/.test(id)) {
      const legacyDirectory = sdkSessionDirectory(root, id);
      const courseOrigin = storage.create && await lstat(join(legacyDirectory, 'origin.json')).catch(error => {
        if (error.code === 'ENOENT') return;
        throw new Failure('session_io');
      });
      if (!storage.create || courseOrigin) {
        return this.openPublished(join(legacyDirectory, 'events.jsonl'), await acquireSDKLock(root, id, true));
      }
    }
    if (resume) throw new Failure('unknown_session');
    if (!storage.create || !storage.root) throw new Failure('invalid_session');
    // Pin existing aliases only on creation. A restored session uses its
    // immutable header, and a missing directory is handled on first use.
    cwd = await realpath(cwd).catch(() => cwd);
    const pending = new SDKTimeline(undefined, nativeSDKLogPath(storage.root, id, cwd, storage.compression), undefined, id, storage.root, Date.now());
    pending.origin = cwd;
    return pending;
  }

  // Only an existing catalog edge may enter here. Never migrate a legacy
  // root or create a missing file to satisfy a continuation request.
  static async openChild(storage: SDKSessionStorage, id: string, parent: string, createdAt: number): Promise<SDKTimeline> {
    if (!storage.root || !id || id === parent || encodeNativeSegment(id).length > 255) throw new Failure('invalid_session');
    await storage.checkEncoding();
    const path = await findNativeSDKLog(storage.root, id, storage.compression);
    if (!path || join(dirname(path), nativeLogFilename(storage.compression)) !== path) throw new Failure('invalid_session');
    const release = await acquireNativeSDKLease(join(dirname(path), 'session.lock'));
    const timeline = await this.openPublished(path, release, id, createdAt);
    timeline.childOf = parent;
    return timeline;
  }

  private static async openPublished(path: string, release: () => Promise<void>, nativeID?: string, createdAt?: number): Promise<SDKTimeline> {
    try {
      const flags = constants.O_RDWR | constants.O_APPEND | (nativeID === undefined ? constants.O_CREAT : 0);
      return new SDKTimeline(await open(path, flags, 0o600), path, release, nativeID, undefined, createdAt);
    } catch {
      await release().catch(() => {});
      throw new Failure('session_io');
    }
  }

  async read(repairTail = true): Promise<SDKEventRow[]> {
    if (this.migration) {
      this.origin = this.migration.origin;
      this.deliveryHeader = JSON.parse(this.migration.header.toString('utf8'));
      return this.migration.rows;
    }
    if (!this.log) return [];
    try {
      const data = await readFile(this.path);
      const end = data.lastIndexOf(0x0a) + 1;
      if (this.nativeID !== undefined) {
        const native = this.compressed ? decodeNativeZstd(data) : { plaintext: data.subarray(0, end), committed: end, recovered: undefined };
        const { rows, origin } = parseNativeSDKLog(native.plaintext, this.nativeID, 4,
          this.childOf ? { parent: this.childOf, createdAt: this.createdAt!, depth: this.childDepth } : undefined);
        this.origin = origin;
        this.deliveryHeader = JSON.parse(native.plaintext.subarray(0, native.plaintext.indexOf(10)).toString('utf8'));
        this.committed = native.committed;
        this.tornTail = this.committed < data.length;
        this.recovered = native.recovered;
        return rows;
      }
      // The session owner can discard a torn final row.
      if (repairTail && end < data.length) {
        await this.log.truncate(end);
        await this.log.sync();
      }
      return parseTimeline(data, end);
    } catch (error) {
      if (error instanceof Failure) throw error;
      throw new Failure(error instanceof SyntaxError ? 'session_corrupt' : 'session_io');
    }
  }

  beginCache(cache?: ProjectionCache) {
    if (!cache || !this.native) return;
    this.cache = cache;
    this.startup = [];
  }

  // Creation includes the committed repairs and the empty end-seed marker.
  cacheCreated(rows: SDKEventRow[]) {
    if (!this.startup) return;
    const committed = this.startup.length ? rows.concat(this.startup) : rows;
    this.startup = undefined;
    this.bindCache(this.cache, committed);
  }

  private bindCache(cache: ProjectionCache | undefined, rows: SDKEventRow[]) {
    if (!cache || !this.native) return;
    this.cache = cache;
    const h = this.deliveryHeader;
    if (!h) return;
    if (h.version !== 4 || h.id !== this.nativeID || typeof h.createdAt !== 'number') {
      this.cache = undefined;
      return;
    }
    try {
      const events = rows.flatMap(rowEvents).map(e => this.external(e));
      const cut = events.findLast(e => e.type === 'session/end-seed' && e.data.inherited === true)?.seq ?? 0;
      this.stream = cache.track({ id: this.nativeID!, version: 4, createdAt: h.createdAt,
        ...(typeof h.cwd === 'string' ? {cwd: h.cwd} : {}), isSeeded: h.isSeeded === true, inheritedEventCount: cut }, events);
    } catch { this.cache = undefined; }
  }

  async append(row: SDKEventRow): Promise<void> {
    await this.appendLog(row);
    if (!this.cache) return;
    if (this.startup) {
      this.startup.push(row);
      return;
    }
    if (!this.stream) this.bindCache(this.cache, []);
    if (this.stream) for (const event of rowEvents(row)) this.stream.observe(this.external(event));
  }

  private async appendLog(row: SDKEventRow): Promise<void> {
    const serialized = this.native
      ? rowEvents(row).map(event => JSON.stringify(this.external(event)) + '\n').join('')
      : JSON.stringify(row) + '\n';
    if (!this.log) {
      if (this.rejected) throw this.rejected;
      try {
        await this.materializeNative(serialized);
      } catch (error) {
        if (error instanceof NativeCreationConflict) {
          this.rejected = error;
          throw error;
        }
        throw new Failure('session_io');
      }
      return;
    }
    try {
      if (this.tornTail) {
        await this.log.truncate(this.committed);
        await this.log.sync();
        this.tornTail = false;
      }
      if (this.recovered) {
        await this.writeBatch(this.log, this.recovered);
        this.recovered = undefined;
      }
      await this.writeBatch(this.log, serialized);
    } catch {
      if (this.native) {
        await this.log.truncate(this.committed).catch(() => {});
        await this.log.sync().catch(() => {});
      }
      throw new Failure('session_io');
    }
  }

  async publishMigration(): Promise<void> {
    const migration = this.migration;
    if (!migration) return;
    try {
      await migration.validateSource();
      await publishNativeLog(this.path, migration.physical, new NativeCreationConflict('session_io'));
      this.log = await open(this.path, constants.O_RDWR | constants.O_APPEND, 0o600);
      this.committed = migration.physical.length;
      this.migration = undefined;
    } catch (error) {
      throw error instanceof Failure ? error : new Failure('session_io');
    }
  }

  private async writeBatch(log: FileHandle, data: Buffer | string): Promise<void> {
    const physical = this.compressed ? encodeNativeZstd(data) : data;
    await log.appendFile(physical);
    await log.sync();
    if (this.native) this.committed += Buffer.byteLength(physical);
  }

  // Read just the committed prefix from the open descriptor. Other events
  // may append while this read yields. They belong to a later observation.
  async committedForkSource(): Promise<Buffer> {
    const log = this.log, size = this.committed;
    if (!this.native || !log || !size || this.pendingNative.length) throw new Failure('session/fork-unavailable');
    const data = Buffer.alloc(size);
    for (let pos = 0; pos < size;) {
      const { bytesRead } = await log.read(data, pos, size - pos, pos);
      if (!bytesRead) throw new Failure('session_io');
      pos += bytesRead;
    }
    return data;
  }

  async publishSeed(first: string, sideParent?: string): Promise<void> {
    if (!this.native || this.log || this.pendingNative.length) throw new Failure('session_already_exists');
    try { await this.materializeNative(first, true, sideParent); }
    catch (error) {
      if (error instanceof NativeCreationConflict) throw new Failure('session_already_exists');
      throw error;
    }
  }

  private async materializeNative(first: string, seeded = false, sideParent?: string): Promise<void> {
    const path = this.path;
    const id = this.nativeID!;
    await ensureNativeDirectories(this.nativeRoot!, path);
    if (!this.release) {
      this.release = await acquireNativeSDKLease(join(dirname(path), 'session.lock')).catch(error => {
        if (error instanceof Failure && error.message === 'session_already_open') {
          throw new NativeCreationConflict(`session "${id}" is already owned by an active write handle`);
        }
        throw error;
      });
    }
    const conflict = new NativeCreationConflict(`refusing to materialize "${id}": a log already exists on disk (open it instead)`);
    if (await findNativeSDKLog(this.nativeRoot, id, this.compressed ? 'zstd' : 'none')) throw conflict;
    const header = { type: 'session', version: 4, id, ...(this.initialPreset?{agentPreset:this.initialPreset}:{}), cwd: this.origin, createdAt: this.createdAt, delegationDepth: this.childOf ? this.childDepth : 0, isSeeded: seeded,
      ...(this.childOf ? { origin: 'subagent', parentSession: this.childOf } : sideParent ? { origin: 'side', parentSession: sideParent } : {}) };
    this.deliveryHeader = header;
    const headerLine = JSON.stringify(header) + '\n';
    const content = this.compressed ? Buffer.concat([encodeNativeZstd(headerLine), encodeNativeZstd(first)]) : headerLine + first;
    await publishNativeLog(path, content, conflict);
    this.log = await open(path, constants.O_RDWR | constants.O_APPEND);
    this.committed = Buffer.byteLength(content);
  }

  bufferNativeEvent(event: SDKEvent): void {
    this.pendingNative.push(this.external(event));
  }

  async flushBlank() {
    if (!this.native) throw new Failure('invalid_config');
    if (this.log) return;
    const first = this.pendingNative.splice(0).map(event => JSON.stringify(event) + '\n').join('');
    await this.materializeNative(first);
  }

  async close(): Promise<void> {
    await this.binding?.close();
    try {
      if (this.pendingNative.length) {
        await this.materializeNative(this.pendingNative.map(event => JSON.stringify(event) + '\n').join(''));
      }
    } finally {
      await this.stream?.close().catch(() => {});
      await this.log?.close().catch(() => {});
      await this.release?.().catch(() => {});
    }
  }
}
