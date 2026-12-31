import { exerciseGo, registerComponent } from './register-component.mjs';
import { inertArchive } from './plugin-archive.mjs';
import test from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { mkdtemp, rm, realpath } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, isAbsolute } from 'node:path';

export function registerPluginPackages() {
  registerComponent({
    pkg: 'plugin',
    peer: 'plugin-package',
    title: 'plugin packages',
    prefix: 'PluginPackages',
    methods: [
      'Registry',
      'Inspect',
      'Origins',
      'Lookup',
      'Versions',
      'Install',
      'Disabled',
      'Fallback',
      'Restore',
      'Preflight',
      'Identity',
      'Repair',
      'Approval',
      'UnknownRun',
      'Cancel',
      'Wait',
      'Applying',
      'Upgrade',
      'UpdateChecks',
      'Remove',
    ],
    extra: [
      'Private',
      'SameRequest',
      'Concurrent',
      'Idle',
      'ActiveRun',
      'ThenFail',
      'Recover',
      'HotUpgrade',
      'Rollback',
    ],
  });
}

if (process.env.DSH_TEST_PNPM_SCRIPT && process.env.DSH_TEST_PNPM_NODE) {
  for (const port of ['Go', 'TypeScript', ...(process.env.DSH_TEST_AUTH_ROOT ? ['Original'] : [])]) {
    test(
      'SDK plugin offline ' + port + ' adds and removes a local scriptless archive using pnpm',
      { timeout: 45000 },
      async () => {
        const home = await realpath(await mkdtemp(join(tmpdir(), 'dsh-offline-package-')));
        try {
          const archive = await inertArchive(home),
            go = port === 'Go';
          const { DSH_TEST_PNPM_NODE: node, DSH_TEST_PNPM_SCRIPT: script } = process.env;
          assert.ok(isAbsolute(node) && isAbsolute(script));
          const env = {
            HOME: home,
            PATH: process.env.PATH,
            DSH_TEST_AUTH_ROOT: process.env.DSH_TEST_AUTH_ROOT,
            DSH_TEST_PNPM_NODE: node,
            DSH_TEST_PNPM_SCRIPT: script,
            DSH_TEST_PACKAGE_ARCHIVE: archive,
            CI: 'true',
          };
          // Changing HOME before compilation also moves Go's default build
          // cache. Isolate the test process, while keeping the same total bound.
          const r = go
            ? await exerciseGo('plugin', 'TestPluginRealPackage', { env, timeout: 40000 })
            : spawnSync(node, [fileURLToPath(new URL('./plugin-archive-peer.mjs', import.meta.url)), port], {
                cwd: home,
                env,
                encoding: 'utf8',
                timeout: 40000,
              });
          assert.equal(r.status, 0, port + ' offline check failed ' + (r.stderr.match(/stage [a-z-]+/)?.[0] ?? ''));
          assert.ok(go ? r.stdout.includes('--- PASS: TestPluginRealPackage ') : r.stdout.trim() === 'ok');
        } finally {
          await rm(home, { recursive: true, force: true });
        }
      }
    );
  }
}
