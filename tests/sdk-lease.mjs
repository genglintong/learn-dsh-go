import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFile, stat, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

// Instrument only the call to open in this temporary binary. The lock,
// recheck, retries, wire response and all session IO are production code.
async function probe(port, root) {
  const [name, command, args] = port;
  if (name !== 'Go') {
    return [name, command, ['--import', new URL('./lease-swap.mjs', import.meta.url).href, ...args]];
  }
  const original = resolve('go/internal/filelock/lock.go');
  const source = await readFile(original, 'utf8');
  assert.equal(source.split('os.OpenFile(').length, 2);
  const replacement = join(root, 'open.go');
  await writeFile(replacement, source.replace('os.OpenFile(', 'openTestLease('));
  const overlay = join(root, 'overlay.json'), binary = join(root, 'lease-probe');
  await writeFile(overlay, JSON.stringify({ Replace: {
    [original]: replacement,
    [join(dirname(original), 'lease_swap.go')]: fileURLToPath(new URL('./lease-swap.go', import.meta.url)),
  } }));
  execFileSync('go', ['build', '-overlay', overlay, '-o', binary, './cmd/dsh'], { cwd: 'go', stdio: 'pipe' });
  return ['Go', binary, []];
}

export function registerLeaseCases({ spawnPorts, withControlTree, messagesAnswer, v4LogFor, controlScope }) {
  if (process.platform === 'win32') return;
  for (const port of spawnPorts) {
    test('chapter 10 SDK lease ' + port[0] + ' reopens a replaced path but never steals a busy lock',
      { timeout: 60_000 }, async t => {
        await withControlTree(t, port, (_body, response) => messagesAnswer(response, 'saved'),
          async (writer, { open, config, requests, workspace }) => {
            await writer.prompt('save-once');
            await writer.wait();
            await writer.shutdown();
            await writer.sdk.closed;
            const log = await v4LogFor(config.DSH_HOME, controlScope.sessionId);
            const lock = join(dirname(log), 'session.lock');
            const modelCalls = requests.length;
            const instrumented = await probe(port, workspace);
            const refused = response => assert.match(response.error?.message ?? '', /session_already_open|already (owned|open)/i);
            for (const [mode, changes] of [['replace', 2], ['remove', 1], ['replace', 3]]) {
              const before = await readFile(log);
              await writeFile(lock + '.opens', '');
              const session = await open(instrumented, {
                DSH_TEST_LEASE_PATH: lock, DSH_TEST_LEASE_MODE: mode, DSH_TEST_LEASE_CHANGES: String(changes),
              });
              try {
                const reply = await session.sdk.request('session/resume', controlScope);
                assert.equal((await stat(lock + '.opens')).size, Math.min(3, changes + 1), mode + ' attempts');
                if (changes === 3) refused(reply);
                else {
                  assert.equal(reply.error?.message, undefined, mode);
                  const contender = await open();
                  try {
                    refused(await contender.sdk.request('session/resume', controlScope));
                    await contender.shutdown();
                  } finally { await contender.sdk.close(); }
                }
                await session.shutdown();
                await session.sdk.closed;
              } finally { await session.sdk.close(); }
              const after = await readFile(log);
              assert.ok(after.subarray(0, before.length).equals(before), 'a lock race cannot rewrite history');
              const extra = after.subarray(before.length).toString().trim().split('\n').filter(Boolean).map(line => JSON.parse(line).type);
              // Only the first successful reopen needs a resume marker.
              // An unsuccessful attempt must leave the original bytes alone.
              assert.deepEqual(extra, changes === 2 ? ['session/end-seed'] : []);
              assert.equal(requests.length, modelCalls);
            }
            const last = await open();
            try {
              await last.resume();
              await last.wait();
              await last.shutdown();
              assert.equal(requests.length, modelCalls);
            } finally { await last.sdk.close(); }
          });
      });
  }
}
