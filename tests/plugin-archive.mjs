import { join } from 'node:path';
import { spawnSync } from 'node:child_process';
import { mkdir, writeFile } from 'node:fs/promises';
import assert from 'node:assert/strict';
export async function inertArchive(root, rows = '- insert: [{ id: inventory, name: "cordis:stock" }]\n') {
  const dir = join(root, 'fixture'),
    path = join(root, 'stock.tgz');
  await mkdir(join(dir, 'package'), { recursive: true });
  await writeFile(
    join(dir, 'package', 'package.json'),
    JSON.stringify({ name: 'stock', version: '1.0.0', dsh: { bundle: { patch: 'rows.yml' } } })
  );
  await writeFile(join(dir, 'package', 'rows.yml'), rows);
  const t = spawnSync('tar', ['-czf', path, 'package'], {
    cwd: dir,
    timeout: 5000,
    env: { PATH: process.env.PATH, COPYFILE_DISABLE: '1' },
  });
  assert.equal(t.status, 0, 'prepare local bundle');
  return path;
}
