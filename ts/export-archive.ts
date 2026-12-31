import { Zip, ZipDeflate } from 'fflate';
import { field, text, list, type Fields } from './query-projection.js';
import { Corpus, type Snapshot, type Options } from './query-source.js';
import { References, type Entry } from './export-attachments.js';
import { markdown } from './export-markdown.js';

export type Config = {
  root: string;
  compression: string;
  attachmentHome: string;
  includePath: boolean;
  level: number;
  flush?: (id: string, signal: AbortSignal) => Promise<void>;
};
export const logName = 'session.v4.jsonl';
export const segment = (value: string) => value.replace(/[^a-zA-Z0-9_-]/g, '_');
export const filename = (id: string) => 'dsh-session-' + segment(id) + '.zip';

export class Source {
  readonly store: Options;
  constructor(readonly config: Config) {
    this.store = {
      ...config,
      index: ':memory:',
      openAt: 'never',
      snippet: 240,
      defaultLimit: 20,
      maxLimit: 100,
      window: 50,
    };
  }
  async read(id: string, flush: boolean, signal: AbortSignal) {
    signal.throwIfAborted();
    if (flush) await this.config.flush?.(id, signal);
    signal.throwIfAborted();
    const entry = (await Corpus.observe(this.store, new Map(), id)).get(id);
    signal.throwIfAborted();
    if (entry?.bad) throw new Error('corrupt session');
    return entry;
  }
  private async *logs(root: Snapshot, include: boolean, signal: AbortSignal): AsyncGenerator<[string, Snapshot]> {
    yield [logName, root];
    if (!include) return;
    const seen = new Set([root.id]);
    const lineage = (await Corpus.observe(this.store, new Map())).trace(root.id);
    const stack = [...list(lineage.descendants)].reverse();
    while (stack.length) {
      signal.throwIfAborted();
      const row = field(stack.pop());
      const header = field(field(row.session).header),
        id = text(header.id);
      if (header.origin !== 'subagent' || !id || seen.has(id)) continue;
      seen.add(id);
      const snap = await this.read(id, true, signal);
      if (!snap) throw new Error('missing descendant');
      yield ['subagents/' + segment(id) + '/' + logName, snap];
      const children = list(row.descendants);
      for (let j = children.length - 1; j >= 0; j--) stack.push(children[j]);
    }
  }
  async *entries(root: Snapshot, include: boolean, signal: AbortSignal): AsyncGenerator<Entry> {
    const refs = new References();
    for await (const [name, snap] of this.logs(root, include, signal)) {
      yield { name, data: serialized(snap, refs, signal) };
    }
    yield* refs.entries(this.config.attachmentHome, signal);
  }
  async *body(root: Snapshot, archive: boolean, include: boolean, signal: AbortSignal) {
    signal.throwIfAborted();
    if (archive) yield* compress(this.entries(root, include, signal), this.config.level, signal);
    else yield Buffer.from(markdown(root.events, this.config.includePath ? root.location : undefined));
  }
}

function header(head: Fields) {
  const selected: Fields = { type: 'session' };
  for (const key of [
    'version',
    'id',
    'createdAt',
    'cwd',
    'parentSession',
    'isSeeded',
    'origin',
    'delegationDepth',
    'agentPreset',
  ]) {
    const value = key === 'delegationDepth' ? (head[key] ?? 0) : head[key];
    if (value != null) selected[key] = value;
  }
  return selected;
}
async function* serialized(snap: Snapshot, refs: References, signal: AbortSignal) {
  yield Buffer.from(JSON.stringify(header(snap.head)) + '\n');
  for (let i = 0; i < snap.committed; ++i) {
    signal.throwIfAborted();
    const event = snap.events[i];
    refs.event(event);
    yield Buffer.from(JSON.stringify(event) + '\n');
  }
}

// The zip encoder is synchronous. Emit each bounded group before reading more.
async function* compress(entries: AsyncIterable<Entry>, level: number, signal: AbortSignal) {
  const chunks: Uint8Array[] = [];
  const names = new Set<string>();
  let failure: Error | undefined,
    finished = false;
  const zip = new Zip((err, data, last) => {
    if (err) failure = err;
    else chunks.push(data);
    if (last) finished = true;
  });
  function* drain() {
    if (failure) throw failure;
    for (const bytes of chunks.splice(0)) {
      signal.throwIfAborted();
      yield bytes;
      signal.throwIfAborted();
    }
  }
  try {
    for await (const { name, data } of entries) {
      signal.throwIfAborted();
      if (names.has(name) || Buffer.byteLength(name) > 65535) throw new Error('unsafe archive entry');
      names.add(name);
      const item = new ZipDeflate(name, { level: level as 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 });
      zip.add(item);
      yield* drain();
      const parts = data instanceof Uint8Array ? [data] : data;
      for await (const part of parts) {
        for (let i = 0; i < part.length; i += 65536) {
          signal.throwIfAborted();
          item.push(part.subarray(i, i + 65536));
          yield* drain();
        }
      }
      item.push(new Uint8Array(0), true);
      yield* drain();
    }
    signal.throwIfAborted();
    zip.end();
    yield* drain();
    if (!finished) throw new Error('incomplete archive');
  } finally {
    if (!finished) zip.terminate();
  }
}
