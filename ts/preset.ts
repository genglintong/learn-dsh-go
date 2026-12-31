import { stringify } from 'yaml';
import { Failure } from './errors.js';
import { fields, config, type Fields } from './profile-document.js';

export type Definition = { id: string; name?: string; description?: string; order?: number; plugins: unknown[] };
export type Defaults = { default?: string; selectedDefault?: string };
export type Contribution = { tools?: string[]; sections?: string[]; services?: Fields; close?: () => void };
export type Module = { requires?: string[]; start?: (config: Fields, services: Fields) => Contribution };
type Enabled = boolean | 'conditional';
type View = {
  entryId: string | null;
  moduleName: string;
  enabled: Enabled;
  condition?: string;
  fiberState?: number;
};
type Entry = { view: View; settings: Fields; isolated: Fields };
type RecordItem = { def: Definition; broken?: string; live?: Generation };
type Metadata = Omit<Definition, 'plugins'>;
const error = (kind: string) =>
  Object.assign(new Failure('agent-preset/' + kind), { code: 'agent-preset/' + kind });
export const projection = {
  key: 'agentPreset',
  stateVersion: 1,
  init: (header: { agentPreset?: string }) => header.agentPreset ?? null,
  apply: (state: string | null, event: { type: string; data: unknown }) => {
    const id = config(event.data).agentPreset;
    return event.type === 'agent-preset/selected' && typeof id === 'string' ? id : state;
  },
  wire: { view: (state: string | null) => state },
};
export function entryListProblem(rows: unknown, at = ''): string | undefined {
  if (!Array.isArray(rows))
    return at
      ? 'group ' + at + ' must hold a list of plugin rows'
      : 'the composition must be a top-level list of plugin rows';
  for (const [i, row] of rows.entries()) {
    const label = (at ? at + ' ' : '') + 'row ' + (i + 1);
    if (!fields(row)) return label + ' is not a plugin row (expected a map with a "name")';
    if (typeof row.name !== 'string' || !row.name) return label + ' names no plugin (a "name" string is required)';
    if (row.group === true) {
      const nested = entryListProblem(row.config, label);
      if (nested) return nested;
    }
  }
}
function filteredRows(rows: unknown[]): Fields[] {
  return rows.map((value) => {
    const row = config(value);
    const view: Fields = {};
    for (const key of ['name', 'id']) if (typeof row[key] === 'string') view[key] = row[key];
    if (typeof row.disabled === 'boolean') view.disabled = row.disabled;
    else if (row.disabled != null) view.disabled = 'conditional';
    if (row.group === true) {
      view.group = true;
      view.config = filteredRows(Array.isArray(row.config) ? row.config : []);
    }
    return view;
  });
}

export function displayText(row: Metadata, translate: (key: string) => string) {
  const name = new Map([
    ['minimal', 'Minimal'],
    ['standard', 'Standard'],
    ['ptc', 'Ptc'],
    ['cordis', 'Cordis'],
  ]).get(row.id);
  if (row.name === undefined && name)
    return { name: translate('preset' + name + 'Name'), description: translate('preset' + name + 'Description') };
  return { name: row.name ?? row.id, ...(row.description === undefined ? {} : { description: row.description }) };
}
function plan(rows: unknown[], parent: Enabled = true, scope: Fields = {}): Entry[] {
  const entries: Entry[] = [];
  for (const row of rows) {
    if (!fields(row)) throw error('invalid');
    const condition = config(row.disabled).__jsExpr;
    const enabled =
      parent === false || row.disabled === true
        ? false
        : parent === 'conditional' || fields(row.disabled)
          ? 'conditional'
          : true;
    const isolated = { ...scope, ...config(row.isolate) };
    if (row.group === true) {
      entries.push(...plan(row.config as unknown[], enabled, isolated));
      continue;
    }
    entries.push({
      view: {
        entryId: typeof row.id === 'string' && row.id ? row.id : null,
        moduleName: String(row.name),
        enabled,
        ...(typeof condition === 'string' ? { condition } : {}),
      },
      settings: config(row.config),
      isolated,
    });
  }
  return entries;
}
export const flatten = (rows: unknown[]) => (entryListProblem(rows) ? [] : plan(rows).map((row) => row.view));

class Generation {
  readonly services: Fields = Object.create(null);
  readonly tools: string[] = [];
  readonly sections: string[] = [];
  readonly rows: View[] = [];
  private readonly cleanups: Array<() => void> = [];
  users = 0;
  retired = false;
  constructor(readonly id: string) {}
  activate(def: Definition, modules: Map<string, Module>) {
    const rows = plan(structuredClone(def.plugins));
    this.rows.push(...rows.map((row) => row.view));
    if (rows.some((row) => row.view.enabled === 'conditional')) return 'condition requires a host decision';
    let pending = rows.filter((row) => row.view.enabled);
    while (pending.length) {
      const wait: Entry[] = [];
      for (const row of pending) {
        const mod = modules.get(row.view.moduleName);
        if (!mod) return 'plugin is unavailable';
        if (mod.requires?.some((name) => !Object.hasOwn(this.services, name))) {
          wait.push(row);
          continue;
        }
        const item = mod.start?.(row.settings, { ...this.services }) ?? {};
        if (item.close) this.cleanups.push(item.close);
        for (const [k, value] of Object.entries(item.services ?? {})) {
          if (!Object.hasOwn(row.isolated, k) || row.isolated[k] !== true)
            return 'preset services require isolation';
          if (Object.hasOwn(this.services, k)) return 'duplicate service';
          this.services[k] = value;
        }
        for (const tool of item.tools ?? []) {
          if (!tool || this.tools.includes(tool)) return 'invalid or duplicate tool';
          this.tools.push(tool);
        }
        this.sections.push(...(item.sections ?? []));
        row.view.fiberState = 2;
      }
      if (wait.length === pending.length) return 'waiting for a required service';
      pending = wait;
    }
  }
  dispose() {
    for (const cleanup of this.cleanups.splice(0).reverse()) cleanup();
  }
}

export class Registry {
  private modules: Map<string, Module>;
  private records = new Map<string, RecordItem>();
  private live = new Set<Generation>();
  private closed = false;
  constructor(
    private defaults: Defaults,
    modules: Record<string, Module>
  ) {
    this.modules = new Map(Object.entries(modules));
  }
  get defaultId() {
    return this.defaults.selectedDefault ?? this.defaults.default;
  }
  setDefault(value?: string) {
    this.defaults.selectedDefault = value;
  }
  async register(def: Definition) {
    if (this.closed || !def.id?.trim()) throw error('invalid');
    if (this.records.has(def.id)) throw error('conflict');
    const record: RecordItem = { def: structuredClone(def) };
    this.records.set(def.id, record);
    record.broken = entryListProblem(def.plugins);
    if (!record.broken) {
      const group = new Generation(def.id);
      try {
        record.broken = group.activate(record.def, this.modules);
      } catch {
        record.broken = 'plugin activation failed';
      }
      if (record.broken) group.dispose();
      else {
        record.live = group;
        this.live.add(group);
      }
    }
    return () => this.unregister(record);
  }
  private unregister(record: RecordItem) {
    if (this.records.get(record.def.id) !== record) return;
    this.records.delete(record.def.id);
    if (record.live) {
      record.live.retired = true;
      this.collect(record.live);
    }
  }
  private collect(group: Generation) {
    if (group.retired && !group.users && this.live.delete(group)) group.dispose();
  }
  close() {
    this.closed = true;
    for (const record of [...this.records.values()]) this.unregister(record);
  }
  private requested(id?: string) {
    const key = id ?? this.defaultId;
    if (key === undefined) throw error('no-default');
    const record = this.records.get(key);
    if (!record) throw error('not-found');
    return record;
  }
  async resolve(id?: string) {
    const { def, broken } = this.requested(id);
    return { id: def.id, ...(broken ? { broken } : {}) };
  }
  remoteExportList() {
    const presets = [...this.records.values()].map(({ def: { plugins, ...metadata }, broken }) => ({
      ...metadata,
      isDefault: metadata.id === this.defaultId,
      ...(broken ? { broken } : {}),
    }));
    return {
      presets: presets.sort((a, b) => (a.order ?? Infinity) - (b.order ?? Infinity) || a.id.localeCompare(b.id)),
    };
  }
  async readDocument(id: string, publicView = false) {
    const { def } = this.requested(id);
    return {
      agentPreset: id,
      ...(def.name === undefined ? {} : { name: def.name }),
      ...(def.description === undefined ? {} : { description: def.description }),
      content: stringify(publicView ? filteredRows(def.plugins) : def.plugins, { lineWidth: -1 }),
    };
  }
  publicInventory() {
    return this.compositionInventory().map(({ rows, ...view }) => ({
      ...view,
      rows: rows.map(({ condition, ...row }) => row),
    }));
  }
  compositionInventory() {
    return [...this.records.values()].map(({ def: { plugins, order, ...meta }, live, broken }) => ({
      ...meta,
      isDefault: meta.id === this.defaultId,
      ...(broken ? { broken } : {}),
      rows: live ? structuredClone(live.rows) : flatten(plugins),
    }));
  }
  inspectCompositions() {
    return [...this.live].map((g) => ({
      id: g.id,
      modules: g.rows
        .filter((v) => v.enabled === true)
        .map((v) => ({ moduleName: v.moduleName, useHostBase: true })),
      leakedServices: [],
    }));
  }
  retain(group: Generation) {
    if (this.closed || !this.live.has(group)) throw error('not-found');
    group.users++;
    let done = false;
    const close = () => {
      if (done) return;
      done = true;
      group.users--;
      this.collect(group);
    };
    return { key: group, close, [Symbol.asyncDispose]: async () => close() };
  }
  async acquireScope(id?: string) {
    return this.lease(id);
  }
  lease(id?: string) {
    const { live, broken } = this.requested(id);
    if (!live || broken) throw error('invalid');
    return this.retain(live);
  }
  mount(id?: string, recorded: string | null = null) {
    return new Binding(this, this.lease(id), recorded);
  }
}
type Lease = ReturnType<Registry['lease']>;
export class Binding {
  private tail: Promise<unknown> = Promise.resolve();
  constructor(
    private registry: Registry,
    private lease: Lease | undefined,
    private recorded: string | null
  ) {}
  get id() {
    return this.lease?.key.id;
  }
  tools() {
    return [...(this.lease?.key.tools ?? [])];
  }
  sections() {
    return [...(this.lease?.key.sections ?? [])];
  }
  service(name: string) {
    return this.lease?.key.services[name];
  }
  selected() {
    return this.recorded;
  }
  composeFrom() {
    if (!this.lease) throw error('not-found');
    return new Binding(this.registry, this.registry.retain(this.lease.key), this.lease.key.id);
  }
  async close() {
    await this.tail;
    this.lease?.close();
    this.lease = undefined;
  }
  select(id: string, started: () => boolean, append: (name: string) => unknown) {
    const write = this.tail.then(async () => {
      if (started()) throw error('locked');
      if (!this.lease || !id) throw error('not-found');
      const next = this.registry.lease(id);
      if (this.lease.key === next.key && this.recorded === id) {
        next.close();
        return id;
      }
      try {
        await append(id);
      } catch (e) {
        next.close();
        throw e;
      }
      const old = this.lease;
      this.lease = next;
      this.recorded = id;
      old.close();
      return id;
    });
    this.tail = write.catch(() => {});
    return write;
  }
}
