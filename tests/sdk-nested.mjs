import assert from 'node:assert/strict';
import test from 'node:test';
import { isDeepStrictEqual } from 'node:util';
import { messagesAnswer, messagesToolCalls, currentInput } from './sdk-messages-fixture.mjs';
import { readFile, writeFile, rm, stat } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import { join } from 'node:path';

const nestedExample = await readFile(new URL('../examples/nested.patch.yml', import.meta.url), 'utf8');
const nestedForkPatch = (await readFile(new URL('../examples/fork.patch.yml', import.meta.url), 'utf8')).replace(
  '    - id: subagent-spawn',
  '      config: {maxDepth: 3, maxActiveSubagents: 8}\n    - id: subagent-spawn'
);
const nestedTeamPatch = (await readFile(new URL('../examples/team.patch.yml', import.meta.url), 'utf8')).replace(
  '    - id: subagent-spawn',
  '      config: {maxDepth: 2, maxActiveSubagents: 8}\n    - id: subagent-spawn'
);
export function registerNestedContracts({
  spawnPorts,
  withControlTree,
  controlPatch,
  controlResult,
  controlSpawn,
  controlCall,
  controlAnswered,
  readV4Rows,
  v4LogFor,
  projectRead,
  projectWrite,
  projectReadPatch,
}) {
  // SDK nested: every scope uses the same synthetic model, never an external provider.
  const nestedPatch = (depth = 2, limit = 8) =>
    nestedExample
      .replace('maxDepth: 2', 'maxDepth: ' + depth)
      .replace('maxActiveSubagents: 8', 'maxActiveSubagents: ' + limit);
  const nestedList =
    'Subagent capacity: running=0, limit=8\nlead [running] — root agent\nprice [inactive] — check price\nprice/math [inactive] — check math';
  const nestedModel = (body, res) => {
    const q = currentInput(body);
    if (q.hasText('nest')) return messagesToolCalls(res, [controlSpawn('price', 'ask-price')]);
    if (q.hasText('ask-price')) return messagesToolCalls(res, [controlSpawn('math', 'ask-math')]);
    if (q.hasText('ask-math')) return messagesToolCalls(res, [controlSpawn('more', 'ask-more')]);
    if (q.hasText('inspect')) return messagesToolCalls(res, [controlCall('catalog', 'list_agents')]);
    if (q.hasText('follow'))
      return messagesToolCalls(res, [
        controlCall('continue-math', 'send_message', { agent: 'price/math', message: 'check-twice' }),
      ]);
    if (q.hasText('check-twice')) return messagesAnswer(res, 'double-checked');
    if (q.hasText('ask-more')) return messagesAnswer(res, 'third');
    return messagesAnswer(res, 'done');
  };
  const nestedRun = async (tree, msg) => {
    await tree.prompt(msg);
    await tree.wait();
  };
  const childIds = (tree) => tree.lifecycle('started').map((e) => e.childSessionId);
  const verifyNested = async (tree) => {
    await nestedRun(tree, 'nest');
    const ids = childIds(tree);
    assert.equal(ids.length, 2);
    const [price, math] = ids;
    assert.equal(tree.lifecycle('started')[1].parentSessionId, price);
    assert.equal(tree.lifecycle('finished').length, 2);
    const entry = tree.results(price)[0];
    assert.deepEqual(entry.data.meta, { kind: 'activation', name: 'price/math' });
    assert.equal(controlResult(entry), 'started subagent price/math');
    const failure = tree.results(math)[0];
    assert.equal(failure.data.error?.code, 'DEPTH_EXCEEDED');
    assert.equal(controlResult(failure), 'Error: subagent depth 3 exceeds maxDepth 2');
    assert.equal(tree.events(price).filter((e) => e.type === 'subagent/catalog')[0].data.name, 'math');
    const message = tree
      .events(math)
      .find((e) => e.type === 'user/message' && e.data.source.kind === 'agent-message');
    assert.equal(message.data.source.senderSessionId, price);
    assert.equal(message.data.content[0].text, 'Agent price sent a message: ');
    await nestedRun(tree, 'inspect');
    assert.equal(controlResult(tree.results().at(-1)), nestedList);
    return ids;
  };
  for (const port of spawnPorts) {
    const nested = (label, patch, check, model = nestedModel) =>
      test('SDK nested ' + port[0] + ' ' + label, { timeout: 20000 }, (t) =>
        withControlTree(t, port, model, check, patch)
      );
    nested(
      'delegates twice with local catalog names and full model paths',
      nestedPatch(),
      async (tree, { requests }) => {
        await verifyNested(tree);
        assert.ok(
          requests
            .filter((r) => currentInput(r.body).hasText('ask-math'))[0]
            .body.tools?.some((t) => t.name === 'subagent')
        );
        assert.equal(requests.filter((r) => currentInput(r.body).hasText('ask-more')).length, 0);
        await tree.shutdown();
      }
    );
    nested(
      'counts the root at depth zero and does not reserve a name when denied',
      nestedPatch(0),
      async (tree) => {
        await nestedRun(tree, 'nest');
        assert.equal(childIds(tree).length, 0);
        assert.equal(tree.results()[0].data.error?.code, 'DEPTH_EXCEEDED');
        assert.equal(controlResult(tree.results()[0]), 'Error: subagent depth 1 exceeds maxDepth 0');
        assert.ok(!tree.events().some((e) => e.type === 'subagent/catalog'));
        await tree.shutdown();
      }
    );
    nested('defaults to one level but reports a depth error at the leaf', controlPatch, async (tree) => {
      await nestedRun(tree, 'nest');
      const ids = childIds(tree);
      assert.equal(ids.length, 1);
      assert.equal(tree.results(ids[0])[0].data.error?.code, 'DEPTH_EXCEEDED');
      assert.equal(controlResult(tree.results(ids[0])[0]), 'Error: subagent depth 2 exceeds maxDepth 1');
      await tree.shutdown();
    });
    nested(
      'tool depth overrides the shared default',
      nestedPatch(1).replace('toolName: subagent', 'toolName: subagent, maxDepth: 2'),
      async (tree) => {
        await verifyNested(tree);
        await tree.shutdown();
      }
    );
    nested('holds one capacity pool across levels', nestedPatch(3, 1), async (tree) => {
      await nestedRun(tree, 'nest');
      const ids = childIds(tree);
      assert.equal(ids.length, 1);
      assert.equal(tree.results(ids[0])[0].data.error?.code, 'ACTIVATION_LIMIT_REACHED');
      await nestedRun(tree, 'inspect');
      assert.equal(
        controlResult(tree.results().at(-1)),
        'Subagent capacity: running=0, limit=1\nlead [running] — root agent\nprice [inactive] — check price'
      );
      await tree.shutdown();
    });
    nested('can delegate to depth three and return every slot', nestedPatch(3), async (tree) => {
      await nestedRun(tree, 'nest');
      const ids = childIds(tree);
      assert.equal(ids.length, 3);
      assert.equal(tree.lifecycle('finished').length, 3);
      assert.equal(controlResult(tree.results(ids[1])[0]), 'started subagent price/math/more');
      await nestedRun(tree, 'inspect');
      assert.equal(controlResult(tree.results().at(-1)), nestedList + '\nprice/math/more [inactive] — check more');
      await tree.shutdown();
    });
    for (const target of spawnPorts)
      nested(
        'to ' + target[0] + ' cold-resumes a grandchild without waking the parent',
        nestedPatch(),
        async (tree, { open, requests }) => {
          const [price, math] = await verifyNested(tree);
          await tree.shutdown();
          const cold = await open(target);
          try {
            await cold.resume();
            await nestedRun(cold, 'inspect');
            assert.equal(controlResult(cold.results()[0]), nestedList);
            await nestedRun(cold, 'follow');
            assert.equal(controlResult(cold.results()[1]), 'message delivered to agent price/math');
            assert.ok(
              isDeepStrictEqual(cold.lifecycle('started'), [{ parentSessionId: price, childSessionId: math }])
            );
            assert.equal(cold.lifecycle('finished').length, 1);
            assert.equal(cold.events(price).length, 0);
            assert.ok(
              !cold.events().some((e) => e.type === 'user/message' && e.data.source.kind === 'subagent-settled')
            );
            const req = requests.filter((r) => currentInput(r.body).hasText('check-twice'));
            assert.equal(req.length, 1);
            assert.ok(JSON.stringify(req[0].body.messages).includes('ask-math'));
            assert.equal(cold.events(math).filter((e) => e.type === 'subagent/descriptor').length, 0);
            await cold.shutdown();
          } finally {
            await cold.sdk.close();
          }
        }
      );
  }

  for (const port of spawnPorts) {
    const nested = (label, patch, check, model = nestedModel) =>
      test('SDK nested ' + port[0] + ' ' + label, { timeout: 20000 }, (t) =>
        withControlTree(t, port, model, check, patch)
      );
    nested(
      'gives siblings independent names and follows the full path on disk',
      nestedPatch(),
      async (tree, { open }) => {
        await nestedRun(tree, 'nest');
        await nestedRun(tree, 'right');
        await nestedRun(tree, 'inspect');
        const [price, math, tax, other] = childIds(tree);
        assert.equal(new Set([price, math, tax, other].filter(Boolean)).size, 4);
        const two = nestedList + '\ntax [inactive] — check tax\ntax/math [inactive] — check math';
        assert.equal(controlResult(tree.results().at(-1)), two);
        assert.equal(controlResult(tree.results(tax)[0]), 'started subagent tax/math');
        await tree.shutdown();
        const cold = await open();
        try {
          await cold.resume();
          await nestedRun(cold, 'inspect');
          assert.equal(controlResult(cold.results()[0]), two);
          await nestedRun(cold, 'follow');
          assert.ok(
            isDeepStrictEqual(cold.lifecycle('started'), [{ parentSessionId: price, childSessionId: math }])
          );
          assert.equal(cold.events(other).length, 0);
          await cold.shutdown();
        } finally {
          await cold.sdk.close();
        }
      },
      (body, res) => {
        const q = currentInput(body);
        if (q.hasText('right')) return messagesToolCalls(res, [controlSpawn('tax', 'next-one')]);
        if (q.hasText('next-one')) return messagesToolCalls(res, [controlSpawn('math', 'next-two')]);
        if (q.hasText('ask-math')) return messagesAnswer(res, 'left-done');
        return nestedModel(body, res);
      }
    );
    nested(
      'accepts provider-managed as a tool depth setting',
      nestedPatch(0).replace('toolName: subagent', 'toolName: subagent, maxDepth: provider-managed'),
      async (tree) => {
        await nestedRun(tree, 'nest');
        assert.equal(childIds(tree).length, 3);
        assert.equal(tree.lifecycle('finished').length, 3);
        await tree.shutdown();
      }
    );
    for (const target of spawnPorts)
      nested(
        'to ' + target[0] + ' reopens a seeded fork with an inherited descriptor and catalog',
        nestedForkPatch,
        async (tree, { open, config, requests }) => {
          await nestedRun(tree, 'nest');
          await nestedRun(tree, 'branch');
          const ids = childIds(tree);
          assert.equal(ids.length, 4);
          const [price, tax, resumed, math] = ids;
          assert.ok(resumed === price && math !== tax);
          assert.equal(tree.lifecycle('finished').length, 4);
          const branches = nestedList.replace('price/math', 'price/tax [inactive] — check tax\nprice/math');
          await nestedRun(tree, 'inspect');
          assert.equal(controlResult(tree.results().at(-1)), branches);
          await tree.shutdown();
          const [h, ...rows] = await readV4Rows(await v4LogFor(config.DSH_HOME, math));
          assert.equal(h.delegationDepth, 2);
          assert.equal(h.isSeeded, true);
          assert.ok(h.parentSession === price);
          const own = rows.findIndex((r) => r.type === 'session/end-seed' && r.data.inherited === true) + 1;
          assert.ok(own > 1);
          assert.equal(rows[own - 2].type, 'turn/end');
          assert.deepEqual(
            rows.filter((e) => e.type === 'subagent/descriptor').map((e) => [e.data.provider, e.data.label]),
            [
              ['spawn', 'check price'],
              ['fork', 'check math'],
            ]
          );
          assert.equal(rows[own].type, 'subagent/descriptor');
          assert.deepEqual(
            rows
              .slice(0, own)
              .filter((r) => r.type === 'subagent/catalog')
              .map((e) => e.data.name),
            ['tax']
          );
          const cold = await open(target);
          try {
            await cold.resume();
            await nestedRun(cold, 'inspect');
            assert.equal(controlResult(cold.results()[0]), branches);
            await nestedRun(cold, 'follow');
            assert.equal(controlResult(cold.results()[1]), 'message delivered to agent price/math');
            assert.ok(
              isDeepStrictEqual(cold.lifecycle('started'), [{ parentSessionId: price, childSessionId: math }])
            );
            assert.equal(cold.events(tax).length, 0);
            const req = requests.filter((r) => currentInput(r.body).hasText('check-twice'));
            assert.equal(req.length, 1);
            assert.ok(JSON.stringify(req[0].body.messages).includes('ask-price'));
            await cold.shutdown();
          } finally {
            await cold.sdk.close();
          }
        },
        (body, res) => {
          const q = currentInput(body);
          if (q.hasText('ask-price')) return messagesToolCalls(res, [controlSpawn('tax', 'ask-tax')]);
          if (q.hasText('branch'))
            return messagesToolCalls(res, [
              controlCall('reopen-price', 'send_message', { agent: 'price', message: 'branch-out' }),
            ]);
          if (q.hasText('branch-out'))
            return messagesToolCalls(res, [{ ...controlSpawn('math', 'forked-math'), name: 'subagent_fork' }]);
          return nestedModel(body, res);
        }
      );
  }

  for (const port of spawnPorts) {
    test(
      'SDK nested ' + port[0] + ' interrupts a running grandchild after its parent has finished',
      { timeout: 20000 },
      async (t) => {
        const entered = Promise.withResolvers(),
          closed = Promise.withResolvers();
        let pending;
        const release = () => {
          entered.resolve();
          closed.resolve(false);
          pending?.destroy();
        };
        t.signal.addEventListener('abort', release, { once: true });
        try {
          await withControlTree(
            t,
            port,
            async (body, res) => {
              const q = currentInput(body);
              if (q.hasText('ask-math')) {
                pending = res;
                res.once('close', () => closed.resolve(!res.writableEnded));
                entered.resolve();
                return;
              }
              if (q.hasResult('start-price')) {
                await entered.promise;
                return messagesAnswer(res, 'working');
              }
              if (q.hasText('stop'))
                return messagesToolCalls(res, [
                  controlCall('stop-math', 'interrupt_agent', { agent: 'price/math' }),
                ]);
              return nestedModel(body, res);
            },
            async (tree) => {
              try {
                await tree.prompt('nest');
                await entered.promise;
                const until = async (f) => {
                  while (!f()) await delay(5, undefined, { signal: t.signal });
                };
                await until(
                  () => tree.lifecycle('finished').length && tree.events().some((e) => e.type === 'turn/end')
                );
                const [price, math] = childIds(tree);
                assert.ok(tree.lifecycle('finished')[0].childSessionId === price);
                await tree.prompt('inspect');
                await until(() => controlAnswered(tree, 'catalog'));
                assert.equal(
                  controlResult(controlAnswered(tree, 'catalog')),
                  nestedList.replace('running=0', 'running=1').replace('math [inactive]', 'math [running]')
                );
                await tree.prompt('stop');
                await until(() => controlAnswered(tree, 'stop-math'));
                assert.equal(
                  controlResult(controlAnswered(tree, 'stop-math')),
                  'interrupt requested for agent price/math'
                );
                assert.equal(await closed.promise, true);
                await tree.wait();
                const done = tree.lifecycle('finished');
                assert.equal(done.length, 2);
                assert.ok(done[1].childSessionId === math && done[1].parentSessionId === price);
                assert.equal(tree.lifecycle('started').length, 2);
                assert.ok(
                  !tree.events().some((e) => e.type === 'user/message' && e.data.source.senderSessionId === math)
                );
                await tree.shutdown();
              } finally {
                release();
              }
            },
            nestedPatch()
          );
        } finally {
          release();
        }
      }
    );
  }

  for (const port of spawnPorts)
    test(
      'SDK nested ' + port[0] + ' isolates a broken branch without starting or rewriting any sibling',
      { timeout: 20000 },
      (t) =>
        withControlTree(
          t,
          port,
          (body, res) => {
            const q = currentInput(body);
            if (q.hasText('other')) return messagesToolCalls(res, [controlSpawn('tax', 'ask-tax')]);
            if (q.hasText('ask-math')) return messagesAnswer(res, 'math-done');
            return nestedModel(body, res);
          },
          async (tree, { open, config }) => {
            await nestedRun(tree, 'nest');
            await nestedRun(tree, 'other');
            const [price, math, tax] = childIds(tree);
            await tree.shutdown();
            const log = await v4LogFor(config.DSH_HOME, price);
            const original = await readFile(log, 'utf8'),
              rows = original.split('\n');
            const unchanged = await Promise.all(
              [math, tax].map(async (id) => {
                const path = await v4LogFor(config.DSH_HOME, id);
                return [path, await readFile(path)];
              })
            );
            for (const [status, bytes] of [
              ['corrupt', [...rows.slice(0, 2), 'broken frame', ...rows.slice(3)].join('\n')],
              ['unavailable', '{}\n'],
              ['unavailable', undefined],
            ]) {
              if (bytes === undefined) await rm(log);
              else await writeFile(log, bytes);
              const cold = await open();
              try {
                await cold.resume();
                await nestedRun(cold, 'inspect');
                assert.equal(
                  controlResult(cold.results()[0]),
                  'Subagent capacity: running=0, limit=8\nlead [running] — root agent\nprice [' +
                    status +
                    ']\ntax [inactive] — check tax'
                );
                assert.equal(cold.lifecycle('started').length, 0);
                await cold.shutdown();
              } finally {
                await cold.sdk.close();
              }
              for (const [file, before] of unchanged) assert.ok(before.equals(await readFile(file)));
              if (bytes !== undefined) assert.ok(bytes === (await readFile(log, 'utf8')));
            }
          },
          nestedPatch()
        )
    );

  for (const port of spawnPorts)
    test(
      'SDK nested ' + port[0] + ' keeps the original inherited count across a resumed child delivery',
      { timeout: 20000 },
      (t) =>
        withControlTree(
          t,
          port,
          (body, res) => {
            const q = currentInput(body);
            if (q.hasText('ask-price')) return messagesAnswer(res, 'stub-price');
            if (q.hasText('branch'))
              return messagesToolCalls(res, [
                controlCall('reopen-price', 'send_message', { agent: 'price', message: 'branch-out' }),
              ]);
            if (q.hasText('branch-out'))
              return messagesToolCalls(res, [{ ...controlSpawn('math', 'forked-math'), name: 'subagent_fork' }]);
            return nestedModel(body, res);
          },
          async (tree, { open, requests, config }) => {
            await nestedRun(tree, 'nest');
            await nestedRun(tree, 'branch');
            const [price, , math] = childIds(tree);
            assert.ok(price && math);
            await tree.shutdown();
            const cold = await open();
            try {
              await cold.resume();
              await nestedRun(cold, 'follow');
              assert.equal(controlResult(cold.results()[0]), 'message delivered to agent price/math');
              await cold.shutdown();
            } finally {
              await cold.sdk.close();
            }
            const [h, ...rows] = await readV4Rows(await v4LogFor(config.DSH_HOME, math));
            const fields = requests.map((r) => r.body.dsh_session_log).filter((f) => f?.session.id === math);
            assert.equal(fields.length, 2);
            const end = rows.findIndex((e) => e.type === 'session/end-seed' && e.data.inherited);
            assert.ok(h.parentSession === price && end > 0);
            assert.equal(rows.filter((r) => r.type === 'session/end-seed' && !r.data.inherited).length, 1);
            assert.deepEqual(
              fields.map((f) => f.session.seedLength),
              [end, end]
            );
            for (const f of fields) {
              assert.equal(f.session.delegationDepth, 2);
              assert.ok(f.session.parentSession === price);
              assert.ok(isDeepStrictEqual(f.events, rows.slice(f.afterSeq + 1, f.throughSeq + 1)));
            }
            assert.equal(fields[1].afterSeq, fields[0].throughSeq);
          },
          nestedForkPatch,
          true
        )
    );

  for (const port of spawnPorts)
    test(
      'SDK nested ' + port[0] + ' lets a grandchild claim and complete one root task across restart',
      { timeout: 20000 },
      (t) =>
        withControlTree(
          t,
          port,
          (body, res) => {
            const q = currentInput(body);
            const task = (id, action, expected_revision) =>
              controlCall(id, 'team_task_update', { task_id: 'task-1', action, expected_revision });
            if (q.hasText('make'))
              return messagesToolCalls(res, [
                controlCall('make-card', 'team_task_create', { subject: 'verify', description: 'add' }),
              ]);
            if (q.hasText('ask-math')) return messagesToolCalls(res, [task('take', 'claim', 1)]);
            if (q.hasText('check-twice')) return messagesToolCalls(res, [task('deliver', 'complete', 2)]);
            if (q.hasText('read-card'))
              return messagesToolCalls(res, [controlCall('read', 'team_task_get', { task_id: 'task-1' })]);
            return nestedModel(body, res);
          },
          async (tree, { open }) => {
            await nestedRun(tree, 'make');
            await nestedRun(tree, 'nest');
            const [price, math] = childIds(tree);
            assert.ok(price && math);
            const changes = (t, id) =>
              t
                .events(id)
                .filter((e) => e.type === 'team/task')
                .map((e) => e.data.task);
            assert.equal(changes(tree, math).length + changes(tree, price).length, 0);
            const owned = changes(tree).at(-1);
            assert.equal(owned.revision, 2);
            assert.equal(owned.ownerName, 'price/math');
            assert.ok(owned.ownerId === math);
            await tree.shutdown();
            const cold = await open();
            try {
              await cold.resume();
              await nestedRun(cold, 'follow');
              await nestedRun(cold, 'read-card');
              const item = JSON.parse(controlResult(controlAnswered(cold, 'read')));
              assert.deepEqual([item.status, item.revision, item.owner], ['completed', 3, 'price/math']);
              assert.equal(changes(cold).length, 1);
              assert.equal(cold.events(price).length, 0);
              assert.ok(changes(cold)[0].ownerId === math);
              await cold.shutdown();
            } finally {
              await cold.sdk.close();
            }
          },
          nestedTeamPatch
        )
    );

  for (const port of spawnPorts) {
    const alt = spawnPorts[(spawnPorts.indexOf(port) + 1) % spawnPorts.length];
    test(
      'SDK nested ' + port[0] + ' to ' + alt[0] + ' follows a compressed catalog across processes',
      { timeout: 20000 },
      (t) =>
        withControlTree(
          t,
          port,
          nestedModel,
          async (tree, { open }) => {
            const [price, math] = await verifyNested(tree);
            await tree.shutdown();
            const cold = await open(alt);
            try {
              await cold.resume();
              await nestedRun(cold, 'inspect');
              await nestedRun(cold, 'follow');
              assert.equal(controlResult(cold.results()[0]), nestedList);
              assert.equal(controlResult(cold.results()[1]), 'message delivered to agent price/math');
              assert.ok(
                isDeepStrictEqual(cold.lifecycle('started'), [{ parentSessionId: price, childSessionId: math }])
              );
              await cold.shutdown();
            } finally {
              await cold.sdk.close();
            }
          },
          nestedPatch() + '- id: sessions\n  config: {root: CONTROL_SESSION_PATH, compression: zstd}\n'
        )
    );
    test('SDK nested ' + port[0] + ' keeps file tools read-only at the grandchild', { timeout: 20000 }, (t) =>
      withControlTree(
        t,
        port,
        (body, res) => {
          const q = currentInput(body);
          if (q.hasText('ask-math')) return messagesToolCalls(res, [projectRead('read-one', 'price.txt')]);
          if (q.hasResult('read-one'))
            return messagesToolCalls(res, [projectWrite('hidden-write', 'other', 'forbidden')]);
          return nestedModel(body, res);
        },
        async (tree, { requests, workspace }) => {
          await writeFile(join(workspace, 'price.txt'), '21\n');
          await nestedRun(tree, 'nest');
          await tree.shutdown();
          const child = requests.find((r) => currentInput(r.body).hasText('ask-math'));
          const visible = child.body.tools?.map((t) => t.name) ?? [];
          assert.deepEqual(
            visible.filter((n) => ['read', 'edit', 'write', 'apply_patch'].includes(n)),
            ['read']
          );
          const id = childIds(tree)[1];
          assert.ok(tree.results(id)[1].data.message.isError);
          await assert.rejects(stat(join(workspace, 'other')), { code: 'ENOENT' });
        },
        nestedPatch() + projectReadPatch
      )
    );
  }
}
