import { createStorage, type Domain, type Storage } from './storage.js';
import { cloneJSON } from './storage-model.js';

type Fields = Record<string, unknown>;
export type ProjectionEvent = { seq: number; type: string; data: Fields; surfaceOp?: unknown; time?: number };
export type ProjectionHeader = {
  id: string;
  version: number;
  createdAt: number;
  cwd?: string;
  isSeeded: boolean;
  inheritedEventCount?: number;
};
type Identity = {
  formatVersion?: number;
  createdAt: number;
  cwd?: string;
  isSeeded?: boolean;
  inheritedEventCount?: number;
};
export type Rows = Record<string, { ver: number; seq: number; val: unknown }>;
export type Checkpoint = { identity: Identity; rows: Rows };
type Parser = { parse: (value: unknown) => unknown };
export type Definition = {
  key: string;
  stateVersion: number;
  init: (header: ProjectionHeader, cut: number) => unknown;
  stateSchema: Parser;
  apply: (value: unknown, event: ProjectionEvent) => unknown;
  wire?: { viewSchema: Parser; view: (value: unknown) => unknown };
};
export type CacheConfig = { writeEveryEvents: number; writeIntervalMs: number };
type Snapshot = { asOfSeq: number; values: Fields };

function isObject(v: unknown): v is Fields {
  return !!v && typeof v === 'object' && !Array.isArray(v);
}
function integer(v: unknown, min = 0) {
  return typeof v === 'number' && Number.isSafeInteger(v) && v >= min;
}
function invalid(): never {
  throw new Error('invalid checkpoint');
}
function parse(value: unknown): Checkpoint {
  if (!isObject(value) || !isObject(value.identity) || !isObject(value.rows)) return invalid();
  const i = value.identity;
  if (
    !integer(i.createdAt) ||
    (i.cwd !== undefined && typeof i.cwd !== 'string') ||
    (i.isSeeded !== undefined && typeof i.isSeeded !== 'boolean') ||
    (i.formatVersion !== undefined && !integer(i.formatVersion)) ||
    (i.inheritedEventCount !== undefined && !integer(i.inheritedEventCount))
  )
    return invalid();
  for (const row of Object.values(value.rows)) {
    if (!isObject(row) || !integer(row.ver) || !integer(row.seq, -1) || !Object.hasOwn(row, 'val'))
      return invalid();
  }
  return value as Checkpoint;
}

function identityOf(h: ProjectionHeader, cut: number): Identity {
  if (!integer(cut) || (!h.isSeeded && cut !== 0)) return invalid();
  return {
    formatVersion: h.version,
    createdAt: h.createdAt,
    ...(h.cwd === undefined ? {} : { cwd: h.cwd }),
    isSeeded: h.isSeeded,
    inheritedEventCount: cut,
  };
}

export class Registry {
  constructor(readonly definitions: readonly Definition[]) {}
  floor(rows: Rows) {
    let min: number | undefined;
    for (const def of this.definitions) {
      const row = rows[def.key];
      if (!row || row.ver !== def.stateVersion) return 0;
      min = Math.min(min ?? row.seq, row.seq);
    }
    return min === undefined ? undefined : Math.max(0, min);
  }
  view(rows: Rows, keys?: readonly string[]) {
    let result: Snapshot | undefined;
    for (const def of this.definitions) {
      if (!def.wire || (keys && !keys.includes(def.key))) continue;
      const row = rows[def.key];
      if (!row || row.ver !== def.stateVersion) continue;
      try {
        const value = def.wire.viewSchema.parse(def.wire.view(def.stateSchema.parse(row.val)));
        result ??= { asOfSeq: row.seq, values: {} };
        result.values[def.key] = value;
        result.asOfSeq = Math.min(result.asOfSeq, row.seq);
      } catch {
        /* A malformed row cannot supply a listing value. */
      }
    }
    return result;
  }
  restore(rows: Rows, events: readonly ProjectionEvent[], base: number, header: ProjectionHeader, cut: number) {
    if (!integer(base) || !events.every((e, i) => e.seq === base + i)) return invalid();
    const end = base + events.length - 1;
    const checkpoint: Rows = {};
    const values: Fields = {};
    for (const def of this.definitions) {
      const row = rows[def.key];
      const usable = row && row.ver === def.stateVersion && row.seq >= base - 1 && row.seq <= end;
      if (!usable && base !== 0) return invalid();
      let state = usable ? def.stateSchema.parse(row.val) : def.init(header, cut);
      for (let i = usable ? row.seq + 1 - base : 0; i < events.length; i++) state = def.apply(state, events[i]);
      if (def.wire) values[def.key] = def.wire.viewSchema.parse(def.wire.view(state));
      checkpoint[def.key] = { ver: def.stateVersion, seq: end, val: state };
    }
    return { snapshot: { values, asOfSeq: end }, checkpoint };
  }
}

export class ProjectionCache {
  readonly registry: Registry;
  private constructor(
    private storage: Storage,
    private domain: Domain,
    definitions: readonly Definition[],
    readonly config: CacheConfig
  ) {
    this.registry = new Registry([...definitions]);
  }
  static async open(root: string, definitions: readonly Definition[], config: CacheConfig) {
    if (!root || !integer(config.writeEveryEvents, 1) || !integer(config.writeIntervalMs, 1)) return invalid();
    const storage = createStorage(root);
    try {
      const domain = await storage.domain.open({
        name: 'session_projcache',
        version: 7,
        compatibleVersions: [3, 4, 5, 6],
        layout: 'per-record',
        invalidRecords: 'backup-and-skip',
        tables: { sessions: { valueSchema: { parse } } },
      });
      return new ProjectionCache(storage, domain, definitions, config);
    } catch (e) {
      await storage.close();
      throw e;
    }
  }
  close() {
    return this.storage.close();
  }
  async save(id: string, record: Checkpoint) {
    const copy = parse(cloneJSON(record));
    await this.domain.table('sessions').put(id, copy);
  }
  private get(h: ProjectionHeader) {
    const record = this.domain.table('sessions').get(h.id) as Checkpoint | undefined;
    if (!record) return;
    const i = record.identity;
    if (i.cwd === h.cwd && i.createdAt === h.createdAt && (i.isSeeded ?? false) === h.isSeeded) return record;
  }
  view(h: ProjectionHeader, keys?: readonly string[]) {
    const r = this.get(h);
    if (r && r.identity.formatVersion === h.version) return this.registry.view(r.rows, keys);
  }
  predecessor(h: ProjectionHeader) {
    const r = this.get(h);
    if (r && (r.identity.formatVersion === undefined || r.identity.formatVersion < h.version))
      return this.registry.view(r.rows, ['title']);
  }
  private base(h: ProjectionHeader, cut: number): Rows {
    identityOf(h, cut);
    const r = this.get(h);
    if (r && r.identity.formatVersion === h.version && (r.identity.inheritedEventCount ?? 0) === cut) return r.rows;
    return {};
  }
  hydrate(h: ProjectionHeader, cut: number, events: readonly ProjectionEvent[]) {
    const rows = this.base(h, cut);
    try {
      return this.registry.restore(rows, events, 0, h, cut);
    } catch {
      return this.registry.restore({}, events, 0, h, cut);
    }
  }
  async cold(h: ProjectionHeader, cut: number, events: readonly ProjectionEvent[]) {
    const result = this.registry.restore(this.base(h, cut), events, 0, h, cut);
    await this.save(h.id, { identity: identityOf(h, cut), rows: result.checkpoint }).catch(() => {});
    return result.snapshot;
  }
  track(h: ProjectionHeader, events: readonly ProjectionEvent[]) {
    const cut = h.inheritedEventCount ?? 0;
    const { checkpoint } = this.hydrate(h, cut, events);
    return new ProjectionStream(this, h.id, { identity: identityOf(h, cut), rows: checkpoint }, events.length);
  }
}

export class ProjectionStream {
  private pending = 0;
  private timer?: ReturnType<typeof setTimeout>;
  private closed = false;
  private writes: Promise<void> = Promise.resolve();
  private failed = false;
  constructor(
    private cache: ProjectionCache,
    private id: string,
    private record: Checkpoint,
    private next: number
  ) {
    this.flush();
  }
  observe(event: ProjectionEvent) {
    if (this.closed) return;
    try {
      if (this.next !== event.seq) invalid();
      for (const def of this.cache.registry.definitions) {
        const row = this.record.rows[def.key];
        row.val = def.apply(row.val, event);
        row.seq = event.seq;
      }
      this.next++;
      this.pending++;
      if (event.type === 'turn/end' || this.pending >= this.cache.config.writeEveryEvents) this.flush();
      else this.timer ??= setTimeout(() => this.flush(), this.cache.config.writeIntervalMs);
    } catch {
      this.closed = true;
      this.failed = true;
      this.clean();
    }
  }
  private clean() {
    if (this.timer !== undefined) clearTimeout(this.timer);
    this.timer = undefined;
    this.pending = 0;
  }
  private flush() {
    this.clean();
    if (this.closed) return;
    const record = structuredClone(this.record);
    this.writes = this.writes
      .then(() => this.cache.save(this.id, record))
      .then(
        () => {
          this.failed = false;
        },
        () => {
          this.failed = true;
        }
      );
  }
  async close() {
    if (!this.closed) {
      this.flush();
      this.closed = true;
    }
    await this.writes;
    return !this.failed;
  }
}
