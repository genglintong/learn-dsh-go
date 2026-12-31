import { readFile, realpath } from 'node:fs/promises';
import { dirname, join, resolve, isAbsolute } from 'node:path';
import { pathToFileURL } from 'node:url';
import { resolveBundle, checkBundle, inside } from './plugin-inventory.js';
import { readProfileVersionExemptions } from './plugin-compatibility.js';
import { patchNames } from './plugin-versions.js';
import { fields, invalid, Patch, type Row } from './profile-document.js';
import type { Launch } from './launcher-args.js';
import {
  prefix,
  readLayerFile,
  inspect,
  shippedBundles as builtins,
  type Selection,
} from './launcher-profile.js';

export type Layer = { label: string; patches: Row[] };
export const catalog = (file: string) =>
  readFile(new URL('../../go/profiles/catalog/' + file, import.meta.url), 'utf8');

function anchor(row: Row, base: string) {
  const spec = row.name;
  if (typeof spec === 'string' && (spec.startsWith('./') || spec.startsWith('../') || isAbsolute(spec)))
    row.name = pathToFileURL(resolve(base, spec)).href;
  if (row.group === true && Array.isArray(row.config))
    for (const item of row.config) if (fields(item)) anchor(item, base);
}
async function fileLayer(path: string): Promise<Layer> {
  const patches = Patch.parse((await readLayerFile(path))!, true).rows;
  for (const p of patches) for (const child of p.insert ?? []) anchor(child, dirname(path));
  return { label: path, patches };
}

export async function overlayPaths(dir: string, home: string, files: string[], defaults: boolean) {
  if (defaults) return [];
  const paths: string[] = [];
  for (const base of [dir, home]) {
    const path = join(base, 'cordis.patch.yml'),
      info = await inspect(path);
    if (!info) continue;
    if (!info.isFile()) throw invalid();
    paths.push(path);
  }
  for (const raw of files) {
    const path = resolve(raw);
    if (/\p{Cc}/u.test(path)) throw invalid();
    paths.push(path);
  }
  return paths;
}

async function bundleLayer(dir: string, label: string): Promise<Layer> {
  if (builtins.has(label)) {
    const data = await catalog(label.slice(prefix.length) + '.yml');
    return { label, patches: Patch.parse(data, true).rows };
  }
  const item = resolveBundle(await realpath(dir), label, process.env.DSH_LESSON_INSTALL_ANCHOR);
  checkBundle(item, readProfileVersionExemptions(dir));
  const patches: Row[] = [];
  for (const file of patchNames(item.info)) {
    const path = resolve(item.dir, file);
    if (isAbsolute(file) || !inside(item.dir, path) || !inside(item.dir, await realpath(path)))
      throw invalid();
    patches.push(...(await fileLayer(path)).patches);
  }
  return { label, patches };
}

export async function layersFor(selection: Selection, home: string, req: Pick<Launch, 'patches' | 'mode'>) {
  const layers: Layer[] = [],
    skipped: string[] = [];
  for (const name of selection.bundles) {
    try {
      layers.push(await bundleLayer(selection.dir, name));
    } catch (e) {
      if (builtins.has(name)) throw e;
      skipped.push(name);
    }
  }
  for (const path of await overlayPaths(
    selection.dir,
    home,
    req.patches,
    req.mode === '--dump-default-config'
  )) {
    layers.push(await fileLayer(path));
  }
  return { layers, skipped };
}
