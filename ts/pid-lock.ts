import { createHash } from 'node:crypto';
import { constants } from 'node:fs';
import { lstat, mkdir, open, unlink, writeFile } from 'node:fs/promises';
import { dirname } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { Failure } from './errors.js';
const errno = (error: unknown) => (error as NodeJS.ErrnoException | null)?.code;
export async function readSmallFile(path: string, limit: number, code = 'files_api'): Promise<string | undefined> {
  let file;
  try {
    file = await open(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  } catch (error) {
    if (errno(error) === 'ENOENT') return;
    throw error;
  }
  try {
    const info = await file.stat();
    if (!info.isFile() || info.size > limit) throw new Failure(code);
    const contents = await file.readFile();
    if (contents.length > limit) throw new Failure(code);
    return contents.toString('utf8');
  } finally {
    await file.close();
  }
}

function holderExited(record: string): boolean {
  if (!/^\d+\n$/.test(record)) return false;
  const pid = Number(record.trim());
  if (!pid || pid > 0x7fffffff || pid === process.pid) return false;
  try {
    process.kill(pid, 0);
  } catch (error) {
    return errno(error) === 'ESRCH';
  }
  return false;
}

const readOwner = (path: string) => readSmallFile(path, 64).catch(() => undefined);

async function takeOver(path: string, owner: string): Promise<boolean> {
  const record = await readOwner(path);
  if (!record || !holderExited(record)) return false;
  const claim = path + '.takeover-' + createHash('sha256').update(record).digest('hex').slice(0, 16);
  try {
    await writeFile(claim, owner, { flag: 'wx', mode: 0o600 });
  } catch (error) {
    if (errno(error) === 'EEXIST' || errno(error) === 'EPERM') return false;
    throw error;
  }
  try {
    if ((await readOwner(path)) !== record || !holderExited(record)) return false;
    return await unlink(path).then(
      () => true,
      () => false
    );
  } finally {
    await unlink(claim).catch(() => {});
  }
}

export async function writerLock(
  path: string,
  signal: AbortSignal,
  timeoutCode = 'files_api'
): Promise<() => Promise<void>> {
  await mkdir(dirname(path), { recursive: true, mode: 0o700 });
  const owner = `${process.pid}\n`;
  const deadline = performance.now() + 2000;
  for (let wait = 20; ; wait = Math.min(wait * 2, 200)) {
    signal.throwIfAborted();
    try {
      await writeFile(path, owner, { flag: 'wx', mode: 0o600 });
      let released = false;
      return async () => {
        // The same process may have acquired this path again.
        if (released) return;
        released = true;
        if ((await readOwner(path)) === owner) await unlink(path);
      };
    } catch (error) {
      if (errno(error) !== 'EEXIST' && (errno(error) !== 'EPERM' || !(await lstat(path).catch(() => undefined))))
        throw error;
    }
    if (await takeOver(path, owner)) continue;
    if (performance.now() >= deadline) throw new Failure(timeoutCode);
    await delay(wait, undefined, { signal });
  }
}
