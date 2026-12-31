import { lstat, mkdir, mkdtemp, open, rename, rm } from 'node:fs/promises';
import { basename, dirname, join, resolve } from 'node:path';
import { publish } from './atomic-write.js';
import { writerLock } from './pid-lock.js';
import type { Launch } from './launcher-args.js';
import { Failure } from './errors.js';
import { fields, invalid } from './profile-document.js';

export const prefix = '@deepseek-ai/dsh-';
const templates = new Map<string, string[]>([
  ['sdk-minimal', [prefix + 'sdk-minimal']],
  ...['acp', 'web', 'sdk', 'headless'].map((key): [string, string[]] => [
    key,
    [prefix + 'base', prefix + key + (key === 'headless' ? '' : '-app')],
  ]),
]);
export const shippedBundles = new Set([...templates.values()].flat());
const retired = new Set(
  ['experimental-schedule-bundle', 'experimental-agent-team-profile', 'personalized-recommendations'].map(
    (name) => prefix + name
  )
);
const same = (a: string[], b: string[]) => a.length === b.length && a.every((v, i) => v === b[i]);

export type Selection = { dir: string; bundles: string[] };
export function profilePath(home: string, name: string) {
  if (
    /\p{Cc}/u.test(home) ||
    !name ||
    ['.', '..', 'node_modules', 'desktop'].includes(name.toLowerCase()) ||
    /[\/\\\p{Cc}]/u.test(name) ||
    (process.platform === 'win32' && /[:*?"<>|]/.test(name))
  )
    throw invalid();
  return join(home, 'profiles', name);
}
export function normalize(name: string, bundles: string[]) {
  if (
    name === 'headless' &&
    same(
      bundles,
      ['base', 'web-app', 'headless'].map((k) => prefix + k)
    )
  )
    return [...templates.get(name)!];
  return bundles.filter((b) => !retired.has(b));
}
export async function inspect(path: string) {
  return lstat(path).catch((e: NodeJS.ErrnoException) => {
    if (e.code !== 'ENOENT') throw invalid();
    return undefined;
  });
}
// Only ENOENT can suppress an optional patch. Do not read a symlink, FIFO,
// directory, or a file that exceeds the per-layer limit.
export async function readLayerFile(path: string, optional = false) {
  const info = await inspect(path);
  if (!info && optional) return undefined;
  const limit = 4 << 20;
  if (!info?.isFile() || info.size > limit) throw invalid();
  const handle = await open(path, 'r');
  try {
    const actual = await handle.stat();
    if (!actual.isFile() || actual.dev !== info.dev || actual.ino !== info.ino || actual.size > limit)
      throw invalid();
    const bytes = Buffer.alloc(actual.size + 1);
    let total = 0;
    while (total < bytes.length) {
      const { bytesRead } = await handle.read(bytes, total, bytes.length - total, null);
      if (!bytesRead) break;
      total += bytesRead;
    }
    if (total !== actual.size) throw invalid();
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes.subarray(0, total));
  } finally {
    await handle.close();
  }
}
function json(value: unknown) {
  return JSON.stringify(value, null, 2) + '\n';
}
async function createProfile(path: string, name: string, bundles: string[]) {
  await mkdir(path, { recursive: true, mode: 0o700 });
  const manifest = {
    name: 'dsh-profile-' + name,
    private: true,
    dependencies: {},
    dsh: { profile: { bundles } },
  };
  for (const [file, contents] of [
    ['cordis.patch.yml', '[]\n'],
    ['pnpm-workspace.yaml', 'packages:\n  - .\n\nnodeLinker: hoisted\nautoInstallPeers: false\n'],
    ['package.json', json(manifest)],
  ]) {
    const target = join(path, file),
      info = await inspect(target);
    if (!info) await publish(target, contents);
    else if (!info.isFile()) throw invalid();
  }
}

async function commitReplacement(dir: string, fresh: string, previous: string) {
  const existed = await inspect(dir);
  if (existed) await rename(dir, previous);
  try {
    await rename(fresh, dir);
  } catch (err) {
    if (existed && !(await inspect(dir))) await rename(previous, dir);
    throw err;
  }
}
async function replaceProfile(dir: string, name: string, template: string[]) {
  const staging = await mkdtemp(join(dirname(dir), '.staging-'));
  const previous = join(staging, 'previous'),
    fresh = join(staging, 'new', name);
  let published = false;
  try {
    await createProfile(fresh, name, template);
    await commitReplacement(dir, fresh, previous);
    published = true;
  } finally {
    // A failed rollback must not discard the last accessible copy.
    if (published || !(await inspect(previous))) await rm(staging, { recursive: true, force: true });
  }
}
export async function lockProfile(home: string, dir: string) {
  const parent = dirname(dir);
  await mkdir(parent, { recursive: true, mode: 0o700 });
  if (!(await inspect(parent))?.isDirectory()) throw invalid();
  const locks = join(home, '.profile-locks');
  await mkdir(locks, { recursive: true, mode: 0o700 });
  if (!(await inspect(locks))?.isDirectory()) throw invalid();
  const release = await writerLock(
    join(locks, basename(dir) + '.lock'),
    new AbortController().signal,
    'invalid_config'
  );
  try {
    const current = await inspect(dir);
    if (current && !current.isDirectory()) throw invalid();
    return release;
  } catch (e) {
    await release();
    throw e;
  }
}

export async function ensurePluginProfile(dir: string, name: string) {
  const info = await inspect(join(dir, 'package.json'));
  if (!info) await createProfile(dir, name, templates.get(name) ?? [prefix + 'base']);
  else if (!info.isFile()) throw invalid();
}
export async function prepareProfile(home: string, req: Launch): Promise<Selection> {
  const dir = profilePath(resolve(home), req.name);
  if (req.from) {
    if (!templates.has(req.from)) throw new Failure('unknown default profile');
    if (templates.has(req.name.toLowerCase())) throw new Failure('cannot replace a shipped profile');
  }
  const release = await lockProfile(home, dir);
  try {
    if (req.from) await replaceProfile(dir, req.name, templates.get(req.from)!);
    const file = join(dir, 'package.json');
    if (!(await inspect(file))) {
      const shipped = templates.get(req.name);
      if (!shipped) throw new Failure('profile does not exist');
      await createProfile(dir, req.name, shipped);
    }
    const manifest = JSON.parse((await readLayerFile(file))!);
    if (!fields(manifest)) throw invalid();
    const spec = fields(manifest.dsh) && fields(manifest.dsh.profile) ? manifest.dsh.profile : {};
    const selected = Object.hasOwn(spec, 'bundles') ? spec.bundles : [];
    if (!Array.isArray(selected) || selected.some((s) => typeof s !== 'string' || !s || /\p{Cc}/u.test(s)))
      throw invalid();
    const bundles = normalize(req.name, selected);
    if (!same(bundles, selected)) {
      spec.bundles = bundles;
      await publish(file, json(manifest));
    }
    const root = join(dir, 'cordis.yml'),
      anchor = await inspect(root);
    if (anchor && !anchor.isFile()) throw invalid();
    await publish(root, '[]\n');
    return { dir, bundles };
  } finally {
    await release();
  }
}
export function runtimeFor(selection: Selection) {
  const builtins = selection.bundles.filter(name => shippedBundles.has(name));
  for (const key of ['sdk-minimal', 'headless','acp','sdk']) if (same(builtins, templates.get(key)!)) return key;
  throw new Failure('profile runtime unavailable in this course');
}
