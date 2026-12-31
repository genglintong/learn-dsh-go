import { publish } from './atomic-write.js';
import { join } from 'node:path';
import { isDeepStrictEqual } from 'node:util';
import { Failure } from './errors.js';
import { writerLock, readSmallFile } from './pid-lock.js';
import {
  Patch,
  config,
  fields,
  flatten,
  unique,
  invalid,
  composeEntries,
  type Row,
  type Fields,
} from './profile-document.js';
export { composeEntries, type Row, type Fields } from './profile-document.js';
const filename = 'cordis.patch.yml',
  maxDocument = 4 << 20;
type Options = {
  dir: string;
  bundle: Row[];
  layers?: Row[][];
  home?: string;
  overlays?: string[];
  validate?: (row: Row) => void;
  activate?: (row: Row) => void | Promise<void>;
  reconcile?: (entries: Row[]) => void | Promise<void>;
};
export type Entry = { options: Row };
type Snapshot = { entries: Row[]; patches: Row[]; warnings: number };
type Change = (current: Fields, inherited: Fields) => Fields;
const unavailable = () => new Failure('profile/entry-unavailable');
const conflict = () => new Failure('profile/overridden');
async function read(path: string, optional = false) {
  try {
    const text = await readSmallFile(path, maxDocument, 'profile/io');
    if (text !== undefined) return text;
    if (optional) return '[]\n';
  } catch {}
  throw new Failure('profile/io');
}
export class ConfigEditor {
  readonly documentPath: string;
  private tail: Promise<unknown> = Promise.resolve();
  private live: Snapshot = { entries: [], patches: [], warnings: 0 };
  private active = new Map<string, Entry>();
  private closed = false;
  private constructor(private opts: Options) {
    this.documentPath = join(opts.dir, filename);
  }
  static async open(options: Options) {
    if (!options.dir) throw invalid();
    const editor = new ConfigEditor({
      ...options,
      bundle: structuredClone(options.bundle),
      layers: structuredClone(options.layers),
      overlays: structuredClone(options.overlays),
    });
    await editor.reload();
    return editor;
  }
  async close() {
    this.closed = true;
    await this.tail;
  }
  snapshot() {
    return structuredClone(this.live);
  }
  entries() {
    return [...this.active.values()];
  }
  find(id: string) {
    return this.active.get(id);
  }
  private layers(patches: Row[]) {
    return [[{ insert: this.opts.bundle }], ...(this.opts.layers ?? []), patches];
  }
  private async compose(patches: Row[]): Promise<Snapshot> {
    const layers = this.layers(patches);
    if (this.opts.home) layers.push(Patch.parse(await read(join(this.opts.home, filename), true)).rows);
    for (const path of this.opts.overlays ?? []) layers.push(Patch.parse(await read(path)).rows);
    let warnings = 0;
    const entries = composeEntries(layers, () => warnings++);
    return { entries, patches: structuredClone(patches), warnings };
  }
  private async current() {
    const text = await read(this.documentPath, true);
    const doc = Patch.parse(text);
    return { text, doc, snapshot: await this.compose(doc.rows) };
  }
  private async apply(next: Snapshot, force = false) {
    if (!force && isDeepStrictEqual(next, this.live)) return;
    const prior = unique(this.live.entries);
    for (const row of flatten(next.entries)) {
      if (row.disabled || (!force && row.id && isDeepStrictEqual(row, prior.get(row.id)))) continue;
      this.opts.validate?.(structuredClone(row));
      await this.opts.activate?.(structuredClone(row));
    }
    await this.opts.reconcile?.(structuredClone(next.entries));
    const active = new Map<string, Entry>();
    for (const [id, row] of unique(next.entries)) {
      if (!row) continue;
      const old = this.find(id);
      const entry = old && old.options.name === row.name ? old : { options: row };
      entry.options = structuredClone(row);
      active.set(id, entry);
    }
    this.live = next;
    this.active = active;
  }
  private exclusive<T>(write: boolean, fn: () => Promise<T>) {
    const task = this.tail.then(async () => {
      if (this.closed) throw unavailable();
      if (!write) return fn();
      const release = await writerLock(
        join(this.opts.dir, 'package.json.lock'),
        new AbortController().signal,
        'FILE_LOCK_TIMEOUT'
      );
      try {
        return await fn();
      } finally {
        await release();
      }
    });
    this.tail = task.catch(() => {});
    return task;
  }
  async reload() {
    await this.exclusive(false, async () => this.apply((await this.current()).snapshot));
  }
  private inherited(id: string, snapshot: Snapshot) {
    const patches = structuredClone(snapshot.patches);
    for (const row of patches) if (row.id === id && !row.insert) delete row.config;
    const tree = composeEntries(this.layers(patches));
    return structuredClone(config(unique(tree).get(id)?.config));
  }
  configuration() {
    return this.entries().map((entry) => {
      const id = entry.options.id!;
      const patch = this.live.patches.findLast((row) => row.id === id && row.config !== undefined);
      return {
        entry,
        inherited: this.inherited(id, this.live),
        override: structuredClone(config(patch?.config)),
        inserted: this.live.patches.some((row) => row.insert?.some((m) => m.id === id)),
      };
    });
  }
  private async commit(rewrite: (doc: Patch, snapshot: Snapshot) => { id: string; expected: Fields } | undefined) {
    await this.exclusive(true, async () => {
      const { text, doc, snapshot } = await this.current();
      await this.apply(snapshot);
      const requested = rewrite(doc, snapshot);
      const after = doc.render();
      if (Buffer.byteLength(after) > maxDocument) throw invalid();
      const next = await this.compose(Patch.parse(after).rows);
      if (requested) {
        const found = unique(next.entries).get(requested.id);
        if (!found || !isDeepStrictEqual(config(found.config), requested.expected)) throw conflict();
      }
      if ((await read(this.documentPath, true)) !== text) throw conflict();
      await publish(this.documentPath, after);
      try {
        await this.apply(next);
      } catch (e) {
        try {
          if ((await read(this.documentPath)) !== after) throw conflict();
          await publish(this.documentPath, text);
          await this.apply(snapshot, true);
        } catch {
          throw new Failure('profile/rollback');
        }
        throw e;
      }
    });
  }
  edit(entry: Entry, change: Change) {
    return this.replace(entry, change, true);
  }
  editRow(entry: Entry, change: Change) {
    return this.replace(entry, change, false);
  }
  private async replace(entry: Entry, change: Change, active: boolean) {
    const id = entry?.options.id;
    if (!id || this.find(id) !== entry) throw unavailable();
    await this.commit((doc, snapshot) => {
      if (this.find(id) !== entry) throw unavailable();
      if (active && entry.options.disabled) throw new Failure('profile/inactive');
      const inherited = this.inherited(id, snapshot);
      const next = structuredClone(
        change(structuredClone(config(entry.options.config)), structuredClone(inherited))
      );
      if (!fields(next)) throw invalid();
      if (!entry.options.disabled) this.opts.validate?.(structuredClone({ ...entry.options, config: next }));
      doc.replace(id, entry.options.name, next, inherited);
      return { id, expected: next };
    });
  }
  async insert(row: Row) {
    const { id, name, config } = structuredClone(row);
    if (!id || !name || !fields(config)) throw invalid();
    await this.commit((doc, snapshot) => {
      if (unique(snapshot.entries).has(id)) throw new Failure('profile/entry-exists');
      doc.insert({ id, name, config });
      return { id, expected: config };
    });
  }
  async remove(entry: Entry) {
    const id = entry?.options.id;
    if (!id || this.find(id) !== entry) throw unavailable();
    await this.commit((doc) => {
      if (this.find(id) !== entry) throw unavailable();
      doc.remove(id);
      return undefined;
    });
  }
}

export const defaultID = 'agent-default-model';
export type Selection = { provider: string; model: string; reasoningEffort?: string };
export function selection(input: Fields): Selection {
  const { provider, model, reasoningEffort } = input;
  if (
    typeof provider !== 'string' ||
    !provider ||
    typeof model !== 'string' ||
    !model ||
    (reasoningEffort !== undefined && (typeof reasoningEffort !== 'string' || !reasoningEffort))
  )
    throw invalid();
  return { provider, model, ...(reasoningEffort === undefined ? {} : { reasoningEffort }) };
}
export class AgentDefaultModel {
  private tail: Promise<void> = Promise.resolve();
  constructor(
    private editor: ConfigEditor | undefined,
    private id = defaultID,
    private fallback: Selection = { provider: 'deepseek-official', model: 'deepseek-flash' }
  ) {
    this.fallback = selection(fallback);
  }
  currentSelection() {
    const entry = this.editor?.find(this.id);
    if (!entry || entry.options.disabled) return { ...this.fallback };
    return selection(config(entry.options.config));
  }
  async saveSelection(next: Selection) {
    const editor = this.editor;
    const entry = editor?.find(this.id);
    if (!entry || !editor) return;
    const config = selection(next);
    const task = this.tail.then(() => editor.edit(entry, () => config));
    this.tail = task.catch(() => {});
    return task;
  }
}
