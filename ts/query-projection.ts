import { createHash } from 'node:crypto';
export type Fields = Record<string, unknown>;
export class QueryFailure extends Error {
  constructor(readonly code: string) {
    super('SESSION_QUERY_' + code);
  }
}
export function fail(code: string): never {
  throw new QueryFailure(code);
}
export const field = (v: unknown): Fields =>
  typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Fields) : {};
export const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
export const text = (v: unknown): string => (typeof v === 'string' ? v : '');
export const number = (v: unknown): number => (typeof v === 'number' && Number.isSafeInteger(v) && v >= 0 ? v : -1);
export const digest = (s: string | Buffer) => createHash('sha256').update(s).digest('hex');
export type Header = Fields & {
  version: 4;
  id: string;
  createdAt: number;
  isSeeded: boolean;
  parentSession?: string;
};
export type Raw = Fields & { seq: number; time: number; type: string; data: Fields };
export type Metadata = {
  sessionId: string;
  seq: number;
  time: number;
  type: string;
  surface: 'current' | 'shadowed' | 'log-only';
};
export type Document = Metadata & { text: string };

function joined(...parts: string[]) {
  return parts
    .map((s) => s.trim())
    .filter(Boolean)
    .join('\n');
}
function content(value: unknown) {
  const out: string[] = [];
  for (const raw of list(value)) {
    const b = field(raw);
    if (b.type === 'text') out.push(text(b.text));
    if (b.type === 'tool-call') out.push(text(b.name), text(b.arguments));
  }
  return joined(...out);
}
export function extract(e: Raw) {
  const d = e.data;
  switch (e.type) {
    case 'user/message':
      return content(d.content);
    case 'assistant/message':
      return content(field(d.message).content);
    case 'tool/call':
      return joined(text(d.name), text(d.arguments));
    case 'tool/result':
      return joined(content(field(d.message).content), text(field(d.error).name), text(field(d.error).code));
    case 'todo/write':
      return joined(...list(d.todos).flatMap((t) => [text(field(t).status), text(field(t).content)]));
    case 'turn/end': {
      const reason = field(d.reason),
        kind = text(reason.kind);
      if (kind === 'error') return joined(kind, text(field(reason.error).message));
      return ['aborted', 'max-tokens', 'interrupted'].includes(kind) ? kind : '';
    }
    default:
      return '';
  }
}
function sources(e: Raw) {
  if (e.sourceEventSeqs === undefined) return [];
  if (!Array.isArray(e.sourceEventSeqs)) fail('INVALID_SURFACE');
  const values: number[] = [];
  for (const entry of e.sourceEventSeqs) {
    const [lo, hi] =
      Array.isArray(entry) && entry.length === 2 ? entry.map(number) : [number(entry), number(entry)];
    if (lo < 0 || lo > hi || hi >= e.seq || lo <= (values.at(-1) ?? -1)) fail('INVALID_SURFACE');
    for (let i = lo; i <= hi; i++) values.push(i);
  }
  e.sourceEventSeqs = values;
  return values;
}
export class Projection {
  readonly nodes: number[] = [];
  readonly records: Metadata[] = [];
  readonly docs: Document[] = [];
  private readonly derived = new Map<number, number[]>();
  private readonly original = new Map<number, number[]>();
  private readonly next = new Map<number, number>();
  private readonly removed = new Map<number, number[]>();
  constructor(
    readonly header: Header,
    readonly events: Raw[]
  ) {
    for (const [seq, e] of events.entries()) {
      if (!e || e.seq !== seq || !text(e.type) || number(e.time) < 0 || field(e.data) !== e.data)
        fail('CORRUPT_SESSION');
      const source = sources(e);
      this.original.set(seq, source);
      for (const id of source) {
        const entries = this.derived.get(id) ?? [];
        entries.push(seq);
        this.derived.set(id, entries);
      }
      if (e.surfaceOp === undefined) {
        if (source.length) fail('INVALID_SURFACE');
        continue;
      }
      if (e.surfaceOp === 'append') {
        this.nodes.push(seq);
        continue;
      }
      const op = field(e.surfaceOp);
      const start = this.nodes.indexOf(number(op.startSeq)),
        end = this.nodes.indexOf(number(op.endSeq));
      if (op.op !== 'replace' || start < 0 || end < start) fail('INVALID_SURFACE');
      const refs = new Set(source),
        old = this.nodes.splice(start, end - start + 1, seq);
      if (!old.every((n) => refs.has(n))) fail('INVALID_SURFACE');
      this.removed.set(seq, old);
      for (const id of old) this.next.set(id, seq);
    }
    const current = new Set(this.nodes);
    for (const e of events) {
      const m: Metadata = {
        sessionId: header.id,
        seq: e.seq,
        type: e.type,
        time: e.time,
        surface: current.has(e.seq) ? 'current' : this.next.has(e.seq) ? 'shadowed' : 'log-only',
      };
      this.records.push(m);
      const s = extract(e);
      if (s) this.docs.push({ ...m, text: s });
    }
  }
  trace(seq: number) {
    const replacementChain: number[] = [];
    for (let n = this.next.get(seq); n !== undefined; n = this.next.get(n)) replacementChain.push(n);
    return {
      session: this.header,
      target: this.records[seq],
      ...(replacementChain.length ? { replacedBy: replacementChain[0] } : {}),
      replacementChain,
      replacedEventSeqs: this.removed.get(seq) ?? [],
      sourceEventSeqs: this.original.get(seq) ?? [],
      derivedEventSeqs: this.derived.get(seq) ?? [],
    };
  }
}
export type Filter = { kind: string; values?: (string | null)[]; from?: number; to?: number; text?: string };
export const normalized = (s: string) => s.trim().replace(/\s+/gu, ' ');
export function filters(value: unknown, scope: 'sessions' | 'events' | 'text'): Filter[] {
  if (value == null) return [];
  if (!Array.isArray(value)) fail('INVALID_FILTER');
  const out: Filter[] = [];
  for (const raw of value) {
    const v = field(raw);
    const kind = text(v.kind);
    const session = ['id', 'cwd', 'parent', 'availability', 'created-at'].includes(kind);
    if ((scope === 'sessions') !== session) fail('INVALID_FILTER');
    const f: Filter = { kind };
    if (['seq', 'time', 'created-at'].includes(kind)) {
      for (const prop of ['from', 'to'] as const) {
        const bound = v[prop];
        if (bound === undefined) continue;
        if (typeof bound !== 'number' || !Number.isFinite(bound)) fail('INVALID_FILTER');
        f[prop] = bound;
      }
      if (f.from !== undefined && f.to !== undefined && f.from > f.to) fail('INVALID_FILTER');
    } else if (kind === 'text' && scope === 'text') {
      f.text = normalized(text(v.text));
      if (!f.text) fail('INVALID_FILTER');
    } else {
      if (!Array.isArray(v.values) || (!session && kind !== 'surface' && kind !== 'type')) fail('INVALID_FILTER');
      f.values = v.values
        .map((x) => {
          if (x === null && (kind === 'cwd' || kind === 'parent')) return null;
          if (
            typeof x !== 'string' ||
            (kind === 'availability' && !['live', 'persisted'].includes(x)) ||
            (kind === 'surface' && !['current', 'shadowed', 'log-only'].includes(x))
          )
            fail('INVALID_FILTER');
          return x;
        })
        .sort((a, b) => (a === null ? (b === null ? 0 : -1) : b === null ? 1 : a.localeCompare(b)));
    }
    out.push(f);
  }
  return out.sort((a, b) => JSON.stringify(a).localeCompare(JSON.stringify(b)));
}
export function matches(row: Fields, set: Filter[]) {
  const h = row.header ? field(row.header) : row;
  return set.every((f) => {
    if (f.kind === 'text') return normalized(text(h.text)).toLowerCase().includes(f.text!.toLowerCase());
    const key = f.kind === 'created-at' ? 'createdAt' : f.kind === 'parent' ? 'parentSession' : f.kind;
    const value = h[key];
    if (f.values)
      return f.values.some((item) =>
        f.kind === 'availability' ? row[String(item)] === true : item === (value ?? null)
      );
    return typeof value === 'number' && value >= (f.from ?? -Infinity) && value <= (f.to ?? Infinity);
  });
}
