import { isDeepStrictEqual } from 'node:util';
import {
  parseDocument,
  isMap,
  isSeq,
  isNode,
  isAlias,
  isScalar,
  visit,
  Scalar,
  type Document,
  type YAMLSeq,
} from 'yaml';
import { Failure } from './errors.js';

export type Fields = Record<string, unknown>;
export type Row = Fields & {
  id?: string;
  name?: string;
  disabled?: boolean;
  config?: unknown;
  group?: boolean;
  insert?: Row[];
};
export function fields(value: unknown): value is Fields {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
export const config = (value: unknown): Fields => (fields(value) ? value : {});
export const invalid = () => new Failure('invalid_config');
export function flatten(list: readonly Row[]): Row[] {
  return list.flatMap((item) =>
    item.group && Array.isArray(item.config) ? [item, ...flatten(item.config)] : [item]
  );
}
export function unique(entries: readonly Row[]) {
  const result = new Map<string, Row | undefined>();
  for (const row of flatten(entries)) if (row.id) result.set(row.id, result.has(row.id) ? undefined : row);
  return result;
}
export function composeEntries(
  layers: readonly Row[][],
  warn: (layer: number, message: string) => void = () => {},
  after?: (layer: number, entries: Row[]) => void
): Row[] {
  const result: Row[] = [];
  const index = new Map<string, Row>();
  const refresh = () => {
    index.clear();
    for (const row of flatten(result)) if (row.id) index.set(row.id, row);
  };
  for (const [i, layer] of structuredClone(layers).entries()) {
    for (const patch of layer) {
      const target = patch.id ? index.get(patch.id) : undefined;
      if (patch.insert) {
        if (!patch.id) result.push(...patch.insert);
        else if (target?.group)
          target.config = [...(Array.isArray(target.config) ? target.config : []), ...patch.insert];
        else {
          warn(i, 'patch insert: entry not found or not a group');
          continue;
        }
        refresh();
        continue;
      }
      if (!target || (patch.name && patch.name !== target.name)) {
        warn(
          i,
          !patch.id
            ? 'patch: id is required for non-insert patches'
            : !target
              ? 'patch: entry not found'
              : 'patch: name mismatch, skipping'
        );
        continue;
      }
      for (const [k, v] of Object.entries(patch))
        if (k !== 'name' && k !== 'id')
          Object.defineProperty(target, k, {
            value: v,
            writable: true,
            enumerable: true,
            configurable: true,
          });
      if (target.group || patch.group !== undefined) refresh();
    }
    after?.(i, result);
  }
  return result;
}

const expr = 'tag:yaml.org,2002:js';
export class Patch {
  private constructor(
    private doc: Document,
    private seq: YAMLSeq,
    readonly rows: Row[]
  ) {}
  static parse(text: string, allowAnonymous = false) {
    try {
      const doc = parseDocument(text, { customTags: [{ tag: expr, resolve: (text: string) => text }] });
      if (doc.errors.length || doc.warnings.length || !isSeq(doc.contents)) throw invalid();
      const safe = doc.clone();
      visit(safe, (_key, node, path) => {
        if (path.length > 192 || isAlias(node) || (isNode(node) && 'anchor' in node && node.anchor))
          throw invalid();
        if (isScalar(node) && node.tag === expr) return safe.createNode({ __jsExpr: node.value });
        if (isMap(node) && node.items.some((p) => !isScalar(p.key) || typeof p.key.value !== 'string'))
          throw invalid();
      });
      const rows: unknown = safe.toJS({ maxAliasCount: 0 });
      if (
        !Array.isArray(rows) ||
        rows.some(
          (row) =>
            !fields(row) ||
            (Object.hasOwn(row, 'insert')
              ? !Array.isArray(row.insert) ||
                row.insert.some((v) => !fields(v) || (!allowAnonymous && (typeof v.id !== 'string' || !v.id)))
              : !allowAnonymous && (typeof row.id !== 'string' || !row.id))
        )
      )
        throw invalid();
      return new Patch(doc, doc.contents, rows as Row[]);
    } catch {
      throw invalid();
    }
  }
  private drop(index: number) {
    const [prior] = this.seq.items.splice(index, 1);
    const comment = isNode(prior) && prior.commentBefore;
    if (!comment) return;
    const following = this.seq.items[index];
    if (isNode(following))
      following.commentBefore = [comment, following.commentBefore].filter(Boolean).join('\n');
    else if (!this.seq.items.length) this.seq.commentBefore = comment;
    else this.doc.comment = [this.doc.comment, comment].filter(Boolean).join('\n');
  }
  switchPlugin(base: Row[], id: string, name: string, enabled: boolean) {
    if (!id || !name) throw invalid();
    const i = this.rows.findLastIndex(
      (row) => row.id === id && !('insert' in row) && (!row.name || row.name === name)
    );
    const implied = () => {
      const other = i < 0 ? this.rows : this.rows.toSpliced(i, 1);
      const row = flatten(composeEntries([base, other])).findLast((r) => r.id === id);
      return !!row && (row.disabled ?? false) === !enabled;
    };
    if (i < 0) {
      if (implied()) return false;
      this.seq.add(this.doc.createNode({ id, disabled: !enabled }));
      return true;
    }
    const node = this.seq.items[i];
    if (!isMap(node)) throw invalid();
    const only = node.items.every(
      (p) => isScalar(p.key) && isScalar(p.value) && (p.key.value === 'id' || p.key.value === 'disabled')
    );
    if (only && implied()) this.drop(i);
    else if (node.get('disabled') === !enabled) return false;
    else node.set('disabled', !enabled);
    return true;
  }
  replace(id: string, name: string | undefined, next: Fields, inherited: Fields) {
    const reset = isDeepStrictEqual(next, inherited);
    for (let i = this.seq.items.length - 1; i >= 0; i--) {
      const node = this.seq.items[i];
      if (!isMap(node) || node.get('id') !== id || node.has('insert')) continue;
      if (reset) {
        node.delete('config');
        if (node.items.length === 1 + Number(node.has('name'))) this.drop(i);
      } else if (!node.has('name') || node.get('name') === name) {
        node.set('config', this.doc.createNode(next));
        return;
      }
    }
    if (!reset) this.seq.add(this.doc.createNode({ id, name, config: next }));
  }
  insert(row: Row) {
    const last = this.seq.items.at(-1);
    const list = isMap(last) && !last.has('id') && last.get('insert');
    if (isSeq(list)) list.add(this.doc.createNode(row));
    else this.seq.add(this.doc.createNode({ insert: [row] }));
  }
  remove(id: string) {
    let found = false;
    for (let i = this.seq.items.length - 1; i >= 0; i--) {
      const node = this.seq.items[i];
      if (!isMap(node)) continue;
      const list = node.get('insert');
      if (isSeq(list)) {
        const j = list.items.findIndex((item) => isMap(item) && item.get('id') === id);
        if (j >= 0) {
          found = true;
          list.items.splice(j, 1);
          if (!list.items.length) this.drop(i);
        }
      } else if (node.get('id') === id) this.drop(i);
    }
    if (!found) throw new Failure('profile/not-inserted');
  }
  render() {
    this.seq.flow = false;
    return renderRows(this.doc, 80);
  }
}

export function renderRows(doc: Document, lineWidth = 0) {
  visit(doc, {
    Map(_key, node) {
      if (node.items.length !== 1 || typeof node.get('__jsExpr') !== 'string') return;
      const value = new Scalar(node.get('__jsExpr'));
      value.tag = expr;
      return value;
    },
  });
  return doc.toString({ lineWidth });
}
