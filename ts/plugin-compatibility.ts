import { createRequire } from 'node:module';
import { lstatSync, readFileSync } from 'node:fs';
import { mkdir } from 'node:fs/promises';
import { release } from 'node:os';
import { join } from 'node:path';
import { fields, type Fields } from './profile-document.js';
import { writerLock } from './pid-lock.js';
import { publish } from './atomic-write.js';
import { Failure } from './errors.js';

const semver = createRequire(import.meta.url)('semver') as {
  valid(value: string): string | null;
  parse(value: string): { version: string; build: string[] } | null;
  satisfies(value: string, range: string, opts: { includePrerelease: true }): boolean;
};
const invalid = () => new Failure('plugin-manager/invalid-manifest');
export const getDshRuntimeVersion = () => '0.2.3-alpha.3';
export const compatibilityFile = 'compatibility.json';

const hosts = new Set([
  'aix',
  'android',
  'darwin',
  'freebsd',
  'haiku',
  'linux',
  'openbsd',
  'sunos',
  'win32',
  'cygwin',
  'netbsd',
  'wsl',
]);
export class UnsupportedBundlePlatformError extends Failure {}
export function assertBundlePlatform(
  allowed: unknown,
  platform: string,
  facts: { env?: NodeJS.ProcessEnv; osRelease?: string } = {}
) {
  if (allowed === undefined) return;
  if (!Array.isArray(allowed) || !allowed.length || !allowed.every((v) => typeof v === 'string' && hosts.has(v)))
    throw invalid();
  const env = facts.env ?? process.env;
  const wsl =
    platform === 'linux' &&
    !!(env.WSL_DISTRO_NAME || env.WSL_INTEROP || /microsoft/i.test(facts.osRelease ?? release()));
  if (!allowed.includes(platform) && !(allowed.includes('wsl') && wsl))
    throw new UnsupportedBundlePlatformError('unsupported-platform');
}

type Rules = Record<string, string[]>;
type Status = { exemptions: Rules; warnings: string[]; rewritable: boolean };
function requirement(version: string, range: unknown) {
  if (typeof range !== 'string') throw invalid();
  return (
    range.length <= 8192 && range.trim().length > 0 && semver.satisfies(version, range, { includePrerelease: true })
  );
}
function unmet(data: Fields, current: string) {
  const out: Record<string, string> = {};
  if (Object.hasOwn(data, 'engines')) {
    const e = data.engines;
    if (!fields(e)) throw invalid();
    if (Object.hasOwn(e, 'dsh')) {
      if (!requirement(current, e.dsh)) out['engines.dsh'] = String(e.dsh);
      return out;
    }
  }
  if (Object.hasOwn(data, 'peerDependencies')) {
    if (!fields(data.peerDependencies)) throw invalid();
    for (const [key, value] of Object.entries(data.peerDependencies)) {
      if (typeof value !== 'string') throw invalid();
      if (key !== '@deepseek-ai/dsh' && !key.startsWith('@deepseek-ai/dsh-')) continue;
      if (!['workspace:*', 'workspace:^', 'workspace:~'].includes(value) && !requirement(current, value))
        out[key] = value;
    }
  }
  return out;
}
export function evaluatePluginCompatibility(
  input: unknown,
  rules: Rules = {},
  runtimeVersion = getDshRuntimeVersion()
) {
  if (!semver.valid(runtimeVersion) || !fields(input)) throw invalid();
  const requirements = unmet(input, runtimeVersion);
  if (!Object.keys(requirements).length) return;
  const { name, version } = input;
  if (typeof name !== 'string' || !name.trim() || typeof version !== 'string' || !version.trim()) throw invalid();
  const key = name + '@' + version;
  return {
    name,
    version,
    runtimeVersion,
    requirements,
    exempted: Object.hasOwn(rules, key) && rules[key].includes(runtimeVersion),
  };
}
function exact(v: unknown): v is string {
  if (typeof v !== 'string') return false;
  const p = semver.parse(v);
  return !!p && v === p.version + (p.build.length ? '+' + p.build.join('.') : '');
}
const named = /^(?:@[a-z0-9][a-z0-9._-]*\/)?[a-z0-9][a-z0-9._-]*$/;
export function validatePluginVersionExemption(key: string, v: string) {
  const i = key.lastIndexOf('@');
  if (i <= 0 || !named.test(key.slice(0, i)) || !exact(key.slice(i + 1)) || !exact(v)) throw invalid();
}
export function readProfileCompatibility(dir: string): Status {
  const path = join(dir, compatibilityFile);
  const result: Status = { exemptions: {}, warnings: [], rewritable: true };
  const warn = () => {
    result.rewritable = false;
    result.warnings.push('invalid version exemption');
  };
  try {
    const st = lstatSync(path, { throwIfNoEntry: false });
    if (!st) return result;
    if (!st.isFile() || st.size > 1 << 20) throw invalid();
    const raw: unknown = JSON.parse(readFileSync(path, 'utf8'));
    if (!fields(raw)) throw invalid();
    for (const [key, versions] of Object.entries(raw)) {
      try {
        validatePluginVersionExemption(key, getDshRuntimeVersion());
        if (!Array.isArray(versions) || !versions.every(exact)) throw invalid();
        result.exemptions[key] = versions;
      } catch {
        warn();
      }
    }
  } catch {
    warn();
  }
  return result;
}
export const readProfileVersionExemptions = (dir: string) => readProfileCompatibility(dir).exemptions;
export async function setProfileVersionExemption(
  dir: string,
  key: string,
  v: string,
  on: boolean,
  acceptRisk: boolean
) {
  validatePluginVersionExemption(key, v);
  if (on && (!acceptRisk || v !== getDshRuntimeVersion())) throw invalid();
  await mkdir(dir, { recursive: true, mode: 0o700 });
  const path = join(dir, compatibilityFile);
  const done = await writerLock(path + '.lock', new AbortController().signal, 'FILE_LOCK_TIMEOUT');
  try {
    const { exemptions, rewritable } = readProfileCompatibility(dir);
    if (!rewritable) throw invalid();
    const list = exemptions[key] ?? [];
    if (on) exemptions[key] = [...new Set([...list, v])];
    else {
      const kept = list.filter((x) => x !== v);
      if (!kept.length) delete exemptions[key];
      else exemptions[key] = kept;
    }
    await publish(path, JSON.stringify(exemptions, null, 2) + '\n');
  } finally {
    await done();
  }
}
