import assert from 'node:assert/strict';
import { readFile, stat, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import test from 'node:test';
import { setTimeout as delay } from 'node:timers/promises';
import { currentInput, messagesAnswer, messagesToolCalls } from './sdk-messages-fixture.mjs';

export function registerSettlements({
  spawnPorts, withControlTree, controlSpawn, projectWrite, v4LogFor, controlScope, observedV4, closeInputs,
  anchoredInputs, isInbox, readV4Rows, inputOccurrence, controlPatch, projectPatch,
}) {
  // The child log and parent log commit separately. Hold the parent HTTP
  // response while the child writes exactly one receipt. A prefix cut is made
  // only after the test process has stopped, never in a reader's session.
  for (const writer of spawnPorts) for (const reader of spawnPorts) {
    for (const cut of writer === reader ? ['normal', 'before', 'pending'] : ['before', 'pending']) {
      test(`chapter 10 SDK settlement ` + writer[0] + ' → ' + reader[0] + ' ' + cut,
        { timeout: 30_000 }, async t => {
          const parentBusy = Promise.withResolvers(), continueParent = Promise.withResolvers();
          const name = 'warehouse-receipt.txt', value = '17 units\n', closing = 'inventory-verified';
          try {
            await withControlTree(t, writer, async (body, res) => {
              const input = currentInput(body);
              if (input.hasText('count-stock')) return messagesToolCalls(res, [controlSpawn('stock', 'write-inventory')]);
              if (input.hasText('write-inventory')) {
                await parentBusy.promise;
                if (!res.destroyed) messagesToolCalls(res, [projectWrite('save-stock', name, value)]);
                return;
              }
              if (input.hasResult('save-stock')) return messagesAnswer(res, closing);
              if (input.hasResult('start-stock')) {
                parentBusy.resolve();
                await continueParent.promise;
                if (res.destroyed) return;
              }
              messagesAnswer(res, 'checked');
            }, async (tree, { config, workspace, requests, open }) => {
              try {
                await tree.prompt('count-stock');
                while (!tree.lifecycle('finished').length) await delay(5, undefined, { signal: t.signal });
                const [started] = tree.lifecycle('started');
                assert.equal(tree.lifecycle('finished')[0].childSessionId, started.childSessionId);
                const parent = await v4LogFor(config.DSH_HOME, controlScope.sessionId, t);
                const child = await v4LogFor(config.DSH_HOME, started.childSessionId, t);
                const rows = await observedV4(t, parent, r => closeInputs(r).length > 0);
                const [notice] = closeInputs(rows);
                assert.equal(notice.source.senderSessionId, started.childSessionId);
                assert.equal(anchoredInputs(rows, [notice.id]).length, 0);
                const receipt = join(workspace, name);
                assert.equal(await readFile(receipt, 'utf8'), value);
                const stamp = async () => {
                  const s = await stat(receipt, { bigint: true });
                  return [s.ino, s.mtimeNs, s.ctimeNs];
                };
                const original = await stamp();
                if (cut === 'normal') {
                  continueParent.resolve();
                  await tree.wait();
                  await tree.shutdown();
                  await tree.sdk.closed;
                } else {
                  await tree.sdk.close();
                  assert.equal((await tree.sdk.closed)[1], 'SIGKILL');
                  continueParent.resolve();
                  if (cut === 'before') {
                    const insertion = rows.findIndex(e => isInbox(e, 'next-step') &&
                      e.data.inserted.some(m => m.id === notice.id));
                    assert.ok(insertion > 0);
                    const lines = (await readFile(parent, 'utf8')).split('\n');
                    await writeFile(parent, lines.slice(0, insertion).join('\n') + '\n');
                  }
                }
                const snapshot = await readFile(child);
                const childBefore = await readV4Rows(child);
                assert.ok(childBefore.some(r => r.type === 'turn/end'));
                assert.equal(childBefore.filter(r => r.type === 'tool/call' && r.data.callId === 'save-stock').length, 1);
                assert.equal(childBefore.filter(r => r.type === 'tool/result' && r.data.message.toolCallId === 'save-stock' &&
                  !r.data.message.isError).length, 1);
                const atRest = await readV4Rows(parent);
                assert.equal(closeInputs(atRest).length, Number(cut !== 'before'));
                assert.equal(anchoredInputs(atRest, [notice.id]).length, Number(cut === 'normal'));
                for (const followup of ['inventory-again', 'check-a-second-time']) {
                  const mark = requests.length, next = await open(reader);
                  try {
                    await next.resume();
                    await next.wait();
                    assert.equal(requests.length, mark, 'opening a settled child must not dispatch more work');
                    await next.prompt(followup);
                    await next.wait();
                    await next.shutdown();
                    assert.equal(next.lifecycle('started').length, 0);
                    assert.equal(next.lifecycle('finished').length, 0);
                    assert.equal(requests.length - mark, 1);
                    assert.equal(inputOccurrence(requests[mark], followup), 1);
                    const after = await readV4Rows(parent);
                    const expected = Number(cut !== 'before');
                    assert.equal(inputOccurrence(requests[mark], closing), expected);
                    assert.equal(closeInputs(after).length, expected);
                    assert.equal(anchoredInputs(after, [notice.id]).length, expected);
                    assert.deepEqual(await stamp(), original);
                    assert.equal(await readFile(receipt, 'utf8'), value);
                    assert.ok((await readFile(child)).equals(snapshot), 'the child was not reopened or rewritten');
                  } finally { await next.sdk.close(); }
                }
              } finally { parentBusy.resolve(); continueParent.resolve(); }
            }, controlPatch + projectPatch);
          } finally { parentBusy.resolve(); continueParent.resolve(); }
        });
    }
  }
}
