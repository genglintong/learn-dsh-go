import { registerPluginHost } from './sdk-plugin-host.mjs';
import { registerPresetHost } from './sdk-preset-host.mjs';
import { spawnSync } from 'node:child_process';
import { createServer } from 'node:http';
import { randomBytes } from 'node:crypto';
import test from 'node:test';
import assert from 'node:assert/strict';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { mkdtemp, mkdir, writeFile, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { parse } from 'yaml';

export function registerModelHost({
  nativeCompactionPrompt,
  nativeCompactionSummary,
  commandQuery,
  ports,
  sdkProcess,
  sdkOK,
  sdkEvents,
  withModel,
  messagesAnswer,
  messagesToolCalls,
  planSDKEnvironment,
  sdkPrompt,
}) {
  const provider = 'deepseek-official';
  const first = { provider, model: 'store-fast', reasoningEffort: 'off' };
  const next = { provider, model: 'store-small' };
  const patch = fileURLToPath(new URL('../examples/api-models.patch.yml', import.meta.url));
  const header = '# Local basket model\n';
  const method = 'session/selectModel',
    catalog = 'session/modelCatalog';
  const send = async (sdk, sessionId) => {
    await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'price'));
    await sdkOK(sdk, 'session/wait', { sessionId });
  };
  const run = async (t, body, handler) => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-pick-')),
      dir = join(root, 'profile'),
      path = join(dir, 'cordis.patch.yml'),
      cwd = join(root, 'workspace');
    try {
      await mkdir(cwd);
      await mkdir(dir);
      const set = (model) =>
        writeFile(path, header + JSON.stringify([{ id: 'agent-default-model', config: model }]) + '\n');
      await set(first);
      const roomy = join(root, 'models.patch.yml');
      // Both the current and the target models need headroom for a switch.
      await writeFile(roomy, (await readFile(patch, 'utf8')).replace('32768', '262144').replace('8192', '131072'));
      await withModel(handler ?? ((_, res) => messagesAnswer(res, 'done')), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '', DSH_LESSON_PROFILE_DIR: dir };
        const launch = async (port, init = {}, extra = {}, models = roomy) => {
          const sdk = await sdkProcess(
            port,
            { ...config, ...extra },
            t,
            ['--patch', models],
            undefined,
            'lesson-controller'
          );
          try {
            await sdkOK(sdk, 'initialize', { cwd, ...init });
            return sdk;
          } catch (e) {
            await sdk.close();
            throw e;
          }
        };
        await body({ path, dir, launch, set, requests, roomy });
      });
    } finally {
      await rm(root, { recursive: true, force: true });
    }
  };
  registerPluginHost({ ports, run, sdkOK, sdkPrompt, sdkEvents, send, messagesToolCalls });
  registerPresetHost({ ports, run, sdkOK, sdkPrompt, sdkEvents, send, messagesToolCalls, messagesAnswer });

  for (const port of ports) {
    test(
      'SDK settings host ' +
        port[0] +
        ' rejects a stale form, carries live defaults to fresh sessions and leaves the open session alone',
      { timeout: 30000 },
      async (t) =>
        run(t, async ({ launch, requests, set }) => {
          const sdk = await launch(port);
          const ns = 'agent-default-model';
          const describe = async () => {
            const v = await sdkOK(sdk, 'settings/describe', {});
            assert.equal(v.hasDocument, true);
            assert.equal(v.writable, true);
            assert.equal(v.namespaces.length, 1);
            return v.namespaces[0];
          };
          try {
            const d = await describe();
            assert.deepEqual([d.ns, d.applies, d.autoGenerate, d.revision, d.secrets], [ns, 'live', false, 0, []]);
            assert.deepEqual(d.base, { provider, model: 'deepseek-flash' });
            assert.deepEqual(d.value, first);
            assert.deepEqual(d.user, first);
            const root = d.schema.refs[d.schema.uid];
            assert.deepEqual(Object.keys(root.dict).sort(), ['model', 'provider', 'reasoningEffort']);
            assert.equal(d.schema.refs[root.dict.model].meta.required, true);
            await send(sdk, 'old');
            const changed = await sdkOK(sdk, 'settings/replace', { ns, section: next, expectedRevision: 0 });
            assert.deepEqual(changed.value, next);
            assert.equal(changed.revision, 1);
            const stale = await sdk.request('settings/update', { ns, patch: first, expectedRevision: 0 });
            assert.deepEqual(stale.error, {
              code: -32603,
              message: 'settings/conflict',
              data: { ns, expected: 0, actual: 1 },
            });
            const wrong = await sdk.request('settings/update', {
              ns,
              patch: { hidden: 'paper' },
              expectedRevision: 1,
            });
            assert.equal(wrong.error.message, 'settings/rejected');
            assert.equal(JSON.stringify(wrong).includes('paper'), false);
            assert.deepEqual((await sdkOK(sdk, catalog, {})).default, next);
            await send(sdk, 'old');
            await send(sdk, 'fresh');
            assert.deepEqual(
              requests.map((r) => r.body.model),
              [first.model, first.model, next.model]
            );
            const r = await sdkOK(sdk, 'settings/mutate', {
              ns,
              ops: [{ op: 'set', path: ['reasoningEffort'], value: 'off' }],
              expectedRevision: 1,
            });
            assert.deepEqual(r.value, { ...next, reasoningEffort: 'off' });
            await set(first);
            const conflict = await sdk.request('settings/update', { ns, patch: next, expectedRevision: 2 });
            assert.deepEqual(conflict.error?.data, { ns, expected: 2, actual: 3 });
            assert.deepEqual((await describe()).value, first);
            for (const input of [
              { ns, patch: [] },
              { ns, patch: { model: 2 } },
              { ns, patch: { model: '' } },
              { ns, patch: { provider: { __jsExpr: 'none' } } },
              { ns, patch: { model: 'paper' }, expectedRevision: 'not-a-number' },
            ]) {
              assert.ok((await sdk.request('settings/update', input)).error);
            }
            assert.equal((await describe()).revision, 3);
            const patch = await sdkOK(sdk, 'settings/update', {
              ns,
              patch: { model: next.model },
              expectedRevision: 3,
            });
            assert.deepEqual(patch.value, { ...first, model: next.model });
            await sdkOK(sdk, 'shutdown');
          } finally {
            await sdk.close();
          }
        })
    );
  }

  for (const start of ports)
    for (const end of ports) {
      test(
        'SDK model host ' + start[0] + ' to ' + end[0] + ' keeps a session choice separate from a later default',
        { timeout: 32000 },
        async (t) =>
          run(t, async ({ path, launch, set, requests }) => {
            const id = 'shelf',
              other = 'basket';
            const sdk = await launch(start);
            try {
              const view = await sdkOK(sdk, catalog, {});
              assert.deepEqual(view.default, first);
              assert.deepEqual(
                view.groups.find((g) => g.id === provider)?.models.map((m) => m.id),
                [first.model, next.model]
              );
              await send(sdk, id);
              await send(sdk, other);
              for (const bad of [
                { provider, model: 'outside' },
                { ...next, reasoningEffort: 'unknown' },
              ]) {
                const result = await sdk.request(method, { sessionId: id, ...bad });
                assert.equal(result.error?.message, 'session/model-unavailable');
              }
              const out = await sdkOK(sdk, method, { sessionId: id, ...next });
              assert.deepEqual(out, { selected: next });
              assert.deepEqual(await sdkOK(sdk, method, { sessionId: id, ...next }), out);
              await send(sdk, id);
              await send(sdk, other);
              const selections = sdkEvents(sdk.frames, id)
                .filter((e) => e.type === 'model/selection')
                .map((e) => e.data);
              assert.deepEqual(selections, [next]);
              assert.deepEqual(
                requests.map((r) => r.body.model),
                [first.model, first.model, next.model, first.model]
              );
              assert.deepEqual(
                requests.map((r) => r.body.max_tokens),
                [1200, 1200, 2048, 1200]
              );
              assert.equal(requests[2].body.output_config.effort, 'low');
              await sdkOK(sdk, 'shutdown');
            } finally {
              await sdk.close();
            }
            const saved = await readFile(path, 'utf8');
            assert.ok(saved.startsWith(header));
            assert.deepEqual(parse(saved).find((row) => row.id === 'agent-default-model').config, next);
            const resumed = await launch(end);
            try {
              assert.deepEqual((await sdkOK(resumed, catalog, {})).default, next);
              await sdkOK(resumed, 'session/resume', { sessionId: other });
              await send(resumed, other);
              await send(resumed, 'fresh');
              assert.deepEqual(
                requests.slice(4).map((r) => [r.body.model, r.body.thinking.type]),
                [
                  [first.model, 'disabled'],
                  [next.model, 'enabled'],
                ]
              );
              assert.equal(sdkEvents(resumed.frames, other).filter((e) => e.type === 'model/selection').length, 0);
              await sdkOK(resumed, 'shutdown');
            } finally {
              await resumed.close();
            }
          })
      );
    }
  for (const port of ports)
    test(
      'SDK model host ' + port[0] + ' keeps the last header when target pressure is invalid',
      { timeout: 24000 },
      async (t) =>
        run(t, async ({ launch, requests }) => {
          const id = 'paper',
            sdk = await launch(port, {}, {}, patch);
          try {
            await send(sdk, id);
            await sdkOK(sdk, method, { sessionId: id, ...next });
            await send(sdk, id);
            const history = sdkEvents(sdk.frames, id);
            assert.deepEqual(
              history.filter((e) => e.type === 'model/selection').map((e) => e.data),
              [next]
            );
            assert.deepEqual(
              history.filter((e) => e.type === 'request/header').map((e) => e.data.header.config.model),
              [first.model]
            );
            assert.equal(
              history.filter((e) => e.type === 'turn/end').at(-1)?.data.reason.error.code,
              'MODEL_SWITCH_COMPACTION_FAILED'
            );
            assert.equal(requests.length, 1);
            await sdkOK(sdk, method, { sessionId: id, ...first });
            await send(sdk, id);
            assert.deepEqual(
              requests.map((r) => r.body.model),
              [first.model, first.model, first.model]
            );
            await sdkOK(sdk, 'shutdown');
          } finally {
            await sdk.close();
          }
        })
    );

  for (const port of ports)
    test(
      'SDK model host ' + port[0] + ' records the choice before a failed default save',
      { timeout: 24000 },
      async (t) =>
        run(t, async ({ path, launch, set, requests }) => {
          const id = 'paper',
            sdk = await launch(port);
          try {
            await send(sdk, id);
            await writeFile(path, 'bad: document\n');
            const out = await sdkOK(sdk, method, { sessionId: id, ...next });
            assert.deepEqual(out.selected, next);
            await send(sdk, id);
            assert.deepEqual(
              requests.map((r) => r.body.model),
              [first.model, next.model]
            );
            await sdkOK(sdk, 'shutdown');
          } finally {
            await sdk.close();
          }
          assert.equal(sdk.defaultFailures(), 1);
          assert.equal(await readFile(path, 'utf8'), 'bad: document\n');
          await set(first);
          const again = await launch(port);
          try {
            assert.deepEqual((await sdkOK(again, catalog, {})).default, first);
            await sdkOK(again, 'session/resume', { sessionId: id });
            await send(again, id);
            await send(again, 'later');
            assert.deepEqual(
              requests.slice(2).map((r) => r.body.model),
              [next.model, first.model]
            );
            await sdkOK(again, 'shutdown');
          } finally {
            await again.close();
          }
        })
    );
  // The four course-to-course pairs also exercise actual multi-Session history above.
  if (process.env.DSH_TEST_AUTH_ROOT) {
    const original = ['Original'];
    const bridge = async (dir, path, mode) => {
      await writeFile(join(dir, 'in.yml'), await readFile(path));
      const proc = spawnSync(
        process.env.DSH_TEST_AUTH_NODE || process.execPath,
        [fileURLToPath(new URL('./profile-peer.mjs', import.meta.url)), 'Original', mode],
        {
          cwd: dir,
          encoding: 'utf8',
          timeout: 16000,
          env: { HOME: dir, PATH: process.env.PATH, DSH_TEST_AUTH_ROOT: process.env.DSH_TEST_AUTH_ROOT },
        }
      );
      assert.ok(proc.status === 0 && proc.stdout.trim() === 'ok', 'profile peer ' + mode);
      if (mode === 'CrossWrite') await writeFile(path, await readFile(join(dir, 'out.yml')));
    };
    for (const source of [...ports, original])
      for (const target of [...ports, original]) {
        if (source !== original && target !== original) continue;
        test(
          'SDK model host ' + source[0] + ' to ' + target[0] + ' reopens a shared profile document',
          { timeout: 40000 },
          async (t) =>
            run(t, async ({ dir, path, launch }) => {
              if (source === original) await bridge(dir, path, 'CrossWrite');
              else {
                const sdk = await launch(source);
                try {
                  await send(sdk, 'cart');
                  await sdkOK(sdk, method, { sessionId: 'cart', ...next });
                  await sdkOK(sdk, 'shutdown');
                } finally {
                  await sdk.close();
                }
              }
              const saved = await readFile(path, 'utf8');
              assert.ok(saved.startsWith(header));
              assert.deepEqual(parse(saved).find((r) => r.id === 'agent-default-model').config, next);
              if (target === original) await bridge(dir, path, 'CrossRead');
              else {
                const sdk = await launch(target);
                try {
                  assert.deepEqual((await sdkOK(sdk, catalog, {})).default, next);
                  await sdkOK(sdk, 'shutdown');
                } finally {
                  await sdk.close();
                }
              }
            })
        );
      }
  }

  for (const [index, port] of ports.entries())
    test(
      'SDK model host ' + port[0] + ' switches at a step boundary without altering an in-flight model',
      { timeout: 28000 },
      async (t) => {
        const opened = Promise.withResolvers(),
          allow = Promise.withResolvers();
        let firstRequest = true;
        t.signal.addEventListener('abort', () => allow.resolve(), { once: true });
        const handle = async (_, res) => {
          if (!firstRequest) return messagesAnswer(res, 'ok');
          firstRequest = false;
          opened.resolve();
          await allow.promise;
          messagesToolCalls(res, [
            { type: 'tool_use', id: 'total', name: 'catalog_total', input: { quantity: 3 } },
          ]);
        };
        await run(
          t,
          async ({ launch, requests }) => {
            const id = 'price',
              sdk = await launch(port);
            try {
              await sdkOK(sdk, 'session/prompt', sdkPrompt(id, 'three'));
              await opened.promise;
              const chosen = await sdkOK(sdk, method, { sessionId: id, ...next });
              assert.deepEqual(chosen, { selected: next });
              assert.deepEqual(
                requests.map((r) => r.body.model),
                [first.model]
              );
              allow.resolve();
              await sdkOK(sdk, 'session/wait', { sessionId: id });
              const history = sdkEvents(sdk.frames, id);
              assert.deepEqual(
                history.filter((e) => e.type === 'request/header').map((e) => e.data.header.config.model),
                [first.model, next.model]
              );
              assert.ok(
                history.findIndex((e) => e.type === 'model/selection') <
                  history.findIndex((e) => e.type === 'assistant/message')
              );
              assert.deepEqual(
                requests.map((r) => [r.body.model, r.body.thinking.type, r.body.max_tokens]),
                [
                  [first.model, 'disabled', 1200],
                  [next.model, 'enabled', 2048],
                ]
              );
              await sdkOK(sdk, 'shutdown');
            } finally {
              allow.resolve();
              await sdk.close();
            }
            const reader = await launch(ports[1 - index]);
            try {
              await sdkOK(reader, 'session/resume', { sessionId: id });
              await send(reader, id);
              assert.deepEqual(
                requests.map((r) => r.body.model),
                [first.model, next.model, next.model]
              );
              await sdkOK(reader, 'shutdown');
            } finally {
              await reader.close();
            }
          },
          handle
        );
      }
    );

  const initialize = 'session/initializeDefaultModel';
  const member = 'deepseek-account';
  const firstMember = { provider: member, model: 'store-chat', reasoningEffort: 'low' };
  if (process.env.DSH_TEST_AUTH_ROOT)
    test(
      'SDK model host Original selects before persistence and checks configured API references',
      { timeout: 18000 },
      async () => {
        const dir = await mkdtemp(join(tmpdir(), 'dsh-controller-'));
        try {
          const proc = spawnSync(
            process.env.DSH_TEST_AUTH_NODE || process.execPath,
            [fileURLToPath(new URL('./controller-original.mjs', import.meta.url))],
            {
              cwd: dir,
              timeout: 15000,
              encoding: 'utf8',
              env: { HOME: dir, PATH: process.env.PATH, DSH_TEST_AUTH_ROOT: process.env.DSH_TEST_AUTH_ROOT },
            }
          );
          assert.ok(proc.status === 0 && proc.stdout.trim() === 'ok', 'original controller did not pass');
        } finally {
          await rm(dir, { recursive: true, force: true });
        }
      }
    );

  const usingAccount = async (t, fn) =>
    run(t, async (lab) => {
      const value = randomBytes(24).toString('hex');
      const calls = [];
      let isolated = true;
      const service = createServer(async (req, res) => {
        isolated &&=
          req.headers['x-dsh-auth-token'] === value && !req.headers.authorization && !req.headers['x-api-key'];
        if (req.method === 'GET' && req.url === '/models') {
          res.setHeader('content-type', 'application/json');
          res.end(
            JSON.stringify({
              data: ['undeclared', 'store-chat', 'shop'].map((id) => ({
                id,
                client_requirements:
                  id === 'undeclared' ? undefined : { 'deepseek-harness': { min_version: '0.1.0' } },
                api_capabilities: { anthropic_messages: {} },
                context_window: 262144,
                max_output_tokens: 1234,
              })),
            })
          );
          return;
        }
        if (req.url !== '/anthropic/v1/messages') return res.writeHead(404).end();
        const chunks = [];
        for await (const part of req) chunks.push(part);
        const body = JSON.parse(Buffer.concat(chunks));
        calls.push({ model: body.model, limit: body.max_tokens, effort: body.output_config?.effort });
        messagesAnswer(res, body.max_tokens === 65536 ? nativeCompactionSummary : 'done');
      });
      await new Promise((resolve) => service.listen(0, '127.0.0.1', resolve));
      try {
        const env = {
          DSH_ACCOUNT_BASE_URL: 'http://127.0.0.1:' + service.address().port + '/anthropic',
          DSH_ACCOUNT_ACCESS_TOKEN: value,
        };
        const opts = join(lab.dir, 'providers.yml');
        await writeFile(
          opts,
          (await readFile(lab.roomy, 'utf8')) +
            '- insert:\n  - id: llm-deepseek-account\n    name: "@deepseek-ai/dsh-llm-deepseek-account"\n    config:\n      reasoningEffort: low\n      modelsTimeoutMs: 2000\n'
        );
        await fn({
          ...lab,
          calls,
          connect: (port, overrides = {}, init = {}) => lab.launch(port, init, { ...env, ...overrides }, opts),
        });
        assert.equal(isolated, true, 'credential boundary');
        assert.ok(!(await readFile(lab.path, 'utf8')).includes(value));
      } finally {
        service.close();
        service.closeAllConnections();
      }
    });

  for (const port of ports) {
    test(
      'SDK model host ' + port[0] + ' initializes after login and keeps available saved effort',
      { timeout: 33000 },
      async (t) =>
        usingAccount(t, async ({ connect, set, path, calls }) => {
          const noAPI = { DEEPSEEK_API_KEY: '' };
          const original = await readFile(path, 'utf8');
          const one = await connect(port);
          try {
            await sdkOK(one, initialize, {});
            assert.equal(await readFile(path, 'utf8'), original);
            await sdkOK(one, 'shutdown');
          } finally {
            await one.close();
          }
          const two = await connect(port, noAPI);
          try {
            assert.deepEqual((await sdkOK(two, catalog, {})).routableProviders, [member]);
            await sdkOK(two, initialize, {});
            assert.deepEqual((await sdkOK(two, catalog, {})).default, firstMember);
            await send(two, 'member');
            assert.deepEqual(calls, [{ model: firstMember.model, limit: 1234, effort: 'low' }]);
            await sdkOK(two, 'shutdown');
          } finally {
            await two.close();
          }
          const retained = { ...firstMember, model: 'shop', reasoningEffort: 'off' };
          await set(retained);
          const saved = await readFile(path, 'utf8');
          const three = await connect(port, noAPI);
          try {
            await sdkOK(three, initialize, {});
            assert.deepEqual((await sdkOK(three, catalog, {})).default, retained);
            assert.equal(await readFile(path, 'utf8'), saved);
            await sdkOK(three, 'shutdown');
          } finally {
            await three.close();
          }
          await set(first);
          const four = await connect(port, { ...noAPI, DSH_ACCOUNT_ACCESS_TOKEN: '' });
          try {
            assert.equal(
              (await four.request(initialize, {})).error?.message,
              'session/provider-models-unavailable'
            );
            assert.deepEqual((await sdkOK(four, catalog, {})).routableProviders, []);
            assert.equal(await readFile(path, 'utf8'), original);
            await sdkOK(four, 'shutdown');
          } finally {
            await four.close();
          }
        })
    );
    test(
      'SDK model host ' + port[0] + ' changes providers without sharing routing or credentials',
      { timeout: 25000 },
      async (t) =>
        usingAccount(t, async ({ connect, calls, requests }) => {
          const id = 'shelf';
          const sdk = await connect(port);
          try {
            const view = await sdkOK(sdk, catalog, {});
            assert.deepEqual(view.routableProviders, [provider, member]);
            assert.deepEqual(
              view.groups[1].models.map((m) => m.id),
              ['store-chat', 'shop']
            );
            await send(sdk, id);
            await send(sdk, 'cart');
            await sdkOK(sdk, method, { sessionId: id, ...firstMember });
            await send(sdk, id);
            await send(sdk, 'cart');
            assert.deepEqual(calls, [{ model: 'store-chat', limit: 1234, effort: 'low' }]);
            assert.deepEqual(
              requests.map((r) => r.body.model),
              [first.model, first.model, first.model]
            );
            await sdkOK(sdk, 'shutdown');
          } finally {
            await sdk.close();
          }
          const again = await connect(port);
          try {
            assert.deepEqual((await sdkOK(again, catalog, {})).default, firstMember);
            await sdkOK(again, 'session/resume', { sessionId: 'cart' });
            await send(again, 'cart');
            await send(again, 'other');
            assert.deepEqual(
              requests.map((r) => r.body.model),
              [first.model, first.model, first.model, first.model]
            );
            assert.deepEqual(
              calls.map((c) => c.model),
              ['store-chat', 'store-chat']
            );
            await sdkOK(again, 'shutdown');
          } finally {
            await again.close();
          }
        })
    );
  }
  for (const reopen of [false, true])
    for (const port of ports)
      test(
        'SDK model host ' +
          port[0] +
          ' summarizes the answered provider before the pending switch' +
          (reopen ? ' after restart' : ''),
        { timeout: 30000 },
        async (t) =>
          usingAccount(t, async ({ connect, calls, requests, set }) => {
            await set(firstMember);
            const id = 'archive';
            let sdk = await connect(port, { DSH_SDK_COMMANDS: 'compact' });
            try {
              await sdkOK(sdk, 'session/prompt', sdkPrompt(id, nativeCompactionPrompt));
              await sdkOK(sdk, 'session/wait', { sessionId: id });
              assert.deepEqual(
                calls.map((c) => c.model),
                ['store-chat']
              );
              await sdkOK(sdk, method, { sessionId: id, ...next });
              if (reopen) {
                await sdkOK(sdk, 'shutdown');
                await sdk.close();
                sdk = await connect(port, { DSH_SDK_COMMANDS: 'compact' });
                await sdkOK(sdk, 'session/resume', { sessionId: id });
              }
              const answer = await commandQuery(sdk, id, '/compact');
              assert.equal(answer.execution.result.kind, 'success');
              assert.deepEqual(
                calls.map((c) => [c.model, c.limit]),
                [
                  ['store-chat', 1234],
                  ['store-chat', 65536],
                ]
              );
              assert.equal(requests.length, 0);
              await send(sdk, id);
              assert.deepEqual(
                requests.map((r) => r.body.model),
                [next.model]
              );
              await sdkOK(sdk, 'shutdown');
            } finally {
              await sdk.close();
            }
          })
      );
  for (const port of ports)
    test(
      'SDK model host ' + port[0] + ' falls back to last header when no assistant has answered',
      { timeout: 25000 },
      async (t) => {
        const handle = (body, res) => {
          if (body.max_tokens === 65536) return messagesAnswer(res, nativeCompactionSummary);
          res
            .writeHead(400, { 'content-type': 'application/json' })
            .end(JSON.stringify({ error: { type: 'invalid_request_error', message: 'invalid input' } }));
        };
        await run(
          t,
          async ({ launch, requests }) => {
            const sdk = await launch(port, {}, { DSH_SDK_COMMANDS: 'compact' });
            const id = 'pending';
            try {
              for (let i = 0; i < 2; i++) {
                await sdkOK(sdk, 'session/prompt', sdkPrompt(id, nativeCompactionPrompt));
                await sdkOK(sdk, 'session/wait', { sessionId: id });
              }
              assert.equal(sdkEvents(sdk.frames, id).filter((e) => e.type === 'assistant/message').length, 0);
              await sdkOK(sdk, method, { sessionId: id, ...next });
              const command = await commandQuery(sdk, id, '/compact');
              assert.equal(command.execution.result.kind, 'success');
              assert.deepEqual(
                requests.map((r) => [r.body.model, r.body.max_tokens]),
                [
                  [first.model, 1200],
                  [first.model, 1200],
                  [first.model, 65536],
                ]
              );
              await sdkOK(sdk, 'shutdown');
            } finally {
              await sdk.close();
            }
          },
          handle
        );
      }
    );
}
