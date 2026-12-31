import { Failure } from './errors.js';
import { isDeepStrictEqual } from 'node:util';
export const defaultReference = 'DEEPSEEK_API_KEY';
const reference = /^[A-Za-z_][A-Za-z0-9_]*$/;
export function isCredentialRefName(value: string) {
  return reference.test(value);
}
export function parseCredentialKey(value: string) {
  if (!/^[a-z][a-z0-9-]*\/[a-z][a-z0-9-]*$/.test(value)) throw new Failure('invalid_config');
  return value;
}
export function modelRefAllowed(ref: string, extra = process.env.DSH_MODEL_KEY_REFS ?? '') {
  return (
    isCredentialRefName(ref) &&
    (ref === defaultReference ||
      /^DSH_MODEL_[A-Za-z0-9_]+_API_KEY$/.test(ref) ||
      extra.split(',').some((x) => x.trim() === ref))
  );
}
export function privateName(name: string, extra = process.env.DSH_MODEL_KEY_REFS ?? '') {
  const upper = name.toUpperCase();
  return (
    upper === defaultReference || upper === 'DSH_ACCOUNT_ACCESS_TOKEN' || upper === 'DSH_LESSON_PROFILE_DIR' || upper === 'DSH_ACCOUNT_BASE_URL' ||
    /^DSH_MODEL_[A-Z0-9_]+_API_KEY$/.test(upper) ||
    extra.split(',').some((x) => x.trim().toUpperCase() === upper)
  );
}

export function normalizeApiKey(raw: string): string | undefined {
  const value = raw.trim();
  return /^[\x21-\x7e]+$/.test(value) ? value : undefined;
}
export function modelAccess(ref = defaultReference) {
  if (!modelRefAllowed(ref)) throw new Failure('invalid_config');
  const raw=process.env[ref];
  if(!raw)return {key:'',failure:'MISSING_CREDENTIAL' as const};
  const key=normalizeApiKey(raw);
  return key ? {key} : {key:'',failure:'INVALID_CREDENTIAL' as const};
}

export function modelKey(ref = defaultReference) {
  if (!modelRefAllowed(ref)) throw new Failure('invalid_config');
  const value = normalizeApiKey(process.env[ref] ?? '');
  if (value === undefined) throw new Failure('invalid_config');
  return value;
}

export type CredentialRecord =
  | { kind: 'grant'; payload: unknown }
  | { kind: 'api-key'; reference?: string; env?: Readonly<Record<string, string>> };
type Changed = (key: string) => unknown;
export type ResolveSource = (name: string) => string | undefined;
export type Resolver = {
  resolve: (name: string) => Promise<{ source: string; value: string } | undefined>;
  describe: (name: string) => Promise<{ configured: boolean; writable: boolean; source?: string }>;
};
function checkedRecord(record: CredentialRecord) {
  if (record.kind === 'grant') {
    const raw = JSON.stringify(record.payload);
    if (raw === undefined || !isDeepStrictEqual(JSON.parse(raw), record.payload))
      throw new Failure('invalid_config');
  } else if (record.kind === 'api-key') {
    if (record.reference !== undefined && !isCredentialRefName(record.reference))
      throw new Failure('invalid_config');
    for (const [name, ref] of Object.entries(record.env ?? {}))
      if (!isCredentialRefName(name) || !isCredentialRefName(ref)) throw new Failure('invalid_config');
  } else throw new Failure('invalid_config');
  return structuredClone(record);
}
// Named values belong to the launch environment. Committed records are
// detached and process-local. A failed mutation leaves the queue usable.
export class EnvironmentCredentials implements Resolver {
  #records = new Map<string, CredentialRecord>();
  #operations = Promise.resolve();
  #closed = false;
  #watchers = new Set<Changed>();
  #lookup: ResolveSource;
  constructor(lookup: ResolveSource = (name) => process.env[name]) {
    this.#lookup = lookup;
  }
  async resolve(ref: string) {
    if (this.#closed || !isCredentialRefName(ref)) return;
    const value = this.#lookup(ref);
    return value ? { value, source: 'env' } : undefined;
  }
  async describe(ref: string) {
    const configured = !!(await this.resolve(ref));
    return { configured, writable: false, ...(configured ? { source: 'env' } : {}) };
  }
  async readRecord(key: string) {
    return structuredClone(this.#records.get(parseCredentialKey(key)));
  }
  async describeRecord(key: string) {
    const current = this.#records.get(parseCredentialKey(key));
    return { configured: !!current, writable: !this.#closed, ...(current ? { kind: current.kind } : {}) };
  }
  async listRecords() {
    return [...this.#records].map(([key, value]) => ({ key, kind: value.kind }));
  }
  subscribe(fn: Changed) {
    this.#watchers.add(fn);
    return () => {
      this.#watchers.delete(fn);
    };
  }
  #publish(key: string) {
    for (const watcher of [...this.#watchers]) {
      try {
        Promise.resolve(watcher(key)).catch(() => {});
      } catch {
        /* listeners are not part of a commit */
      }
    }
  }
  #enqueue<T>(op: () => Promise<T>) {
    const result = this.#operations.then(() => {
      if (this.#closed) throw new Failure('closed');
      return op();
    });
    this.#operations = result.then(
      () => {},
      () => {}
    );
    return result;
  }
  async modifyRecord(
    key: string,
    mutate: (current: CredentialRecord | undefined) => Promise<CredentialRecord | undefined>
  ) {
    parseCredentialKey(key);
    return this.#enqueue(async () => {
      const current = await this.readRecord(key);
      const next = await mutate(current);
      if (next === undefined) return this.readRecord(key);
      const committed = checkedRecord(next);
      this.#records.set(key, committed);
      this.#publish(key);
      return structuredClone(committed);
    });
  }
  async deleteRecord(key: string) {
    parseCredentialKey(key);
    return this.#enqueue(async () => {
      if (this.#records.delete(key)) this.#publish(key);
    });
  }
  async close() {
    this.#closed = true;
    await this.#operations;
    this.#watchers.clear();
    this.#records.clear();
  }
}
