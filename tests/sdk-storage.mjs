import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtemp, rm } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { exerciseStorage, storageCases } from './storage-scenario.mjs';

export function registerStorage() {
  for (const mode of storageCases) {
    if (process.env.DSH_TEST_STORAGE_ROOT)
      test('SDK storage Original ' + mode, () =>
        temporary(async (cwd) => {
          const child = spawnSync(
            process.env.DSH_TEST_STORAGE_NODE || process.execPath,
            [fileURLToPath(new URL('./storage-original.mjs', import.meta.url)), mode],
            {
              cwd,
              env: {
                PATH: process.env.PATH,
                HOME: cwd,
                DSH_HOME: cwd,
                DSH_TEST_STORAGE_ROOT: process.env.DSH_TEST_STORAGE_ROOT,
              },
              timeout: 10000,
            }
          );
          assert.equal(
            child.status,
            0,
            child.stderr?.toString().match(/(?:storage-original|storage-scenario)\.mjs:\d+/u)?.[0]
          );
        })
      );
    test('SDK storage TypeScript ' + mode, () =>
      temporary(async (root) => {
        const { createStorage, defineDomain, StorageError } = await import('../dist/ts/storage.js');
        const storage = createStorage(root, { routed: 'empty' });
        try {
          await exerciseStorage(
            {
              storage,
              root,
              defineDomain,
              StorageError,
              open: (s) => storage.domain.open(s),
              openRaw: (s) => storage.backend.get('json').kv.open(s),
              subscribe: (f) => storage.domain.subscribe(f),
            },
            mode
          );
        } finally {
          await storage.close();
        }
      })
    );
  }
}
async function temporary(fn) {
  const root = await mkdtemp(join(tmpdir(), 'lesson-storage-'));
  try {
    await fn(root);
  } finally {
    await rm(root, { recursive: true });
  }
}
