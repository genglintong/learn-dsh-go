import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { test } from 'node:test';
import { mkdtemp, rm } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { definitions, checkpointScenario } from './projection-scenario.mjs';

async function temp(fn) {
  const dir = await mkdtemp(join(tmpdir(), 'lesson-projection-'));
  try {
    await fn(dir);
  } finally {
    await rm(dir, { recursive: true });
  }
}
export function registerProjectionComponent() {
  if (process.env.DSH_TEST_STORAGE_ROOT)
    test('SDK projection component Original identity, cursor and recovery', () =>
      temp(async (cwd) => {
        const child = spawnSync(
          process.env.DSH_TEST_STORAGE_NODE || process.execPath,
          [fileURLToPath(new URL('./projection-original.mjs', import.meta.url))],
          {
            cwd,
            env: {
              HOME: cwd,
              DSH_HOME: cwd,
              PATH: process.env.PATH,
              DSH_TEST_STORAGE_ROOT: process.env.DSH_TEST_STORAGE_ROOT,
            },
            timeout: 10000,
          }
        );
        assert.equal(
          child.status,
          0,
          child.stderr?.toString().match(/(?:projection-original|projection-scenario)\.mjs:\d+/u)?.[0]
        );
      }));
  test('SDK projection component TypeScript identity, cursor and recovery', () =>
    temp(async (root) => {
      const { ProjectionCache } = await import('../dist/ts/projection-cache.js');
      const cache = await ProjectionCache.open(root, definitions, { writeEveryEvents: 200, writeIntervalMs: 5000 });
      try {
        await checkpointScenario({
          put: (id, row) => cache.save(id, row),
          view: (...args) => cache.view(...args),
          predecessor: (...args) => cache.predecessor(...args),
          restore: (...args) => cache.registry.restore(...args),
          floor: (rows) => cache.registry.floor(rows),
          hydrate: (...args) => cache.hydrate(...args).snapshot,
          cold: (...args) => cache.cold(...args),
        });
      } finally {
        await cache.close();
      }
    }));
}
