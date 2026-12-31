import { createRequire } from 'node:module';
import { isAbsolute, join, dirname, relative } from 'node:path';
import { readdirSync, readFileSync, statSync, realpathSync } from 'node:fs';
import { config, fields, type Fields } from './profile-document.js';
import { Failure } from './errors.js';
import { packagePattern, parseInstallSpec, pinnedGitOrigin, type Registry } from './plugin-spec.js';

const version = createRequire(import.meta.url)('semver') as {
  valid(v: string): string | null;
  gt(a: string, b: string): boolean;
  rcompare(a: string, b: string): number;
  prerelease(v: string): unknown[] | null;
};
const invalid = () => new Failure('plugin-manager/invalid-manifest');
export function newerVersions(answer: unknown, installed: string) {
  const data = config(answer);
  const packs = typeof data.versions === 'string' ? [data.versions] : data.versions;
  if (!Array.isArray(packs) || !version.valid(installed)) throw invalid();
  const time = config(data.time),
    tags = Object.entries(config(data['dist-tags']));
  return packs
    .filter((s): s is string => typeof s === 'string' && !!version.valid(s) && version.gt(s, installed))
    .sort(version.rcompare)
    .map((s) => ({
      version: s,
      tags: tags.filter(([, target]) => target === s).map(([tag]) => tag),
      prerelease: !!version.prerelease(s),
      ...(typeof time[s] === 'string' ? { publishedAt: time[s] } : {}),
    }));
}
export function versionFacts(raw: unknown, name: string, release: string) {
  const input = config(raw),
    manifest: Fields = { name, version: release };
  for (const k of ['name', 'version']) if (typeof input[k] === 'string') manifest[k] = input[k];
  for (const k of ['engines', 'peerDependencies']) if (Object.hasOwn(input, k)) manifest[k] = input[k];
  return {
    manifest,
    bundle: fields(config(input.dsh).bundle),
    ...(typeof input.deprecated === 'string' && input.deprecated ? { deprecated: input.deprecated } : {}),
  };
}
export function inspectionOf(kind: 'path' | 'registry', input: Fields, registry: Registry) {
  const extra: Fields = {};
  for (const key of ['name', 'version', 'description'])
    if (typeof input[key] === 'string' && (key !== 'description' || input[key])) extra[key] = input[key];
  return { status: 'accepted', kind, bundle: fields(config(input.dsh).bundle), registry, ...extra } as const;
}
export function updateRefusal(item: Fields | undefined, name: string) {
  if (
    !item ||
    item.name !== name ||
    item.installed !== true ||
    item.availability !== 'profile' ||
    item.official === true ||
    typeof item.source !== 'string'
  )
    return 'not-installed';
  if (item.readOnlyReason !== undefined) return 'management';
  if (typeof item.version !== 'string' || !version.valid(item.version)) return 'unknown-version';
  const source = item.source,
    installed = item.version,
    origin = pinnedGitOrigin(source);
  if (origin) return { kind: 'git', bundle: item, source, installed, origin } as const;
  try {
    const parsed = parseInstallSpec(source);
    if (parsed.kind === 'registry' && parsed.name === name && !parsed.range?.includes(':'))
      return { kind: 'registry', installed, parsed, bundle: item } as const;
  } catch {}
  return 'unrecoverable-source';
}

export function readManifest(path: string): Fields {
  try {
    const st = statSync(path);
    if (st.isFile() && st.size <= 4 << 20) {
      const value = JSON.parse(readFileSync(path, 'utf8'));
      if (fields(value)) return value;
    }
  } catch {}
  throw invalid();
}
export function patchNames(data: Fields): string[] {
  const value = config(config(data.dsh).bundle).patch;
  const files = typeof value === 'string' ? [value] : value;
  if (!Array.isArray(files) || files.some((v) => typeof v !== 'string' || !v)) throw invalid();
  return files;
}
function inside(root: string, file: string) {
  const rel = relative(root, file);
  return !!rel && rel !== '..' && !/^\.\.[\\/]/.test(rel) && !isAbsolute(rel);
}
function hasFile(root: string, file: unknown) {
  if (typeof file !== 'string' || !file || isAbsolute(file)) return false;
  const path = realpathSync(join(root, file));
  return inside(root, path) && statSync(path).isFile();
}
function directories(dir: string) {
  return readdirSync(dir, { withFileTypes: true })
    .filter((v) => v.isDirectory())
    .map((v) => join(dir, v.name));
}
export function officialBundleInstallTarget(name: string, installAnchor: string, release: string) {
  try {
    if (!packagePattern.test(name) || !version.valid(release)) throw invalid();
    const anchor = realpathSync(installAnchor),
      app = readManifest(anchor);
    if (
      app.name !== '@deepseek-ai/dsh' ||
      !Object.values(config(app.dependencies)).some((v) => typeof v === 'string' && v.startsWith('workspace:'))
    )
      return { spec: name + '@' + release, version: release };
    const root = dirname(dirname(dirname(anchor)));
    if (
      anchor !== join(root, 'apps', 'cli', 'package.json') ||
      readManifest(join(root, 'package.json')).name !== '@deepseek-ai/dsh-root'
    )
      throw invalid();
    let chosen: string | undefined;
    for (const pkg of directories(join(root, 'packages')).flatMap(directories)) {
      if (!readdirSync(pkg).includes('package.json')) continue;
      const row = readManifest(join(pkg, 'package.json'));
      if (row.name !== name) continue;
      if (
        chosen ||
        row.private === true ||
        row.version !== release ||
        !hasFile(pkg, row.main) ||
        !patchNames(row).every((file) => hasFile(pkg, file))
      )
        throw invalid();
      chosen = pkg;
    }
    if (!chosen) throw invalid();
    return { spec: 'link:' + chosen, version: release };
  } catch {
    throw new Failure('plugin-manager/target-unavailable');
  }
}
