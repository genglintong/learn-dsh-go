import test from 'node:test';
import assert from 'node:assert/strict';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { writeFile, readFile } from 'node:fs/promises';
import { parse } from 'yaml';

export function registerPresetHost({
  ports,
  run,
  sdkOK,
  sdkPrompt,
  sdkEvents,
  send,
  messagesToolCalls,
  messagesAnswer,
}) {
  const presetPath = fileURLToPath(new URL('../examples/presets.patch.yml', import.meta.url));
  const configurePresets = async (roomy, extra = '') =>
    writeFile(roomy, (await readFile(roomy, 'utf8')) + '\n' + (await readFile(presetPath, 'utf8')) + extra);
  const toolNames = (req) => req.body.tools?.map((t) => t.name) ?? [];
  const choose = (sdk, sessionId, agentPreset) => sdkOK(sdk, 'agentPresets/select', { sessionId, agentPreset });
  for (const start of ports) {
    const end = ports.find((other) => other !== start);
    test(
      'SDK preset host ' +
        start[0] +
        ' forks a selected header in zstd and reopens an untouched blank in ' +
        end[0],
      { timeout: 32000 },
      async (t) =>
        run(t, async ({ launch, roomy, requests, dir }) => {
          await configurePresets(
            roomy,
            '- id: sessions\n  config: {root: ' + join(dir, 'sessions') + ', compression: zstd}\n'
          );
          const first = await launch(start);
          let child;
          try {
            await sdkOK(first, 'session/create', { sessionId: 'waiting', agentPreset: 'organizer' });
            await sdkOK(first, 'session/create', { sessionId: 'source', agentPreset: 'organizer' });
            await send(first, 'source');
            assert.deepEqual(toolNames(requests[0]), ['todo_write']);
            child = (await sdkOK(first, 'session/fork', { sessionId: 'source' })).sessionId;
            await sdkOK(first, 'shutdown');
          } finally {
            await first.close();
          }
          const resumed = await launch(end);
          try {
            for (const sessionId of [child, 'waiting']) {
              await sdkOK(resumed, 'session/resume', { sessionId });
              await send(resumed, sessionId);
              assert.deepEqual(toolNames(requests.at(-1)), ['todo_write']);
            }
            await sdkOK(resumed, 'shutdown');
          } finally {
            await resumed.close();
          }
        })
    );
    test(
      'SDK preset host ' + start[0] + ' does not reveal private plugin parameters in a public document',
      { timeout: 18000 },
      async (t) =>
        run(t, async ({ launch, roomy }) => {
          await configurePresets(
            roomy,
            '    - id: preset-local\n      name: "@deepseek-ai/dsh-agent-preset"\n      config:\n        id: local\n        plugins:\n          - name: cordis:group\n            group: true\n            config:\n              - name: "@deepseek-ai/dsh-tool-todo"\n                config: {ownerMemo: "wrapping-note"}\n              - name: private-extension\n                disabled: true\n                config: {internal: "basket-note"}\n              - name: local-condition\n                disabled: {__jsExpr: "delivery-note"}\n'
          );
          const sdk = await launch(start);
          try {
            const doc = await sdkOK(sdk, 'agentPresets/read', { agentPreset: 'local' });
            assert.equal(parse(doc.content)[0].config.length, 3);
            const inventory = await sdkOK(sdk, 'agentPresets/inventory', {});
            const local = inventory.find((row) => row.id === 'local');
            assert.equal(local.rows.at(-1).enabled, 'conditional');
            assert.doesNotMatch(
              doc.content + JSON.stringify(inventory),
              /ownerMemo|wrapping-note|basket-note|internal|delivery-note/
            );
            await sdkOK(sdk, 'shutdown');
          } finally {
            await sdk.close();
          }
        })
    );
    test(
      'SDK preset host ' +
        start[0] +
        ' honors the active turn boundary and drops undeclared tools after a blank switch',
      { timeout: 26000 },
      async (t) => {
        const ready = Promise.withResolvers(),
          release = Promise.withResolvers();
        t.signal.addEventListener('abort', () => release.resolve(), { once: true });
        await run(
          t,
          async ({ launch, roomy, requests }) => {
            await configurePresets(roomy);
            const sdk = await launch(start);
            try {
              await sdkOK(sdk, 'session/create', { sessionId: 'before' });
              await choose(sdk, 'before', 'empty');
              await sdkOK(sdk, 'session/prompt', sdkPrompt('before', 'price'));
              await ready.promise;
              const res = await sdk.request('agentPresets/select', {
                sessionId: 'before',
                agentPreset: 'observer',
              });
              assert.equal(res.error?.message, 'agent-preset/locked');
              release.resolve();
              await sdkOK(sdk, 'session/wait', { sessionId: 'before' });
              assert.deepEqual(toolNames(requests[0]), []);
              await sdkOK(sdk, 'shutdown');
            } finally {
              release.resolve();
              await sdk.close();
            }
          },
          async (_, res) => {
            ready.resolve();
            await release.promise;
            messagesAnswer(res, 'done');
          }
        );
      }
    );
  }

  for (const start of ports)
    for (const end of ports) {
      test(
        'SDK preset host ' + start[0] + ' to ' + end[0] + ' restores the selected preset over its creation header',
        { timeout: 32000 },
        async (t) =>
          run(t, async ({ launch, roomy, requests }) => {
            await configurePresets(roomy);
            const sdk = await launch(start);
            try {
              const rows = (await sdkOK(sdk, 'agentPresets/list', {})).presets;
              assert.deepEqual(
                rows.map((v) => [v.id, v.isDefault]),
                [
                  ['observer', true],
                  ['organizer', false],
                  ['empty', false],
                ]
              );
              const d = await sdkOK(sdk, 'agentPresets/read', { agentPreset: 'organizer' });
              assert.equal(parse(d.content)[1].config[0].id, 'tool-todo');
              const sessionId = 'basket';
              const opened = await sdkOK(sdk, 'session/create', { sessionId });
              assert.equal(opened.sessionId, sessionId);
              await choose(sdk, sessionId, 'observer');
              const missing = await sdk.request('agentPresets/select', { sessionId, agentPreset: 'absent' });
              assert.equal(missing.error?.message, 'agent-preset/not-found');
              assert.equal(await choose(sdk, sessionId, 'organizer'), 'organizer');
              await choose(sdk, sessionId, 'organizer');
              const changes = sdkEvents(sdk.frames, sessionId).filter((e) => e.type === 'agent-preset/selected');
              assert.deepEqual(
                changes.map((e) => e.data.agentPreset),
                ['organizer']
              );
              await send(sdk, sessionId);
              assert.deepEqual(toolNames(requests[0]), ['todo_write']);
              assert.ok(JSON.stringify(requests[0].body.system).includes('Organize the shelf.'));
              const locked = await sdk.request('agentPresets/select', { sessionId, agentPreset: 'observer' });
              assert.equal(locked.error?.message, 'agent-preset/locked');
              await send(sdk, 'shelf');
              assert.deepEqual(toolNames(requests[1]), ['read']);
              assert.ok(JSON.stringify(requests[1].body.system).includes('Review the shelf.'));
              await sdkOK(sdk, 'shutdown');
            } finally {
              await sdk.close();
            }
            const resumed = await launch(end);
            try {
              for (const id of ['basket', 'shelf']) {
                await sdkOK(resumed, 'session/resume', { sessionId: id });
                await send(resumed, id);
              }
              assert.deepEqual(requests.slice(2).map(toolNames), [['todo_write'], ['read']]);
              const locked = await resumed.request('agentPresets/select', {
                sessionId: 'basket',
                agentPreset: 'observer',
              });
              assert.equal(locked.error?.message, 'agent-preset/locked');
              await sdkOK(resumed, 'shutdown');
            } finally {
              await resumed.close();
            }
          })
      );
    }
  for (const port of ports) {
    test(
      'SDK preset host ' + port[0] + ' hides a forbidden tool and also blocks its execution',
      { timeout: 22000 },
      async (t) => {
        let count = 0;
        await run(
          t,
          async ({ launch, roomy, requests }) => {
            await configurePresets(roomy);
            const sdk = await launch(port);
            try {
              await send(sdk, 'observe');
              assert.deepEqual(toolNames(requests[0]), ['read']);
              const events = sdkEvents(sdk.frames, 'observe');
              assert.equal(events.filter((x) => x.type === 'todo/write').length, 0);
              assert.ok(events.some((e) => e.type === 'tool/result' && e.data.error?.code === 'UNKNOWN_TOOL'));
              const last = await sdkOK(sdk, 'settings/update', {
                ns: 'agent-preset-registry',
                patch: { selectedDefault: 'empty' },
                expectedRevision: 0,
              });
              assert.equal(last.value.selectedDefault, 'empty');
              await send(sdk, 'none');
              assert.deepEqual(toolNames(requests.at(-1)), []);
              await sdkOK(sdk, 'shutdown');
            } finally {
              await sdk.close();
            }
            const fresh = await launch(port);
            try {
              const roster = await sdkOK(fresh, 'agentPresets/list', {});
              assert.equal(roster.presets.find((v) => v.isDefault).id, 'empty');
              await send(fresh, 'after');
              assert.deepEqual(toolNames(requests.at(-1)), []);
              await fresh.request('shutdown', {});
            } finally {
              await fresh.close();
            }
          },
          (_, res) =>
            ++count === 1
              ? messagesToolCalls(res, [
                  { type: 'tool_use', id: 'hidden', name: 'todo_write', input: { todos: [] } },
                ])
              : messagesAnswer(res, 'done')
        );
      }
    );
    test(
      'SDK preset host ' + port[0] + ' retains a broken definition without starting an unknown plugin',
      { timeout: 22000 },
      async (t) =>
        run(t, async ({ launch, roomy, requests }) => {
          await configurePresets(
            roomy,
            '    - id: preset-bad\n      name: "@deepseek-ai/dsh-agent-preset"\n      config: {id: bad, plugins: [{name: undeclared}]}\n'
          );
          const sdk = await launch(port);
          try {
            const rows = (await sdkOK(sdk, 'agentPresets/list', {})).presets;
            assert.ok(rows.find((r) => r.id === 'bad').broken);
            const result = await sdk.request('session/create', { sessionId: 'none', agentPreset: 'bad' });
            assert.equal(result.error?.message, 'agent-preset/invalid');
            const created = await sdkOK(sdk, 'session/create', { sessionId: 'none', agentPreset: 'empty' });
            assert.equal(created.sessionId, 'none');
            await send(sdk, 'none');
            assert.deepEqual(toolNames(requests[0]), []);
            await sdkOK(sdk, 'shutdown');
          } finally {
            await sdk.close();
          }
        })
    );
  }

  for (const port of ports) {
    test(
      'SDK preset host ' +
        port[0] +
        ' binds a real child to the selected composition without granting the other provider',
      { timeout: 26000 },
      async (t) => {
        let n = 0;
        const extra = `    - id: preset-worker
      name: "@deepseek-ai/dsh-agent-preset"
      config:
        id: worker
        plugins:
          - name: "@deepseek-ai/dsh-tool-fs"
            config: {read: true, readImage: false, write: false, edit: false, applyPatch: false}
          - name: "@deepseek-ai/dsh-tool-subagent"
            config: {provider: spawn, toolName: subagent}
          - name: "@deepseek-ai/dsh-persona"
            config: {prefix: "Check basket prices."}
`;
        await run(
          t,
          async ({ launch, roomy, requests }) => {
            await configurePresets(
              roomy,
              extra + (await readFile(new URL('../examples/fork.patch.yml', import.meta.url), 'utf8'))
            );
            const sdk = await launch(port);
            try {
              await sdkOK(sdk, 'session/create', { sessionId: 'basket', agentPreset: 'worker' });
              await send(sdk, 'basket');
              assert.deepEqual(toolNames(requests[0]), ['read', 'subagent']);
              assert.ok(sdk.frames.some((f) => f.method === 'subagent.finished'));
              const child = requests.find(
                (r) =>
                  JSON.stringify(r.body.messages).includes('price-of-apples') &&
                  !JSON.stringify(r.body.messages).includes('start-apple')
              );
              assert.ok(child);
              assert.deepEqual(toolNames(child), ['read', 'subagent']);
              for (const req of [requests[0], child]) {
                assert.ok(JSON.stringify(req.body.system).includes('Check basket prices.'));
                assert.ok(!JSON.stringify(req.body.system).includes('subagent_fork'));
              }
              await sdkOK(sdk, 'shutdown');
            } finally {
              await sdk.close();
            }
          },
          (_, res) =>
            ++n === 1
              ? messagesToolCalls(res, [
                  {
                    type: 'tool_use',
                    id: 'start-apple',
                    name: 'subagent',
                    input: { name: 'fruit', prompt: 'price-of-apples', description: 'check apples' },
                  },
                ])
              : messagesAnswer(res, 'done')
        );
      }
    );
    test(
      'SDK preset host ' +
        port[0] +
        ' narrows generated program declarations to the same tools the program can call',
      { timeout: 20000 },
      async (t) => {
        const extra = `    - id: preset-code
      name: "@deepseek-ai/dsh-agent-preset"
      config:
        id: code
        plugins:
          - name: "@deepseek-ai/dsh-tool-fs"
          - name: "@deepseek-ai/dsh-tool-registry-ptc"
`;
        await run(t, async ({ launch, roomy, requests }) => {
          const program = await readFile(new URL('../examples/ptc.patch.yml', import.meta.url), 'utf8');
          await configurePresets(
            roomy,
            extra +
              program.slice(program.indexOf('- id: tool-registry-native')) +
              (await readFile(new URL('../examples/nested.patch.yml', import.meta.url), 'utf8'))
          );
          const sdk = await launch(port);
          try {
            await sdkOK(sdk, 'session/create', { sessionId: 'basket', agentPreset: 'code' });
            await send(sdk, 'basket');
            assert.deepEqual(toolNames(requests[0]), ['run_code']);
            const instructions = JSON.stringify(requests[0].body.system);
            assert.ok(instructions.includes('read:'));
            assert.ok(!instructions.includes('todo_write'));
            assert.ok(!instructions.includes('subagent:'));
            await sdkOK(sdk, 'shutdown');
          } finally {
            await sdk.close();
          }
        });
      }
    );
  }
}
