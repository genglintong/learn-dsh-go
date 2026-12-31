import { JsonStorageBackend } from './storage-json.js';
import {
  type Backend,
  type DomainSpec,
  type Unit,
  type Snapshot,
  type Change,
  defineDomain,
  fail,
  StorageError,
  cloneJSON,
  applyChanges,
} from './storage-model.js';
export { defineDomain, StorageError, JsonStorageBackend };
export type { Backend, DomainSpec, Change };

class Registry<T> {
  private readonly slots = new Map<string, { value: T }>();
  constructor(
    private readonly duplicate: string,
    private readonly missing: string
  ) {}
  register(name: string, value: T) {
    if (this.slots.has(name)) fail(this.duplicate);
    const slot = { value };
    this.slots.set(name, slot);
    return () => {
      if (this.slots.get(name) === slot) this.slots.delete(name);
    };
  }
  get(name: string): T {
    const slot = this.slots.get(name);
    if (!slot) fail(this.missing);
    return slot.value;
  }
  names() {
    return [...this.slots.keys()];
  }
}

export class Storage {
  readonly backend = new Registry<Backend>('duplicate-backend', 'backend-not-found');
  private readonly forms = new Registry<unknown>('duplicate-mount', 'form-not-mounted');
  mount(name: string, value: unknown) {
    return this.forms.register(name, value);
  }
  form(name: string) {
    return this.forms.get(name);
  }
  get domain() {
    return this.form('domain') as DomainFacility;
  }
  async close() {
    await this.domain.closeAll();
    await Promise.all(
      [...new Set(this.backend.names().map((name) => this.backend.get(name)))].map((b) => b.close())
    );
  }
}

export function createStorage(root: string, routes: Record<string, string> = {}) {
  const storage = new Storage();
  storage.backend.register('json', new JsonStorageBackend(root));
  storage.mount('domain', new DomainFacility(storage, 'json', { ...routes }));
  return storage;
}

export class DomainFacility {
  private readonly domains = new Map<string, Domain>();
  private readonly opening = new Map<string, Promise<Domain>>();
  private readonly listeners = new Set<(e: Change) => void>();
  private closed = false;
  constructor(
    private readonly storage: Storage,
    private readonly backend: string,
    private readonly routes: Record<string, string> = {}
  ) {}
  subscribe(fn: (e: Change) => void) {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }
  private notify = (e: Change) => {
    for (const fn of [...this.listeners]) {
      try {
        fn(structuredClone(e));
      } catch {
        /* Observers cannot undo a committed write. */
      }
    }
  };
  get(name: string) {
    return this.domains.get(name);
  }
  async open(raw: DomainSpec) {
    if (this.closed) fail('closed');
    const spec = defineDomain(raw);
    const name = spec.name;
    if (this.domains.has(name) || this.opening.has(name)) fail('already-open');
    const pending = Promise.resolve().then(() => this.openUnit(spec));
    this.opening.set(name, pending);
    try {
      return await pending;
    } finally {
      this.opening.delete(name);
    }
  }
  private async openUnit(spec: DomainSpec) {
    const name = spec.name;
    const backend = this.storage.backend.get(Object.hasOwn(this.routes, name) ? this.routes[name] : this.backend);
    if (!backend.kv) fail('facet-unsupported');
    const unit = await backend.kv.open(spec);
    try {
      const state = await unit.load();
      for (const [table, records] of state.tables) {
        for (const [key, raw] of records) {
          try {
            records.set(key, spec.tables[table].valueSchema.parse(raw));
          } catch {
            if (spec.invalidRecords !== 'backup-and-skip' || spec.layout !== 'per-record') fail('invalid-record');
            await unit.backup(table, key);
            records.delete(key);
          }
        }
      }
      if (spec.global && state.global !== null) {
        try {
          state.global = spec.global.schema.parse(state.global);
        } catch {
          fail('invalid-record');
        }
      }
      const domain = new Domain(spec, unit, state, this.notify, () => this.domains.delete(name));
      this.domains.set(name, domain);
      return domain;
    } catch (error) {
      await unit.close();
      throw error;
    }
  }
  async closeAll() {
    this.closed = true;
    await Promise.allSettled(this.opening.values());
    await Promise.all([...this.domains.values()].map((d) => d.close()));
  }
}

function detached(value: unknown) {
  return value === undefined ? undefined : structuredClone(value);
}
export class Domain {
  private tail: Promise<void> = Promise.resolve();
  private closing?: Promise<void>;
  private closed = false;
  private failure?: StorageError;
  constructor(
    private readonly spec: DomainSpec,
    private readonly unit: Unit,
    private readonly state: Snapshot,
    private readonly notify: (e: Change) => void,
    private readonly done: () => void
  ) {}
  get name() {
    return this.spec.name;
  }
  private assertOpen() {
    if (this.closed) fail('closed');
    if (this.failure) throw this.failure;
  }
  private enqueue<T>(job: () => Promise<T>) {
    if (this.closing) return Promise.reject(new StorageError('closed'));
    const run = this.tail.then(async () => {
      this.assertOpen();
      try {
        return await job();
      } catch (e) {
        if (e instanceof StorageError && e.code === 'unknown-state') this.failure = e;
        throw e;
      }
    });
    this.tail = run.then(
      () => {},
      () => {}
    );
    return run;
  }
  private async commit(batch: Change[]) {
    if (!batch.length) return;
    await this.unit.apply(this.state, batch);
    applyChanges(this.state, batch);
    for (const change of batch) this.notify(change);
  }
  private put(table: string, key: string, value: unknown) {
    return this.commit([{ domain: this.name, table, key, operation: 'put', value: cloneJSON(value) }]);
  }
  get global() {
    const global = this.spec.global;
    if (!global) fail('missing-global');
    return {
      get: () => {
        this.assertOpen();
        return detached(this.state.global ?? global.initial);
      },
      set: (v: unknown) =>
        this.enqueue(async () => {
          if (v === null) fail('invalid-record');
          await this.put('', '', v);
        }),
    };
  }
  table(table: string) {
    const data = this.state.tables.get(table);
    if (!data) fail('unknown-table');
    const current = () => {
      this.assertOpen();
      return data;
    };
    const remove = (keys: readonly string[]) =>
      this.enqueue(async () => {
        const present = [...new Set(keys)].filter((k) => data.has(k));
        await this.commit(present.map((key) => ({ domain: this.name, table, key, operation: 'deleted' })));
        return present.length;
      });
    return {
      get: (key: string) => detached(current().get(key)),
      get size() {
        return current().size;
      },
      entries: () => structuredClone(current()).entries(),
      keys: () => [...current().keys()][Symbol.iterator](),
      put: (key: string, value: unknown) => this.enqueue(() => this.put(table, key, value)),
      update: (key: string, fn: (v: unknown) => unknown) =>
        this.enqueue(async () => {
          if (!data.has(key)) fail('missing-key');
          const value = fn(detached(data.get(key)));
          await this.put(table, key, value);
          return value;
        }),
      delete: async (key: string) => (await remove([key])) === 1,
      deleteMany: remove,
    };
  }
  close() {
    this.closing ??= this.tail.then(async () => {
      try {
        await this.unit.close();
      } finally {
        this.closed = true;
        this.done();
      }
    });
    return this.closing;
  }
}
