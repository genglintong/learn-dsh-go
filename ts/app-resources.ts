import { readFile, writeFile, realpath, lstat, mkdir, mkdtemp, rename, rm } from 'node:fs/promises';
import { join, dirname, isAbsolute, basename } from 'node:path';

let assets: Record<string, Record<string, string>> | undefined;
export async function stockDirectory(home: string, name: string) {
  assets ??= JSON.parse(await readFile(new URL('../../go/internal/appspec/resources.json', import.meta.url), 'utf8'));
  const files = assets?.[name];
  if (!home || !files) throw new Error('missing stock skill');
  const base = join(home, 'bundled-skills');
  await mkdir(base, { recursive: true, mode: 0o700 });
  if (!(await lstat(base)).isDirectory()) throw new Error('invalid stock skill directory');
  const target = join(base, name + '-841f76d3c519');
  const exists = await lstat(target).catch((e) => {
    if (e.code !== 'ENOENT') throw e;
    return undefined;
  });
  if (!exists) {
    const tmp = await mkdtemp(join(base, '.skill-'));
    try {
      for (const [key, value] of Object.entries(files)) {
        if (isAbsolute(key) || key.includes('..')) throw new Error('invalid stock resource path');
        const path = join(tmp, key);
        await mkdir(dirname(path), { recursive: true, mode: 0o700 });
        await writeFile(path, value, { mode: 0o600, flag: 'wx' });
      }
      try {
        await rename(tmp, target);
        return target;
      } catch (e) {
        if (!['EEXIST', 'ENOTEMPTY', 'EPERM'].includes((e as NodeJS.ErrnoException).code ?? '')) throw e;
      }
    } finally {
      await rm(tmp, { recursive: true, force: true });
    }
  }
  // The directory may have been published by another writer. A stale
  // symlink or changed example must never replace a bundled resource.
  const parent = await realpath(base);
  for (const [key, expected] of Object.entries(files)) {
    const path = join(parent, basename(target), key);
    const info = await lstat(path);
    if (
      (await realpath(path)) !== path ||
      !info.isFile() ||
      info.size !== Buffer.byteLength(expected) ||
      (await readFile(path, 'utf8')) !== expected
    )
      throw new Error('invalid stock resource');
  }
  return target;
}
