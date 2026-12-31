import { createHash } from 'node:crypto';
import { open, realpath, stat } from 'node:fs/promises';
import { homedir } from 'node:os';
import { basename, dirname, isAbsolute, join, relative, resolve, sep } from 'node:path';
import { configuredDshHome } from './deepseek-upload-index.js';
import { Failure } from './errors.js';
import type { Document, Rule } from './instruction-text.js';

export interface InstructionConfig {
  projectRootMarkers: string[];
  maxBytes: number;
  maxSourceBytes: number;
  instructionFileCandidates: string[];
  localInstructionFileCandidates: string[];
}
const validName = (s: string) => s && s !== '.' && s !== '..' && !/[\\/\0]/.test(s);
export function instructionConfig(fields: Record<string, unknown>): InstructionConfig {
  const invalid = () => new Failure('invalid_config');
  const names = (key: string, fallback: string[]) => {
    if (!Object.hasOwn(fields, key)) return fallback;
    const list = fields[key];
    if (!Array.isArray(list) || list.some((x) => typeof x !== 'string')) throw invalid();
    if (key === 'projectRootMarkers' && list.some((x) => !validName(x))) throw invalid();
    return list.filter(validName);
  };
  const { maxBytes, maxSourceBytes = 1_048_576 } = fields;
  if (
    typeof maxBytes !== 'number' ||
    !Number.isSafeInteger(maxBytes) ||
    typeof maxSourceBytes !== 'number' ||
    !Number.isSafeInteger(maxSourceBytes) ||
    maxSourceBytes <= 0
  )
    throw invalid();
  const config = {
    projectRootMarkers: names('projectRootMarkers', ['.git']),
    maxBytes,
    maxSourceBytes,
    instructionFileCandidates: names('instructionFileCandidates', ['AGENTS.md', 'CLAUDE.md']),
    localInstructionFileCandidates: names('localInstructionFileCandidates', ['AGENTS.local.md', 'CLAUDE.local.md']),
  };
  if (Object.keys(fields).some((key) => !Object.hasOwn(config, key))) throw invalid();
  return config;
}
export const local = (s: string) => s && !isAbsolute(s) && !s.includes('\0') && !s.split(sep).includes('..');
export const digest = (text: string) => createHash('sha1').update(text).digest('hex');
export const globalDir = 'user-global';
export const group = (dir: string) => (dir === 'agents-global' ? globalDir : dir);
export type Candidate = { dir: string; path: string; scope: string; base: string; absolute: string };
const absent = (error: unknown) => (error as NodeJS.ErrnoException)?.code === 'ENOENT';
export async function findRoot(cwd: string, markers: string[], signal: AbortSignal): Promise<string> {
  for (let dir = cwd; ; dir = dirname(dir)) {
    signal.throwIfAborted();
    for (const marker of markers) {
      try {
        await stat(join(dir, marker));
        return dir;
      } catch (error) {
        if (!absent(error)) throw new Failure('workspace_root_unavailable');
      }
    }
    if (dirname(dir) === dir) return cwd;
  }
}
export function chain(root: string, dir: string): string[] {
  const rel = relative(root, dir);
  if (rel && !local(rel)) return [];
  const path = [root];
  if (rel) for (const part of rel.split(sep)) path.push(join(path.at(-1)!, part));
  return path;
}
export function projectDir(root: string, target: string) {
  const dir = relative(root, target) || '.';
  return group(dir.split(sep)[0]) === globalDir ? '.' + sep + dir : dir;
}
export function candidates(root: string, dir: string, cfg: InstructionConfig): Candidate[] {
  return [...cfg.instructionFileCandidates, ...cfg.localInstructionFileCandidates].map((name) => ({
    dir,
    path: dir === '.' ? name : dir + sep + name,
    scope: dir + '\0' + name,
    base: root,
    absolute: join(root, dir, name),
  }));
}
export function baseDirs(root: string, cwd: string, cfg: InstructionConfig) {
  const homes: Candidate[] = [];
  function home(base: string | undefined, dir: string, display: string) {
    if (!base) return;
    const name = 'AGENTS.md';
    homes.push({ dir, path: display + '/' + name, scope: dir + '\0' + name, base, absolute: join(base, name) });
  }
  home(configuredDshHome(), globalDir, '$DSH_HOME');
  const agents = process.env.DSH_AGENTS_HOME;
  if (agents)
    home(
      agents === '~' ? homedir() : /^~[\\/]/.test(agents) ? join(homedir(), agents.slice(2)) : resolve(agents),
      'agents-global',
      '$DSH_AGENTS_HOME'
    );
  const groups = new Map([[globalDir, homes]]);
  for (const dir of chain(root, cwd)) {
    const name = projectDir(root, dir);
    groups.set(name, candidates(root, name, cfg));
  }
  return groups;
}
// 'absent' can withdraw a prior rule. A failed or oversized read cannot.
export async function probe(
  file: Candidate,
  limit: number,
  signal: AbortSignal
): Promise<Document | 'absent' | 'unavailable'> {
  let resolved: string;
  try {
    resolved = await realpath(file.absolute);
  } catch (error) {
    return absent(error) ? 'absent' : 'unavailable';
  }
  try {
    const root = await realpath(file.base);
    if (!local(relative(root, resolved))) return 'unavailable';
    const info = await stat(resolved);
    if (!info.isFile()) return 'absent';
    if (info.size > limit) return 'unavailable';
    const input = await open(resolved, 'r');
    try {
      const actual = await input.stat();
      if (!actual.isFile() || actual.dev !== info.dev || actual.ino !== info.ino) return 'unavailable';
      const chunks: Buffer[] = [];
      let left = limit;
      for (;;) {
        signal.throwIfAborted();
        const buf = Buffer.alloc(Math.min(65536, left + 1));
        const { bytesRead } = await input.read(buf);
        if (bytesRead > left) return 'unavailable';
        if (!bytesRead) break;
        left -= bytesRead;
        chunks.push(buf.subarray(0, bytesRead));
      }
      const body = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(Buffer.concat(chunks));
      const { dir, path, scope } = file;
      return { dir, path, scope, body, digest: digest(body), action: 'set' };
    } finally {
      await input.close();
    }
  } catch {
    signal.throwIfAborted();
    return 'unavailable';
  }
}
export function validRule(value: unknown): value is Rule {
  if (!value || typeof value !== 'object') return false;
  const { scope, path, digest, action } = value as Rule;
  if (typeof path !== 'string' || !local(path) || typeof scope !== 'string') return false;
  const [dir, name, ...extra] = scope.split('\0');
  if (!local(dir) || !validName(name) || extra.length || basename(path) !== name) return false;
  return action === 'remove'
    ? digest === undefined
    : (action === 'set' || action === 'replace') && typeof digest === 'string' && /^[a-f\d]{40}$/.test(digest);
}
