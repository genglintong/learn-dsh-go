import assert from 'node:assert/strict';
import { spawn, execFile } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { once } from 'node:events';
import { mkdtemp, rm } from 'node:fs/promises';
import { createInterface } from 'node:readline';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { test } from 'node:test';
import { exerciseAccount } from './account-scenario.mjs';

async function peer(port, home, origin, harness, signal) {
  const original = port === 'Original';
  const go = port === 'Go';
  const bin = join(home, process.platform === 'win32' ? 'account.test.exe' : 'account.test');
  if (go) {
    try {
      await promisify(execFile)('go', ['test', '-c', '-o', bin, './internal/account'], {
        cwd: fileURLToPath(new URL('../go/', import.meta.url)),
        signal,
      });
    } catch {
      throw new Error('Go account peer did not compile');
    }
  }
  const child = spawn(
    go ? bin : original ? process.env.DSH_TEST_AUTH_NODE || process.execPath : process.execPath,
    go ? ['-test.run=^TestAccountPeer$'] : [fileURLToPath(new URL('./account-peer.mjs', import.meta.url)), port],
    {
      signal,
      cwd: home,
      stdio: ['pipe', 'pipe', 'ignore'],
      env: {
        HOME: home,
        PATH: process.env.PATH,
        DSH_TEST_ACCOUNT_URL: origin,
        DSH_TEST_NOTICE_URL: harness,
        ...(original ? { DSH_TEST_AUTH_ROOT: process.env.DSH_TEST_AUTH_ROOT } : {}),
      },
    }
  );
  const end = once(child, 'close').catch(() => [-1]);
  child.stdin.on('error', () => {});
  const replies = createInterface({ input: child.stdout })[Symbol.asyncIterator]();
  const ask = async (command) => {
    child.stdin.write(command + '\n');
    const line = await replies.next();
    assert.ok(!line.done, 'peer stopped at ' + command);
    try {
      return JSON.parse(line.value);
    } catch {
      throw new Error('peer sent invalid result at ' + command);
    }
  };
  return {
    ask,
    async close() {
      child.stdin.end();
      const kill = setTimeout(() => child.kill(), 1500);
      const [status] = await end;
      clearTimeout(kill);
      return status === 0;
    },
  };
}
export function registerAccount() {
  test('SDK account TypeScript authorization is opaque in JSON and diagnostics', async () => {
    const { inspect } = await import('node:util');
    const { DeepSeekAuth } = await import('../dist/ts/deepseek-auth.js');
    const { EnvironmentCredentials } = await import('../dist/ts/credentials.js');
    const value = 'r'.repeat(25);
    const api = new DeepSeekAuth(new EnvironmentCredentials(() => value));
    const auth = await api.authorize({
      consumer: 'unit',
      accepts: ['api-key'],
      billing: 'api-key',
      connections: { 'api-key': { baseURL: 'https://example.invalid' } },
      destination: { path: '/v1/messages' },
    });
    assert.ok(auth?.headers.authorization?.endsWith(value));
    assert.ok(!JSON.stringify(auth).includes(value) && !inspect(auth).includes(value));
  });

  for (const port of ['Go', 'TypeScript', ...(process.env.DSH_TEST_AUTH_ROOT ? ['Original'] : [])])
    test(
      'SDK account ' + port + ' browser, platform, inference and logout share a grant',
      { timeout: 30000 },
      async (t) => {
        const home = await mkdtemp(join(tmpdir(), 'dsh-account-'));
        try {
          await exerciseAccount((origin, harness) => peer(port, home, origin, harness, t.signal));
        } finally {
          await rm(home, { recursive: true, force: true });
        }
      }
    );
}
