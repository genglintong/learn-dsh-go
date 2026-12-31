import { fields, config, type Fields } from './profile-document.js';
import { livePath, own, form, reject, type Schema } from './settings-schema.js';
export type Op = { op: 'set'; path: string[]; value: unknown } | { op: 'unset'; path: string[] };
export function merge(under: Fields, over: Fields): Fields {
  return {
    ...under,
    ...Object.fromEntries(
      Object.entries(over).map(([k, x]) => {
        const base = own(under, k);
        return [k, fields(base) && fields(x) ? merge(base, x) : x];
      })
    ),
  };
}
function at(node: unknown, path: string[]) {
  for (const k of path) {
    if ((!Array.isArray(node) && !fields(node)) || !Object.hasOwn(node, k)) return undefined;
    node = Reflect.get(node, k);
  }
  return node;
}
export function applyPathOp(schema: Schema, current: Fields, base: Fields, op: Op) {
  if (
    !['set', 'unset'].includes(op.op) ||
    !Array.isArray(op.path) ||
    !op.path.every((k) => typeof k === 'string') ||
    (op.path.length && !livePath(schema, op.path))
  )
    throw reject();
  if (op.op === 'unset' && !Array.isArray(at(current, op.path.slice(0, -1)))) {
    const value = at(base, op.path);
    if (value !== undefined) op = { op: 'set', path: op.path, value };
  }
  const edit = (node: Schema | undefined, input: unknown, offset: number): unknown => {
    if (offset === op.path.length) return op.op === 'set' ? op.value : undefined;
    const key = op.path[offset];
    const v = input === undefined ? node?.meta?.default : input;
    if (Array.isArray(v)) {
      const i = Number(key),
        last = offset + 1 === op.path.length;
      if (!/^(0|[1-9][0-9]*)$/.test(key) || i > v.length || (i === v.length && (!last || op.op !== 'set')))
        throw reject();
      const out = v.slice();
      if (last && op.op === 'unset') out.splice(i, 1);
      else out[i] = edit(node?.inner, v[i], offset + 1);
      return out;
    }
    const out = { ...config(v) };
    const child = edit(own(node?.dict, key) ?? node?.inner, own(out, key), offset + 1);
    if (child === undefined) {
      delete out[key];
      return out;
    }
    return { ...out, [key]: child };
  };
  const next = edit(schema, current, 0);
  if (!fields(next)) throw reject();
  return next;
}
export function permitted(n: Schema, value: Fields): boolean {
  if (n.meta?.volatile) return true;
  return Object.entries(value).every(([k, v]) => {
    const child = own(n.dict, k);
    return !!child && (child.meta?.volatile === true || (fields(v) && !!form(child) && permitted(child, v)));
  });
}
export function strip(n: Schema, raw: Fields): Fields {
  if (n.meta?.volatile) return {};
  return Object.fromEntries(
    Object.entries(raw).flatMap(([k, x]) => {
      const child = own(n.dict, k);
      if (child?.meta?.volatile) return [];
      return [[k, child && fields(x) && form(child) ? strip(child, x) : x]];
    })
  );
}
