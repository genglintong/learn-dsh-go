import { constants, realpathSync, statSync, type BigIntStats } from 'node:fs';
import { open, lstat, link, mkdir, realpath, rename, unlink } from 'node:fs/promises';
import { randomUUID } from 'node:crypto';
import { dirname, isAbsolute, join, relative, resolve, sep } from 'node:path';
import { FileError } from './project-window.js';

export const denied = () => new FileError('FS_PERMISSION_DENIED', 'file access is outside the allowed project scope');
export const tooLarge = () => new FileError('FS_TOO_LARGE', 'file exceeds the local mutation budget');
export const tooBig = 16 << 20;
export type Info = BigIntStats | undefined;
export type Target = { cwd: string; path: string; info: Info };

export function sameVersion(a: Info, b: Info) {
  return sameContentsInfo(a, b) && a?.ctimeNs === b?.ctimeNs;
}

function sameContentsInfo(a: Info, b: Info) {
  if (!a || !b) return a === b;
  return a.dev === b.dev && a.ino === b.ino && a.mtimeNs === b.mtimeNs && a.size === b.size && a.mode === b.mode;
}

export function stale(verb: string, path: string, missing: boolean) {
  const reason = verb === 'write' && missing ? 'file no longer exists' : 'file changed since it was read';
  return new FileError('FS_STALE_VERSION', 'cannot ' + verb + ' "' + path + '": ' + reason + ' — re-read the file, then retry');
}

async function stat(path: string) {
  try { return await lstat(path, { bigint: true }); }
  catch (e) {
    if ((e as NodeJS.ErrnoException).code === 'ENOENT') return undefined;
    throw denied();
  }
}

// Reject aliases in every present component. No path from the model is used
// as a temp name. The initial spelling and publication are checked separately.
export function projectPath(cwd: string, file: string) {
  if (!isAbsolute(cwd) || /[\0\r\n]/.test(file) || file.split(sep).includes('..')) throw denied();
  const path = resolve(cwd, file);
  const rel = relative(cwd, path);
  if (isAbsolute(rel) || rel === '..' || rel.startsWith('..' + sep)) throw denied();
  return path;
}

export type ProjectAccess = { cwd:string; readOnly:boolean; additional?: readonly string[] };

// Only explicit grants enable a leading parent traversal. Do not normalize
// away an intervening symlink. target checks the physical path again at use.
export function projectGrant({cwd,additional}:ProjectAccess, file:string){
  if(!additional?.length)return {cwd,path:projectPath(cwd,file)};
  if(!isAbsolute(cwd)||/[\0\r\n]/.test(file))throw denied();
  let named=isAbsolute(file);
  for(const part of file.split(process.platform==='win32'?/[\\/]/:sep)){
    if(!part||part==='.')continue;
    if(part==='..'){if(named)throw denied()}
    else named=true;
  }
  const roots=additional.map(raw=>{
    try {
      const path=realpathSync.native(raw);
      if(isAbsolute(raw)&&relative(raw,path)===''&&statSync(path).isDirectory())return path;
    }catch{/* A missing grant cannot be used. */}
    throw denied();
  });
  const path=resolve(cwd,file);
  try{return {cwd,path:projectPath(cwd,file)}}catch(error){
    for(const root of roots){
      const rel=relative(root,path);
      if(!isAbsolute(rel)&&rel!=='..'&&!rel.startsWith('..'+sep))return {cwd:root,path:projectPath(root,path)};
    }
    throw error;
  }
}

export async function target(cwd: string, file: string): Promise<Target> {
  const path = projectPath(cwd, file), rel = relative(cwd, path);
  if (await realpath(cwd) !== cwd) throw denied();
  let prefix = cwd;
  for (const piece of rel.split(sep)) {
    prefix = join(prefix, piece);
    const info = await stat(prefix);
    if (!info) return { cwd, path, info: undefined };
    if (info.isSymbolicLink()) throw denied();
    if (prefix === path) return { cwd, path, info };
    if (!info.isDirectory()) throw new FileError('FS_NOT_FOUND', 'a parent path segment is not a directory');
  }
  throw denied();
}

export async function* chunks(t: Target, signal: AbortSignal, threshold: number) {
  const handle = await open(t.path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  try {
    const info = await handle.stat({ bigint: true });
    if (!info.isFile() || !sameVersion(info, t.info) || await realpath(t.path) !== t.path) throw denied();
    const buf = Buffer.allocUnsafe(info.size < Math.min(threshold, 10 << 20) ? Number(info.size) + 1 : 64 << 10);
    for (;;) {
      signal.throwIfAborted();
      const { bytesRead } = await handle.read(buf, 0, buf.length);
      if (!bytesRead) return;
      yield buf.subarray(0, bytesRead);
    }
  } finally { await handle.close(); }
}

export async function readOriginal(t: Target, signal: AbortSignal, max: number, verb: string) {
  if (!t.info || t.info.size > max) throw tooLarge();
  const parts: Buffer[] = [];
  let bytes = 0;
  for await (const part of chunks(t, signal, 0)) {
    bytes += part.length;
    if (bytes > max) throw tooLarge();
    parts.push(Buffer.from(part));
  }
  const data = Buffer.concat(parts);
  const reason = 'cannot ' + verb + ' "' + t.path + '": ';
  if (data.includes(0)) throw new FileError('FS_NOT_TEXT', reason + 'binary file');
  try { return new TextDecoder('utf-8', { fatal: true }).decode(data); }
  catch { throw new FileError('FS_NOT_TEXT', reason + 'invalid UTF-8 text'); }
}

// Serialise mutations across the server, even when separate sessions have
// observed the same revision. A rejected operation cannot poison the queue.
export class ProjectStore {
  private tail = Promise.resolve();
  async mutate<T>(f: () => Promise<T>): Promise<T> {
    const task = this.tail.then(f);
    this.tail = task.then(() => {}, () => {});
    return task;
  }
}

async function ensureParent(t: Target) {
  const parent = dirname(t.path);
  let path = t.cwd;
  for (const part of relative(t.cwd, parent).split(sep)) {
    if (!part) continue;
    path = join(path, part);
    if (!await stat(path)) {
      try { await mkdir(path, { mode: 0o755 }); }
      catch (e) { if ((e as NodeJS.ErrnoException).code !== 'EEXIST') throw e; }
    }
    if (!(await stat(path))?.isDirectory() || await realpath(path) !== path) throw denied();
  }
  return parent;
}

export async function publish(t: Target, text: string, signal: AbortSignal, verb: string, inherit = t.info) {
  signal.throwIfAborted();
  const parent = await ensureParent(t);
  const tmp = join(parent, '.dsh-' + randomUUID() + '.tmp');
  const out = await open(tmp, constants.O_CREAT | constants.O_EXCL | constants.O_WRONLY | constants.O_NOFOLLOW, 0o600);
  let cleanup = true;
  try {
    let written: BigIntStats;
    try {
      if (await realpath(tmp) !== tmp) throw denied();
      await out.writeFile(text, { encoding: 'utf8', signal });
      if (inherit) await out.chmod(Number(inherit.mode) & 0o777);
      await out.sync();
      written = await out.stat({ bigint: true });
    } finally { await out.close(); }
    const current = await target(t.cwd, t.path);
    if (!sameVersion(current.info, t.info)) throw stale(verb, t.path, !current.info);
    if (!sameVersion(written, await stat(tmp)) || await realpath(parent) !== parent) throw denied();
    signal.throwIfAborted();
    if (t.info) {
      await rename(tmp, t.path);
      cleanup = false;
    } else {
      try { await link(tmp, t.path); }
      catch (err) {
        if ((err as NodeJS.ErrnoException).code === 'EEXIST') throw stale(verb, t.path, false);
        throw err;
      }
    }
    // Capture the version after the final link count change.
    if (cleanup) {
      await unlink(tmp);
      cleanup = false;
    }
    const final = await stat(t.path);
    if (!final || !sameContentsInfo(written, final)) throw stale(verb, t.path, !final);
    return final;
  } finally {
    if (cleanup && await realpath(parent).catch(() => '') === parent) await unlink(tmp).catch(() => {});
  }
}
