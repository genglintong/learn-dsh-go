import assert from 'node:assert/strict';
import { readFile, stat } from 'node:fs/promises';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import test from 'node:test';

async function approval(t, sdk, sdkEvents, callId) {
  for (;;) {
    const request = sdk.frames.find(f => f.method === 'approval/request' && f.params.callId === callId);
    if (request) return request;
    const finished = sdkEvents(sdk.frames, 'files').some(e => e.type === 'tool/result' && e.data.message.toolCallId === callId);
    assert.ok(!finished, 'write settled without approval; check the hook module and its dependencies');
    await delay(10, undefined, { signal: t.signal });
  }
}

export function registerInterruptedWrites({
  projectPorts, withProject, projectApproval, projectWrite, projectRead, v4LogFor, readV4Rows, observedV4, sdkOK, sdkEvents,
}) {
  const peers = projectPorts.filter(p => p[0] !== 'Original' || process.env.DSH_TEST_APPROVAL_HOOK);
  for (const writer of peers) for (const reader of peers) {
    test('chapter 37 SDK interrupted writes ' + writer[0] + ' to ' + reader[0] + ' during second approval',
      { timeout: 40000 }, async t => {
        const files = ['saved.txt', 'waiting.txt', 'later.txt'];
        const ids = ['saved', 'waiting', 'later'];
        const scope = { sessionId: 'files' };
        await withProject(t, writer, projectApproval, async ({ sdk, workspace, begin, open, root, requests }) => {
          const stamp = async () => {
            const info = await stat(join(workspace, files[0]), { bigint: true });
            return [info.ino, info.mtimeNs, info.ctimeNs];
          };
          const check = async () => {
            assert.equal(await readFile(join(workspace, files[0]), 'utf8'), 'price 1\n');
            for (const file of files.slice(1)) await assert.rejects(stat(join(workspace, file)), { code: 'ENOENT' });
          };
          await begin(files.map((file, i) => projectWrite(ids[i], file, 'price ' + (i + 1) + '\n')));
          const first = await approval(t, sdk, sdkEvents, 'saved');
          sdk.reply(first.id, { result: { outcome: 'allowed-once' } });
          await approval(t, sdk, sdkEvents, 'waiting');
          await check();
          const original = await stamp();
          const log = await v4LogFor(join(root, 'home'), 'files', t);
          // RPC notification and JSONL flushing are separate. Kill only
          // after the exact call marker is durable, never on a fixed delay.
          await observedV4(t, log, rows => rows.some(e => e.type === 'tool/call' && e.data.callId === 'waiting'));
          await sdk.close();
          assert.equal((await sdk.closed)[1], 'SIGKILL');
          const before = await readV4Rows(log);
          const calls = rows => rows.filter(e => e.type === 'tool/call');
          const results = rows => rows.filter(e => e.type === 'tool/result');
          assert.deepEqual(calls(before).map(e => e.data.callId), ['saved', 'waiting']);
          assert.deepEqual(results(before).map(e => e.data.message.toolCallId), ['saved']);
          const pending = calls(before)[1];
          assert.equal(requests.length, 1);
          const patch = await projectApproval(root, reader);
          const model = 'deepseek-v4-flash';
          const restart = () => open(reader, patch, false, { model, reasoningEffort: 'off' });
          const resumed = await restart();
          try {
            await resumed.resume();
            await sdkOK(resumed.sdk, 'session/wait', scope);
            assert.equal(requests.length, 1, 'recovery may not submit a new request');
            assert.ok(!resumed.sdk.frames.some(f => f.method === 'approval/request'));
            await resumed.shutdown();
          } finally { await resumed.sdk.close(); }
          const restored = await readV4Rows(log);
          assert.equal(calls(restored).length, 2);
          assert.deepEqual(results(restored).map(e => [e.data.message.toolCallId, e.data.error?.code]), [
            ['saved', undefined], ['waiting', 'TOOL_OUTCOME_UNKNOWN'], ['later', 'TOOL_NOT_STARTED'],
          ]);
          assert.deepEqual(results(restored)[1].sourceEventSeqs, [pending.seq]);
          assert.equal(results(restored)[2].sourceEventSeqs, undefined);
          assert.equal(restored.findLast(e => e.type === 'turn/end').data.reason.kind, 'interrupted');
          assert.deepEqual(restored.filter(e => e.type === 'model/selection').map(e => e.data.model), [model]);
          await check();
          const next = await restart();
          try {
            await next.resume();
            assert.equal(requests.length, 1);
            const [read] = await next.batch([projectRead('verify', files[0])]);
            assert.equal(read.meta.lines[0].text, 'price 1');
            await next.shutdown();
          } finally { await next.sdk.close(); }
          assert.deepEqual(requests.map(r => r.body.model), ['deepseek-v4-pro', model, model]);
          assert.equal(requests[1].body.thinking.type, 'disabled');
          const replay = requests[1].body.messages.flatMap(m => m.content).filter(b => b.type === 'tool_result');
          assert.deepEqual(replay.map(b => [b.tool_use_id, !!b.is_error]),
            [['saved', false], ['waiting', true], ['later', true]]);
          const end = await readV4Rows(log);
          assert.deepEqual(calls(end).map(e => e.data.callId), ['saved', 'waiting', 'verify']);
          assert.equal(results(end).length, 4);
          assert.equal(end.filter(e => e.type === 'model/selection').length, 1);
          await check();
          assert.deepEqual(await stamp(), original);
        }, { approvalRequests: true });
      });
  }
}
