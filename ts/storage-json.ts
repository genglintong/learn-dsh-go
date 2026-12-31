import { randomUUID } from 'node:crypto';
import { lstat, mkdir, open, readdir, readFile, rename, unlink } from 'node:fs/promises';
import { join, dirname } from 'node:path';
import {
  type DomainSpec,
  type Unit,
  type Backend,
  type Snapshot,
  type Change,
  defineDomain,
  StorageError,
  fail,
  applyChanges,
} from './storage-model.js';

const missing = (e: unknown) => (e as NodeJS.ErrnoException)?.code === 'ENOENT';
const recordName = (key: string) => /^[A-Za-z0-9_-]+$/.test(key);
const object = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value);
async function info(path: string) {
  try {
    return await lstat(path);
  } catch (e) {
    if (!missing(e)) throw e;
    return undefined;
  }
}
async function directory(dir: string) {
  try {
    await mkdir(dir, { mode: 0o700 });
  } catch (e) {
    if ((e as NodeJS.ErrnoException).code !== 'EEXIST') throw e;
  }
  if (!(await lstat(dir)).isDirectory()) fail('malformed-medium');
}
async function read(path: string) {
  const file = await info(path);
  if (!file) return undefined;
  if (!file.isFile()) fail('malformed-medium');
  const text = await readFile(path, 'utf8');
  try {
    return JSON.parse(text) as unknown;
  } catch {
    fail('malformed-medium');
  }
}
async function syncDir(dir: string) {
  if (process.platform === 'win32') return;
  const f = await open(dir, 'r');
  try {
    await f.sync();
  } finally {
    await f.close();
  }
}
async function publish(path: string, value: unknown) {
  const data = JSON.stringify(value, null, 2) + '\n';
  const dir = dirname(path),
    tmp = join(dir, '.' + randomUUID() + '.tmp');
  const file = await open(tmp, 'wx', 0o600);
  try {
    try {
      await file.writeFile(data, 'utf8');
      await file.sync();
    } finally {
      await file.close();
    }
    await rename(tmp, path);
  } catch (e) {
    await unlink(tmp).catch(() => {});
    throw e;
  }
  try {
    await syncDir(dir);
  } catch {
    fail('unknown-state');
  }
}
async function removeRecords(dir: string, batch: readonly Change[]) {
  const staged: [string, string][] = [];
  try {
    for (const c of batch) {
      const file = join(dir, c.key + '.json'),
        to = file + '.deleting';
      const st = await info(file);
      if (!st) continue;
      if (!st.isFile()) fail('malformed-medium');
      try {
        await rename(file, to);
      } catch (e) {
        if (missing(e)) continue;
        throw e;
      }
      staged.push([file, to]);
    }
    if (staged.length) await syncDir(dir);
  } catch (e) {
    let failed = false;
    for (const [file, tmp] of staged.reverse()) {
      try {
        await rename(tmp, file);
      } catch {
        failed = true;
      }
    }
    if (staged.length)
      try {
        await syncDir(dir);
      } catch {
        failed = true;
      }
    if (failed) fail('unknown-state');
    throw e;
  }
  await Promise.allSettled(staged.map(([, to]) => unlink(to)));
}
export class JsonStorageBackend implements Backend {
  private readonly active = new Map<string, JsonUnit>();
  private readonly opening = new Map<string, Promise<JsonUnit>>();
  private closed = false;
  constructor(private readonly root: string) {}
  readonly kv = {
    open: async (raw: DomainSpec) => {
      if (this.closed) fail('closed');
      const spec = defineDomain(raw),
        name = spec.name;
      if (this.active.has(name) || this.opening.has(name)) fail('already-open');
      const pending = mkdir(this.root, { mode: 0o700, recursive: true }).then(() => {
        if (this.closed) fail('closed');
        const unit = new JsonUnit(this.root, spec, () => this.active.delete(name));
        this.active.set(name, unit);
        return unit;
      });
      this.opening.set(name, pending);
      try {
        return await pending;
      } finally {
        this.opening.delete(name);
      }
    },
  };
  async close() {
    this.closed = true;
    await Promise.allSettled(this.opening.values());
    await Promise.all([...this.active.values()].map((u) => u.close()));
  }
}
class JsonUnit implements Unit {
  private readonly dir: string;
  private readonly file: string;
  private readonly pending = new Set<Promise<unknown>>();
  private failure?: StorageError;
  private disposal?: Promise<void>;
  constructor(
    root: string,
    private spec: DomainSpec,
    private done: () => void
  ) {
    this.dir = join(root, spec.name);
    this.file = this.dir + '.json';
  }
  private async run<T>(job: () => Promise<T>) {
    if (this.failure) throw this.failure;
    const result = job();
    this.pending.add(result);
    try {
      return await result;
    } catch (e) {
      if (e instanceof StorageError && e.code === 'unknown-state') this.failure = e;
      throw e;
    } finally {
      this.pending.delete(result);
    }
  }
  close() {
    return (this.disposal ??= this.dispose());
  }
  private async dispose() {
    this.failure = new StorageError('closed');
    await Promise.allSettled(this.pending);
    this.done();
  }
  private empty(): Snapshot {
    return { global: null, tables: new Map(Object.keys(this.spec.tables).map((t) => [t, new Map()])) };
  }
  private accepts(n: number) {
    return n === this.spec.version || this.spec.compatibleVersions?.includes(n);
  }
  load() {
    return this.run(() => (this.spec.layout === 'per-record' ? this.loadRecords() : this.loadSingle()));
  }
  private async loadSingle() {
    const value = await read(this.file);
    const state = this.empty();
    if (value === undefined) return state;
    if (
      !object(value) ||
      !object(value.unit) ||
      value.unit.name !== this.spec.name ||
      typeof value.unit.version !== 'number'
    )
      fail('malformed-medium');
    if (!this.accepts(value.unit.version)) fail('version-mismatch');
    if (!object(value.tables)) fail('malformed-medium');
    for (const name of state.tables.keys()) {
      if (!Object.hasOwn(value.tables, name)) continue;
      const table = value.tables[name];
      if (!object(table)) fail('malformed-medium');
      state.tables.set(name, new Map(Object.entries(table)));
    }
    state.global = value.global ?? null;
    return state;
  }
  private async record(path: string) {
    const row = await read(path).catch(() => undefined);
    if (object(row) && typeof row.version === 'number' && this.accepts(row.version)) return row.record;
  }
  private async loadRecords() {
    const state = this.empty();
    let current = false;
    const dir = await info(this.dir);
    if (dir) {
      if (!dir.isDirectory()) fail('malformed-medium');
      const global = join(this.dir, 'global.json');
      if (this.spec.global && (await info(global))) {
        current = true;
        state.global = (await this.record(global)) ?? null;
      }
      for (const [name, table] of state.tables) {
        const path = join(this.dir, name),
          st = await info(path);
        if (!st) continue;
        if (!st.isDirectory()) fail('malformed-medium');
        current = true;
        const entries = await readdir(path, { withFileTypes: true });
        for (const entry of entries) {
          if (!entry.isFile() || !entry.name.endsWith('.json')) continue;
          const key = entry.name.slice(0, -5);
          if (!recordName(key)) continue;
          const v = await this.record(join(path, entry.name));
          if (v !== undefined) table.set(key, v);
        }
      }
    }
    if (current) return state;
    let old: Snapshot;
    try {
      old = await this.loadSingle();
    } catch (e) {
      if (e instanceof StorageError && ['version-mismatch', 'malformed-medium'].includes(e.code)) return state;
      throw e;
    }
    for (const table of old.tables.values())
      for (const k of table.keys()) if (!recordName(k)) fail('invalid-record-key');
    for (const [table, rows] of old.tables)
      for (const [key, value] of rows) {
        await this.applyRecords([{ domain: this.spec.name, table, key, value, operation: 'put' }]);
      }
    old.global = null;
    return old;
  }
  apply(state: Snapshot, batch: readonly Change[]) {
    return this.run(async () => {
      if (!batch.length) return;
      const { table, operation } = batch[0];
      if (table && !Object.hasOwn(this.spec.tables, table)) fail('unknown-table');
      if (!table && !this.spec.global) fail('missing-global');
      if (
        batch.some((c) => c.domain !== this.spec.name || c.table !== table || c.operation !== operation) ||
        (operation === 'put' && batch.length !== 1) ||
        (operation === 'deleted' && !table)
      )
        fail('malformed-medium');
      if (this.spec.layout === 'per-record') return this.applyRecords(batch);
      const next = { global: state.global, tables: new Map(state.tables) };
      if (table) next.tables.set(table, new Map(state.tables.get(table)));
      applyChanges(next, batch);
      const { name, version } = this.spec;
      const tables = Object.fromEntries([...next.tables].map(([k, v]) => [k, Object.fromEntries(v)]));
      await publish(this.file, { unit: { name, version }, global: next.global, tables });
    });
  }
  private async applyRecords(batch: readonly Change[]) {
    const { table, key, value, operation } = batch[0];
    if (table && !batch.every((c) => recordName(c.key))) fail('invalid-record-key');
    await directory(this.dir);
    let path = join(this.dir, 'global.json');
    if (table) {
      const dir = join(this.dir, table);
      await directory(dir);
      if (operation === 'deleted') return removeRecords(dir, batch);
      path = join(dir, key + '.json');
    }
    await publish(path, { version: this.spec.version, record: value });
  }
  backup(table: string, key: string) {
    return this.run(async () => {
      if (!Object.hasOwn(this.spec.tables, table) || this.spec.layout !== 'per-record' || !recordName(key))
        fail('invalid-record-key');
      const date = new Date();
      const stamp = [date.getFullYear(), date.getMonth() + 1, date.getDate(), date.getHours(), date.getMinutes()]
        .map((n) => String(n).padStart(2, '0'))
        .join('');
      const src = join(this.dir, table, key + '.json'),
        base = src + '.bak.' + stamp;
      let dst = base;
      for (let i = 1; await info(dst); i++) dst = base + '-' + i;
      await rename(src, dst);
      await syncDir(dirname(src));
    });
  }
}
