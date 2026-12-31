import test from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { tmpdir } from 'node:os';
import { mkdtemp, rm, mkdir, writeFile } from 'node:fs/promises';
export function registerOfficialProvider({
  projectPorts,
  sdkOK,
  sdkProcess,
  planSDKEnvironment,
  sdkEvents,
  sdkPrompt,
  withModel,
  messagesAnswer,
}) {
  for (const first of projectPorts)
    for (const second of projectPorts) {
      test(
        'SDK official catalog ' + first[0] + ' to ' + second[0] + ' recomputes defaults from a changed patch',
        { timeout: 28000 },
        async (t) => {
          const root = await mkdtemp(join(tmpdir(), 'dsh-model-generation-'));
          const cwd = join(root, 'workspace'),
            patch = join(root, 'pricing.yml');
          try {
            await mkdir(cwd);
            await withModel(
              (_, res) => messagesAnswer(res, 'done'),
              async (env, requests) => {
                const scope = { sessionId: 'pricing' },
                  route = { cwd, provider: 'deepseek-official', model: 'store' };
                for (const [i, port] of [first, second].entries()) {
                  const effort = i ? 'max' : 'low',
                    limit = i ? 4096 : 1024;
                  await writeFile(
                    patch,
                    [
                      '- id: llm-deepseek',
                      '  config:',
                      '    reasoningEffort: ' + effort,
                      '    models:',
                      '      - id: store',
                      '        maxTokens: ' + limit,
                      '        contextWindow: 32768',
                      '',
                    ].join('\n')
                  );
                  const sdk = await sdkProcess(
                    port,
                    { ...planSDKEnvironment(root, env), DSH_STORE: '' },
                    t,
                    ['--patch', patch],
                    undefined,
                    'sdk-minimal'
                  );
                  try {
                    await sdkOK(sdk, 'initialize', route);
                    if (i) await sdkOK(sdk, 'session/resume', scope);
                    await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, i ? 'price again' : 'price'));
                    await sdkOK(sdk, 'session/wait', scope);
                    const events = sdkEvents(sdk.frames, scope.sessionId);
                    const headers = events.filter((e) => e.type === 'request/header').map((e) => e.data);
                    assert.deepEqual(
                      headers.map((row) => row.reason),
                      [i ? 'resume' : 'initial']
                    );
                    assert.equal(events.filter((e) => e.type === 'request/context').length, i ? 0 : 1);
                    assert.deepEqual(headers[0].header.adapterDefaults, { maxTokens: true, reasoningEffort: true });
                    assert.equal(headers[0].header.config.reasoningEffort, effort);
                    assert.equal(headers[0].header.config.maxTokens, limit);
                    assert.equal(requests[i].body.max_tokens, limit);
                    assert.equal(requests[i].body.output_config.effort, effort);
                    await sdkOK(sdk, 'shutdown');
                  } finally {
                    await sdk.close();
                  }
                }
                assert.equal(requests.length, 2);
              }
            );
          } finally {
            await rm(root, { recursive: true, force: true });
          }
        }
      );
    }

  for (const port of projectPorts) {
    test(
      'SDK official catalog ' + port[0] + ' rejects high on a disabled route and allows retry',
      { timeout: 24000 },
      async (t) => {
        const root = await mkdtemp(join(tmpdir(), 'dsh-off-'));
        const cwd = join(root, 'workspace'),
          patch = join(root, 'off.yml');
        try {
          await mkdir(cwd);
          await writeFile(patch, '- id: llm-deepseek\n  config:\n    thinking: disabled\n');
          await withModel(
            (_, res) => messagesAnswer(res, 'done'),
            async (env, requests) => {
              const sdk = await sdkProcess(
                port,
                { ...planSDKEnvironment(root, env), DSH_STORE: '' },
                t,
                ['--patch', patch],
                undefined,
                'sdk-minimal'
              );
              try {
                const provider = 'deepseek-official',
                  model = 'store',
                  sessionId = 'priced';
                const denied = await sdk.request('initialize', { cwd, provider, model, reasoningEffort: 'high' });
                assert.equal(
                  denied.error?.message,
                  'provider "deepseek-official" model "store" does not support reasoning effort "high"'
                );
                assert.equal(requests.length, 0);
                await sdkOK(sdk, 'initialize', { cwd, provider, model });
                await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'price'));
                await sdkOK(sdk, 'session/wait', { sessionId });
                assert.equal(requests.length, 1);
                assert.equal(requests[0].body.thinking.type, 'disabled');
                const header = sdkEvents(sdk.frames, sessionId).find((e) => e.type === 'request/header')?.data
                  .header;
                assert.equal(header.config.reasoningEffort, 'off');
                assert.equal(header.adapterDefaults.reasoningEffort, true);
                await sdkOK(sdk, 'shutdown');
              } finally {
                await sdk.close();
              }
            }
          );
        } finally {
          await rm(root, { recursive: true, force: true });
        }
      }
    );

    for (const [label, source, code] of [
      ['absent', undefined, 'MISSING_CREDENTIAL'],
      ['empty', '', 'MISSING_CREDENTIAL'],
      ['whitespace', '  ', 'INVALID_CREDENTIAL'],
      ['split', 'basket price', 'INVALID_CREDENTIAL'],
    ]) {
      test(
        'SDK official credentials ' + port[0] + ' ' + label + ' stops before IO',
        { timeout: 18000 },
        async (t) => {
          const root = await mkdtemp(join(tmpdir(), 'dsh-empty-'));
          const cwd = join(root, 'workspace'),
            patch = join(root, 'pricing.yml');
          try {
            await mkdir(cwd);
            await writeFile(patch, '- id: llm-deepseek\n  config:\n    apiKeyEnv: DSH_MODEL_EMPTY_API_KEY\n');
            await withModel(
              (_, res) => messagesAnswer(res, 'done'),
              async (env, requests) => {
                const original = port[0] === 'Original';
                const sdk = await sdkProcess(
                  port,
                  { ...planSDKEnvironment(root, env), DSH_STORE: '', DSH_MODEL_EMPTY_API_KEY: source },
                  t,
                  ['--patch', patch],
                  undefined,
                  original ? 'sdk-minimal' : 'lesson-controller'
                );
                const provider = 'deepseek-official',
                  model = 'store',
                  sessionId = 'priced';
                try {
                  await sdkOK(sdk, 'initialize', { cwd, provider, model });
                  if (!original) assert.deepEqual((await sdkOK(sdk, 'models/list', { provider })).models, []);
                  await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'price'));
                  await sdkOK(sdk, 'session/wait', { sessionId });
                  assert.equal(requests.length, 0);
                  const events = sdkEvents(sdk.frames, sessionId);
                  const stream = events.find((e) => e.type === 'assistant/attempt')?.data.stream;
                  assert.deepEqual(
                    stream?.map((e) => e.chunk?.type),
                    ['finish']
                  );
                  assert.equal(stream[0].chunk.reason.failure.code, code);
                  assert.equal(events.find((e) => e.type === 'turn/end')?.data.reason.kind, 'error');
                  if (label === 'split')
                    assert.ok(!JSON.stringify(sdk.frames).includes(source), 'invalid candidate escaped');
                  await sdkOK(sdk, 'shutdown');
                } finally {
                  await sdk.close();
                }
              }
            );
          } finally {
            await rm(root, { recursive: true, force: true });
          }
        }
      );
    }

    for (const [model, settings, window, limit, effort] of [
      ['store-fast', {}, 8192, 1200, 'low'],
      ['store-small', {}, 32768, 2048, 'low'],
      ['store-fast', { maxTokens: 3360, reasoningEffort: 'off' }, 8192, 3360, 'off'],
      ['outside', {}, 32768, 2048, 'low'],
    ])
      test('SDK official catalog ' + port[0] + ' uses ' + model + ' ' + effort, { timeout: 24000 }, async (t) => {
        const root = await mkdtemp(join(tmpdir(), 'dsh-configured-'));
        const original = port[0] === 'Original';
        const patch = fileURLToPath(new URL('../examples/api-models.patch.yml', import.meta.url));
        try {
          const cwd = join(root, 'workspace');
          await mkdir(cwd);
          await withModel(
            (_, res) => messagesAnswer(res, 'done'),
            async (env, requests) => {
              const sdk = await sdkProcess(
                port,
                { ...planSDKEnvironment(root, env), DSH_STORE: '' },
                t,
                ['--patch', patch],
                undefined,
                original ? 'sdk-minimal' : 'lesson-controller'
              );
              try {
                const provider = 'deepseek-official';
                const sessionId = 'priced';
                await sdkOK(sdk, 'initialize', { cwd, provider, model, ...settings });
                await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'price'));
                await sdkOK(sdk, 'session/wait', { sessionId });
                assert.equal(requests.length, 1);
                const { body } = requests[0];
                assert.equal(body.max_tokens, limit);
                assert.equal(body.model, model);
                assert.equal(body.thinking.type, effort === 'off' ? 'disabled' : 'enabled');
                assert.equal(body.output_config?.effort, effort === 'off' ? undefined : effort);
                const events = sdkEvents(sdk.frames, sessionId);
                const context = events.find((e) => e.type === 'request/context')?.data;
                assert.equal(context?.contextWindow, window);
                assert.equal(context?.systemPromptUpdate, model === 'store-fast' ? 'in-history' : undefined);
                const header = events.find((e) => e.type === 'request/header')?.data?.header;
                assert.equal(header?.config.maxTokens, limit);
                assert.equal(header?.config.reasoningEffort, effort);
                assert.equal(!!header.adapterDefaults?.reasoningEffort, !settings.reasoningEffort);
                if (!original) {
                  const { models } = await sdkOK(sdk, 'models/list', { provider });
                  assert.deepEqual(
                    models.map((m) => [
                      m.id,
                      m.context.contextWindow,
                      m.defaultMaxTokens,
                      m.defaultReasoningEffort,
                    ]),
                    [
                      ['store-fast', 8192, 1200, 'low'],
                      ['store-small', 32768, 2048, 'low'],
                    ]
                  );
                  assert.equal(models[0].toolUpdate, 'in-history');
                  assert.equal(models[1].description, 'Small store');
                }
                await sdkOK(sdk, 'shutdown');
              } finally {
                await sdk.close();
              }
            }
          );
        } finally {
          await rm(root, { recursive: true, force: true });
        }
      });
  }

  for (const port of ['Go', 'TypeScript', ...(process.env.DSH_TEST_AUTH_ROOT ? ['Original'] : [])]) {
    test(
      'SDK official catalog ' + port + ' chooses a listing by exact origin and resolved catalog',
      { timeout: 25000 },
      async () => {
        const root = await mkdtemp(join(tmpdir(), 'dsh-directory-'));
        try {
          const go = port === 'Go';
          const result = go
            ? spawnSync(
                'go',
                ['test', './internal/discovery', '-count=1', '-run', '^TestOfficialDirectory$', '-v'],
                { encoding: 'utf8', cwd: fileURLToPath(new URL('../go/', import.meta.url)), timeout: 20000 }
              )
            : spawnSync(
                port === 'Original' ? process.env.DSH_TEST_AUTH_NODE || process.execPath : process.execPath,
                [fileURLToPath(new URL('./official-provider-peer.mjs', import.meta.url)), port],
                {
                  encoding: 'utf8',
                  cwd: root,
                  timeout: 20000,
                  env: { HOME: root, PATH: process.env.PATH, DSH_TEST_AUTH_ROOT: process.env.DSH_TEST_AUTH_ROOT },
                }
              );
          assert.equal(result.status, 0, port + ' directory failed');
          assert.ok(go ? result.stdout.includes('--- PASS: TestOfficialDirectory') : result.stdout.trim() === 'ok');
        } finally {
          await rm(root, { recursive: true, force: true });
        }
      }
    );
  }
}
