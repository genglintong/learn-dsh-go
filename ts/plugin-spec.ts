import { homedir } from 'node:os';
import { isAbsolute, resolve } from 'node:path';
import { Failure } from './errors.js';
export const packagePattern = /^(?:@[a-z0-9][a-z0-9._~-]*\/)?[a-z0-9][a-z0-9._~-]*$/;
const shortHosts = new Map([
  ['github', 'github.com'],
  ['gitlab', 'gitlab.com'],
  ['gist', 'gist.github.com'],
  ['bitbucket', 'bitbucket.org'],
]);
const archive = /\.(?:tgz|tar\.gz)(?:#.*)?$/i;
const http = /^https?:\/\//i;
const webUser = /^((?:git\+)?https?:\/\/)[^/]*@/i;
const git = /^(?:git(?:\+[a-z]+)?:\/\/|git@[^:]+:|https?:\/\/[^/]+\/[^/]+\/[^/#]+(?:#.*)?$)/i;
const invalid = () => new Failure('plugin-manager/invalid-spec');
export type Spec =
  | { kind: 'registry'; spec: string; name: string; range?: string }
  | { kind: 'path'; spec: string; path: string }
  | { kind: 'git'; spec: string; host: string }
  | { kind: 'tarball'; spec: string; path?: string; host?: string };
function shortHost(raw: string) {
  const index = raw.indexOf(':');
  return index < 0 ? undefined : shortHosts.get(raw.slice(0, index).toLowerCase());
}
export function parseInstallSpec(input: string): Spec {
  const spec = input.trim();
  if (!spec || /[\r\n\0]/.test(spec) || webUser.test(spec)) throw invalid();
  const path = spec.replace(/^(?:file|link):/, '');
  if (path !== spec || isAbsolute(path)) {
    if (!isAbsolute(path)) throw invalid();
    return archive.test(path) ? { kind: 'tarball', spec, path } : { kind: 'path', spec, path };
  }
  const shorthand = shortHost(spec);
  const repository = !!shorthand || git.test(spec);
  const tar = archive.test(spec);
  if ((repository && !tar) || http.test(spec)) {
    if (!tar && !repository) throw invalid();
    const host = shorthand ?? /^git@([^:]+):/i.exec(spec)?.[1]?.toLowerCase();
    if (host) return { kind: 'git', spec, host };
    try {
      const url = new URL(spec.replace(/^git\+/i, ''));
      if (url.password || !url.host) throw invalid();
      return tar
        ? { kind: 'tarball', spec, host: url.host.toLowerCase() }
        : { kind: 'git', spec, host: url.host.toLowerCase() };
    } catch {
      throw invalid();
    }
  }
  const at = spec.indexOf('@', 1);
  const name = at < 0 ? spec : spec.slice(0, at);
  if (name.length > 214 || !packagePattern.test(name) || at === spec.length - 1) throw invalid();
  return { kind: 'registry', spec, name, ...(at < 0 ? {} : { range: spec.slice(at + 1) }) };
}
export function pinnedGitOrigin(spec: string): string | undefined {
  let source: Spec;
  try {
    source = parseInstallSpec(spec);
  } catch {
    return;
  }
  if (source.kind !== 'git') return;
  const hash = source.spec.indexOf('#');
  if (hash < 0) return;
  let pinned = false,
    sub: string | undefined;
  for (const part of source.spec.slice(hash + 1).split('&')) {
    if (sub === undefined && part.startsWith('path:')) sub = part.slice(5).replace(/^\/+|\/+$/g, '');
    else if (!pinned && /^[a-f0-9]{40}$/i.test(part)) pinned = true;
    else return;
  }
  if (!pinned) return;
  let value = source.spec.slice(0, hash);
  if (shortHost(value) || /^git@/i.test(value)) value = source.host + '/' + value.slice(value.indexOf(':') + 1);
  else
    value = value
      .slice(value.indexOf('://') + 3)
      .replace(/^[^@/]+@/, '')
      .replace(/^[^/]+/, (host) => host.toLowerCase());
  return value.replace(/\/+$/, '').replace(/\.git$/i, '') + '#' + (sub ?? '');
}
export function dependencySpec(name: string, value: string, dir: string, actual = name) {
  const local = /^(file|link):(.*)$/s.exec(value);
  let spec: string;
  if (local)
    spec =
      local[1] +
      ':' +
      resolve(
        dir,
        local[2].replace(/^~(?=$|[\\/])/, () => homedir())
      );
  else if (/^(?!(?:npm|jsr|workspace|catalog):)[a-z][a-z0-9+.-]*:|^[^@/:\s]+@[^:/\s]+:/i.test(value))
    spec = value.replace(webUser, '$1');
  else return name + '@' + value;
  return name === actual ? spec : name + '@' + spec;
}

export type Registry = string | null;
export type Registries = { registry: Registry; fallbackRegistries: string[]; resolved: Registry };
export const officialRegistry = 'https://registry.npmjs.org/';
export function normalizeRegistry(raw: string) {
  try {
    const u = new URL(raw);
    if (
      !['http:', 'https:'].includes(u.protocol) ||
      u.username ||
      u.password ||
      u.href.includes('?') ||
      u.href.includes('#')
    )
      throw invalid();
    if (!u.pathname.endsWith('/')) u.pathname += '/';
    return u.href;
  } catch {
    throw new Failure('plugin-manager/invalid-registry');
  }
}
export function registryPlan(requested: Registry | undefined, config: Registries): Registry[] {
  const home = config.resolved === null ? null : normalizeRegistry(config.resolved);
  const mirrors = config.fallbackRegistries.map(normalizeRegistry);
  const isPublic = home !== null && (home === officialRegistry || mirrors.includes(home));
  const normalize = (raw: Registry) => (raw === null ? null : normalizeRegistry(raw));
  const first = normalize(requested === undefined ? config.registry : requested);
  const key = first ?? home;
  if (!isPublic && key === home) return [first];
  const options = new Map<Registry, Registry>();
  for (const entry of [config.registry, ...mirrors]) {
    if (entry === null && !isPublic) continue;
    const value = normalize(entry);
    if (!options.has(value ?? home)) options.set(value ?? home, value);
  }
  if (!options.delete(key)) return [first];
  return [first, ...options.values()];
}
const kinds = [
  ['build-blocked', /ERR_PNPM_IGNORED_BUILDS|Ignored build scripts|ERR_PNPM_GIT_DEP_PREPARE_NOT_ALLOWED/],
  ['not-found', /ERR_PNPM_FETCH_404|\bE404\b|404 Not Found|Not Found - GET/],
  ['no-matching-version', /ERR_PNPM_NO_MATCHING_VERSION|\bETARGET\b|No matching version/],
  ['disk-full', /\bENOSPC\b|no space left on device/i],
  ['permission', /\bEACCES\b|\bEPERM\b|permission denied/i],
  ['integrity', /ERR_PNPM_TARBALL_INTEGRITY|ERR_PNPM_BAD_TARBALL_SIZE|\bEINTEGRITY\b/],
  ['unknown', /The requested URL returned error: 40[134]\b/],
  [
    'network',
    /\b(?:ENOTFOUND|ECONNRESET|ETIMEDOUT|ECONNREFUSED|EAI_AGAIN|FETCH_ERROR)\b|ERR_PNPM_META_FETCH_FAIL|ERR_PNPM_FETCH_5\d\d|ERR_PNPM_FETCH_TIMEOUT|socket hang up|Could not resolve host|unable to access/,
  ],
] as const;
export function classifyInstallFailure({
  log,
  cause,
  timedOut,
}: {
  log: string;
  cause?: unknown;
  timedOut?: boolean;
}) {
  if (timedOut) return 'timeout';
  if ((cause as NodeJS.ErrnoException | undefined)?.code === 'ENOENT') return 'pnpm-missing';
  return kinds.find(([, pattern]) => pattern.test(log))?.[0] ?? 'unknown';
}
export function attributeFailure(kind: string, log: string, spec: Spec) {
  if (!['network', 'timeout', 'not-found', 'no-matching-version'].includes(kind)) return 'other';
  const host = spec.kind === 'tarball' || spec.kind === 'git' ? spec.host?.toLowerCase() : undefined;
  if (
    host &&
    log
      .split('\n')
      .some(
        (s) =>
          /ERR_|ERROR|\berror\b|fatal:|Could not resolve|unable to access|ssh:|\bE[A-Z]{4,}\b/.test(s) &&
          s.toLowerCase().includes(host)
      )
  )
    return 'spec-host';
  return 'registry';
}
