import assert from 'node:assert/strict';
import test from 'node:test';
import { readFile } from 'node:fs/promises';

const childForkPatch = await readFile(new URL('../examples/fork.patch.yml', import.meta.url), 'utf8');
export function registerChildForkContracts({
  spawnPorts,
  controlCall,
  currentInput,
  messagesAnswer,
  messagesToolCalls,
  projectDeadline,
  withControlTree,
  readV4Rows,
  v4LogFor,
  controlScope,
  controlResult,
  controlAnswered,
  leadSettlements,
  controlSpawn,
  deadline,
  deliverControl,
}) {
  // Online fork delegates only the last completed prefix, not the in-flight turn.
  const childForkCall = (name, prompt, id = 'fork-' + name) =>
    controlCall(id, 'subagent_fork', { name, description: 'check ' + name, prompt });
  const branchText = (body, text) =>
    body.messages.some((m) => m.content.some((b) => b.type === 'text' && b.text === text));
  const branchModel = (body, res) => {
    const input = currentInput(body);
    if (input.hasText('prior-request')) return messagesAnswer(res, 'prior-response');
    if (input.hasText('current-turn')) return messagesToolCalls(res, [childForkCall('audit', 'fork-task')]);
    if (input.hasText('fork-task')) return messagesAnswer(res, 'fork-only-answer');
    return messagesAnswer(res, 'lead-received');
  };
  for (const port of spawnPorts)
    for (const seeded of [true, false]) {
      test(
        'chapter 10 SDK child fork ' +
          port[0] +
          (seeded ? ' inherits exactly the completed turns' : ' starts empty inside the first turn'),
        projectDeadline(port),
        async (t) => {
          await withControlTree(
            t,
            port,
            branchModel,
            async (tree, { requests, config }) => {
              if (seeded) {
                await tree.prompt('prior-request');
                await tree.wait();
              }
              await tree.prompt('current-turn');
              await tree.wait();
              await tree.shutdown();
              const pair = tree.lifecycle('started')[0];
              assert.ok(pair);
              const task = requests.find((r) => currentInput(r.body).hasText('fork-task'))?.body;
              assert.ok(task);
              const rows = await readV4Rows(await v4LogFor(config.DSH_HOME, pair.childSessionId));
              const parent = await readV4Rows(await v4LogFor(config.DSH_HOME, controlScope.sessionId));
              checkBranchDisk(rows, parent, tree.events(pair.childSessionId), seeded, tree);
              assert.equal(branchText(task, 'prior-request'), seeded);
              assert.equal(branchText(task, 'prior-response'), seeded);
              assert.equal(branchText(task, 'current-turn'), false);
              assert.equal(controlResult(controlAnswered(tree, 'fork-audit')), 'started subagent audit');
              assert.deepEqual(
                tree.lifecycle('finished').map((c) => [c.provider, c.stopReason]),
                [['fork', 'completed']]
              );
              assert.equal(rows.find((e) => e.type === 'subagent/descriptor').data.provider, 'fork');
              assert.equal(leadSettlements(tree).length, 1);
            },
            childForkPatch
          );
        }
      );
    }

  function checkBranchDisk(rows, parent, live, seeded, tree) {
    const [header, ...child] = rows;
    assert.equal(header.isSeeded, seeded);
    assert.equal(header.origin, 'subagent');
    assert.equal(header.delegationDepth, 1);
    assert.equal(header.parentSession, controlScope.sessionId);
    const first = child.findIndex((e) => e.type === 'subagent/descriptor');
    const count = seeded ? parent.findIndex((e) => e.type === 'turn/end') : 0;
    assert.equal(first, seeded ? count + 1 : 0);
    if (seeded) {
      assert.ok(count > 0);
      assert.ok(
        JSON.stringify(child.slice(0, count)) === JSON.stringify(parent.slice(1, count + 1)),
        'inherited rows differ from the original prefix'
      );
      assert.equal(child[count].type, 'session/end-seed');
      assert.deepEqual(child[count].data, { inherited: true });
    }
    assert.equal(live[0].seq, first);
    assert.equal(live[0].type, 'subagent/descriptor');
    assert.equal(child[first + 1].type, 'model/selection');
    assert.deepEqual(
      child.map((e) => e.seq),
      child.map((_, i) => i)
    );
    assert.equal(live.find((e) => e.type === 'turn/start').data.turn, seeded ? 2 : 1);
    assert.equal(live.find((e) => e.type === 'request/header').data.reason, seeded ? 'resume' : 'initial');
    const identity = live.find((e) => e.type === 'user/message' && e.data.source?.kind === 'runtime-context').data;
    assert.equal(
      identity.content.some((b) => b.text?.includes('replaces earlier')),
      seeded
    );
    assert.ok(identity.source.sections.at(-1).text.includes('Your name is "audit"'));
    assert.equal(tree.events().filter((e) => e.type === 'subagent/catalog').length, 1);
  }
  for (const port of spawnPorts) {
    test(
      'chapter 10 SDK child fork ' +
        port[0] +
        ' preserves a completed tool call in the fork and starts an independent sibling without that context',
      projectDeadline(port),
      async (t) => {
        await withControlTree(
          t,
          port,
          (body, res) => {
            const input = currentInput(body);
            if (input.hasText('completed-lookup'))
              return messagesToolCalls(res, [controlCall('directory', 'list_agents')]);
            if (input.hasResult('directory')) return messagesAnswer(res, 'after-lookup');
            if (input.hasText('run-both'))
              return messagesToolCalls(res, [
                controlSpawn('fresh', 'new-task'),
                childForkCall('audit', 'fork-task'),
              ]);
            if (input.hasText('new-task')) return messagesAnswer(res, 'fresh-finished');
            if (input.hasText('fork-task')) return messagesAnswer(res, 'audit-finished');
            return messagesAnswer(res, 'observed');
          },
          async (tree, { requests }) => {
            await tree.prompt('completed-lookup');
            await tree.wait();
            await tree.prompt('run-both');
            await tree.wait();
            await tree.shutdown();
            const tools = requests[0].body.tools,
              branch = tools.find((t) => t.name === 'subagent_fork');
            assert.ok(branch.description.includes('all completed turns'));
            assert.ok(branch.input_schema.properties.prompt.description.includes('completed turns'));
            assert.deepEqual(branch.input_schema.required, ['description', 'prompt']);
            assert.deepEqual(
              tools.filter((t) => t.name.startsWith('subagent')).map((t) => t.name),
              ['subagent', 'subagent_fork']
            );
            const guidance = tree.events().find((e) => e.type === 'system/message').data.message;
            const section = guidance.source.sections.find((s) => s.name === 'tool:subagent');
            assert.ok(guidance.content[section.contentIndex].text.includes('`subagent` or `subagent_fork`'));
            for (const [prompt, inherit] of [
              ['new-task', false],
              ['fork-task', true],
            ]) {
              const task = requests.find((r) => currentInput(r.body).hasText(prompt))?.body;
              assert.ok(task);
              assert.equal(branchText(task, 'completed-lookup'), inherit);
              assert.equal(branchText(task, 'after-lookup'), inherit);
              assert.equal(
                task.messages
                  .flatMap((m) => m.content)
                  .filter((b) => b.type === 'tool_result' && b.tool_use_id === 'directory').length,
                inherit ? 1 : 0
              );
              assert.equal(branchText(task, 'run-both'), false);
            }
            assert.deepEqual(
              tree
                .lifecycle('finished')
                .map((e) => e.provider)
                .sort(),
              ['fork', 'spawn']
            );
            assert.equal(leadSettlements(tree).length, 2);
          },
          childForkPatch
        );
      }
    );
  }
  for (const writer of spawnPorts)
    for (const reader of spawnPorts) {
      test(
        'chapter 10 SDK child fork ' +
          writer[0] +
          ' → ' +
          reader[0] +
          ' resumes the same fork generation and its own messages without duplicating inherited events',
        [writer, reader].some((port) => port[0] === 'Original') ? { timeout: 20000 } : deadline,
        async (t) => {
          await withControlTree(
            t,
            writer,
            (body, res) => {
              const input = currentInput(body);
              if (input.hasText('continue-review'))
                return messagesToolCalls(res, [deliverControl('reopen', 'audit', 'second-review')]);
              if (input.hasText('second-review')) return messagesAnswer(res, 'second-done');
              return branchModel(body, res);
            },
            async (tree, { open, config, requests }) => {
              await tree.prompt('prior-request');
              await tree.wait();
              await tree.prompt('current-turn');
              await tree.wait();
              const pair = tree.lifecycle('started')[0];
              assert.ok(pair);
              await tree.shutdown();
              await tree.sdk.close();
              const disk = await v4LogFor(config.DSH_HOME, pair.childSessionId);
              const before = (await readV4Rows(disk)).length;
              const other = await open(reader);
              try {
                await other.resume();
                await other.prompt('continue-review');
                await other.wait();
                assert.equal(controlResult(controlAnswered(other, 'reopen')), 'message delivered to agent audit');
                assert.deepEqual(other.lifecycle('started'), [pair]);
                assert.deepEqual(
                  other.lifecycle('finished').map((e) => [e.provider, e.status]),
                  [['fork', 'ok']]
                );
                const latest = requests.find((r) => currentInput(r.body).hasText('second-review'))?.body;
                assert.ok(latest);
                const blocks = latest.messages.flatMap((m) => m.content);
                for (const text of [
                  'prior-request',
                  'prior-response',
                  'fork-task',
                  'fork-only-answer',
                  'second-review',
                ])
                  assert.equal(blocks.filter((b) => b.text === text).length, 1);
                assert.equal(branchText(latest, 'current-turn'), false);
                assert.equal(branchText(latest, 'continue-review'), false);
                await other.shutdown();
                const rows = await readV4Rows(disk);
                assert.ok(rows.length > before);
                assert.equal(rows.filter((e) => e.type === 'subagent/descriptor').length, 1);
                assert.equal(
                  rows.filter((e) => e.type === 'session/end-seed' && e.data.inherited === true).length,
                  1
                );
                assert.deepEqual(
                  rows.filter((e) => e.type === 'turn/start').map((e) => e.data.turn),
                  [1, 2, 3]
                );
              } finally {
                await other.sdk.close();
              }
            },
            childForkPatch
          );
        }
      );
    }
}
