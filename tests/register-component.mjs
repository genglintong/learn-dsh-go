import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, rm } from 'node:fs/promises';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';
import { tmpdir } from 'node:os';

// Keep only the executable for the duration of this suite. Each case still
// gets its own process, package directory and deadline including any build.
const binaries = new Map();
const root = fileURLToPath(new URL('../go/', import.meta.url));
let temp;
test.after(async () => {
  if (temp) await rm(temp, { recursive: true, force: true });
});

export async function exerciseGo(pkg, name, { env, timeout = 25000 } = {}) {
  const start = performance.now();
  if (!binaries.has(pkg)) {
    temp ??= await mkdtemp(join(tmpdir(), 'dsh-component-test-'));
    const binary = join(temp, pkg + (process.platform === 'win32' ? '.exe' : ''));
    const built = spawnSync('go', ['test', '-c', '-o', binary, './internal/' + pkg], {
      cwd: root,
      timeout,
      encoding: 'utf8',
    });
    assert.equal(built.status, 0, 'could not build ' + pkg + ' tests');
    binaries.set(pkg, binary);
  }
  const remaining = Math.floor(timeout - (performance.now() - start));
  assert.ok(remaining > 0, 'component build exceeded test deadline');
  return spawnSync(binaries.get(pkg), ['-test.run=^' + name + '$', '-test.v'], {
    cwd: join(root, 'internal', pkg),
    env,
    timeout: remaining,
    encoding: 'utf8',
  });
}

// Exercise a Go package, the TypeScript implementation or an explicitly
// installed upstream component. Only status escapes the temporary process.
export function registerComponent({ pkg, title, prefix, methods, extra = [], peer = pkg, originalArgs = [] }) {
  for (const port of ['Go', 'TypeScript', ...(process.env.DSH_TEST_AUTH_ROOT ? ['Original'] : [])]) {
    for (const method of [...methods, ...(port === 'Original' ? [] : extra)]) {
      test('SDK ' + title + ' ' + port + ' ' + method, { timeout: 30000 }, async () => {
        const dir = await mkdtemp(join(tmpdir(), 'dsh-component-'));
        try {
          const go = port === 'Go';
          const original = port === 'Original';
          const result = go
            ? await exerciseGo(pkg, 'Test' + prefix + method)
            : spawnSync(
                original ? process.env.DSH_TEST_AUTH_NODE || process.execPath : process.execPath,
                [
                  ...(original ? originalArgs : []),
                  fileURLToPath(new URL('./' + peer + '-peer.mjs', import.meta.url)),
                  port,
                  method,
                ],
                {
                  cwd: dir,
                  timeout: 25000,
                  encoding: 'utf8',
                  env: { HOME: dir, PATH: process.env.PATH, DSH_TEST_AUTH_ROOT: process.env.DSH_TEST_AUTH_ROOT },
                }
              );
          assert.equal(result.status, 0, port + ' ' + method + ' failed');
          assert.ok(
            go ? result.stdout.includes('--- PASS: Test' + prefix + method + ' ') : result.stdout.trim() === 'ok'
          );
        } finally {
          await rm(dir, { recursive: true, force: true });
        }
      });
    }
  }
}
