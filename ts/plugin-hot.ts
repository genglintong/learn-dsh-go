import { createHash } from 'node:crypto';
import { isDeepStrictEqual } from 'node:util';
import { pathToFileURL } from 'node:url';
import Hmr, { ModuleFiles, watchConfig, planReplacement, type Environment } from './hmr.js';
import { invalid, patchFile, projectEntries, type Inventory, type LiveEntry } from './plugin-inventory.js';
import type { Row } from './profile-document.js';

type Stop = () => void | Promise<void>;
type Start = (row: Row) => Promise<Stop | void>;
type Instance = { row: Row; stop?: Stop; start: Start };
type Candidate = { id: string; old: Instance; start: Start };
function sourcePath(file: string | undefined): file is string {
  return !!file && !file.startsWith('node:') && !pathToFileURL(file).href.includes('/node_modules/');
}
async function load(module: Registered) {
  const start = module.prepare ? await module.prepare() : module.start;
  if (typeof start !== 'function') throw invalid();
  return start;
}
type Registered = {
  file?: string;
  dependencies?: string[];
  host?: boolean;
  unmanaged?: boolean;
  start?: Start;
  prepare?: () => Promise<Start>;
};
export type HotOptions = {
  watch?: boolean;
  watchSources?: boolean;
  interval?: number;
  modules?: Record<string, Registered>;
  onError?: () => void;
};
export type Generation = {
  live?: LiveEntry[];
  warnings: string[];
  pending: { url: string; reason: string }[];
  restartReason?: string;
};

export class LiveProfile {
  readonly queue = new Hmr();
  private files = new ModuleFiles();
  private stops: Stop[] = [];
  private active = new Map<string, Instance>();
  private order: string[] = [];
  private failed = new Map<string, Row>();
  private paths = new Map<string, string>();
  private last?: string;
  private modules = new Map<string, Registered>();
  constructor(
    private host: Inventory,
    private options: HotOptions,
    private publish: (live: LiveEntry[]) => void,
    private markFailed: (id: string) => void
  ) {
    for (const [name, definition] of Object.entries(options.modules ?? {})) {
      if (typeof definition.start !== 'function' && typeof definition.prepare !== 'function') throw invalid();
      this.modules.set(name, { ...definition, dependencies: definition.dependencies?.slice() });
    }
  }
  async start() {
    await this.refresh();
    if (!this.options.watch && !this.options.watchSources) return;
    const context = {
      logger: { warn: () => this.options.onError?.() },
      effect: (fn: () => () => Promise<void>) => fn(),
    };
    for (const name of this.options.watch ? [patchFile, 'package.json'] : []) {
      this.stops.push(
        await watchConfig(
          context,
          this.host.file(name),
          { interval: this.options.interval },
          async () => {
            await this.refresh([], true);
          },
          () => this.queue.inside()
        )
      );
    }
    if (this.options.watchSources) {
      const paths = new Set<string>();
      for (const module of this.modules.values()) {
        if (!module.prepare) continue;
        for (const path of [module.file, ...(module.dependencies ?? [])]) if (sourcePath(path)) paths.add(path);
      }
      for (const path of paths)
        this.stops.push(
          await watchConfig(
            context,
            path,
            { interval: this.options.interval },
            () => this.replaceSources([path], true),
            () => this.queue.inside()
          )
        );
    }
  }
  async close() {
    await this.queue.close();
    await Promise.allSettled(this.stops.splice(0).map((fn) => fn()));
    for (const id of this.order.reverse()) {
      try {
        await this.active.get(id)?.stop?.();
      } catch {
        this.options.onError?.();
      }
    }
    this.order = [];
    this.active.clear();
  }
  refresh(required: string[] = [], automatic = false) {
    return this.queue.runExclusive(async () => {
      const snapshot = this.host.snapshot();
      const tag = createHash('sha256').update(JSON.stringify(snapshot.selected)).update(snapshot.raw).digest('hex');
      if (automatic && tag === this.last) return { warnings: [], pending: [] } as Generation;
      const result = await this.apply(snapshot.rows, required);
      this.last = tag;
      return result;
    });
  }
  // Only the host can register a loader. A changed path selects existing
  // instances, never a program supplied by the editing client.
  replaceSources(files: string[], automatic = false) {
    return this.queue.runExclusive(async () => {
      const { paths, env } = this.graph();
      let stale = [
        ...new Set(
          files
            .filter(sourcePath)
            .map((f) => pathToFileURL(f).href)
            .filter((u) => paths.has(u))
        ),
      ];
      if (automatic) stale = [...this.files.compare(stale).stale];
      const plan = planReplacement({ ...env, stale });
      if (plan.pending.length) throw invalid();
      const prepared = new Map<string, Start>(),
        batch: Candidate[] = [];
      for (const id of this.order) {
        if (!plan.fibers.includes(id)) continue;
        const old = this.active.get(id)!;
        const key = old.row.name!;
        const factory = this.modules.get(key)!;
        if (!sourcePath(factory.file)) continue;
        if (!factory.prepare) throw invalid();
        const start = prepared.get(key) ?? (await load(factory));
        prepared.set(key, start);
        batch.push({ id, old, start });
      }
      const removed: Candidate[] = [];
      for (const next of batch) {
        const { id, old, start } = next;
        await this.stopCurrent(id);
        removed.push(next);
        try {
          await this.activate(id, old.row, start);
        } catch {
          for (const { id, old } of removed) {
            await this.stopCurrent(id);
            try {
              await this.activate(id, old.row, old.start);
            } catch {
              this.markFailed(id);
              this.options.onError?.();
            }
          }
          this.order = this.order.filter((id) => this.active.has(id));
          throw invalid();
        }
      }
      if (batch.length) this.files.refresh(stale);
    });
  }
  private async activate(id: string, row: Row, start: Start) {
    const stop = await start(structuredClone(row));
    this.active.set(id, { row, start, ...(stop ? { stop } : {}) });
  }
  private async stopCurrent(id: string) {
    try {
      await this.active.get(id)?.stop?.();
    } catch {
      this.options.onError?.();
    }
    this.active.delete(id);
  }
  private resolution() {
    const current = new Map<string, string>();
    for (const name of this.host.profile().selected) {
      let item;
      try {
        item = this.host.resolve(name);
      } catch {
        continue;
      }
      if (this.paths.has(name) && this.paths.get(name) !== item.dir) return;
      current.set(name, item.dir);
    }
    return current;
  }
  private graph() {
    const paths = new Set<string>(),
      graph = new Map<string, string[]>();
    const env: Environment = { stale: [], managed: [], running: [], graph: [], roots: [], host: [] };
    for (const id of this.order) {
      const def = this.modules.get(this.active.get(id)?.row.name ?? '');
      if (!def?.file) continue;
      const key = pathToFileURL(def.file).href;
      paths.add(key);
      if (def.host) env.host.push(key);
      if (!def.unmanaged) env.managed.push(id);
      env.running.push([id, key]);
      for (const path of def.dependencies ?? []) {
        const u = pathToFileURL(path).href;
        paths.add(u);
        graph.set(u, [...(graph.get(u) ?? []), key]);
      }
    }
    env.graph = [...graph];
    return { paths, env };
  }
  async apply(rows: Row[], required: string[]): Promise<Generation> {
    const current = this.resolution();
    if (!current) return { warnings: [], pending: [], restartReason: 'package-moved' };
    const at = this.files.now(),
      { paths, env } = this.graph();
    const { stale, seen } = this.files.compare(paths);
    const plan = planReplacement({ ...env, stale: [...stale] });
    const retained = new Set(plan.pending.map((row) => row.url));
    try {
      const live = projectEntries(rows);
      const selected = new Map<string, Row>();
      for (const row of rows) {
        if (!row.id) continue;
        if (selected.has(row.id)) throw invalid();
        selected.set(row.id, row);
      }
      let problem = false;
      for (const id of [...this.order].reverse()) {
        const previous = this.active.get(id);
        if (!plan.fibers.includes(id) && isDeepStrictEqual(previous?.row, selected.get(id))) continue;
        try {
          await previous?.stop?.();
        } catch {
          problem = true;
        }
        this.active.delete(id);
      }
      this.order = [];
      const failures = new Map<string, Row>(),
        warnings: string[] = [];
      for (const item of live) {
        const id = item.id;
        if (!item.enabled || !id) continue;
        const factory = this.modules.get(item.moduleName);
        if (!factory) continue;
        if (!this.active.has(id)) {
          const row = selected.get(id)!;
          try {
            await this.activate(id, row, await load(factory));
          } catch {
            item.fiberPhase = 'inactive';
            failures.set(id, row);
            if (required.includes(id) || !isDeepStrictEqual(this.failed.get(id), row)) problem = true;
            warnings.push('plugin activation failed');
            continue;
          }
        }
        this.order.push(id);
      }
      this.paths = current;
      this.failed = failures;
      this.publish(live);
      if (problem) throw invalid();
      return { live, warnings, pending: plan.pending };
    } finally {
      this.files.observe(this.graph().paths, { seen, retained, at });
    }
  }
}
