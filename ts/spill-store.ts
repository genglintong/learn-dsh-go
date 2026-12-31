import { createHash, randomBytes } from 'node:crypto';
import { mkdir, mkdtemp, realpath, open, lstat, unlink, readdir, rmdir } from 'node:fs/promises';
import { isAbsolute, resolve, dirname, basename, join } from 'node:path';
import { tmpdir } from 'node:os';
import { Failure } from './errors.js';

export const retrievalHint = 'Use read with offset/limit, or grep this path to search within it.';
export type SpillConfig = { enabled?: boolean; root?: string; days?: number; tokens?: number };
export function addSpill(cfg: SpillConfig, id: string, fields: Record<string, unknown>) {
  const invalid = () => new Failure('invalid_config');
  if (id === 'spill-policy') {
    const n = fields.maxInlineTokens;
    if (Object.keys(fields).length === 0) return;
    if (Object.keys(fields).length !== 1 || typeof n !== 'number' || !Number.isSafeInteger(n) || n < 0)
      throw invalid();
    cfg.tokens = n;
    return;
  }
  const root = fields.root;
  if (
    Object.keys(fields).some((k) => k !== 'root' && k !== 'cleanupPeriodDays') ||
    (root !== undefined && (typeof root !== 'string' || !root.trim() || root.includes('\0')))
  )
    throw invalid();
  const days = fields.cleanupPeriodDays === undefined ? 30 : fields.cleanupPeriodDays;
  if (typeof days !== 'number' || !Number.isSafeInteger(days) || days < 0 || days > 100000000) throw invalid();
  Object.assign(cfg, { enabled: true, root, days });
}

export function segment(input: string) {
  if (!input) return '~';
  if (input === '.' || input === '..') return '~002E'.repeat(input.length);
  return input.replace(
    /[^A-Za-z0-9._-]/g,
    (ch) => '~' + ch.charCodeAt(0).toString(16).toUpperCase().padStart(4, '0')
  );
}
const bucket = (id: string) => 'session-' + createHash('sha256').update(id).digest('hex').slice(0, 12);
const filename = /^[0-9a-f]{12}-[a-zA-Z0-9.~_-]+$/;
const owned = (s: { uid: number }) => !!process.geteuid && s.uid === process.geteuid();
async function privateDirectory(path: string) {
  try {
    const st = await lstat(path);
    return st.isDirectory() && owned(st) && !(st.mode & 0o022) && (await realpath(path)) === path;
  } catch {
    return false;
  }
}
async function protectedDirectory(path: string) {
  if (!(await privateDirectory(path))) return false;
  let child = path;
  while (dirname(child) !== child) {
    const parent = dirname(child),
      st = await lstat(parent);
    if (!st.isDirectory()) return false;
    if (st.mode & 0o022 && (!(st.mode & 0o1000) || !owned(await lstat(child)))) return false;
    child = parent;
  }
  return true;
}

// Only the explicitly configured archive and files shaped like ours.
async function sweep(root: string, cutoff: number) {
  if (!(await protectedDirectory(root))) return;
  for (const name of await readdir(root)) {
    if (!/^session-[0-9a-f]{12}$/.test(name)) continue;
    const dir = join(root, name);
    if (!(await privateDirectory(dir))) continue;
    for (const file of await readdir(dir)) {
      if (!filename.test(file)) continue;
      const dest = join(dir, file);
      const info = await lstat(dest).catch(() => undefined);
      if (info?.isFile() && owned(info) && info.mtimeMs < cutoff) await unlink(dest).catch(() => {});
    }
    await rmdir(dir).catch(() => {});
  }
}

export class SpillStore {
  private path?: Promise<string>;
  constructor(readonly config: SpillConfig) {}
  start() {
    return (this.path ??= this.initialize().catch(() => ''));
  }
  private async initialize() {
    if (!this.config.root) return mkdtemp(join(await realpath(tmpdir()), 'dsh-spill-'));
    const root = resolve(this.config.root);
    if (this.config.days) await sweep(root, Date.now() - this.config.days * 86400000).catch(() => {});
    return root;
  }

  async readDirectory(owner: string, path: string) {
    if (!owner || !isAbsolute(path) || resolve(path) !== path || !filename.test(basename(path))) return;
    const root = await this.start();
    if (!root) return;
    const dir = join(root, bucket(owner));
    if (dir !== dirname(path) || !(await privateDirectory(root)) || !(await privateDirectory(dir))) return;
    const info = await lstat(path).catch(() => undefined);
    if (info?.isFile() && owned(info) && !(info.mode & 0o022)) return dir;
  }

  async save(owner: string, name: string, content: string) {
    const root = await this.start();
    if (!root || !owner) return;
    const dir = join(root, bucket(owner));
    const path = join(dir, randomBytes(6).toString('hex') + '-' + segment(name));
    for (let retry = 0; retry < 2; retry++) {
      try {
        await mkdir(root, { recursive: true, mode: 0o700 });
        if (!(await privateDirectory(root))) return;
        await mkdir(dir, { recursive: true, mode: 0o700 });
        if (!(await privateDirectory(dir))) return;
        const handle = await open(path, 'wx', 0o600);
        try {
          try {
            await handle.writeFile(content);
          } finally {
            await handle.close();
          }
        } catch {
          await unlink(path).catch(() => {});
          return;
        }
        return { locator: path, bytes: Buffer.byteLength(content) };
      } catch (error) {
        if ((error as NodeJS.ErrnoException).code !== 'ENOENT') return;
      }
    }
  }
}
