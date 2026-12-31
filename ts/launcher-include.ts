import { dirname, extname, join, relative, sep } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { composeEntries, fields, invalid, Patch, type Row, type Fields } from './profile-document.js';
import { inside } from './plugin-inventory.js';
import { inspect, readLayerFile } from './launcher-profile.js';
import type { Diagnostic } from './launcher-schema.js';

function rowList(value: unknown): Row[] {
  if (!Array.isArray(value) || !value.every(fields)) throw invalid();
  return value;
}
function validateMembers(rows: Row[], depth: number) {
  if (depth > 32 || rows.length > 4096) throw invalid();
  for (const row of rows)
    if (row.group === true && Array.isArray(row.config)) validateMembers(rowList(row.config), depth + 1);
}
function validGroup(row: Row) {
  return row.group == null || typeof row.group === 'boolean';
}
function checkPatch(p: Row) {
  if (Object.hasOwn(p, '__jsExpr') || !validGroup(p)) throw invalid();
  for (const name of [p.id, p.name]) if (name !== undefined && typeof name !== 'string') throw invalid();
  if (p.insert !== undefined) validateMembers(rowList(p.insert), 0);
}
async function includeFile(root: string, base: string, specifier: string) {
  const path = fileURLToPath(new URL(specifier, pathToFileURL(base + sep)));
  if (!inside(root, path) || !['.yml', '.yaml', '.json'].includes(extname(path))) throw invalid();
  let parent = root;
  for (const part of relative(root, path).split(sep)) {
    parent = join(parent, part);
    if ((await inspect(parent))?.isSymbolicLink()) throw invalid();
  }
  return path;
}

type Registration = { configRef: string; status: string; tree?: string };
export async function collectEntries(
  root: string,
  items: Row[],
  notes: Diagnostic[],
  register: (name: string, path: string) => Registration
) {
  const entries: Fields[] = [],
    targets = new Map<string, string>(),
    ancestors = new Set<string>();
  const error = (path: string, message: string) => {
    notes.push({ level: 'error', path, message });
  };

  async function visitInclude(cfg: unknown, base: string, path: string, depth: number) {
    if (!fields(cfg) || cfg.__jsExpr != null || typeof cfg.path !== 'string') throw invalid();
    const file = await includeFile(root, base, cfg.path);
    if (ancestors.has(file)) return error(path, 'include cycle');
    const raw = await readLayerFile(file, true);
    if (raw === undefined && !Array.isArray(cfg.initial))
      return error(path, 'include file not found or missing initial');
    const rows =
      raw === undefined
        ? rowList(cfg.initial)
        : extname(file) === '.json'
          ? rowList(JSON.parse(raw))
          : Patch.parse(raw, true).rows;
    validateMembers(rows, depth);
    const patches = cfg.patches === undefined ? [] : rowList(cfg.patches);
    patches.forEach(checkPatch);
    const children = composeEntries([[{ insert: rows }], patches], (_, message) =>
      notes.push({ level: 'warning', path, message })
    );
    ancestors.add(file);
    try {
      await walk(children, dirname(file), path + '/include', false, depth + 1);
    } finally {
      ancestors.delete(file);
    }
  }

  async function walk(
    rows: Row[],
    base: string,
    pointer: string,
    targetable: boolean,
    depth: number
  ): Promise<void> {
    if (depth > 32) return error(pointer, 'include depth exceeded');
    for (const [i, row] of rows.entries()) {
      if (entries.length >= 4096) return error(pointer, 'entry limit exceeded');
      const path = pointer + '/' + i;
      const entry: Fields = { path, status: 'error', configRef: '#/$defs/unknownConfig' };
      if (typeof row.id === 'string') entry.id = row.id;
      if (typeof row.name === 'string') entry.name = row.name;
      entries.push(entry);
      if (targetable && typeof row.id === 'string' && (typeof row.name !== 'string' || !validGroup(row)))
        targets.delete(row.id);
      if (typeof row.name !== 'string') {
        error(path, 'each entry must be a mapping with a literal plugin name');
        continue;
      }
      if (row.id !== undefined && typeof row.id !== 'string') {
        error(path, 'id must be a literal string');
        continue;
      }
      if (!validGroup(row)) {
        error(path, 'group must be a literal boolean or null');
        continue;
      }
      if (targetable && row.id) targets.set(row.id, row.name);
      const result = register(row.name, path);
      Object.assign(entry, result);
      if (!result.tree) continue;
      const disabled: unknown = row.disabled;
      if (
        !Object.hasOwn(row, 'config') &&
        row.group !== true &&
        (disabled === true || (fields(disabled) && disabled.__jsExpr != null))
      )
        continue;
      if (result.tree === 'group') {
        if (!Array.isArray(row.config) || !row.config.every(fields)) {
          error(path, 'expected a literal entry list');
          continue;
        }
        await walk(row.config, base, path + '/config', targetable && row.group === true, depth + 1);
      } else {
        try {
          await visitInclude(row.config, base, path, depth);
        } catch {
          error(path, 'invalid_config');
        }
      }
    }
  }
  await walk(items, root, '', true, 0);
  return { entries, targets };
}
