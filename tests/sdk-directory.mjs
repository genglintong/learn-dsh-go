import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { tmpdir } from 'node:os';
import { checkDirectory, checkRefresh } from './directory-scenario.mjs';

export function registerDirectory() {
  const types = process.env.DSH_TEST_AUTH_ROOT ? ['Original', 'TypeScript', 'Go'] : ['TypeScript', 'Go'];
  for (const port of types) {
    for (const mode of ['catalog', 'refresh']) {
      test('SDK directory ' + port + ' ' + mode, { timeout: 25000 }, async () => {
        if (port === 'Original') {
          const result = spawnSync(
            process.env.DSH_TEST_AUTH_NODE || process.execPath,
            [fileURLToPath(new URL('./directory-original.mjs', import.meta.url)), mode],
            {
              cwd: tmpdir(),
              encoding: 'utf8',
              timeout: 18000,
              env: { PATH: process.env.PATH, DSH_TEST_AUTH_ROOT: process.env.DSH_TEST_AUTH_ROOT },
            }
          );
          assert.equal(result.status, 0, 'original component ' + mode);
          assert.ok(result.stdout.trim() === 'ok');
        } else if (port === 'Go') {
          const result = spawnSync(
            'go',
            [
              'test',
              '-count=1',
              './internal/discovery',
              '-run',
              mode === 'catalog' ? '^TestCatalog$' : '^TestRefresh$',
              '-v',
            ],
            {
              cwd: fileURLToPath(new URL('../go/', import.meta.url)),
              encoding: 'utf8',
              timeout: 20000,
            }
          );
          assert.equal(result.status, 0, 'go directory ' + mode);
          assert.ok(result.stdout.includes('--- PASS: ' + (mode === 'catalog' ? 'TestCatalog' : 'TestRefresh')));
        } else {
          const m = await import('../dist/ts/discovery.js');
          if (mode === 'catalog') await checkDirectory(m);
          else await checkRefresh(m);
        }
      });
    }
  }
}
