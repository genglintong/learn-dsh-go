import { constants } from 'node:fs';
import { lstat, mkdir, open } from 'node:fs/promises';
import { constants as osConstants } from 'node:os';
import { join, toNamespacedPath } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import type koffi from 'koffi';
import { Failure } from './errors.js';

type Release = () => Promise<void>;
type Acquire = (path: string, exclusive: boolean) => Promise<Release>;

export const sdkSessionDirectory = (root: string, id: string) => join(root, '.sdk', id);

class ReplacedLock extends Error {}

function unixBinding(native: typeof koffi): Acquire {
  const flock = native.load(null).func('int flock(int fd, int operation)');
  const shared = 1, exclusiveLock = 2, nonblocking = 4;
  return async (path, exclusive) => {
    const file = await open(path, constants.O_CREAT | constants.O_RDWR | constants.O_NONBLOCK | constants.O_NOFOLLOW, 0o600);
    try {
      if (flock(file.fd, (exclusive ? exclusiveLock : shared) | nonblocking) !== 0) {
        const errno = native.errno();
        const { EAGAIN, EWOULDBLOCK } = osConstants.errno;
        throw new Failure(errno === EAGAIN || errno === EWOULDBLOCK ? 'session_already_open' : 'session_io');
      }
      const locked = await file.stat({ bigint: true });
      const current = await lstat(path, { bigint: true }).catch(error => {
        if (error.code === 'ENOENT') throw new ReplacedLock();
        throw error;
      });
      if (!locked.isFile() || !current.isFile()) throw new Failure('session_io');
      if (locked.dev !== current.dev || locked.ino !== current.ino) throw new ReplacedLock();
      return () => file.close();
    } catch (error) {
      await file.close();
      throw error;
    }
  };
}

function windowsBinding(native: typeof koffi): Acquire {
  const kernel = native.load('kernel32.dll');
  const overlapped = native.struct({
    internal: 'uintptr_t', internalHigh: 'uintptr_t', offset: 'uint32', offsetHigh: 'uint32', event: 'void *',
  });
  const position = native.pointer(overlapped);
  const create = kernel.func('__stdcall', 'CreateFileW', 'intptr_t',
    ['str16', 'uint32', 'uint32', 'void *', 'uint32', 'uint32', 'intptr_t']);
  const lock = kernel.func('__stdcall', 'LockFileEx', 'int', ['intptr_t', 'uint32', 'uint32', 'uint32', 'uint32', position]);
  const unlock = kernel.func('__stdcall', 'UnlockFileEx', 'int', ['intptr_t', 'uint32', 'uint32', 'uint32', position]);
  const close = kernel.func('__stdcall', 'CloseHandle', 'int', ['intptr_t']);
  const lastError = kernel.func('__stdcall', 'GetLastError', 'uint32', []);

  return async (path, exclusive) => {
    const readWriteAccess = 0xc0000000, shareReadWrite = 3, openAlways = 4, normal = 0x80;
    const handle = create(toNamespacedPath(path), readWriteAccess, shareReadWrite, null, openAlways, normal, 0);
    if (handle === -1 || handle === -1n) throw new Failure('session_io');
    // Match the Go lock on byte zero. The open handle prevents the path from being replaced.
    const failImmediately = 1, exclusiveLock = 2, lockViolation = 33;
    const start = { internal: 0, internalHigh: 0, offset: 0, offsetHigh: 0, event: null };
    if (!lock(handle, exclusive ? failImmediately | exclusiveLock : failImmediately, 0, 1, 0, start)) {
      const code = lastError();
      close(handle);
      throw new Failure(code === lockViolation ? 'session_already_open' : 'session_io');
    }
    return async () => {
      unlock(handle, 0, 1, 0, start);
      close(handle);
    };
  };
}

let binding: Promise<Acquire> | undefined;

export async function acquireFileLock(path: string, exclusive: boolean): Promise<Release> {
  return acquire(path, exclusive, false);
}

// Only native session writers retry identity changes. A competing flock
// holder is a different condition and must be reported immediately.
export async function acquireSessionLease(path: string): Promise<Release> {
  return acquire(path, true, true);
}

async function acquire(path: string, exclusive: boolean, session: boolean): Promise<Release> {
  try {
    binding ??= import('koffi').then(({ default: native }) => (
      process.platform === 'win32' ? windowsBinding(native) : unixBinding(native)
    ));
    const lock = await binding;
    for (let attempt = 0; attempt < 3; attempt++) {
      try { return await lock(path, exclusive); }
      catch (error) {
        if (!session || !(error instanceof ReplacedLock)) throw error;
      }
    }
    throw new Failure('session_already_open');
  } catch (error) {
    if (error instanceof Failure) throw error;
    throw new Failure('session_io');
  }
}

export async function waitForFileLock(path: string, signal?: AbortSignal): Promise<Release> {
  for (;;) {
    signal?.throwIfAborted();
    try {
      return await acquireFileLock(path, true);
    } catch (error) {
      if (!(error instanceof Failure) || error.message !== 'session_already_open') throw error;
      await delay(25, undefined, { signal });
    }
  }
}

export async function acquireSDKLock(root: string, id: string, exclusive: boolean): Promise<Release> {
  const directory = sdkSessionDirectory(root, id);
  try {
    await mkdir(directory, { recursive: true, mode: 0o700 });
  } catch {
    throw new Failure('session_io');
  }
  return acquireFileLock(join(directory, 'session.lock'), exclusive);
}
