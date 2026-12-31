import test from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtemp, rm } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { observeScenario } from './job-observer-scenario.mjs';
export function registerJobObservers() {
  for (const mode of ['events', 'cancel', 'shutdown']) {
    if (process.env.DSH_TEST_JOBS_ROOT)
      test('SDK job observer Original ' + mode, () => {
        return original(mode);
      });
    test('SDK job observer TypeScript ' + mode, async () => {
      const { Jobs } = await import('../dist/ts/jobs.js');
      const { CommandConfig } = await import('../dist/ts/jobs-config.js');
      const config = Object.assign(new CommandConfig(), {
        retainBytes: 8,
        settledRetainBytes: 4,
        controls: true,
        inlineOutputBytes: 0,
      });
      const jobs = new Jobs(config);
      const lifetime = new AbortController();
      try {
        await observeScenario(
          {
            subscribe: (...args) => jobs.subscribe(...args),
            readAt: (...args) => jobs.readAt(...args),
            remove: (...args) => jobs.remove(...args),
            wait: (id, owner) => jobs.wait(id, 1000, owner),
            consume: (...args) => jobs.consume(...args),
            shutdown: () => jobs.close(),
            kill: (...args) => jobs.kill(...args),
            async open(owner) {
              const host = {
                id: owner,
                record: async () => {},
                deliver: async () => undefined,
                withdraw: async () => false,
                onInput: () => () => {},
              };
              let finish, handle;
              const id = await jobs.start(host, lifetime.signal, {
                kind: 'workflow',
                label: 'sum',
                callId: 'sum',
                open: async () => {},
                seed: { progress: 'opening', chunks: [{ text: 'a', channel: 'log' }] },
                run(signal, log, output) {
                  handle = output;
                  return new Promise((resolve) => {
                    finish = resolve;
                    signal.addEventListener('abort', () => resolve({ status: 'killed' }), { once: true });
                  });
                },
              });
              assert.equal(typeof id, 'string');
              return { id, handle, finish };
            },
          },
          mode
        );
      } finally {
        lifetime.abort();
        await jobs.close();
      }
    });
  }
}
async function original(mode) {
  const tmp = await mkdtemp(join(tmpdir(), 'lesson-job-view-'));
  try {
    const original = fileURLToPath(new URL('./jobs-observer-original.mjs', import.meta.url));
    const child = spawnSync(process.env.DSH_TEST_JOBS_NODE || process.execPath, [original, mode], {
      cwd: tmp,
      env: { PATH: process.env.PATH, HOME: tmp, DSH_HOME: tmp, DSH_TEST_JOBS_ROOT: process.env.DSH_TEST_JOBS_ROOT },
      timeout: 10000,
    });
    assert.equal(
      child.status,
      0,
      child.stderr?.toString().match(/(?:jobs-observer-original|job-observer-scenario)\.mjs:\d+/u)?.[0]
    );
  } finally {
    await rm(tmp, { recursive: true });
  }
}
