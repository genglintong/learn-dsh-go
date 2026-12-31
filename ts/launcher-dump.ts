import { isDeepStrictEqual } from 'node:util';
import { Document } from 'yaml';
import { composeEntries, fields, invalid, renderRows, type Row } from './profile-document.js';
import type { Layer } from './launcher-layers.js';

type Origin = { source: string; changed: string[] };
export type Tree = { entries: Row[]; origins: Origin[]; warnings: { label: string; message: string }[] };

function track(origins: Origin[], before: Row[], entries: Row[], label: string) {
  entries.forEach((row, i) => {
    if (i >= before.length) origins.push({ source: label, changed: [] });
    else if (!isDeepStrictEqual(before[i], row)) origins[i].changed.push(label);
  });
  return structuredClone(entries);
}
export function compose(layers: Layer[]): Tree {
  const warnings: Tree['warnings'] = [],
    origins: Origin[] = [];
  let previous: Row[] = [];
  const entries = composeEntries(
    layers.map((l) => l.patches),
    (i, message) => warnings.push({ label: layers[i].label, message }),
    (i, rows) => {
      previous = track(origins, previous, rows, layers[i].label);
    }
  );
  return { entries, origins, warnings };
}

function label({ source, changed }: Origin) {
  return source + (changed.length ? ', patched by ' + changed.join(', ') : '');
}
const sensitive = new Set([
  'apikey',
  'token',
  'accesstoken',
  'refreshtoken',
  'authorization',
  'cookie',
  'password',
  'secret',
  'clientsecret',
  'privatekey',
]);
function printable(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(printable);
  if (!fields(v)) return v;
  return Object.fromEntries(
    Object.entries(v).map(([k, x]) => {
      const mask = x !== null && sensitive.has(k.toLowerCase().replace(/[-_]/g, ''));
      return [k, mask ? '[redacted]' : printable(x)];
    })
  );
}

export function renderGroups(tree: Tree) {
  if (tree.entries.length !== tree.origins.length) throw invalid();
  let text = '';
  for (let i = 0; i < tree.entries.length; ) {
    const origin = label(tree.origins[i]);
    const run: unknown[] = [];
    while (i < tree.entries.length && label(tree.origins[i]) === origin)
      run.push(printable(tree.entries[i++]));
    text += '# == ' + origin + '\n' + renderRows(new Document(run));
  }
  return text || '\n';
}
