import { randomUUID } from 'node:crypto';
import { open, readFile, realpath, rename, rm, stat } from 'node:fs/promises';
import { homedir } from 'node:os';
import { isAbsolute, join, resolve } from 'node:path';
import { Failure } from './errors.js';
import type { UserMessage } from './sdk-recover.js';

export type DirectoryState = { origin: string; current: string; reported?: string; reportedSeq?: number; identityStale?: boolean; policy?: string; notices: UserMessage[] };

export function validDirectory(path: unknown): path is string {
  return typeof path === 'string' && isAbsolute(path) && !path.includes('\x00');
}

export async function loadOrigin(directory: string, cwd: string, resume: boolean, materialized: boolean): Promise<string> {
  const header = join(directory, 'origin.json');
  let contents: string | undefined;
  try {
    contents = await readFile(header, 'utf8');
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code !== 'ENOENT') throw new Failure('session_io');
  }
  if (resume && !materialized && contents === undefined) throw new Failure('unknown_session');
  if (!resume && (materialized || contents !== undefined)) throw new Failure('session_already_exists');
  if (contents !== undefined) {
    try {
      const origin: unknown = JSON.parse(contents);
      if (validDirectory(origin)) return origin;
    } catch { /* An incomplete or invalid header is corrupt. */ }
    throw new Failure('session_corrupt');
  }
  const original = resolve(cwd);
  const origin = await realpath(original).catch(() => original);
  const temp = header + '.' + randomUUID();
  try {
    const file = await open(temp, 'wx', 0o600);
    try {
      await file.writeFile(JSON.stringify(origin) + '\n');
      await file.sync();
    } finally { await file.close(); }
    await rename(temp, header);
  } catch {
    throw new Failure('session_io');
  } finally { await rm(temp, { force: true }).catch(() => {}); }
  return origin;
}

export async function canonicalDirectory(path: string, base: string): Promise<string | undefined> {
  if (!path.trim()) return;
  if (path === '~' || path.startsWith('~/') || process.platform === 'win32' && path.startsWith('~\\')) {
    path = homedir() + path.slice(1);
  }
  // POSIX follows a symlink before walking back through its parent.
  const spelling = process.platform === 'win32' ? resolve(base, path) : isAbsolute(path) ? path : base + '/' + path;
  try {
    const target = await realpath(spelling);
    if ((await stat(target)).isDirectory()) return target;
  } catch { /* Missing and inaccessible destinations are unusable. */ }
}

export const initialDirectory = (origin: string): DirectoryState => ({ origin, current: origin, notices: [] });
export const directorySection = (cwd: string) => ({
  name: 'working-directory:current',
  text: `Current working directory: ${JSON.stringify(cwd)}.`,
});

export function directoryContext(cwd: string, replaces: boolean, id: string, identity?: string, policy: {name:string;text:string}[] = []): UserMessage {
  const sections = [directorySection(cwd), ...policy];
  if (identity) sections.push({ name: 'subagent:identity', text: identity });
  const intro = replaces
    ? 'The following information describes your current session. It replaces earlier versions of this context, including any retained in conversation summaries.'
    : 'The following information describes your current session:';
  const body = sections.map(s => s.text).join('\n\n').replace(/<\/system-reminder\s*>/gi, tag => '<\\' + tag.slice(1));
  return {
    id, role: 'user',
    content: [{ type: 'text', text: `<system-reminder>\n${intro}\n\n${body}\n</system-reminder>` }],
    source: { kind: 'runtime-context', form: 'snapshot', sections },
  };
}
