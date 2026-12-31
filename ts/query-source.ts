import { recover } from './query-recover.js';
import { constants } from 'node:fs';
import { open, readdir, realpath } from 'node:fs/promises';
import { join, relative, isAbsolute, sep } from 'node:path';
import { decodeNativeZstd } from './sdk-native-zstd.js';
import { encodeNativeSegment } from './sdk-native-timeline.js';
import {
  field,
  list,
  text,
  number,
  fail,
  Projection,
  digest,
  type Fields,
  type Header,
  type Raw,
  type Filter,
  matches,
} from './query-projection.js';

export type Options = {
  root: string;
  index: string;
  openAt: string;
  compression: string;
  snippet: number;
  defaultLimit: number;
  maxLimit: number;
  window: number;
};
function header(input: unknown): Header {
  const h = field(input);
  if (!text(h.id) || h.version !== 4 || number(h.createdAt) < 0 || typeof h.isSeeded !== 'boolean')
    fail('CORRUPT_SESSION');
  return h as Header;
}
function compatible(a: Header, b: Header) {
  return (
    ['id', 'createdAt', 'cwd', 'parentSession', 'isSeeded'].every((key) => a[key] === b[key]) &&
    (a.delegationDepth ?? 0) === (b.delegationDepth ?? 0)
  );
}
export class Snapshot {
  location?: string;
  private value?: Projection;
  inherited = 0;
  constructor(
    readonly head: Header,
    readonly events: Raw[],
    readonly revision: string,
    readonly live: boolean,
    public persisted: boolean,
    readonly bad = false,
    readonly committed = events.length
  ) {
    for (const event of events)
      if (event.type === 'session/end-seed' && event.data?.inherited === true) this.inherited = event.seq;
  }
  get id() {
    return this.head.id;
  }
  record() {
    return { header: this.head, live: this.live, persisted: this.persisted, formatStatus: 'current' };
  }
  project() {
    if (this.bad) fail('CORRUPT_SESSION');
    return (this.value ??= new Projection(this.head, this.events));
  }
  static live(p: Fields) {
    if (!Array.isArray(p.events)) fail('CORRUPT_SESSION');
    const copy = structuredClone(p);
    const value = new Snapshot(
      header(copy.header),
      list(copy.events) as Raw[],
      digest(JSON.stringify(copy)),
      true,
      false
    );
    recover(value.events, false);
    value.project();
    return value;
  }
}
function fromDisk(raw: Buffer, compressed: boolean): Snapshot {
  if (compressed) raw = decodeNativeZstd(raw).plaintext;
  const complete = raw.subarray(0, raw.lastIndexOf(10) + 1);
  const rows = new TextDecoder('utf-8', { fatal: true }).decode(complete).split('\n');
  rows.pop();
  const head = field(JSON.parse(rows.shift() ?? 'null'));
  if (head.type !== 'session') fail('CORRUPT_SESSION');
  delete head.type;
  const events: Raw[] = [];
  let committed = 0, bad = false,
    gap = false;
  try {
    for (const row of rows) {
      let e;
      try {
        e = JSON.parse(row);
      } catch {
        gap = true;
        continue;
      }
      if (e?.seq !== events.length || !text(e.type) || number(e.time) < 0 || field(e.data) !== e.data) gap = true;
      if (gap) {
        if (e?.type === 'turn/end') fail('CORRUPT_SESSION');
        continue;
      }
      events.push(e);
    }
    committed = events.length;
    recover(events, true);
  } catch {
    bad = true;
  }
  return new Snapshot(header(head), events, digest(complete), false, true, bad, committed);
}

export class Corpus extends Map<string, Snapshot> {
  readonly failures = new Map<string, string>();
  static async observe(config: Options, live: ReadonlyMap<string, Snapshot>, target?: string, batch?: Set<string>) {
    const corpus = new Corpus();
    for (const [id, v] of live)
      if ((!target || id === target) && (!batch || batch.has(id)))
        corpus.set(id, new Snapshot(v.head, v.events, v.revision, true, false));
    const wanted = new Map(
      [...(batch ?? [])].filter((id) => !corpus.has(id)).map((id) => [encodeNativeSegment(id), id])
    );
    if (!config.root || (target && corpus.has(target)) || (batch && !wanted.size)) return corpus;
    const root = await realpath(config.root),
      compressed = config.compression === 'zstd';
    for (const dir of await readdir(root, { withFileTypes: true })) {
      if (!dir.isDirectory()) continue;
      const project = join(root, dir.name);
      for (const item of await readdir(project, { withFileTypes: true })) {
        if (
          (batch && !wanted.has(item.name)) ||
          !item.isDirectory() ||
          (target && item.name !== encodeNativeSegment(target))
        )
          continue;
        const path = join(project, item.name, compressed ? 'session.v4.jsonl.zstd' : 'session.v4.jsonl');
        const file = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK).catch(
          (error) => {
            if (!['ENOENT', 'ELOOP'].includes(error.code)) throw error;
          }
        );
        if (!file) continue;
        let e: Snapshot;
        try {
          if (!(await file.stat()).isFile()) continue;
          const actual = await realpath(path);
          const offset = relative(root, actual);
          if (actual !== path || offset.startsWith('..' + sep) || isAbsolute(offset)) fail('PERSISTENCE_FAILED');
          const data = await file.readFile();
          try {
            e = fromDisk(data, compressed);
            e.location = actual;
            if (item.name !== encodeNativeSegment(e.id)) fail('CORRUPT_SESSION');
          } catch {
            if (batch) corpus.failures.set(wanted.get(item.name)!, 'CORRUPT_SESSION');
            if (target) fail('CORRUPT_SESSION');
            continue;
          }
        } finally {
          await file.close();
        }
        const existing = corpus.get(e.id);
        if (existing) {
          if (existing.persisted || !compatible(existing.head, e.head)) {
            if (!batch) fail('SOURCE_CONFLICT');
            corpus.failures.set(e.id, 'SOURCE_CONFLICT');
            continue;
          }
          existing.persisted = true;
        } else corpus.set(e.id, e);
      }
    }
    return corpus;
  }
  ordered(filters: Filter[]) {
    return [...this.values()]
      .sort((a, b) => b.head.createdAt - a.head.createdAt || a.id.localeCompare(b.id))
      .map((e) => e.record())
      .filter((e) => matches(e, filters));
  }
  trace(id: string) {
    let current = this.get(id) ?? fail('SESSION_NOT_FOUND');
    const result: Fields = { target: current.record(), complete: true },
      ancestors = [];
    const seen = new Set([id]);
    for (;;) {
      const name = current.head.parentSession;
      if (!name) {
        result.root = current.record();
        break;
      }
      if (seen.has(name)) fail('INVALID_LINEAGE');
      seen.add(name);
      const parent = this.get(name);
      if (!parent) {
        result.complete = false;
        result.unresolvedParentId = name;
        break;
      }
      current = parent;
      ancestors.push(parent.record());
    }
    result.ancestors = ancestors;
    const children = new Map<string, Snapshot[]>();
    for (const v of this.values()) {
      const parent = v.head.parentSession;
      if (!parent) continue;
      const siblings = children.get(parent) ?? [];
      siblings.push(v);
      children.set(parent, siblings);
    }
    const todo = [{ key: id, row: result }];
    while (todo.length) {
      const { key, row } = todo.pop()!;
      row.descendants = (children.get(key) ?? [])
        .sort((a, b) => a.head.createdAt - b.head.createdAt || a.id.localeCompare(b.id))
        .map((v) => {
          const node: Fields = { session: v.record() };
          todo.push({ key: v.id, row: node });
          return node;
        });
    }
    return result;
  }
}
