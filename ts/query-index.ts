import { randomBytes, createHmac, timingSafeEqual } from 'node:crypto';
import { createRequire } from 'node:module';
import type { DatabaseSync } from 'node:sqlite';
import { openSync, closeSync, readSync, lstatSync, realpathSync, mkdirSync } from 'node:fs';
import { dirname, extname, resolve } from 'node:path';
import {
  type Fields,
  type Metadata,
  type Filter,
  QueryFailure,
  fail,
  number,
  text,
  digest,
  filters,
  matches,
  normalized,
} from './query-projection.js';
import { type Corpus, type Options } from './query-source.js';

const startMark = '\uFDD0',
  endMark = '\uFDD1';
const sanitize = (s: string) => s.replace(/[\u0000\uFDD0\uFDD1]/gu, '\uFFFD');
function quote(s: string) {
  return '"' + s.replaceAll('"', '""') + '"';
}
function snippet(marked: string, max: number) {
  const chars: string[] = [];
  let hit = -1;
  for (const ch of marked) {
    if (ch === startMark) {
      if (hit < 0) hit = chars.length;
      continue;
    }
    if (ch === endMark) continue;
    if (/\s/u.test(ch)) {
      if (chars.length && chars.at(-1) !== ' ') chars.push(' ');
    } else chars.push(ch);
  }
  if (chars.at(-1) === ' ') chars.pop();
  if (chars.length <= max) return chars.join('');
  if (max === 1) return '…';
  hit = Math.max(0, Math.min(chars.length - 1, hit));
  let from = Math.max(0, hit - Math.floor(max / 3));
  const prefix = from ? '…' : '';
  let suffix = '…',
    width = max - 1 - prefix.length;
  if (width < 1) {
    suffix = '';
    width++;
    from = hit;
  } else if (from + width <= hit) from = hit - width + 1;
  if (from + width >= chars.length && suffix) {
    suffix = '';
    width++;
    from = Math.max(0, chars.length - width);
  }
  return prefix + chars.slice(from, from + width).join('') + suffix;
}

function directory(path: string) {
  const stat = lstatSync(path, { throwIfNoEntry: false });
  if (!stat) {
    const parent = dirname(path);
    if (parent === path) fail('INDEX_FAILED');
    directory(parent);
    mkdirSync(path, { mode: 0o700 });
    return;
  }
  if (!stat.isDirectory() || realpathSync(path) !== path) fail('INDEX_FAILED');
}

function claim(path: string) {
  if (path === ':memory:') return;
  if (!['.db', '.sqlite', '.sqlite3'].includes(extname(path))) fail('INDEX_FAILED');
  directory(dirname(resolve(path)));
  for (const suffix of ['-wal', '-journal', '-shm']) {
    const side = lstatSync(path + suffix, { throwIfNoEntry: false });
    if (side && (!side.isFile() || (side.mode & 0o077) !== 0)) fail('INDEX_FAILED');
  }
  try {
    closeSync(openSync(path, 'wx', 0o600));
    return;
  } catch (e) {
    if ((e as NodeJS.ErrnoException).code !== 'EEXIST') throw e;
  }
  const stat = lstatSync(path);
  if (!stat.isFile() || (stat.mode & 0o077) !== 0) fail('INDEX_FAILED');
  if (!stat.size) return;
  const fd = openSync(path, 'r');
  try {
    const bytes = Buffer.alloc(72);
    if (
      readSync(fd, bytes) !== bytes.length ||
      bytes.toString('ascii', 0, 16) !== 'SQLite format 3\0' ||
      bytes.readUInt32BE(68) !== 0x44534c51 ||
      bytes.readUInt32BE(60) !== 1
    )
      fail('INDEX_FAILED');
  } finally {
    closeSync(fd);
  }
}

type Request = {
  within: boolean;
  id: string;
  term: string;
  sessions: Filter[];
  events: Filter[];
  limit: number;
  key: string;
};
type Candidate = { id: string; score: number; size: number; hit: Metadata & { snippet: string } };
function fits(within: boolean, all: Filter[]) {
  let clauses = within ? 1 : 0,
    params = within ? 13 : 12;
  for (const f of all) {
    if (f.kind === 'availability') {
      if (new Set(f.values).size < 2) clauses++;
    } else if (f.values) {
      clauses++;
      params += f.values.filter((v) => v !== null).length;
    } else {
      const ends = Number(f.from !== undefined) + Number(f.to !== undefined);
      clauses += ends;
      params += ends;
    }
  }
  return clauses <= 14 && params <= 32766;
}

function normalize(within: boolean, p: Fields, options: Options): Request {
  if (within && typeof p.sessionId !== 'string') fail('INVALID_FILTER');
  const id = within ? text(p.sessionId) : '';
  const sessions = within ? [] : filters(p.sessionFilters, 'sessions'),
    events = filters(within ? p.filters : p.eventFilters, 'events');
  const all = [...events, ...sessions];
  if (!fits(within, all)) fail('INVALID_FILTER');
  const query = normalized(text(p.query));
  if (!query || query.includes('\0')) fail('INVALID_QUERY');
  const term = sanitize(query),
    limit = number(p.limit ?? options.defaultLimit);
  if (limit < 1 || limit > options.maxLimit) fail('INVALID_LIMIT');
  const key = digest(JSON.stringify({ within, id, term, sessions, events, limit }));
  return { within, id, term, sessions, events, limit, key };
}
export class Search {
  private db?: DatabaseSync;
  private versions = new Map<string, number>();
  private state = new Map<string, string>();
  private epoch = 0;
  private readonly secret = randomBytes(32);
  private signed(key: string, version: number, offset: number) {
    const info = Buffer.alloc(16);
    info.writeBigUInt64BE(BigInt(version), 0);
    info.writeBigUInt64BE(BigInt(offset), 8);
    return Buffer.concat([info, createHmac('sha256', this.secret).update(key).update(info).digest()]);
  }
  private pageOffset(value: unknown, key: string, current: number) {
    if (typeof value !== 'string' || !/^[a-zA-Z0-9_-]{64}$/.test(value)) fail('INVALID_CURSOR');
    const data = Buffer.from(value, 'base64url');
    const version = Number(data.readBigUInt64BE()),
      offset = Number(data.readBigUInt64BE(8));
    if (
      !Number.isSafeInteger(offset) ||
      !Number.isSafeInteger(version) ||
      !timingSafeEqual(this.signed(key, version, offset), data)
    )
      fail('INVALID_CURSOR');
    if (current !== version) fail('STALE_CURSOR');
    return offset;
  }
  constructor(private readonly config: Options) {
    if (config.openAt === 'startup') this.ready();
  }
  close() {
    this.db?.close();
    this.db = undefined;
  }
  private ready() {
    if (this.config.openAt === 'never') fail('SEARCH_DISABLED');
    if (this.db) return this.db;
    let db: DatabaseSync | undefined;
    try {
      claim(this.config.index);
      const { DatabaseSync } = createRequire(import.meta.url)('node:sqlite') as typeof import('node:sqlite');
      db = new DatabaseSync(this.config.index === ':memory:' ? this.config.index : resolve(this.config.index));
      db.exec(`PRAGMA trusted_schema=OFF;PRAGMA temp_store=MEMORY;
    PRAGMA secure_delete=ON;
    PRAGMA busy_timeout=1200;
    PRAGMA application_id=1146309713;
    PRAGMA user_version=1;
    CREATE TABLE IF NOT EXISTS source(id TEXT PRIMARY KEY, revision TEXT NOT NULL) STRICT;
    CREATE VIRTUAL TABLE IF NOT EXISTS docs USING fts5(text, sid UNINDEXED, seq UNINDEXED, size UNINDEXED, tokenize='unicode61');
    CREATE VIRTUAL TABLE temp.resident USING fts5(text, sid UNINDEXED, seq UNINDEXED, size UNINDEXED, tokenize='unicode61');`);
      this.db = db;
      return db;
    } catch {
      db?.close();
      return fail('INDEX_FAILED');
    }
  }
  private refresh(db: DatabaseSync, corpus: Corpus) {
    db.exec('BEGIN IMMEDIATE');
    const state = new Map<string, string>();
    try {
      db.exec('DELETE FROM resident');
      const stored = new Map(
        db
          .prepare('SELECT id,revision FROM source')
          .all()
          .map((r) => [String(r.id), String(r.revision)])
      );
      for (const [id, rev] of stored) {
        const entry = corpus.get(id);
        if (!entry?.persisted || (!entry.live && entry.revision !== rev)) {
          db.prepare('DELETE FROM docs WHERE sid=?').run(id);
          db.prepare('DELETE FROM source WHERE id=?').run(id);
          stored.delete(id);
        }
      }
      for (const [id, e] of corpus) {
        state.set(id, digest(JSON.stringify([e.revision, e.live, e.persisted])));
        if (!e.live && stored.get(id) === e.revision) continue;
        const insert = db.prepare(
          'INSERT INTO ' + (e.live ? 'resident' : 'docs') + '(text,sid,seq,size) VALUES(?,?,?,?)'
        );
        if (!e.live) db.prepare('INSERT INTO source VALUES(?,?)').run(id, e.revision);
        if (e.bad) fail('PERSISTENCE_FAILED');
        for (const d of e.project().docs) {
          const clean = sanitize(d.text);
          insert.run(clean, id, d.seq, Array.from(clean).length);
        }
      }
      db.exec('COMMIT');
    } catch (e) {
      db.exec('ROLLBACK');
      throw e;
    }
    for (const [id, value] of state) if (this.state.get(id) !== value) this.versions.set(id, ++this.epoch);
    for (const id of this.state.keys())
      if (!state.has(id)) {
        this.epoch++;
        this.versions.delete(id);
      }
    this.state = state;
  }
  private ranked(db: DatabaseSync, corpus: Corpus, r: Request) {
    const candidates: Candidate[] = [];
    for (const t of ['docs', 'resident']) {
      const stmt = db.prepare(
        'SELECT sid,seq,size, highlight(' + t + ',0,?,?) AS marked FROM ' + t + ' WHERE ' + t + ' MATCH ?'
      );
      for (const row of stmt.all(startMark, endMark, quote(r.term))) {
        const id = String(row.sid),
          seq = Number(row.seq),
          entry = corpus.get(id);
        if (
          !entry ||
          entry.live !== (t === 'resident') ||
          (r.within && r.id !== id) ||
          !matches(entry.record(), r.sessions)
        )
          continue;
        const m = entry.project().records[seq];
        if (!m) fail('INDEX_FAILED');
        if (!matches(m, r.events)) continue;
        const marked = String(row.marked);
        candidates.push({
          id,
          size: Number(row.size),
          score: marked.split(startMark).length - 1,
          hit: { ...m, snippet: snippet(marked, this.config.snippet) },
        });
      }
    }
    candidates.sort(
      (a, b) =>
        b.score - a.score ||
        a.size - b.size ||
        b.hit.time - a.hit.time ||
        Buffer.compare(Buffer.from(a.id), Buffer.from(b.id)) ||
        b.hit.seq - a.hit.seq
    );
    if (r.within) return candidates;
    const seen = new Set<string>();
    return candidates.filter((v) => {
      if (seen.has(v.id)) return false;
      seen.add(v.id);
      return true;
    });
  }
  query(corpus: Corpus, within: boolean, p: Fields) {
    const r = normalize(within, p, this.config);
    const db = this.ready();
    try {
      this.refresh(db, corpus);
      const selected = within ? (corpus.get(r.id) ?? fail('SESSION_NOT_FOUND')) : undefined;
      const version = within ? this.versions.get(r.id)! : this.epoch;
      const offset = 'cursor' in p ? this.pageOffset(p.cursor, r.key, version) : 0;
      const hits = this.ranked(db, corpus, r),
        end = offset + r.limit;
      const items = hits.slice(offset, end).map(({ hit, id }) => {
        if (within) return hit;
        const e = corpus.get(id)!,
          header = { ...e.head };
        delete header.origin;
        return { header, live: e.live, persisted: e.persisted, bestMatch: hit };
      });
      const h = selected ? { ...selected.head } : undefined;
      if (h) delete h.origin;
      const answer: Fields = { ...(h ? { session: h } : {}), items };
      if (end < hits.length) {
        answer.nextCursor = this.signed(r.key, version, end).toString('base64url');
      }
      return answer;
    } catch (e) {
      if (e instanceof QueryFailure) throw e;
      return fail('INDEX_FAILED');
    }
  }
}
