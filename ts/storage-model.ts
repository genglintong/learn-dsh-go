export type Shape = { parse(value: unknown): unknown; safeParse?(value: unknown): { success: boolean } };
export type DomainSpec = {
  name: string;
  version: number;
  compatibleVersions?: readonly number[];
  layout?: 'single' | 'per-record';
  invalidRecords?: 'backup-and-skip';
  global?: { schema: Shape; initial: unknown };
  tables: Record<string, { valueSchema: Shape }>;
};
export type Snapshot = { global: unknown; tables: Map<string, Map<string, unknown>> };
export type Change = { domain: string; table: string; key: string; operation: 'put' | 'deleted'; value?: unknown };
export interface Unit {
  load(): Promise<Snapshot>;
  apply(state: Snapshot, batch: readonly Change[]): Promise<void>;
  backup(table: string, key: string): Promise<void>;
  close(): Promise<void>;
}
export interface Backend {
  kv?: { open(spec: DomainSpec): Promise<Unit> };
  close(): Promise<void>;
}
export class StorageError extends Error {
  constructor(readonly code: string) {
    super(code);
  }
}
export function fail(code: string): never {
  throw new StorageError(code);
}
export function cloneJSON(value: unknown): unknown {
  try {
    return JSON.parse(
      JSON.stringify(value, (_, v) => {
        if (
          v === undefined ||
          typeof v === 'function' ||
          typeof v === 'symbol' ||
          (typeof v === 'number' && !Number.isFinite(v))
        )
          fail('invalid-record');
        return v;
      })
    );
  } catch {
    fail('invalid-record');
  }
}
export function defineDomain(spec: DomainSpec): DomainSpec {
  const valid = (s: string) => /^[a-z][a-z0-9_]*$/.test(s);
  const n = spec.version;
  if (
    !valid(spec.name) ||
    !Number.isInteger(n) ||
    n < 0 ||
    spec.compatibleVersions?.some((v) => !Number.isInteger(v) || v < 0 || v >= n) ||
    (spec.layout !== undefined && !['single', 'per-record'].includes(spec.layout)) ||
    (spec.invalidRecords !== undefined && spec.invalidRecords !== 'backup-and-skip') ||
    !Object.keys(spec.tables).every(valid)
  )
    fail('invalid-descriptor');
  if (spec.global) {
    let acceptsNull = true;
    try {
      spec.global.schema.parse(null);
    } catch {
      acceptsNull = false;
    }
    if (acceptsNull) fail('invalid-descriptor');
    spec.global.schema.parse(spec.global.initial);
  }
  return {
    ...spec,
    tables: { ...spec.tables },
    compatibleVersions: spec.compatibleVersions?.slice(),
    global: spec.global ? { ...spec.global, initial: cloneJSON(spec.global.initial) } : undefined,
  };
}
export function applyChanges(state: Snapshot, batch: readonly Change[]) {
  for (const c of batch) {
    if (!c.table) state.global = c.value;
    else if (c.operation === 'deleted') state.tables.get(c.table)!.delete(c.key);
    else state.tables.get(c.table)!.set(c.key, c.value);
  }
}
