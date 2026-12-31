import { validatePluginVersionExemption } from './plugin-compatibility.js';
import { readFileSync, lstatSync, realpathSync, statSync } from 'node:fs';
import { isAbsolute, relative, join, dirname, basename, sep } from 'node:path';
import { composeEntries, config, fields, Patch, flatten, type Fields, type Row } from './profile-document.js';
import { packagePattern, dependencySpec } from './plugin-spec.js';
import { patchNames, readManifest, updateRefusal } from './plugin-versions.js';
import { optionalBundles, onDemandBundles, protectedModules } from './plugin-catalog.js';
import {
  assertBundlePlatform,
  UnsupportedBundlePlatformError,
  evaluatePluginCompatibility,
  readProfileVersionExemptions,
} from './plugin-compatibility.js';
import { Failure } from './errors.js';

export const patchFile = 'cordis.patch.yml';
export class Refusal extends Failure {}
export function errorCode(e: unknown) {
  if (e instanceof UnsupportedBundlePlatformError) return 'unsupported-platform';
  if (e instanceof Refusal) return e.message;
  if (e instanceof Failure && e.message === 'plugin-manager/stale-approval') return 'stale-approval';
  if (e instanceof Failure && e.message === 'plugin-manager/invalid-spec') return 'invalid-spec';
  return 'operation-error';
}
export const invalid = () => new Refusal('operation-error');
export function optionalFile(path: string) {
  const st = lstatSync(path, { throwIfNoEntry: false });
  if (!st) return;
  if (!st.isFile() || st.size > 4 << 20) throw invalid();
  const text = readFileSync(path, 'utf8');
  if (Buffer.byteLength(text) > 4 << 20) throw invalid();
  return text;
}
export const packageName = (value: unknown): value is string =>
  typeof value === 'string' && value.length <= 214 && packagePattern.test(value);
export function manifest(path: string) {
  const raw: unknown = JSON.parse(optionalFile(path) ?? 'null');
  if (!fields(raw)) throw invalid();
  if (Object.hasOwn(raw, 'dsh') && !fields(raw.dsh)) throw invalid();
  const dsh = config(raw.dsh);
  if (Object.hasOwn(dsh, 'profile') && !fields(dsh.profile)) throw invalid();
  const selection = config(dsh.profile);
  const selected = selection.bundles === undefined ? [] : selection.bundles;
  if (!Array.isArray(selected) || !selected.every(packageName)) throw invalid();
  const deps = raw.dependencies === undefined ? {} : raw.dependencies;
  if (
    !fields(deps) ||
    Object.entries(deps).some(([name, value]) => !packageName(name) || typeof value !== 'string')
  )
    throw invalid();
  return { raw, selected: selected as string[], dependencies: deps as Record<string, string> };
}
export function inside(dir: string, real: string) {
  const rel = relative(dir, real);
  return !!rel && rel !== '..' && !rel.startsWith('..' + sep) && !isAbsolute(rel);
}

export type LiveEntry = {
  entryId: string;
  moduleName: string;
  enabled: boolean;
  fiberPhase: string;
  id?: string;
  parent?: string;
};
export function projectEntries(rows: Row[]) {
  const live: LiveEntry[] = [
    { entryId: 'include', moduleName: 'cordis:include', enabled: true, fiberPhase: 'active' },
  ];
  for (const row of rows) {
    if (!row.id || !row.name) continue;
    const enabled = !(row.disabled ?? false);
    live.push({
      id: row.id,
      parent: 'include',
      entryId: 'include:' + row.id,
      moduleName: row.name,
      enabled,
      fiberPhase: enabled ? 'active' : 'inactive',
    });
  }
  return live;
}
export function addressEntries(input: LiveEntry[], rows: Row[], owner?: string) {
  return input.map(({ id, parent, ...entry }) => {
    const keys = rows.filter((v) => v.id && v.id === id);
    if (entry.entryId === owner || protectedModules.includes(entry.moduleName))
      return { ...entry, readOnlyReason: 'management-required' };
    if (keys.length !== 1 || keys[0].name !== entry.moduleName || parent !== 'include')
      return { ...entry, readOnlyReason: 'unaddressable' };
    return { ...entry, patchId: id };
  });
}
type BundleRow = { rowId: string; moduleName: string; entryId?: string };
export function declaredRows(patches: Row[], live: LiveEntry[]) {
  const inserted = patches.filter((p) => 'insert' in p);
  const ids = new Map(live.map((v) => [v.id, v.entryId]));
  const rows: BundleRow[] = [];
  for (const v of flatten(composeEntries([inserted]))) {
    if (!v.id || !v.name || v.group) continue;
    const id = ids.get(v.id);
    rows.push({ rowId: v.id, moduleName: v.name, ...(id ? { entryId: id } : {}) });
  }
  const declared = new Set(rows.map((v) => v.rowId));
  const overrides = [
    ...new Set(patches.flatMap((p) => (!('insert' in p) && p.id && !declared.has(p.id) ? [p.id] : []))),
  ];
  return { rows, overrides };
}
export function publicModule(name: string) {
  return packagePattern.test(name) || (name.startsWith('cordis:') && packagePattern.test(name.slice(7)))
    ? name
    : 'local';
}
export type Listing = Fields & {
  name: string;
  enabled: boolean;
  installed: boolean;
  availability: string;
  official: boolean;
  optional: boolean;
  removable: boolean;
  rows: BundleRow[];
  overrides: string[];
  source?: string;
  version?: string;
  error?: { code: string };
  readOnlyReason?: string;
};
export type PackageLayer = { dir: string; info: Fields; definition: Fields };
export type ProfileOptions = import('./plugin-package-runner.js').PackageOptions & {
  dir: string;
  anchor?: string;
  ownerEntryId?: string;
  report?: (event: Fields) => void;
  reconcile?: (
    rows: Row[],
    required: string[]
  ) => Promise<{ live?: LiveEntry[]; restartReason?: string; warnings?: string[] }>;
  remove?: (name: string) => Promise<void>;
};
export function installationRoots(anchor?: string) {
  if (!anchor) return [];
  if (!isAbsolute(anchor) || basename(anchor) !== 'package.json') throw invalid();
  const manifest = realpathSync(anchor);
  if (!statSync(manifest).isFile()) throw invalid();
  const app = dirname(manifest);
  let boundary = app;
  for (let d = app; d !== dirname(d); d = dirname(d)) if (basename(d) === 'node_modules') boundary = d;
  const roots: { modules: string; boundary: string }[] = [];
  for (let d = app; ; d = dirname(d)) {
    if (basename(d) !== 'node_modules') roots.push({ modules: join(d, 'node_modules'), boundary });
    else if (d === boundary) roots.push({ modules: d, boundary });
    if (d === boundary) return roots;
  }
}
export function resolveBundle(root: string, name: string, anchor?: string): PackageLayer {
  if (!packageName(name)) throw invalid();
  const roots = installationRoots(anchor);
  roots.push({ modules: join(root, 'node_modules'), boundary: root });
  for (const { modules, boundary } of roots) {
    let dir: string;
    try {
      dir = realpathSync(join(modules, name));
    } catch (e) {
      if ((e as NodeJS.ErrnoException).code === 'ENOENT') continue;
      throw invalid();
    }
    if (!inside(boundary, dir)) throw invalid();
    if (!lstatSync(join(dir, 'package.json'), { throwIfNoEntry: false })) continue;
    const file = realpathSync(join(dir, 'package.json'));
    if (!inside(dir, file)) throw invalid();
    const info = readManifest(file);
    return { dir, info, definition: config(config(info.dsh).bundle) };
  }
  throw invalid();
}
export function checkBundle(item: PackageLayer, rules: Record<string, string[]>) {
  if (item.definition.patch === undefined) throw new Refusal('not-bundle');
  assertBundlePlatform(item.definition.platforms, process.platform);
  const issue = evaluatePluginCompatibility(item.info, rules);
  if (issue && !issue.exempted) throw new Refusal('incompatible-version');
}

export class ProfileFiles {
  readonly dir: string;
  readonly anchor?: string;
  constructor(opts: ProfileOptions) {
    if (!isAbsolute(opts.dir) || (opts.anchor && !isAbsolute(opts.anchor))) throw invalid();
    this.dir = realpathSync(opts.dir);
    if (opts.anchor) this.anchor = realpathSync(opts.anchor);
  }
  file(name: string) {
    return join(this.dir, name);
  }
  profile() {
    return manifest(this.file('package.json'));
  }
  resolve(name: string): PackageLayer {
    return resolveBundle(this.dir, name, this.anchor);
  }
  patches(item: PackageLayer) {
    if (item.definition.patch === undefined) throw new Refusal('not-bundle');
    const rows: Row[] = [];
    for (const name of patchNames(item.info)) {
      if (isAbsolute(name)) throw invalid();
      const path = realpathSync(join(item.dir, name));
      if (!inside(item.dir, path) || !statSync(path).isFile()) throw invalid();
      const raw = optionalFile(path);
      if (raw === undefined) throw invalid();
      rows.push(...Patch.parse(raw).rows);
    }
    return rows;
  }
  readiness(item: PackageLayer, rules: Record<string, string[]>) {
    checkBundle(item, rules);
  }
}

export class Inventory extends ProfileFiles {
  readonly guards = new Set<string>();
  protected started: string[];
  protected live: LiveEntry[];
  protected closed = false;
  constructor(protected opts: ProfileOptions) {
    super(opts);
    const s = this.snapshot();
    this.live = projectEntries(s.rows);
    this.started = s.started;
    for (const name of s.started) if (this.protects(this.patches(this.resolve(name)))) this.guards.add(name);
  }
  close() {
    this.closed = true;
  }
  snapshot() {
    if (this.closed) throw invalid();
    const p = this.profile(),
      rules = readProfileVersionExemptions(this.dir);
    const started: string[] = [],
      base: Row[] = [];
    for (const name of p.selected) {
      try {
        const item = this.resolve(name);
        this.readiness(item, rules);
        base.push(...this.patches(item));
        started.push(name);
      } catch {
        /* The broken layer stays in the listing for repair. */
      }
    }
    const raw = optionalFile(this.file(patchFile)) ?? '[]\n';
    const patch = Patch.parse(raw);
    const rows = flatten(composeEntries([base, patch.rows]));
    return { started, base, patch, rows, raw, selected: p.selected };
  }
  protects(patches: Row[]) {
    return flatten(composeEntries([patches])).some(
      (r) => protectedModules.includes(r.name ?? '') || 'include:' + r.id === this.opts.ownerEntryId
    );
  }
  protected entries() {
    return addressEntries(this.live, this.snapshot().rows, this.opts.ownerEntryId);
  }
  async listPlugins() {
    return this.entries();
  }
  async listPublicPlugins() {
    return this.entries()
      .filter((r) => safeEntry(r.entryId) && (!('patchId' in r) || !r.patchId || safeEntry(r.patchId)))
      .map((r) => ({ ...r, moduleName: publicModule(r.moduleName) }));
  }
  protected listing(only?: string): Listing[] {
    if (this.closed) throw invalid();
    const p = this.profile(),
      rules = readProfileVersionExemptions(this.dir);
    const host = this.anchor ? manifest(this.anchor).dependencies : {};
    const names = new Set([
      ...p.selected,
      ...Object.keys(p.dependencies),
      ...Object.keys(host),
      ...onDemandBundles,
    ]);
    const result: Listing[] = [];
    for (const name of names) {
      if (only !== undefined && name !== only) continue;
      const installed = Object.hasOwn(p.dependencies, name),
        enabled = p.selected.includes(name),
        shipped = Object.hasOwn(host, name);
      const optional = optionalBundles.includes(name),
        offered = onDemandBundles.includes(name);
      const b: Listing = {
        name,
        installed,
        enabled,
        optional,
        official: optional || offered,
        availability: 'missing',
        removable: !shipped && (installed || enabled),
        rows: [],
        overrides: [],
      };
      if (offered && !installed && !shipped) {
        if (enabled) b.error = { code: 'not-bundle' };
        result.push(b);
        continue;
      }
      let manager = this.guards.has(name);
      let actual = name;
      try {
        const item = this.resolve(name);
        b.availability = shipped ? 'installation' : 'profile';
        if (item.definition.patch === undefined && !enabled && !offered) continue;
        if (typeof item.info.name === 'string') actual = item.info.name;
        if (typeof item.info.version === 'string') b.version = item.info.version;
        if (typeof item.definition.listedByDefault === 'boolean')
          b.listedByDefault = item.definition.listedByDefault;
        const patches = this.patches(item);
        manager ||= this.protects(patches);
        try {
          this.readiness(item, rules);
        } catch (e) {
          if (!(e instanceof UnsupportedBundlePlatformError)) throw e;
          b.listedByDefault = false;
          b.error = { code: errorCode(e) };
        }
        Object.assign(b, declaredRows(patches, this.live));
      } catch (e) {
        if (!installed && !enabled && !optional && !offered) continue;
        b.error = { code: errorCode(e) };
      }
      if (manager) {
        b.readOnlyReason = 'management-required';
        b.removable = false;
      }
      if (installed && !shipped) b.source = dependencySpec(name, p.dependencies[name], this.dir, actual);
      const plan = updateRefusal(b, name);
      if (typeof plan !== 'string') b.update = plan.kind;
      result.push(b);
    }
    return result;
  }
  async listBundles() {
    return this.listing();
  }
  async listPublicBundles(names?: string[]) {
    const visible = names ? names.flatMap((name) => this.listing(name)) : this.listing();
    return visible.map(({ source, ...v }) => {
      if (v.version) {
        try {
          validatePluginVersionExemption('bundle@' + v.version, v.version);
        } catch {
          delete v.version;
        }
      }
      return {
        ...v,
        rows: v.rows
          .filter((r) => safeEntry(r.rowId))
          .map((r) => ({
            rowId: r.rowId,
            moduleName: publicModule(r.moduleName),
            ...(r.entryId && safeEntry(r.entryId) ? { entryId: r.entryId } : {}),
          })),
        overrides: v.overrides.filter(safeEntry),
      };
    });
  }
  referenceReader() {
    return {
      listBundles: (names: string[]) => this.listPublicBundles(names),
      readInventory: async () => ({
        entries: this.live
          .filter((r) => safeEntry(r.entryId))
          .map((r) => ({ entryId: r.entryId, enabled: r.enabled, fiberPhase: r.fiberPhase })),
      }),
      bundleDir: (name: string) => this.resolve(name).dir,
    };
  }
}
export function safeEntry(value: string) {
  return /^[A-Za-z0-9_.:-]{1,256}$/.test(value);
}
