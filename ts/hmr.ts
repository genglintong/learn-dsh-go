import { AsyncLocalStorage } from 'node:async_hooks';
import {
  closeSync,
  existsSync,
  fstatSync,
  lstatSync,
  mkdtempSync,
  openSync,
  readdirSync,
  realpathSync,
  rmSync,
  statSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, relative, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

type Snapshot = Map<string, string | undefined>;
type Observation = { seen?: Snapshot; retained?: ReadonlySet<string>; at?: number };
function identity(file: string) {
  try {
    const stat = statSync(file);
    return { key: [stat.ino, stat.size, stat.mtimeMs].join(':'), modifiedAt: stat.mtimeMs };
  } catch {
    return undefined;
  }
}

export class ModuleFiles {
  private files: Snapshot = new Map();
  private at = Date.now();
  now() {
    let temp: string | undefined, fd: number | undefined;
    try {
      temp = mkdtempSync(join(tmpdir(), 'dsh-hmr-clock-'));
      fd = openSync(join(temp, 'now'), 'wx', 0o600);
      return fstatSync(fd).mtimeMs;
    } catch {
      return Date.now();
    } finally {
      if (fd !== undefined) closeSync(fd);
      if (temp) rmSync(temp, { recursive: true, force: true });
    }
  }
  compare(urls: Iterable<string>) {
    const seen: Snapshot = new Map(),
      stale = new Set<string>();
    for (const url of urls) {
      const entry = identity(fileURLToPath(url));
      seen.set(url, entry?.key);
      if (!entry || (this.files.has(url) ? this.files.get(url) !== entry.key : entry.modifiedAt >= this.at - 2000))
        stale.add(url);
    }
    return { seen, stale };
  }
  observe(urls: Iterable<string>, { at = this.now(), seen, retained }: Observation = {}) {
    const next: Snapshot = new Map();
    for (const url of urls) {
      if (retained?.has(url)) next.set(url, this.files.get(url));
      else if (seen?.has(url)) next.set(url, seen.get(url));
      else {
        const entry = identity(fileURLToPath(url));
        next.set(url, entry && entry.modifiedAt <= at ? entry.key : undefined);
      }
    }
    this.files = next;
    this.at = at;
  }
  refresh(urls: Iterable<string>) {
    for (const url of urls) this.files.set(url, identity(fileURLToPath(url))?.key);
  }
}

export function profileRoots(dir: string) {
  const root = realpathSync(dir),
    base = join(root, 'node_modules');
  const roots = new Set([root + sep]);
  const append = (path: string) => {
    if (lstatSync(path).isSymbolicLink() && existsSync(path)) roots.add(realpathSync(path) + sep);
  };
  if (existsSync(base))
    for (const key of readdirSync(base)) {
      const path = join(base, key);
      if (key.startsWith('@')) for (const child of readdirSync(path)) append(join(path, child));
      else append(path);
    }
  return [...roots];
}

export function packageManifests(url: string, roots: readonly string[]) {
  const out: string[] = [];
  for (
    let dir = dirname(fileURLToPath(url));
    roots.some((root) => (dir + sep).startsWith(root));
    dir = dirname(dir)
  ) {
    const file = join(dir, 'package.json');
    if (existsSync(file)) out.push(file);
    if (dir === dirname(dir)) break;
  }
  return out;
}

type Linked = { stashed: Set<string>; externals: Set<string>; getLinked: (id: string) => Promise<string[]> };
export async function analyzeChanges(input: Linked) {
  const reverse = new Map<string, Set<string>>();
  const visited = new Set(input.stashed);
  const declined = new Set(input.externals);
  for (const source of visited) {
    const deps = await input.getLinked(source);
    for (const id of deps) {
      if (declined.has(id) || id.startsWith('node:') || id.includes('/node_modules/')) continue;
      visited.add(id);
      const uses = reverse.get(id) ?? new Set();
      uses.add(source);
      reverse.set(id, uses);
    }
  }
  const accepted = new Set(input.stashed);
  for (const id of accepted) for (const source of reverse.get(id) ?? []) accepted.add(source);
  for (const id of visited) if (!accepted.has(id)) declined.add(id);
  return { accepted, declined };
}

type Running = [id: string, module: string, parent?: string];
export type Environment = {
  stale: string[];
  graph: Array<[string, string[]]>;
  running: Running[];
  managed: string[];
  host: string[];
  roots: string[];
};
export function planReplacement({ stale, graph, running, managed, host, roots }: Environment) {
  const importers = new Map(graph),
    isHost = new Set(host),
    owns = new Set(managed);
  const grouped = new Map<string, Running[]>(),
    parents = new Map<string, string | undefined>();
  for (const r of running) {
    const rows = grouped.get(r[1]) ?? [];
    rows.push(r);
    grouped.set(r[1], rows);
    parents.set(r[0], r[2]);
  }
  const evicted = new Set<string>(),
    plugins = new Set<string>(),
    fibers = new Set<string>(),
    manifests = new Set<string>();
  const pending: Array<{ url: string; reason: string }> = [];
  for (const url of stale) {
    const affected = new Set([url]);
    for (const path of affected) for (const consumer of importers.get(path) ?? []) affected.add(consumer);
    const rows = [...affected].flatMap((name) => grouped.get(name) ?? []);
    const changed = new Set(rows.map((r) => r[0]));
    function owned(id: string) {
      const seen = new Set<string>();
      for (let item: string | undefined = id; item && !seen.has(item); item = parents.get(item)) {
        if (owns.has(item) && changed.has(item)) return true;
        seen.add(item);
      }
      return false;
    }
    if ([...affected].some((k) => isHost.has(k))) {
      pending.push({ url, reason: 'host-module' });
      continue;
    }
    if (rows.some(([id]) => !owned(id))) {
      pending.push({ url, reason: 'unmanaged-plugin' });
      continue;
    }
    for (const name of packageManifests(url, roots)) manifests.add(name);
    for (const path of affected) evicted.add(path);
    for (const [id, module] of rows) {
      plugins.add(module);
      fibers.add(id);
    }
  }
  return { pending, evicted: [...evicted], manifests: [...manifests], plugins: [...plugins], fibers: [...fibers] };
}

export default class Hmr {
  private active = new AsyncLocalStorage<boolean>();
  private tail: Promise<unknown> = Promise.resolve();
  closing = false;
  runExclusive<T>(operate: () => Promise<T>): Promise<T> {
    if (this.active.getStore()) return Promise.reject(new Error('HMR transactions cannot be nested'));
    const turn = this.tail.then(() => {
      if (this.closing) throw new Error('HMR is disposed');
      return this.active.run(true, operate);
    });
    this.tail = turn.catch(() => {});
    return turn;
  }
  inside() {
    return !!this.active.getStore();
  }
  async close() {
    this.closing = true;
    if (!this.inside()) await this.tail;
  }
}

type Stop = () => Promise<void>;
type WatchContext = { logger: { warn: (value: string) => void }; effect: (create: () => Stop) => Stop };
const subscriptions = new WeakMap<WatchContext, Set<string>>();
export function canonicalConfig(name: string) {
  const file = resolve(name);
  for (let root = dirname(file); ; root = dirname(root)) {
    const entry = statSync(root, { throwIfNoEntry: false });
    if (!entry) {
      if (root === dirname(root)) throw new Error('config root is missing');
      continue;
    }
    if (!entry.isDirectory()) throw new Error('config parent is not a directory');
    return resolve(realpathSync(root), relative(root, file));
  }
}
export async function watchConfig(
  ctx: WatchContext,
  name: string,
  options: { interval?: number },
  refresh: () => void | Promise<void>,
  inside = () => false
) {
  const file = canonicalConfig(name);
  const seen = subscriptions.get(ctx) ?? new Set<string>();
  if (seen.has(file)) throw new Error('config path already registered');
  seen.add(file);
  subscriptions.set(ctx, seen);
  let dirty = false,
    closed = false,
    active: Promise<void> | undefined;
  const signal = () => {
    dirty = true;
    if (active) return;
    active = Promise.resolve()
      .then(async () => {
        while (dirty && !closed) {
          dirty = false;
          try {
            await refresh();
          } catch {
            ctx.logger.warn('config refresh failed');
          }
        }
      })
      .finally(() => {
        active = undefined;
        if (!closed && dirty) signal();
      });
  };
  let last = identity(file)?.key;
  if (last !== undefined) signal();
  const timer = setInterval(
    () => {
      const next = identity(file)?.key;
      if (next !== last) {
        last = next;
        signal();
      }
    },
    Math.max(1, options.interval ?? 100)
  );
  const stop = async () => {
    if (!closed) {
      closed = true;
      clearInterval(timer);
      seen.delete(file);
    }
    if (!inside()) await active;
  };
  try {
    return ctx.effect(() => stop);
  } catch (e) {
    await stop();
    throw e;
  }
}
