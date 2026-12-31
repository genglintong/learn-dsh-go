import { Failure } from './errors.js';
import { fields, type Fields } from './profile-document.js';

export type Schema = {
  type: string;
  meta?: Fields;
  dict?: Record<string, Schema>;
  inner?: Schema;
  sKey?: Schema;
  list?: Schema[];
};
export type Secret = { path: string[]; set: boolean };
export const reject = () => new Failure('settings/rejected');
export const own = <T>(obj: Record<string, T> | undefined, k: string): T | undefined =>
  obj && Object.hasOwn(obj, k) ? obj[k] : undefined;
export const entries = (obj?: Fields) => Object.entries(obj ?? {});
const isPlain = (x: unknown): x is Fields =>
  fields(x) && (Object.getPrototypeOf(x) === Object.prototype || Object.getPrototypeOf(x) === null);
const expr = (x: Fields) => Object.keys(x).length === 1 && typeof x.__jsExpr === 'string';

// Reject values that JSON would silently coerce, drop or execute.
export function cloneData(value: unknown, stack = new WeakSet<object>()): unknown {
  if (
    value === null ||
    typeof value === 'string' ||
    typeof value === 'boolean' ||
    (typeof value === 'number' && Number.isFinite(value))
  )
    return value;
  if ((!isPlain(value) && !Array.isArray(value)) || stack.has(value)) throw reject();
  stack.add(value);
  const result: unknown = Array.isArray(value)
    ? Array.from(value, (item) => cloneData(item, stack))
    : Object.fromEntries(
        entries(value)
          .filter(([, v]) => v !== undefined)
          .map(([k, v]) => [k, cloneData(v, stack)])
      );
  stack.delete(value);
  return result;
}
export function plain(value: unknown): Fields {
  const out = cloneData(value);
  if (!fields(out)) throw reject();
  return out;
}

export function redactSecrets(schema: Schema, input: unknown) {
  const slots = new Map<string, Secret>();
  const walk = (n: Schema | undefined, v: unknown, path: string[]): unknown => {
    if (!n) return v;
    if (n.meta?.role === 'secret') {
      const key = JSON.stringify(path);
      slots.set(key, { path, set: v !== undefined || slots.get(key)?.set === true });
      return undefined;
    }
    switch (n.type) {
      case 'object': {
        const src = fields(v) ? v : undefined;
        const out = { ...src };
        for (const [k, child] of Object.entries(n.dict ?? {})) {
          const x = walk(child, own(src, k), [...path, k]);
          if (x === undefined) delete out[k];
          else Object.defineProperty(out, k, { value: x, enumerable: true, writable: true, configurable: true });
        }
        return src || Object.keys(out).length ? out : v;
      }
      case 'dict':
        if (fields(v))
          return Object.fromEntries(
            entries(v)
              .map(([k, x]) => [k, walk(n.inner, x, [...path, k])])
              .filter(([, x]) => x !== undefined)
          );
        break;
      case 'array':
        if (Array.isArray(v)) return v.map((x, i) => walk(n.inner, x, [...path, String(i)]));
        break;
      case 'transform':
        return walk(n.inner, v, path);
      case 'union':
      case 'intersect':
        for (const child of n.list ?? []) v = walk(child, v, path);
    }
    return v;
  };
  return { value: walk(schema, structuredClone(input), []), secrets: [...slots.values()] };
}
function scrub(n: Schema) {
  const meta = (n.meta ??= {});
  delete meta.volatile;
  if (meta.role === 'secret') {
    delete meta.default;
    delete meta.required;
  } else if (meta.default !== undefined) meta.default = redactSecrets(n, meta.default).value;
  for (const child of Object.values(n.dict ?? {})) scrub(child);
  if (n.inner) scrub(n.inner);
  if (n.sKey) scrub(n.sKey);
  for (const child of n.list ?? []) scrub(child);
}
export function form(n: Schema): Schema | undefined {
  if (n.meta?.volatile) {
    const out = structuredClone(n);
    scrub(out);
    return out;
  }
  if (n.type !== 'object') return;
  const dict = Object.fromEntries(
    Object.entries(n.dict ?? {}).flatMap(([k, child]) => {
      const field = form(child);
      return field ? [[k, field]] : [];
    })
  );
  if (Object.keys(dict).length) return { type: 'object', meta: { default: {} }, dict };
}
export function wire(n: Schema) {
  let uid = 0;
  const refs: Record<number, Fields> = {};
  const add = (node: Schema): number => {
    const row: Fields = { type: node.type, meta: node.meta ?? {} };
    if (node.dict) row.dict = Object.fromEntries(Object.entries(node.dict).map(([k, x]) => [k, add(x)]));
    if (node.inner) row.inner = add(node.inner);
    if (node.sKey) row.sKey = add(node.sKey);
    if (node.list) row.list = node.list.map(add);
    refs[++uid] = row;
    return uid;
  };
  return { uid: add(n), refs };
}
export function livePath(n: Schema, path: string[]): boolean {
  let current: Schema | undefined = n;
  for (const k of path) {
    if (current?.meta?.volatile) return true;
    current = own(current?.dict, k);
  }
  return current?.meta?.volatile === true;
}
export function project(n: Schema, v: unknown): unknown {
  if (n.type !== 'object' || !fields(v) || expr(v)) return v;
  return Object.fromEntries(
    Object.entries(n.dict ?? {}).flatMap(([k, child]) => (Object.hasOwn(v, k) ? [[k, project(child, v[k])]] : []))
  );
}
export function resolve(n: Schema | undefined, v: unknown): unknown {
  if (!n) return v;
  if (v === undefined) {
    if (n.meta?.required) throw reject();
    v = n.meta?.default;
    if (v === undefined) return;
  }
  if (fields(v) && expr(v)) return v;
  switch (n.type) {
    case 'object': {
      if (!fields(v)) throw reject();
      const src = v;
      const parts = Object.entries(n.dict ?? {})
        .map(([k, child]) => [k, resolve(child, own(src, k))])
        .filter(([, x]) => x !== undefined);
      return { ...src, ...Object.fromEntries(parts) };
    }
    case 'dict':
      if (!fields(v)) throw reject();
      return Object.fromEntries(entries(v).map(([k, x]) => [resolve(n.sKey, k), resolve(n.inner, x)]));
    case 'array':
      if (!Array.isArray(v)) throw reject();
      return v.map((x) => resolve(n.inner, x));
    case 'union':
      for (const child of n.list ?? []) {
        try {
          return resolve(child, v);
        } catch {
          continue;
        }
      }
      throw reject();
    case 'intersect':
      for (const child of n.list ?? []) v = resolve(child, v);
      break;
    case 'transform':
      return resolve(n.inner, v);
    case 'number':
      if (
        typeof v !== 'number' ||
        (typeof n.meta?.min === 'number' && v < n.meta.min) ||
        (typeof n.meta?.max === 'number' && v > n.meta.max)
      )
        throw reject();
      break;
    case 'string':
    case 'boolean':
      if (typeof v !== n.type) throw reject();
      break;
    case 'any':
      break;
    default:
      throw reject();
  }
  return v;
}
