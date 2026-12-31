import { join } from 'node:path';
import { fields, type Fields } from './profile-document.js';
import { catalog } from './launcher-layers.js';
import type { Tree } from './launcher-dump.js';
import { collectEntries } from './launcher-include.js';

export type Diagnostic = { level: 'warning' | 'error'; path?: string; message: string };
type Declaration = { schema?: unknown; required?: boolean; notes?: Diagnostic[] };
type Registry = Record<string, Declaration>;
const ref = (key: string) => ({ $ref: '#/$defs/' + key });
const required = (field: string) => ({ required: [field] });
const properties = (name: string, rule: Fields) => ({ properties: { [name]: rule } });

// Rewrite only typed defaults from trusted, fixed declarations. User input
// cannot request a lookup in this catalog or access the process environment.
export function projectDefault(value: unknown, home: string, cwd: string): unknown {
  if (Array.isArray(value)) return value.map((x) => projectDefault(x, home, cwd));
  if (!fields(value)) return value;
  if (Object.keys(value).length === 1) {
    if (value.$dshDefault === 'cwd') return cwd;
    if (value.$dshDefault === 'office') return join(home, 'office-kit', 'outputs');
  }
  return Object.fromEntries(Object.entries(value).map(([k, x]) => [k, projectDefault(x, home, cwd)]));
}

function entryRule(name: string, key: string, needsConfig: boolean) {
  const condition = { ...properties('name', { const: name }), ...required('name') };
  const validated = properties('config', { anyOf: [ref(key)] });
  if (!needsConfig) return { if: condition, then: validated };
  const dormant = {
    ...required('disabled'),
    properties: {
      disabled: { anyOf: [{ const: true }, ref('loaderExpression')] },
      group: { not: { const: true } },
    },
  };
  const child = key === 'entryList' || key === 'includeConfig';
  return {
    if: condition,
    then: {
      if: dormant,
      else: { ...validated, ...required('config') },
      ...(child ? {} : { then: validated }),
    },
  };
}
function patchRule(id: string, name: string, key: string) {
  const match = {
    ...properties('id', { const: id }),
    ...required('id'),
    allOf: [
      { not: required('insert') },
      { anyOf: [{ not: required('name') }, properties('name', { enum: ['', name] })] },
    ],
  };
  return { if: match, then: properties('config', ref(key)) };
}

export async function buildSchema(name: string, dir: string, home: string, tree: Tree, skipped: string[]) {
  const [raw, structure] = await Promise.all([catalog('declarations.json'), catalog('structure.json')]);
  const registry: Registry = JSON.parse(raw);
  const { $schema, description, $comment, entryDescription, definitions: defs } = JSON.parse(structure);
  const notes: Diagnostic[] = [];
  for (const _ of skipped)
    notes.push({ level: 'error', message: 'selected profile bundle could not be loaded' });
  for (const { message } of tree.warnings) notes.push({ level: 'warning', message });
  const references = new Map([
    ['cordis:group', 'entryList'],
    ['cordis:include', 'includeConfig'],
  ]);
  let serial = 0;
  const register = (name: string, path: string) => {
    const declaration = Object.hasOwn(registry, name) ? registry[name] : undefined;
    const kind =
      name === 'cordis:group' || name === '@deepseek-ai/cordis-plugin-group'
        ? 'group'
        : name === 'cordis:include' || name === '@deepseek-ai/cordis-plugin-include'
          ? 'include'
          : undefined;
    let key = references.get(name);
    if (!key) {
      key = 'unknownConfig';
      if (kind) key = kind === 'group' ? 'entryList' : 'includeConfig';
      else if (declaration?.schema !== undefined) {
        key = 'config' + serial++;
        defs[key] = projectDefault(declaration.schema, home, process.cwd());
      }
      references.set(name, key);
    }
    if (kind) return { ...refFor(key), status: 'absent', tree: kind };
    if (!declaration) {
      notes.push({
        level: 'error',
        path,
        message: name.startsWith('cordis:')
          ? 'unknown Cordis builtin'
          : 'no trusted Config declaration for this plugin',
      });
      return { ...refFor(key), status: 'error' };
    }
    for (const note of declaration.notes ?? []) notes.push({ ...note, path });
    const partial = declaration.notes?.some((n) => n.level === 'warning');
    return {
      ...refFor(key),
      status: partial ? 'partial' : declaration.schema !== undefined ? 'schema' : 'absent',
    };
  };
  const { entries, targets } = await collectEntries(dir, tree.entries, notes, register);
  const group = {
    if: { ...properties('group', { const: true }), ...required('group') },
    then: { ...properties('config', ref('entryList')), ...required('config') },
  };
  const rules = [...references].map(([plugin, key]) =>
    entryRule(
      plugin,
      key,
      key === 'entryList' ||
        key === 'includeConfig' ||
        (Object.hasOwn(registry, plugin) && !!registry[plugin].required)
    )
  );
  defs.entry = {
    type: 'object',
    ...required('name'),
    allOf: [ref('entryMetadata'), group, ...rules],
    description: entryDescription,
  };
  const patches = [...targets].map(([id, plugin]) => patchRule(id, plugin, references.get(plugin)!));
  defs.patch = { ...defs.includePatch, allOf: [ref('entryMetadata'), ...patches] };
  const complete = !notes.some((n) => n.level === 'error') && !entries.some((e) => e.status === 'partial');
  const document = {
    $schema,
    title: 'Cordis configuration for profile ' + name,
    description,
    $comment,
    type: 'array',
    items: ref('entry'),
    $defs: defs,
    'x-cordis': { profile: name, complete, entries, diagnostics: notes, patchSchema: '#/$defs/patchList' },
  };
  return { document, notes, complete };
}
function refFor(key: string) {
  return { configRef: ref(key).$ref };
}
