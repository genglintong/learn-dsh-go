import { test } from 'node:test';
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { spawn } from 'node:child_process';
import { createServer } from 'node:http';
import { once } from 'node:events';
import { createInterface } from 'node:readline';
import { fileURLToPath } from 'node:url';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { mkdtemp, writeFile, mkdir, rm, readdir, readFile } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import { acceptFile } from './files-fixture.mjs';
import { png, imageBlock } from './image-fixtures.mjs';
import { messagesAnswer, messagesToolCalls } from './sdk-messages-fixture.mjs';
const provider = 'deepseek-account';
const patch = await readFile(new URL('../examples/account.patch.yml', import.meta.url), 'utf8');
const secret = () => randomBytes(22).toString('base64url');
const entry = (id, requirement = '0.1.0') => ({
  id,
  api_capabilities: { anthropic_messages: {} },
  client_requirements: { 'deepseek-harness': { min_version: requirement } },
  context_window: 8700,
  max_output_tokens: 1234,
});
const models = [
  entry('store-chat'),
  entry('later', '99.0.0'),
  { id: 'not-messages' },
  { ...entry('deepseek-flash'), input_modalities: ['text', 'image'] },
];
async function start(run) {
  const root = await mkdtemp(join(tmpdir(), 'dsh-provider-'));
  const account = secret(),
    key = secret();
  const env = { DSH_ACCOUNT_ACCESS_TOKEN: account, DEEPSEEK_API_KEY: key };
  const metrics = { histories: [], uploads: [], images: [], calls: [], reads: 0, other: 0, auth: true, mode: 'ok' };
  const server = createServer(async (req, res) => {
    metrics.auth &&=
      req.headers['x-dsh-auth-token'] === account && !req.headers.authorization && !req.headers['x-api-key'];
    if (req.url === '/models' && req.method === 'GET') {
      metrics.reads++;
      res.setHeader('content-type', 'application/json');
      if (metrics.mode === 'offline') {
        res.writeHead(503).end();
        return;
      }
      res.end(
        JSON.stringify({
          data: metrics.policy
            ? [
                {
                  ...entry('store-chat'),
                  api_capabilities: {
                    anthropic_messages: {
                      tool_update: metrics.policy,
                      system_prompt_update: metrics.policy === 'leading-only' ? 'leading-only' : 'in-history',
                    },
                  },
                },
              ]
            : models,
        })
      );
      return;
    }
    if (req.method === 'POST' && req.url === '/anthropic/v1/files') {
      const parts = [];
      for await (const part of req) parts.push(part);
      await acceptFile(
        req,
        res,
        Buffer.concat(parts),
        metrics.uploads,
        metrics.mode === 'no-files' ? 404 : 200,
        'x-dsh-auth-token'
      );
      return;
    }
    if (req.method !== 'POST' || req.url !== '/anthropic/v1/messages') {
      metrics.other++;
      res.writeHead(404).end();
      return;
    }
    let raw = '';
    for await (const part of req) raw += part;
    const body = JSON.parse(raw);
    metrics.images.push(
      body.messages.flatMap((m) =>
        m.content.filter((c) => c.type === 'image').map((c) => c.source.file_id ?? c.source.type)
      )
    );
    metrics.histories.push({
      updated: body.messages.some(
        (m) =>
          m.role === 'system' && m.content.some((c) => c.type === 'text' && c.text.includes('second store rule'))
      ),
      prefixed: !!body.system?.includes('second store rule'),
      changes: body.messages.flatMap((m) =>
        m.content.filter((b) => b.tool?.name === 'catalog_total').map((b) => b.type)
      ),
      deferred: !!body.tools?.find((t) => t.name === 'catalog_total')?.defer_loading,
      beta: !!req.headers['anthropic-beta']?.includes('mid-conversation-tool-changes'),
    });
    metrics.calls.push({ id: body.model, limit: body.max_tokens });
    if (metrics.mode === 'question') {
      messagesToolCalls(res, [
        {
          type: 'tool_use',
          id: 'pending',
          name: 'ask_user_question',
          input: {
            questions: [
              {
                id: 'format',
                question: 'Pick a format?',
                header: 'Format',
                options: [{ label: 'CSV' }, { label: 'JSON' }],
              },
            ],
          },
        },
      ]);
      return;
    }
    if (metrics.mode === 'quota' || metrics.mode === 'expired') {
      const status = metrics.mode === 'expired' ? 401 : 402;
      res.writeHead(status, { 'content-type': 'application/json' });
      res.end(
        JSON.stringify({
          error: {
            type: status === 401 ? 'authentication_error' : 'invalid_request_error',
            message: status === 401 ? 'authentication failed' : 'Insufficient balance',
          },
        })
      );
      return;
    }
    if (metrics.mode === 'stream') {
      res.writeHead(200, { 'content-type': 'text/event-stream' });
      res.end(
        'event: error\ndata: {"type":"error","error":{"type":"invalid_request_error","code":"insufficient_balance","message":"Insufficient balance"}}\n\n'
      );
      return;
    }
    messagesAnswer(res, 'done');
  });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  env.DSH_ACCOUNT_BASE_URL = 'http://127.0.0.1:' + server.address().port + '/anthropic';
  const config = join(root, 'account.yml');
  try {
    await mkdir(join(root, 'workspace'));
    await writeFile(config, patch);
    await run({ root, env, metrics, config });
    for (const item of await readdir(root, { recursive: true, withFileTypes: true }))
      if (item.isFile()) {
        const bytes = await readFile(join(item.parentPath, item.name));
        assert.ok(!bytes.includes(account) && !bytes.includes(key), 'saved authorization');
      }
  } finally {
    server.close();
    server.closeAllConnections();
    await rm(root, { recursive: true, force: true });
  }
}
async function original(t, { root, env }) {
  const bin = process.env.DSH_TEST_AUTH_NODE || process.execPath;
  const child = spawn(bin, [fileURLToPath(new URL('./provider-original.mjs', import.meta.url))], {
    env: { ...env, PATH: process.env.PATH, HOME: root, DSH_TEST_AUTH_ROOT: process.env.DSH_TEST_AUTH_ROOT },
    cwd: root,
    signal: t.signal,
    stdio: ['pipe', 'pipe', 'ignore'],
  });
  const done = once(child, 'close').catch(() => [-1]);
  const lines = createInterface({ input: child.stdout })[Symbol.asyncIterator]();
  child.stdin.on('error', () => {});
  return {
    async act(model) {
      child.stdin.write(model + '\n');
      const { value, done } = await lines.next();
      if (done) throw new Error('original stopped');
      try {
        return JSON.parse(value);
      } catch {
        throw new Error('original output');
      }
    },
    async close() {
      child.stdin.end();
      await done;
    },
  };
}
export function registerAccountProvider({
  projectPorts,
  projectDeadline,
  sdkProcess,
  sdkOK,
  sdkPrompt,
  sdkEvents,
  planSDKEnvironment,
}) {
  async function local(port, t, { env, config, root }, model) {
    const sdk = await sdkProcess(
      port,
      { ...planSDKEnvironment(root, {}), DSH_STORE: '', ...env },
      t,
      ['--patch', config],
      undefined,
      env.DSH_STORE ? 'sdk-minimal' : 'lesson-controller'
    );
    let seq = 0;
    const init = await sdk.request('initialize', {
      provider,
      model,
      cwd: join(root, 'workspace'),
      capabilities: { userQuestions: true },
    });
    return {
      init,
      sdk,
      async act(name) {
        if (init.error) return init.error.message;
        if (name === 'models') return (await sdkOK(sdk, 'models/list', { provider })).models.map((m) => m.id);
        if (name === 'description')
          return (await sdkOK(sdk, 'models/list', { provider })).models.find((m) => m.id === model)?.description;
        if (name === 'info') {
          const info = (await sdkOK(sdk, 'models/list', { provider })).models.find((m) => m.id === model);
          return [info.context.contextWindow, info.defaultMaxTokens, info.inputModalities];
        }
        const sessionId = 'case-' + ++seq;
        await sdkOK(
          sdk,
          'session/prompt',
          name === 'image'
            ? { sessionId, contentBlocks: [imageBlock(png), imageBlock(png)] }
            : sdkPrompt(sessionId, 'basket price')
        );
        await sdkOK(sdk, 'session/wait', { sessionId });
        assert.ok(
          !env.DSH_ACCOUNT_ACCESS_TOKEN || !JSON.stringify(sdk.frames).includes(env.DSH_ACCOUNT_ACCESS_TOKEN),
          'control channel leak'
        );
        const events = sdkEvents(sdk.frames, sessionId);
        const failure = events.find((e) => e.type === 'assistant/attempt')?.data?.stream?.at(-1)?.chunk
          ?.reason?.failure;
        if (failure) return failure.code;
        return events.some((e) => e.type === 'assistant/message') ? 'ok' : 'no-result';
      },
      async close() {
        try {
          await sdk.request('shutdown', {});
        } finally {
          await sdk.close();
        }
      },
    };
  }
  for (const port of projectPorts
    .filter((p) => p[0] !== 'Original')
    .concat(process.env.DSH_TEST_AUTH_ROOT ? [['Original']] : [])) {
    const isOriginal = port[0] === 'Original';
    const open = (t, args, model) => (isOriginal ? original(t, args) : local(port, t, args, model));
    test('SDK account provider ' + port[0] + ' absent account cannot use an API key', { timeout: 12000 }, (t) =>
      start(async (args) => {
        delete args.env.DSH_ACCOUNT_ACCESS_TOKEN;
        const client = await open(t, args, 'store-chat');
        try {
          assert.deepEqual(await client.act('models'), []);
          assert.equal(await client.act('store-chat'), 'ACCOUNT_SIGN_IN_REQUIRED');
          assert.equal(args.metrics.reads + args.metrics.calls.length + args.metrics.other, 0);
        } finally {
          await client.close();
        }
      })
    );
    test('SDK account provider ' + port[0] + ' cold listing unavailable uses builtins', { timeout: 18000 }, (t) =>
      start(async (args) => {
        args.metrics.mode = 'offline';
        const client = await open(t, args, 'deepseek-v4-pro');
        try {
          assert.deepEqual(await client.act('models'), ['deepseek-flash', 'deepseek-v4-pro']);
          assert.equal(await client.act('deepseek-v4-pro'), 'ok');
          assert.ok(args.metrics.reads >= 1 && args.metrics.auth);
          assert.equal(args.metrics.calls.length, 1);
        } finally {
          await client.close();
        }
      })
    );
    for (const kind of ['in-history', 'addition-only', 'leading-only'])
      test('SDK account provider ' + port[0] + ' tool projection ' + kind, { timeout: 25000 }, (t) =>
        start(async (args) => {
          args.metrics.policy = kind;
          if (isOriginal) {
            const client = await open(t, args, 'store-chat');
            try {
              for (const mode of ['add', 'drop', 'again']) assert.equal(await client.act(mode), 'ok');
            } finally {
              await client.close();
            }
          } else {
            const sessionId = 'policy-history';
            let contexts = 0;
            for (const [i, profile] of ['status-only', 'default', 'status-only', 'default'].entries()) {
              const client = await local(
                port,
                t,
                {
                  ...args,
                  env: {
                    ...args.env,
                    DSH_PROFILE: profile,
                    DSH_SYSTEM_PROMPT: i ? 'second store rule' : 'first store rule',
                    DSH_STORE: join(args.root, 'store'),
                  },
                },
                'store-chat'
              );
              try {
                if (i) await sdkOK(client.sdk, 'session/resume', { sessionId });
                await sdkOK(client.sdk, 'session/prompt', sdkPrompt(sessionId, 'basket price'));
                await sdkOK(client.sdk, 'session/wait', { sessionId });
                contexts += sdkEvents(client.sdk.frames, sessionId).filter(
                  (e) => e.type === 'request/context'
                ).length;
                assert.equal(contexts, 1, 'same model capabilities recorded twice');
              } finally {
                await client.close();
              }
            }
          }
          const observed = args.metrics.histories.slice(isOriginal ? 0 : 1);
          assert.deepEqual(
            observed.map((v) => [v.updated, v.prefixed]),
            Array.from({ length: 3 }, () => [kind !== 'leading-only', kind === 'leading-only'])
          );
          const expected =
            kind === 'in-history'
              ? [
                  ['tool_addition'],
                  ['tool_addition', 'tool_removal'],
                  ['tool_addition', 'tool_removal', 'tool_addition'],
                ]
              : kind === 'addition-only'
                ? [['tool_addition'], [], ['tool_addition']]
                : [[], [], []];
          assert.deepEqual(
            observed.map((v) => v.changes),
            expected
          );
          assert.deepEqual(
            observed.map((v) => v.deferred),
            expected.map((changes) => !!changes.length)
          );
          assert.deepEqual(
            observed.map((v) => v.beta),
            expected.map((changes) => !!changes.length)
          );
        })
      );

    for (const mode of ['files', 'no-files'])
      test('SDK account provider ' + port[0] + ' ' + mode + ' request credential', { timeout: 18000 }, (t) =>
        start(async (args) => {
          args.metrics.mode = mode;
          const client = await open(t, args, 'deepseek-flash');
          try {
            assert.equal(await client.act('image'), 'ok');
            if (mode === 'files') assert.equal(await client.act('image'), 'ok');
            const source = mode === 'files' ? 'file-fixture-1' : 'base64';
            assert.ok(args.metrics.auth);
            assert.equal(args.metrics.other, 0);
            assert.equal(args.metrics.uploads.length, 1);
            assert.deepEqual(
              args.metrics.images,
              Array.from({ length: mode === 'files' ? 2 : 1 }, () => [source, source])
            );
          } finally {
            await client.close();
          }
        })
      );

    if (isOriginal)
      test('SDK account provider Original sign-out only cancels running account work', { timeout: 15000 }, (t) =>
        start(async (args) => {
          const client = await open(t, args, 'store-chat');
          try {
            assert.deepEqual(await client.act('tasks'), [
              true,
              false,
              [[0, { kind: 'hook', reason: 'deepseek-account/signed-out' }, { keepInbox: true }]],
            ]);
          } finally {
            await client.close();
          }
        })
      );

    if (!isOriginal)
      test(
        'SDK account provider ' + port[0] + ' cancels pending interaction and keeps queued mail',
        { timeout: 16000 },
        (t) =>
          start(async (args) => {
            const client = await open(t, args, 'store-chat');
            const { sdk } = client;
            const sessionId = 'shop';
            const events = () => sdkEvents(sdk.frames, sessionId);
            const until = async (fn) => {
              const signal = AbortSignal.any([t.signal, AbortSignal.timeout(4000)]);
              while (!fn()) await delay(10, undefined, { signal });
            };
            try {
              args.metrics.mode = 'question';
              await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'choose'));
              await until(() => sdk.frames.some((f) => f.method === 'user-question/ask')).catch(() =>
                assert.fail('question failed to start')
              );
              await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'after'));
              args.metrics.mode = 'expired';
              assert.equal(await client.act('store-chat'), 'ACCOUNT_TOKEN_INVALID');
              await until(() => events().some((e) => e.type === 'turn/end')).catch(() =>
                assert.fail('sign out did not cancel')
              );
              await sdkOK(sdk, 'session/wait', { sessionId });
              assert.deepEqual(
                events()
                  .filter((e) => e.type === 'turn/end')
                  .map((e) => e.data.reason),
                [{ kind: 'aborted', reason: { kind: 'hook', reason: 'deepseek-account/signed-out' } }]
              );
              assert.equal(events().filter((e) => e.type === 'tool/result').length, 1);
              assert.equal(
                events().filter((e) => e.type === 'agent/inbox/spliced' && e.data.removedCount === 1).length,
                1
              );
              assert.equal(args.metrics.calls.length, 2);
              await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'resume'));
              await sdkOK(sdk, 'session/wait', { sessionId });
              assert.equal(events().filter((e) => e.type === 'turn/start').length, 3);
              assert.equal(args.metrics.calls.length, 2);
            } finally {
              await client.close();
            }
          })
      );

    test('SDK account provider ' + port[0] + ' listing, quota, rejection and sign-in', { timeout: 25000 }, (t) =>
      start(async (args) => {
        const sdk = await open(t, args, 'store-chat');
        const { metrics } = args;
        try {
          assert.deepEqual(await sdk.act('models'), ['store-chat', 'deepseek-flash']);
          assert.deepEqual(await sdk.act('info'), [12000, 1234, ['text']]);
          assert.equal(await sdk.act('description'), 'Shop prices');
          for (const [mode, code] of [
            ['ok', 'ok'],
            ['quota', 'ACCOUNT_QUOTA'],
            ['stream', 'ACCOUNT_QUOTA'],
            ['expired', 'ACCOUNT_TOKEN_INVALID'],
            ['missing', 'ACCOUNT_SIGN_IN_REQUIRED'],
          ]) {
            metrics.mode = mode;
            assert.equal(await sdk.act('store-chat'), code, mode);
          }
          assert.deepEqual(await sdk.act('models'), []);
          assert.equal(metrics.reads, 1);
          assert.ok(metrics.auth, 'unexpected authorization');
          assert.equal(metrics.other, 0);
          assert.deepEqual(
            metrics.calls,
            Array.from({ length: 4 }, () => ({ id: 'store-chat', limit: 1234 }))
          );
        } finally {
          await sdk.close();
        }
      })
    );
    for (const [model, code] of [
      ['later', 'CLIENT_UPGRADE_REQUIRED'],
      ['not-messages', 'MODEL_UNSUPPORTED'],
      ['passthrough', 'ok'],
    ]) {
      test('SDK account provider ' + port[0] + ' admission ' + model, { timeout: 18000 }, (t) =>
        start(async (args) => {
          const sdk = await open(t, args, model);
          try {
            assert.equal(await sdk.act(model), code);
            assert.equal(args.metrics.calls.length, code === 'ok' ? 1 : 0);
            assert.equal(args.metrics.reads, 1);
            assert.ok(args.metrics.auth);
          } finally {
            await sdk.close();
          }
        })
      );
    }
  }
}
