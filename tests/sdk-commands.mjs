import { imageBlock, png } from './image-fixtures.mjs';
import assert from 'node:assert/strict';
import test from 'node:test';
import { spawnSync } from 'node:child_process';
import { readFile, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { commandScenario } from './commands-scenario.mjs';
const patch = await readFile(new URL('../examples/commands.patch.yml', import.meta.url), 'utf8');
const permission = `    - id: bash-sandbox
      name: "@deepseek-ai/dsh-bash-sandbox"
    - id: approval
      name: "@deepseek-ai/dsh-user-approval"
    - id: permission
      name: "@deepseek-ai/dsh-permission-presets"
      config:
        defaultPreset: fixture-read
        presets:
          fixture-read: {sandbox: read-only, approval: ask}
          fixture-write: {sandbox: workspace-write, approval: ask}
`;
const scope = { sessionId: 'files' };

export function registerCommands({ projectPorts, withProject, sdkOK, sdkPrompt, projectDeadline }) {
  if (process.env.DSH_TEST_COMMAND_ROOT)
    test('SDK commands Original components handle raw lines without an SDK client', async () => {
      const root = await mkdtemp(join(tmpdir(), 'dsh-command-'));
      try {
        // Give the helper a non-directory as DSH_HOME so the upstream identity stays in memory.
        const home = join(root, 'no-storage');
        await writeFile(home, '');
        const run = spawnSync(
          process.env.DSH_TEST_COMMAND_NODE || process.execPath,
          [fileURLToPath(new URL('./commands-official.mjs', import.meta.url))],
          {
            cwd: root,
            env: {
              PATH: process.env.PATH,
              HOME: root,
              DSH_HOME: home,
              DSH_TEST_COMMAND_ROOT: process.env.DSH_TEST_COMMAND_ROOT,
            },
            timeout: 10000,
          }
        );
        assert.equal(run.status, 0, run.stderr?.toString().match(/commands-(?:official|scenario)\.mjs:\d+/)?.[0]);
      } finally {
        await rm(root, { recursive: true, force: true });
      }
    });
  for (const port of projectPorts) {
    test(
      'SDK commands ' + port[0] + ' sends a bare permission name to the model only on the query path',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, patch + permission, async ({ sdk, events, requests, shutdown }) => {
          for (const [line, kind] of [
            ['/权限', 'prompt'],
            ['/permission fixture-read', 'command'],
            ['/权限\u3000missing', 'command'],
          ]) {
            const receipt = await sdkOK(sdk, 'session/query', sdkPrompt('files', line));
            assert.equal(receipt.kind, kind);
            if (line.endsWith('missing')) assert.equal(receipt.execution.result.kind, 'error');
            await sdkOK(sdk, 'session/wait', scope);
          }
          assert.equal(requests.length, 1);
          assert.deepEqual(
            events()
              .filter((e) => e.type === 'command/run')
              .map((e) => e.data.args),
            [' fixture-read', ' missing']
          );
          await shutdown();
        });
      }
    );
    const label = 'SDK commands ' + port[0] + ' ';
    test(
      label + 'routes only SDK spellings and rejects host methods on minimal',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, patch, async ({ sdk, events, requests, shutdown }) => {
          const f = await sdk.request('commands/list', scope);
          assert.ok(f.error);
          const seen = [];
          for (const line of [
            ' /目标 ',
            ' /压缩 ',
            '/反馈 price',
            '/feedback price',
            '/export',
            '/compact x',
            '/计划\u00a0off',
            '/permission',
          ]) {
            const result = await sdkOK(sdk, 'session/query', sdkPrompt('files', line));
            seen.push(result.kind);
            await sdkOK(sdk, 'session/wait', scope);
          }
          await sdkOK(sdk, 'session/prompt', sdkPrompt('files', '/goal'));
          await sdkOK(sdk, 'session/wait', scope);
          assert.deepEqual(seen, [
            'command',
            'command',
            'prompt',
            'prompt',
            'prompt',
            'prompt',
            'command',
            'prompt',
          ]);
          assert.equal(requests.length, 6);
          assert.deepEqual(
            events()
              .filter((e) => e.type === 'command/run')
              .map((e) => [e.data.name, e.data.args]),
            [
              ['goal', ''],
              ['compact', ''],
              ['plan', ' off'],
            ]
          );
          assert.equal(events().filter((e) => e.type === 'feedback/record').length, 0);
          await shutdown();
        });
      }
    );
    if (port[0] === 'Original') continue;
    const host = (sdk, line, attachments = []) => sdkOK(sdk, 'commands/execute', { ...scope, line, attachments });
    test(label + 'keeps raw arguments and feedback off the model route', projectDeadline(port), async (t) => {
      await withProject(
        t,
        port,
        patch,
        async ({ sdk, events, requests, shutdown, open }) => {
          await commandScenario({
            list: () => sdkOK(sdk, 'commands/list', scope),
            execute: (...args) => host(sdk, ...args),
            record: (params) => sdkOK(sdk, 'session-feedback/record', params),
            events,
          });
          assert.equal(requests.length, 0);
          assert.ok(!sdk.frames.some((f) => f.method === 'session.query.completed'));
          for (const bad of [{ category: 'invented' }, { text: 42 }, { text: null }, { category: null }]) {
            assert.ok((await sdk.request('session-feedback/record', { ...scope, ...bad })).error);
          }
          assert.equal(events().filter((e) => e.type === 'feedback/record').length, 4);
          await shutdown();
          const next = await open();
          try {
            await next.resume();
            await sdkOK(next.sdk, 'session/prompt', sdkPrompt('files', 'reply'));
            await sdkOK(next.sdk, 'session/wait', scope);
            assert.equal(requests.length, 1);
            assert.ok(!JSON.stringify(requests[0].body.messages).includes('price 42'));
            const result = await host(next.sdk, '/feedback new');
            assert.equal(result.result.kind, 'success');
            assert.ok(!events().some((e) => e.data.commandId === result.commandId));
            await next.shutdown();
          } finally {
            await next.sdk.close();
          }
        },
        { controller: true }
      );
    });
    test(
      label + 'distinguishes a host command from a query waiting for its own turn',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          patch,
          async ({ sdk, requests, events, shutdown }) => {
            const plan = await host(sdk, '/plan \tfind the unit price   ');
            assert.equal(plan.result.kind, 'success');
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(requests.length, 1);
            assert.equal(events().find((e) => e.type === 'command/run').data.args, ' \tfind the unit price   ');
            assert.ok(!sdk.frames.some((f) => f.method === 'session.query.completed'));
            const query = await sdkOK(sdk, 'session/query', sdkPrompt('files', '/计划 off'));
            assert.equal(query.execution.result.text, 'Plan mode off.');
            assert.deepEqual(
              sdk.frames.filter((f) => f.method === 'session.query.completed').map((f) => f.params.commandId),
              [query.execution.commandId]
            );
            const goal = await host(sdk, '/goal compare 42');
            assert.equal(goal.result.kind, 'success');
            assert.match((await host(sdk, '/goal')).result.text, /compare 42/);
            assert.equal((await host(sdk, '/goal clear')).result.text, 'Goal cleared.');
            assert.equal(sdk.frames.filter((f) => f.method === 'session.query.completed').length, 1);
            await shutdown();
          },
          { controller: true }
        );
      }
    );
    test(
      label + 'returns the current permission without a write or a model request',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          patch + permission,
          async ({ sdk, requests, events, shutdown }) => {
            assert.deepEqual(
              (await sdkOK(sdk, 'commands/list', scope)).map((d) => d.name),
              ['compact', 'export', 'feedback', 'goal', 'permission', 'plan']
            );
            assert.equal(
              (await host(sdk, '/permission')).result.text,
              'current preset fixture-read (available: fixture-read, fixture-write)'
            );
            assert.equal(events().filter((e) => e.type === 'permission/preset').length, 0);
            assert.equal((await host(sdk, '/permission fixture-write')).result.text, 'preset fixture-write');
            assert.match((await host(sdk, '/permission \t')).result.text, /current preset fixture-write /);
            assert.equal(requests.length, 0);
            await shutdown();
          },
          { controller: true }
        );
      }
    );
    test(
      label + 'does not grant host commands just by selecting the controller',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          '',
          async ({ sdk, events, shutdown }) => {
            assert.deepEqual(await sdkOK(sdk, 'commands/list', scope), []);
            assert.equal(await host(sdk, '/feedback price'), null);
            assert.ok((await sdk.request('session-feedback/record', scope)).error);
            assert.equal(events().filter((e) => e.type === 'command/run').length, 0);
            await shutdown();
          },
          { controller: true }
        );
      }
    );
  }
  test('SDK commands TypeScript scopes keep exact names separate from builtin aliases', async () => {
    const { CommandRegistry } = await import('../dist/ts/commands.js');
    const r = new CommandRegistry({ goal: true, permission: true });
    const local = { name: 'goal', description: 'local', action: 'fixture' };
    const dispose = r.register('a', local);
    assert.throws(() => r.register('a', local));
    assert.equal(r.raw('a', '/goal   a ').action, 'fixture');
    assert.equal(r.query('a', '/goal'), undefined);
    assert.equal(r.query('a', '/目标'), undefined);
    assert.equal(r.query('b', '/目标').action, 'goal');
    dispose();
    assert.equal(r.query('a', '/目标').action, 'goal');
    const replacement = r.register('a', local);
    dispose();
    assert.equal(r.raw('a', '/goal').action, 'fixture');
    replacement();
    const alias = new CommandRegistry();
    const catalog = r.list('a');
    alias.register('', { ...catalog[0], name: 'aim', action: 'goal' });
    catalog[0].input.hint = 'changed';
    assert.notEqual(alias.list('a')[0].input.hint, 'changed');
    assert.equal(alias.query('a', ' \ufeff/目标\u3000\u3000a ').args, ' \u3000a');
    assert.equal(alias.query('a', '/goal').name, 'aim');
    assert.equal(alias.query('a', '/goal\u0085a'), undefined);
    assert.equal(alias.raw('a', '/目标'), undefined);
    assert.equal(r.query('a', '/permission'), undefined);
    assert.equal(r.query('a', '/权限  read ').args, '  read');
  });
  for (const writer of projectPorts.filter((p) => p[0] !== 'Original')) {
    for (const model of ['deepseek-v4-pro', 'deepseek-flash'])
      test(
        'SDK commands ' + writer[0] + ' admits an image before a plan transition and pairs failures on ' + model,
        projectDeadline(writer),
        async (t) => {
          await withProject(
            t,
            writer,
            patch,
            async ({ sdk, events, requests, shutdown }) => {
              const execute = (line, attachments) =>
                sdkOK(sdk, 'commands/execute', { ...scope, line, attachments });
              const rejected = await execute('/plan off', [imageBlock(png)]);
              assert.equal(rejected.result.text, 'Attachments cannot accompany /plan off.');
              const invalid = await execute('/plan on', [{ type: 'text', text: 'bad' }]);
              assert.equal(invalid.result.kind, 'error');
              assert.equal(events().filter((e) => e.type === 'plan/mode').length, 0);
              assert.equal(requests.length, 0);
              const plan = await execute('/plan check', [imageBlock(png)]);
              await sdkOK(sdk, 'session/wait', scope);
              assert.equal(plan.result.kind, 'success');
              assert.equal(requests.length, 1);
              assert.ok(
                events().some((e) => e.type === 'user/message' && e.data.content.some((b) => b.type === 'image'))
              );
              assert.equal(
                requests[0].body.messages.some(
                  (m) => Array.isArray(m.content) && m.content.some((b) => b.type === 'image')
                ),
                model === 'deepseek-flash'
              );
              assert.deepEqual(
                events()
                  .filter((e) => e.type === 'command/done')
                  .map((e) => e.data.commandId),
                [rejected.commandId, invalid.commandId, plan.commandId]
              );
              await shutdown();
            },
            { controller: true, model }
          );
        }
      );
    for (const reader of projectPorts) {
      test(
        'SDK commands ' + writer[0] + ' to ' + reader[0] + ' resumes feedback and export events as log only',
        projectDeadline(reader),
        async (t) => {
          await withProject(
            t,
            writer,
            patch,
            async ({ sdk, requests, shutdown, open }) => {
              await sdkOK(sdk, 'commands/execute', { ...scope, line: '/feedback offline-test-501' });
              await sdkOK(sdk, 'commands/execute', { ...scope, line: '/export' });
              await sdkOK(sdk, 'session/prompt', sdkPrompt('files', 'initial'));
              await sdkOK(sdk, 'session/wait', scope);
              await shutdown();
              const next = await open(reader, patch, false);
              try {
                await next.resume();
                await sdkOK(next.sdk, 'session/prompt', sdkPrompt('files', 'follow-up'));
                await sdkOK(next.sdk, 'session/wait', scope);
                await next.shutdown();
                assert.equal(requests.length, 2);
                const messages = JSON.stringify(requests[1].body.messages);
                assert.ok(messages.includes('initial') && messages.includes('follow-up'));
                assert.ok(!messages.includes('offline-test-501') && !messages.includes('download requested'));
              } finally {
                await next.sdk.close();
              }
            },
            { controller: true }
          );
        }
      );
    }
  }
}
