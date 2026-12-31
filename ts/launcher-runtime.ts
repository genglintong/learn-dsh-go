import { isDeepStrictEqual } from 'node:util';
import { Failure } from './errors.js';
import { applicationRow } from './app-rows.js';
import { composeEntries, fields, type Row } from './profile-document.js';
import { layersFor, type Layer } from './launcher-layers.js';
import { runtimeFor, shippedBundles, type Selection } from './launcher-profile.js';

// Preserve order and keep data from admitted packages in memory. Handing
// paths to the runtime would give a second read a different trust boundary.
const unsupported = () => new Failure('profile requires an unsupported runtime change');

function literal(value: unknown): boolean {
  if (Array.isArray(value)) return value.every(literal);
  if (!fields(value)) return true;
  return Object.entries(value).every(([k, v]) => k !== '__jsExpr' && k !== '__proto__' && literal(v));
}

function sessionCodec(id: string | undefined, value: unknown) {
  if (id !== 'sessions' && id !== 'session-persistence-jsonl') return;
  if (!fields(value) || Object.keys(value).length !== 2 ||
      !isDeepStrictEqual(value.root, { __jsExpr: "dshHomePath('sessions')" })) return;
  if (value.compression === 'zstd' || value.compression === 'none') return value.compression;
}

function dataPatch(row: Row) {
  if (typeof row.id !== 'string' || !row.id) return false;
  return Object.entries(row).every(([k, v]) =>
    k === 'id' || (k === 'name' && typeof v === 'string') ||
    (k === 'disabled' && typeof v === 'boolean') ||
    (k === 'config' && fields(v) && (sessionCodec(row.id, v) !== undefined || literal(v)))
  );
}

function nativeEdit(id: string | undefined, key: string, value: unknown): Row {
  const compression = sessionCodec(id, value);
  if (key === 'config' && compression) return { id: 'sessions', config: { compression } };
  if (id === 'tool-fs' || id === 'session-title' || applicationRow(id) || (id === 'attachment-local' && key === 'config'))
    return { id, [key]: value };
  throw unsupported();
}

function runtimeChanges(layers: Layer[]) {
  let warnings = 0;
  const builtins: Row[][] = [];
  for (const layer of layers) {
    if (shippedBundles.has(layer.label)) builtins.push(layer.patches);
    else if (!layer.patches.every(dataPatch)) throw unsupported();
  }
  const baseline = composeEntries(builtins);
  const effective = composeEntries(layers.map(l => l.patches), () => warnings++);
  // Only value edits are admitted. The ordered targets must be identical.
  if (baseline.length !== effective.length) throw unsupported();
  const changes: Row[] = [];
  for (const [i, row] of effective.entries()) {
    const original = baseline[i];
    if (row.id !== original.id || row.name !== original.name) throw unsupported();
    for (const key of ['config', 'disabled'] as const) {
      const value = row[key];
      if (isDeepStrictEqual(value, original[key])) continue;
      if (row.group) throw unsupported();
      changes.push(nativeEdit(row.id, key, value));
    }
  }
  return { changes, warnings };
}

export async function startup(selection: Selection, home: string) {
  const runtime = runtimeFor(selection);
  if (selection.bundles.every(name => shippedBundles.has(name)))
    return { runtime, changes: [] as Row[], skipped: [] as string[], warnings: 0 };
  const { layers, skipped } = await layersFor(selection, home, { patches: [], mode: '--dump-default-config' });
  return { runtime, skipped, ...runtimeChanges(layers) };
}
