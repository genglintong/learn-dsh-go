import { registerInterruptedWrites } from './sdk-interrupted-writes.mjs';
import { registerSettlements } from './sdk-settlement.mjs';
import { registerLeaseCases } from './sdk-lease.mjs';
import { registerProjectionComponent } from './projection-component.mjs';
import { registerApplications } from './applications.mjs';
import { registerModelHost } from './sdk-default-model.mjs';

import { registerHeadless, registerHeadlessProjection } from './cli-headless.mjs';
import { sdkBundleRead } from './cli-bundle-boot.mjs';
import { registerLauncher } from './cli-launcher.mjs';
import { registerPluginCLI } from './cli-plugin.mjs';
import { registerHMR, registerLiveSessions } from './sdk-hmr.mjs';

import { registerPluginTool } from './sdk-plugin-tool.mjs';

import { registerPluginPackages } from './sdk-plugin-packages.mjs';
import { registerPluginProfile } from './sdk-plugin-profile.mjs';
import { registerPlugin } from './sdk-plugin.mjs';
import { registerPresets } from './sdk-presets.mjs';
import { registerSettings } from './sdk-settings.mjs';
import { registerProfile } from './sdk-profile.mjs';

import { registerOfficialProvider } from './sdk-official-provider.mjs';
import { registerAccountProvider } from './sdk-account-provider.mjs';

import { registerDirectory } from './sdk-directory.mjs';

import { registerAccount } from './sdk-account.mjs';

import { registerAuthorization } from './sdk-auth.mjs';
import { registerProjectionCache } from './sdk-projection-cache.mjs';
import { registerStorage } from './sdk-storage.mjs';
import { registerJobObservers } from './sdk-job-observer.mjs';
import { registerWorkflows } from './sdk-workflow.mjs';
import { registerPTC } from './sdk-ptc.mjs';

import { registerCommands } from './sdk-commands.mjs';
import { registerPowerShell } from './sdk-pwsh.mjs';

import { registerExportContracts } from './session-export.mjs';
import { registerQueryContracts } from './session-query.mjs';
import { registerNestedContracts } from './sdk-nested.mjs';

import { registerDeliveryContracts } from './sdk-delivery.mjs';
import { registerTitleContracts } from './sdk-title.mjs';
import { registerWebContracts } from './sdk-web.mjs';
import { registerMCPContracts } from './sdk-mcp.mjs';
import { registerTimerContracts } from './timer-fixture.mjs';
import { registerJobContracts } from './sdk-jobs.mjs';
import { registerTeamContracts } from './sdk-team.mjs';
import { registerChildForkContracts } from './sdk-child-fork.mjs';
import { registerTodoContracts } from './sdk-todo.mjs';
import { registerSpillContracts } from './sdk-spill.mjs';
import { registerSearchContracts } from './sdk-search.mjs';
import { registerSkillContracts } from './sdk-skills.mjs';
import { registerInstructionContracts } from './sdk-instructions.mjs';
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { appendFile, mkdir, mkdtemp, readFile, realpath, rename, rm, readdir, stat, symlink, unlink, utimes, writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { homedir, tmpdir } from 'node:os';
import { basename, dirname, join, resolve, sep } from 'node:path';
import test from 'node:test';
import { setTimeout as delay } from 'node:timers/promises';
import * as zlib from 'node:zlib';
import { expectedImageBudgetFailure, gif, imageBlock, imageID, imagePolicyPatch, imagePolicyRoutes, imagePolicyVariantKeys, imagePressureRoutes,
  jpeg, png, pngRaster, pngWithComment, requestVariantKeys, webp } from './image-fixtures.mjs';
import sharp from 'sharp';
import { acceptFile, filesBeta, quotaFilesFixture, rejectFileId } from './files-fixture.mjs';
import { expectedUsage, usageSSE } from './messages-usage-fixture.mjs';
import { nativeTurnUsage, sessionUsageSteps, turnUsageCases, turnUsagePrompts, turnUsageScenario, usageBuckets } from './turn-usage-fixture.mjs';
import { pressureMismatchRows, pressureProjectionSteps, pressureSeed, pressureStructureSteps, pressureSummary, pressureTailPrompt, pressureTailReply } from './context-pressure-fixture.mjs';
import { breakdownInvalidReplacements, breakdownProjectionSteps, breakdownView, repeatedCompactionSteps } from './context-breakdown-fixture.mjs';
import { measurementEvents, measurementHeader, requestMeasurements } from './request-measurement-fixture.mjs';
import { assertBashDisposal, assertBashShutdown, assertBashStartup, bashBackpressureCases, bashCases, bashDisposalPatch, bashDisposalScenarios,
  bashFixtureOutput, bashInterruptCases, bashInterruptPatch, bashLimitCases, bashLimitsPatch,
  assertBashReadiness, bashOutputCases, bashPartialScenarios, bashProtocolCases, bashReadinessPatch, bashReadinessScenarios, bashRequest, bashResult,
  bashScrollbackCases, bashSendBufferScenarios, bashShutdownCase, bashStartupPatch, bashStartupScenarios, bashTerminalScenarios, nativeToolNames, nativeToolTokens,
  observeBashDisposal, observeBashReadiness, patchedToolTokens, waitForBashDisposalPrograms, waitForBashForeground } from './persistent-bash-fixture.mjs';

import './course-contract.mjs';
import { currentInput, messagesAnswer, messagesToolCalls } from './sdk-messages-fixture.mjs';
import { ports, environment, cli, cliAsync, both, deadline, withModel } from './cli-fixture.mjs';

// The pinned official SDK launches a line-JSON transport. Exercise the same
// process boundary with deterministic HTTP barriers before using the npm SDK.
async function sdkProcess(port, env, t, options = [], cwd, profile = 'sdk-minimal') {
  const { createInterface } = await import('node:readline');
  const { once } = await import('node:events');
  const [, binary, base] = port;
  const child = spawn(binary, [...base, '--profile', profile, ...options], { cwd, env: environment({ DSH_PROFILE: 'default', ...env }) });
  const closed = once(child, 'close');
  const lines = createInterface({ input: child.stdout });
  const pending = new Map();
  const frames = [];
  const stop = () => child.kill('SIGKILL');
  t.signal.addEventListener('abort', stop, { once: true });
  const reading = (async () => {
    for await (const line of lines) {
      const frame = JSON.parse(line);
      frames.push(frame);
      const receiver = frame.method === undefined && pending.get(frame.id);
      if (receiver) {
        pending.delete(frame.id);
        receiver.resolve(frame);
      }
    }
  })().finally(() => {
    for (const receiver of pending.values()) receiver.reject(new Error('SDK closed before response'));
    pending.clear();
  });
  reading.catch(() => {});
  child.stdin.on('error', () => {});
  let defaultFailures = 0;
  if (env.DSH_LESSON_PROFILE_DIR) {
    createInterface({ input: child.stderr }).on('line', line => {
      if (line === 'session/default-save-failed') defaultFailures++;
    });
  } else child.stderr.resume();
  let counter = 0;
  function requestBatch(...requests) {
    const items = requests.map(([method, params = {}]) => {
      const id = ++counter;
      const promise = new Promise((resolve, reject) => pending.set(id, { resolve, reject }));
      return { id, promise, line: JSON.stringify({ jsonrpc: '2.0', id, method, params }) + '\n' };
    });
    child.stdin.write(items.map(item => item.line).join(''), error => {
      if (!error) return;
      for (const { id } of items) {
        pending.get(id)?.reject(error);
        pending.delete(id);
      }
    });
    return Promise.all(items.map(item => item.promise));
  }
  return {
    frames,
    defaultFailures: () => defaultFailures,
    notify(method, params) {
      child.stdin.write(JSON.stringify({ jsonrpc: '2.0', method, params }) + '\n');
    },
    reply(id, payload) {
      child.stdin.write(JSON.stringify({ jsonrpc: '2.0', id, ...payload }) + '\n');
    },
    requestBatch,
    async request(method, params) { return (await requestBatch([method, params]))[0]; },
    async close() {
      t.signal.removeEventListener('abort', stop);
      if (child.exitCode === null && child.signalCode === null) stop();
      await closed.catch(() => {});
      lines.close();
      await reading.catch(() => {});
    },
    closeInput: () => child.stdin.end(),
    closed,
  };
}

const originalHostQuestionsBin = process.env.DSH_TEST_HOST_QUESTIONS_BIN;
const hostQuestionPorts = originalHostQuestionsBin
  ? [['Original', process.env.DSH_TEST_HOST_QUESTIONS_NODE || process.execPath, [originalHostQuestionsBin]]]
  : ports;
for (const port of hostQuestionPorts) {
  test(`chapter 52 ${port[0]} handles the host capability handshake before dispatching any tool`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-capabilities-'));
    try {
      const sdk = await sdkProcess(port, { DSH_STORE: root, DSH_HOME: join(root, 'home'), DSH_AGENTS_HOME: join(root, 'agents'),
        DSH_TELEMETRY_DISABLED: '1', DEEPSEEK_API_KEY: 'synthetic-fixture' }, t);
      try {
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const malformed = await sdk.request('initialize', { ...route, approvalRequests: 'true' });
        assert.equal(malformed.error?.message, 'initialize approvalRequests must be a boolean');
        const initialized = await sdkOK(sdk, 'initialize', { ...route, approvalRequests: true, capabilities: { userQuestions: true } });
        assert.deepEqual(initialized.serverInfo, { name: 'deepseek-harness-sdk-runtime', version: '0.0.1' });
        await sdkOK(sdk, 'shutdown');
      } finally { await sdk.close(); }
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 52 ${port[0]} correlates host questions while waits are active and cancels on shutdown`, { timeout: 20_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-host-questions-'));
    const questions = [{ id: 'format', question: 'Which format?', header: 'Format', multi_select: true,
      options: [{ label: 'CSV' }, { label: 'JSON' }] }];
    const [{ multi_select, ...question }] = questions;
    const answer = { answers: [{ id: 'format', selected: ['CSV'], custom: 'include a header <CSV>\\u2028\u2029' }] };
    const expected = new Map([
      ['answer', { text: JSON.stringify(answer) }],
      ['dismiss', { code: 'ASK_CANCELLED', text: 'Error: The user dismissed the SDK question' }],
      ['invalid', { code: 'BAD_ANSWER', text: 'Error: SDK host must answer each question id exactly once with selected labels and optional custom text' }],
      ['failed', { code: 'PROVIDER_ERROR', text: 'Error: SDK host could not answer the user question' }],
    ]);
    const badArguments = new Map([
      ['missing-questions', { input: {}, code: 'INVALID_ARGS', text: 'Error: invalid arguments: missing required property "questions"' }],
      ['wrong-label', { input: { questions: [{ id: 'format', question: 'Which?', options: [{ label: 7 }] }] }, code: 'INVALID_ARGS',
        text: 'Error: invalid arguments: "questions[0].options[0].label" must be a string' }],
      ['empty-list', { input: { questions: [] }, code: 'EMPTY_QUESTIONS', text: 'Error: ask_user_question requires at least one question' }],
    ]);
    const received = new Map();
    const patch = join(root, 'user-questions.yml');
    try {
      await writeFile(patch, '- insert:\n    - id: user-questions\n      name: "@deepseek-ai/dsh-user-questions"\n'
        + '    - id: tool-ask-user\n      name: "@deepseek-ai/dsh-tool-ask-user"\n'
        + (port[0] === 'Original' ? '- id: session-log-deepseek\n  disabled: true\n' : ''));
      await withModel((body, response) => {
        const session = modelTexts({ body }).find(text => expected.has(text) || badArguments.has(text) || text === 'shutdown' || text === 'no-provider');
        assert.ok(session);
        const result = body.messages.at(-1).content.find(block => block.type === 'tool_result');
        if (result) {
          received.set(session, result);
          return messagesAnswer(response, 'TURN_DONE');
        }
        const tool = body.tools.find(tool => tool.name === 'ask_user_question');
        assert.deepEqual(tool.input_schema.required, ['questions']);
        messagesToolCalls(response, [{ type: 'tool_use', id: 'question-' + session, name: tool.name,
          input: badArguments.get(session)?.input ?? { questions } }]);
      }, async env => {
        const childEnv = { DSH_STORE: root, DSH_PROFILE: '', DSH_TELEMETRY_DISABLED: '1',
          DSH_HOME: join(root, 'home'), DSH_AGENTS_HOME: join(root, 'agents'), DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
          DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const sdk = await sdkProcess(port, childEnv, t, ['--patch', patch]);
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        async function waitForQuestion(sessionId) {
          const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5000)]);
          for (;;) {
            const frame = sdk.frames.find(frame => frame.method === 'user-question/ask' && frame.params.sessionId === sessionId);
            if (frame) {
              assert.match(frame.id, /^req_[0-9a-f]{32}$/);
              assert.match(frame.params.requestId, /^[0-9a-f-]{36}$/);
              assert.deepEqual(frame.params.questions, [{ ...question, multiSelect: multi_select }]);
              return frame;
            }
            await delay(10, undefined, { signal });
          }
        }
        try {
          await sdkOK(sdk, 'initialize', { ...route, approvalRequests: false, capabilities: { userQuestions: true } });
          for (const sessionId of expected.keys()) await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, sessionId));
          const waits = Promise.all([...expected.keys()].map(sessionId => sdkOK(sdk, 'session/wait', { sessionId })));
          waits.catch(() => {});
          const requests = await Promise.all([...expected.keys()].map(waitForQuestion));
          assert.equal(new Set(requests.map(frame => frame.id)).size, expected.size);
          assert.equal(new Set(requests.map(frame => frame.params.requestId)).size, expected.size);
          const [first, second, third, fourth] = requests;
          assert.equal(received.size, 0);
          sdk.reply('req_00000000000000000000000000000000', { result: answer });
          sdk.reply(fourth.id, { error: { code: -32603, message: 'synthetic callback failure' } });
          sdk.reply(third.id, { result: { answers: [{ id: 'wrong', selected: [] }] } });
          sdk.reply(second.id, { result: { cancelled: true } });
          sdk.reply(second.id, { result: answer });
          sdk.reply(first.id, { result: answer });
          await waits;
          for (const [sessionId, { text, code }] of expected) {
            const result = received.get(sessionId);
            assert.equal(result.tool_use_id, 'question-' + sessionId);
            assert.equal(typeof result.content === 'string' ? result.content : result.content.map(block => block.text).join(''), text);
            assert.equal(result.is_error ?? false, Boolean(code));
            const event = sdk.frames.find(frame => frame.params?.sessionId === sessionId && frame.params.event?.type === 'tool/result')?.params.event;
            assert.deepEqual(event.data.error, code ? { name: 'UserQuestionError', code } : undefined);
          }
          for (const [sessionId, { text, code }] of badArguments) {
            await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, sessionId));
            await sdkOK(sdk, 'session/wait', { sessionId });
            const result = received.get(sessionId);
            assert.equal(typeof result.content === 'string' ? result.content : result.content.map(block => block.text).join(''), text);
            assert.equal(result.is_error, true);
            const event = sdk.frames.find(frame => frame.params?.sessionId === sessionId && frame.params.event?.type === 'tool/result')?.params.event;
            assert.deepEqual(event.data.error, { name: code === 'INVALID_ARGS' ? 'ToolArgsError' : 'UserQuestionError', code });
          }
          assert.equal(sdk.frames.filter(frame => frame.method === 'user-question/ask').length, expected.size);
          await sdkOK(sdk, 'session/prompt', sdkPrompt('shutdown', 'shutdown'));
          const hanging = await waitForQuestion('shutdown');
          await sdkOK(sdk, 'shutdown');
          await sdk.closed;
          const cancelled = sdk.frames.filter(frame => frame.method === 'user-question.cancelled');
          assert.deepEqual(cancelled.map(frame => frame.params), [{ requestId: hanging.params.requestId, sessionId: 'shutdown' }]);
          assert.equal(received.has('shutdown'), false);
        } finally { await sdk.close(); }
        const withoutHost = await sdkProcess(port, childEnv, t, ['--patch', patch]);
        try {
          await sdkOK(withoutHost, 'initialize', route);
          await sdkOK(withoutHost, 'session/prompt', sdkPrompt('no-provider', 'no-provider'));
          await sdkOK(withoutHost, 'session/wait', { sessionId: 'no-provider' });
          assert.equal(withoutHost.frames.some(frame => frame.method === 'user-question/ask'), false);
          const result = received.get('no-provider');
          assert.equal(result.is_error, true);
          assert.equal(typeof result.content === 'string' ? result.content : result.content.map(block => block.text).join(''),
            'Error: no user-questions answerer accepted the request');
          await sdkOK(withoutHost, 'shutdown');
        } finally { await withoutHost.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of hostQuestionPorts) {
  test(`chapter 55 ${port[0]} settles timed host questions by call and ignores replies after the deadline`, { timeout: 35_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-timed-question-'));
    const questions = [{ id: 'format', question: 'Which format?', options: [{ label: 'CSV' }, { label: 'JSON' }] }];
    const answer = { answers: [{ id: 'format', selected: ['CSV'] }] };
    const notice = 'No answer batch arrived before the timeout. This is pending, not a skipped answer. '
      + 'Continue useful independent work. The user can still answer; their reply will be a user message '
      + 'identified as answer_to_pending_question with this callId and the original questions. Do not treat this as permission.';
    const cases = new Map([
      ['promptly', { reply: { result: answer }, text: JSON.stringify(answer) }],
      ['late', { pending: true, cancelled: true }],
      ['override', { timeout: 2, hold: true, reply: { result: answer }, text: JSON.stringify(answer) }],
      ['indefinite', { timeout: -1, hold: true, reply: { result: answer }, text: JSON.stringify(answer) }],
      ['dismissed', { reply: { result: { cancelled: true } }, text: 'Error: The user dismissed the SDK question', code: 'ASK_CANCELLED' }],
      ['failed', { reply: { error: { code: -32603, message: 'fixture host unavailable' } },
        text: 'Error: SDK host could not answer the user question', code: 'PROVIDER_ERROR' }],
      ['invalid-seconds', { timeout: 0, code: 'INVALID_ARGS',
        text: 'Error: invalid arguments: timeout must be -1 or a positive integer up to 2147483 seconds' }],
      ['invalid-type', { timeout: '2', code: 'INVALID_ARGS', text: 'Error: invalid arguments: "timeout" must be an integer' }],
      ['duplicate', { questions: [questions[0], questions[0]], code: 'INVALID_ARGS',
        text: 'Error: invalid arguments: question id "format" must be unique within this call' }],
      ['without-host', { enabled: false, pending: true }],
      ['without-host-indefinite', { enabled: false, timeout: -1, code: 'NO_PROVIDER',
        text: 'Error: no user-questions answerer accepted the request' }],
      ['shutdown', { timeout: 20, shutdown: true }],
      ['shutdown-without-host', { enabled: false, timeout: 20, shutdown: true }],
    ]);
    const started = new Map();
    const results = new Map();
    const callId = key => 'timed-' + key;
    const patch = join(root, 'timed.yml');
    try {
      await writeFile(patch, '- insert:\n    - id: user-questions\n      name: "@deepseek-ai/dsh-user-questions"\n'
        + '    - id: tool-ask-user\n      name: "@deepseek-ai/dsh-tool-ask-user"\n      config: { mode: timed, timeout: 1 }\n'
        + (port[0] === 'Original' ? '- id: session-log-deepseek\n  disabled: true\n' : ''));
      await withModel((body, response) => {
        const key = modelTexts({ body }).find(text => cases.has(text));
        const item = cases.get(key);
        assert.ok(item);
        const result = body.messages.at(-1).content.find(block => block.type === 'tool_result');
        if (result) {
          results.set(key, { result, at: performance.now() });
          return messagesAnswer(response, 'TIMED_DONE');
        }
        const tool = body.tools.find(tool => tool.name === 'ask_user_question');
        assert.deepEqual(tool.input_schema.required, ['questions']);
        assert.equal(tool.input_schema.properties.questions.description, 'Questions to ask the user.');
        assert.deepEqual(tool.input_schema.properties.timeout, { type: 'integer',
          description: 'Wait seconds for the entire batch (default 1); omit unless the user specifies a duration. Use -1 only when an answer is required before proceeding.' });
        started.set(key, performance.now());
        const input = { questions: item.questions ?? questions, ...(item.timeout === undefined ? {} : { timeout: item.timeout }) };
        messagesToolCalls(response, [{ type: 'tool_use', id: callId(key), name: tool.name, input }]);
      }, async env => {
        for (const enabled of [false, true]) {
          const sdk = await sdkProcess(port, { DSH_STORE: join(root, 'store'), DSH_PROFILE: '', DSH_TELEMETRY_DISABLED: '1',
            DSH_HOME: join(root, 'home'), DSH_AGENTS_HOME: join(root, 'agents'),
            DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t, ['--patch', patch]);
          const findFrame = async (method, key) => {
            const signal = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
            let frame;
            while (!(frame = sdk.frames.find(f => f.method === method && f.params.sessionId === key))) {
              await delay(10, undefined, { signal });
            }
            return frame;
          };
          try {
            await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro',
              ...(enabled ? { capabilities: { userQuestions: true } } : {}) });
            for (const [key, item] of cases) {
              if ((item.enabled ?? true) !== enabled) continue;
              await sdkOK(sdk, 'session/prompt', sdkPrompt(key, key));
              const asks = enabled && !!(item.reply || item.pending || item.shutdown);
              const request = asks ? await findFrame('user-question/ask', key) : undefined;
              if (request) {
                assert.match(request.id, /^req_[0-9a-f]{32}$/);
                const { requestId } = request.params;
                assert.match(requestId, /^[0-9a-f-]{36}$/);
                assert.deepEqual(request.params, { requestId, sessionId: key, questions });
              }
              if (item.shutdown) {
                if (!enabled) {
                  const signal = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
                  while (!sdkEvents(sdk.frames, key).some(event => event.type === 'tool/call' && event.data.callId === callId(key))) {
                    await delay(10, undefined, { signal });
                  }
                  await delay(120, undefined, { signal });
                }
                await sdkOK(sdk, 'shutdown');
                await sdk.closed;
                if (enabled) {
                  const cancelled = await findFrame('user-question.cancelled', key);
                  assert.deepEqual(cancelled.params, { requestId: request.params.requestId, sessionId: key });
                } else {
                  assert.ok(!sdk.frames.some(frame => frame.method === 'user-question.cancelled'));
                }
                assert.ok(!results.has(key));
                let files = [join(root, 'store', '.sdk', key, 'events.jsonl')];
                if (port[0] === 'Original') {
                  const directory = join(root, 'home', 'sessions');
                  files = (await readdir(directory, { recursive: true })).filter(name => name.endsWith('.jsonl'))
                    .map(name => join(directory, name));
                }
                const events = (await Promise.all(files.map(async file => (await readFile(file, 'utf8'))
                  .trimEnd().split('\n').map(line => {
                    const row = JSON.parse(line);
                    return row.event ?? row;
                  })))).find(log => log.some(event => event.type === 'tool/call' && event.data.callId === callId(key)));
                const settled = events.findLast(event => event.type === 'tool/result');
                assert.deepEqual(settled.data.error, { name: 'UserQuestionError', code: 'ASK_ABORTED' });
                assert.equal(settled.data.message.content[0].text, enabled ? 'Error: SDK server is shutting down'
                  : 'Error: ask_user_question was aborted before the user answered');
                assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'aborted');
                break;
              }
              if (item.hold) {
                await delay(1150, undefined, { signal: t.signal });
                assert.ok(!results.has(key), key);
              }
              if (item.reply) sdk.reply(request.id, item.reply);
              if (item.cancelled) {
                const cancelled = await findFrame('user-question.cancelled', key);
                assert.deepEqual(cancelled.params, { requestId: request.params.requestId, sessionId: key });
                sdk.reply(request.id, { result: answer });
              }
              await sdkOK(sdk, 'session/wait', { sessionId: key });
              const { result, at } = results.get(key);
              assert.equal(result.tool_use_id, callId(key));
              const text = typeof result.content === 'string' ? result.content : result.content.map(block => block.text).join('');
              assert.equal(text, item.pending ? JSON.stringify({ pending: true, callId: callId(key), message: notice }) : item.text, key);
              assert.equal(result.is_error ?? false, !!item.code);
              if (item.pending) assert.ok(at - started.get(key) >= 900, key);
              assert.equal(sdk.frames.filter(f => f.method === 'user-question/ask' && f.params.sessionId === key).length, asks ? 1 : 0);
              assert.equal(sdk.frames.filter(f => f.method === 'user-question.cancelled' && f.params.sessionId === key).length, item.cancelled ? 1 : 0);
              const events = sdkEvents(sdk.frames, key).filter(event => event.type === 'tool/result');
              assert.equal(events.length, 1);
              assert.deepEqual(events[0].data.error, item.code
                ? { name: item.code === 'INVALID_ARGS' ? 'ToolArgsError' : 'UserQuestionError', code: item.code } : undefined);
            }
          } finally { await sdk.close(); }
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const originalResumeBin = process.env.DSH_TEST_RESUME_BIN;
const resumePorts = originalResumeBin
  ? [['Original', process.env.DSH_TEST_RESUME_NODE || process.execPath, [originalResumeBin]]]
  : ports;
for (const port of resumePorts) {
  test(`chapter 56 ${port[0]} rejects malformed permission overrides before restoring history`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-resume-permission-'));
    try {
      const patch = join(root, 'no-telemetry.yml');
      const original = port[0] === 'Original';
      if (original) await writeFile(patch, '- id: session-log-deepseek\n  disabled: true\n');
      let requests = 0;
      await withModel((_body, response) => {
        requests++;
        messagesAnswer(response, 'SAVED');
      }, async env => {
        const scope = { sessionId: 'saved' };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const start = () => sdkProcess(port, { DSH_STORE: join(root, 'store'), DSH_PROFILE: '', DSH_TELEMETRY_DISABLED: '1',
          DSH_HOME: join(root, 'home'), DSH_AGENTS_HOME: join(root, 'agents'),
          DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY },
        t, original ? ['--patch', patch] : []);
        const first = await start();
        try {
          await sdkOK(first, 'initialize', route);
          await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, 'create synthetic history'));
          await sdkOK(first, 'session/wait', scope);
          await sdkOK(first, 'shutdown');
          await first.closed;
        } finally { await first.close(); }
        const next = await start();
        try {
          const reject = async (params, message) => {
            const reply = await next.request('session/resume', params);
            assert.equal(reply.error?.message, message);
          };
          await reject({}, 'session/resume requires a non-empty sessionId string');
          await reject(scope, 'SDK server is not initialized');
          await sdkOK(next, 'initialize', route);
          await reject({ sessionId: '' }, 'session/resume requires a non-empty sessionId string');
          await reject({ ...scope, permission_mode: 'fixture', permissionMode: 1 },
            'unknown session/resume parameter "permission_mode"; expected sessionId and optional permissionMode');
          await reject({ ...scope, control: true, alternate: true },
            'unknown session/resume parameter "control"; expected sessionId and optional permissionMode');
          await reject({ ...scope, control: true, 3: true, 2: true },
            'unknown session/resume parameter "2"; expected sessionId and optional permissionMode');
          for (const permissionMode of [null, '', 1, true, {}]) {
            await reject({ ...scope, permissionMode }, 'session/resume permissionMode must be a non-empty string');
          }
          const unavailable = 'session/resume permissionMode requires the permission-presets service';
          await reject({ sessionId: 'missing', permissionMode: 'fixture' }, unavailable);
          await reject({ ...scope, permissionMode: 'fixture' }, unavailable);
          assert.deepEqual(await sdkOK(next, 'session/resume', scope), {});
          await reject({ ...scope, permissionMode: 'fixture' }, 'SDK session is already open or opening: saved');
          assert.equal(requests, 1);
          await sdkOK(next, 'shutdown');
        } finally { await next.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const originalPermissionBin = process.env.DSH_TEST_PERMISSION_BIN;
const permissionCordis = new URL('./official-cordis.mjs', import.meta.url);
permissionCordis.searchParams.set('root', process.env.DSH_TEST_PERMISSION_CORDIS_ROOT ?? '');
const permissionNodeArgs = process.env.DSH_TEST_PERMISSION_CORDIS_ROOT ? ['--import', permissionCordis.href] : [];
const permissionPorts = originalPermissionBin
  ? [['Original', process.env.DSH_TEST_PERMISSION_NODE || process.execPath, [...permissionNodeArgs, originalPermissionBin]]]
  : ports;
for (const port of permissionPorts) {
  test(`chapter 57 ${port[0]} applies and restores sandboxed Bash permission presets`,
    { timeout: 45_000, skip: process.platform !== 'darwin' }, async t => {
      // Both /tmp and TMPDIR are writable under workspace-write. An isolated
      // HOME may itself live under /tmp, and a checkout may also be temporary.
      // Resolve symlinks before choosing the parent of the negative control.
      const grants = await Promise.all(['/tmp', tmpdir()].map(dir => realpath(dir)));
      const parents = await Promise.all([homedir(), join(process.cwd(), 'dist')].map(dir => realpath(dir)));
      const parent = parents.find(dir => grants.every(grant => dir !== grant && !dir.startsWith(join(grant, sep))));
      assert.ok(parent, 'chapter 57 needs HOME or the checkout outside /tmp and TMPDIR');
      const root = await mkdtemp(join(parent, '.dsh-permissions-'));
      const cwd = join(root, 'workspace');
      const home = join(root, 'home');
      const store = join(root, 'store');
      const original = port[0] === 'Original';
      const scope = { sessionId: 'permission' };
      const prefix = '@deepseek-ai/dsh-';
      const permission = original ? process.env.DSH_TEST_PERMISSION_PLUGIN : prefix + 'permission-presets';
      const shell = original ? process.env.DSH_TEST_PERMISSION_BASH : prefix + 'bash-sandbox';
      const patch = join(root, 'permissions.yml');
      const minimal = join(root, 'no-telemetry.yml');
      const events = new Map();
      const outputs = new Map();
      try {
        const nested = join(cwd, 'nested');
        await mkdir(nested, { recursive: true });
        await writeFile(patch, '- insert:\n    - id: bash-sandbox\n      name: ' + JSON.stringify(shell)
          + '\n    - id: approval\n      name: "@deepseek-ai/dsh-user-approval"\n'
          + '    - id: permission\n      name: ' + JSON.stringify(permission)
          + '\n      config:\n        defaultPreset: fixture-read\n        presets:\n'
          + '          fixture-read: {sandbox: read-only, approval: ask}\n'
          + '          fixture-workspace: {sandbox: workspace-write, approval: never}\n'
          + (original ? '- id: session-log-deepseek\n  disabled: true\n' : ''));
        if (original) await writeFile(minimal, '- id: session-log-deepseek\n  disabled: true\n');
        await symlink(root, join(cwd, 'outside-link'));
        const prompt = key => 'sandbox fixture: ' + key;
        const cases = ['read', 'workspace', 'reopen', 'isolation', 'header-only', 'legacy'];
        const command = key => `printf '%s' inside > ${key}.fixture; printf '%s' outside > outside-link/${key}.fixture`;
        await withModel((body, response) => {
          const key = cases.findLast(value => modelTexts({ body }).includes(prompt(value)));
          assert.ok(key);
          const result = body.messages.at(-1).content.find(block => block.type === 'tool_result');
          if (!result) return messagesToolCalls(response, [{ type: 'tool_use', id: 'write-' + key, name: 'bash', input: { command: command(key) } }]);
          const text = typeof result.content === 'string' ? result.content : result.content.map(block => block.text).join('');
          outputs.set(key, { text, error: result.is_error ?? false });
          messagesAnswer(response, 'CHECKED');
        }, async (env, requests) => {
          const route = { cwd, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
          const start = async (run, withPermission = true) => {
            const options = withPermission ? ['--patch', patch] : original ? ['--patch', minimal] : [];
            const sdk = await sdkProcess(port, { DSH_STORE: store, DSH_PROFILE: '', DSH_TELEMETRY_DISABLED: '1',
              DSH_HOME: home, DSH_AGENTS_HOME: join(root, 'agents'), DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
              DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t, options);
            try {
              await sdkOK(sdk, 'initialize', route);
              await run(sdk);
              await sdkOK(sdk, 'shutdown');
              assert.deepEqual(await sdk.closed, [0, null]);
            } finally { await sdk.close(); }
          };
          const send = async (sdk, key, { sessionId } = scope) => {
            await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, prompt(key)));
            await sdkOK(sdk, 'session/wait', { sessionId });
          };
          await start(async sdk => {
            await send(sdk, 'read');
            await assert.rejects(stat(join(cwd, 'read.fixture')), { code: 'ENOENT' });
          });
          await start(async sdk => {
            assert.equal((await sdk.request('session/resume', { ...scope, permissionMode: 'fixture-unknown' })).error?.message,
              'permission: unknown preset "fixture-unknown" (known: fixture-read, fixture-workspace)');
            await sdkOK(sdk, 'session/resume', { ...scope, permissionMode: 'fixture-workspace' });
            assert.equal(requests.length, 2);
            await send(sdk, 'workspace');
            assert.equal(await readFile(join(cwd, 'workspace.fixture'), 'utf8'), 'inside');
            await send(sdk, 'isolation', { sessionId: 'separate-permission' });
            await assert.rejects(stat(join(cwd, 'isolation.fixture')), { code: 'ENOENT' });
          });
          await start(async sdk => {
            await sdkOK(sdk, 'session/resume', scope);
            assert.equal(requests.length, 6);
            await send(sdk, 'reopen');
            assert.equal(await readFile(join(cwd, 'reopen.fixture'), 'utf8'), 'inside');
          });
          const headerOnly = { sessionId: 'header-only-permission' };
          const legacy = { sessionId: 'legacy-permission' };
          await start(async sdk => {
            await sdkOK(sdk, 'session/working-directory/get', headerOnly);
            await sdkOK(sdk, 'session/working-directory/set', { ...legacy, path: nested });
            await sdkOK(sdk, 'session/working-directory/set', { ...legacy, path: cwd });
          }, false);
          await start(async sdk => {
            const select = { ...headerOnly, permissionMode: 'fixture-workspace' };
            if (original) {
              assert.equal((await sdk.request('session/resume', select)).error?.message, 'session "header-only-permission" not found');
            } else {
              await sdkOK(sdk, 'session/resume', select);
              await send(sdk, 'header-only', headerOnly);
              assert.equal(await readFile(join(cwd, 'header-only.fixture'), 'utf8'), 'inside');
            }
            assert.equal(requests.length, original ? 8 : 10);
            await sdkOK(sdk, 'session/resume', { ...legacy, permissionMode: 'fixture-workspace' });
            assert.equal(requests.length, original ? 8 : 10);
            await send(sdk, 'legacy', legacy);
            assert.equal(await readFile(join(cwd, 'legacy.fixture'), 'utf8'), 'inside');
          });
          assert.equal(requests.length, original ? 10 : 12);
        });
        for (const key of cases.filter(key => key !== 'header-only' || !original)) {
          await assert.rejects(stat(join(root, key + '.fixture')), { code: 'ENOENT' });
          assert.equal(outputs.get(key).error, false);
          assert.match(outputs.get(key).text, /Operation not permitted/);
          assert.match(outputs.get(key).text, /\[Command finished with exit code 1\]/);
        }
        const sessionRoot = original ? join(home, 'sessions') : join(store, '.sdk');
        for (const path of await readdir(sessionRoot, { recursive: true })) {
          if (!path.endsWith('.jsonl')) continue;
          const rows = (await readFile(join(sessionRoot, path), 'utf8')).trimEnd().split('\n').map(line => {
            const row = JSON.parse(line);
            return row.event ?? row;
          });
          const key = rows.some(event => event.type === 'tool/call' && event.data.callId === 'write-read') ? 'main'
            : rows.some(event => event.type === 'tool/call' && event.data.callId === 'write-isolation') ? 'isolated' : undefined;
          if (key) events.set(key, rows.filter(event => ['permission/preset', 'sandbox/mode', 'approval/policy'].includes(event.type))
            .map(event => [event.type, event.data]));
        }
        const seeded = [['permission/preset', { preset: 'fixture-read' }], ['sandbox/mode', { mode: 'read-only' }],
          ['approval/policy', { policy: 'ask' }]];
        assert.deepEqual(events.get('main'), [...seeded, ['permission/preset', { preset: 'fixture-workspace' }],
          ['sandbox/mode', { mode: 'workspace-write' }], ['approval/policy', { policy: 'never' }]]);
        assert.deepEqual(events.get('isolated'), seeded);
      } finally { await rm(root, { recursive: true, force: true }); }
    });
}

for (const port of permissionPorts) {
  test(`chapter 58 ${port[0]} switches a live permission preset and delivers the policy notice to the next step`,
    { timeout: 45_000, skip: process.platform !== 'darwin' }, async t => {
      const root = await mkdtemp(join(process.cwd(), 'dist', 'dsh-live-permissions-'));
      const cwd = join(root, 'workspace');
      const home = join(root, 'home');
      const store = join(root, 'store');
      const original = port[0] === 'Original';
      const scope = { sessionId: 'permission-live' };
      const commandsPlugin = original ? process.env.DSH_TEST_PERMISSION_COMMANDS : '@deepseek-ai/dsh-commands';
      const permissionPlugin = original ? process.env.DSH_TEST_PERMISSION_PLUGIN : '@deepseek-ai/dsh-permission-presets';
      const shellPlugin = original ? process.env.DSH_TEST_PERMISSION_BASH : '@deepseek-ai/dsh-bash-sandbox';
      const patch = join(root, 'permissions.yml');
      const quiet = 'The user changed the approval policy from "ask the user for approval" to "never ask the user for approval".';
      const ask = 'The user changed the approval policy from "never ask the user for approval" to "ask the user for approval".';
      const fence = 'cannot change sandbox mode from "workspace-write" to "read-only" while persistent terminal sessions are open or being created; wait for creation to settle and close them first';
      const bash = new Map([['open-fixture', 'printf LIVE > live.fixture'], ['exit-fixture', 'exit'],
        ['check-restored', 'printf BAD > blocked.fixture']]);
      const textInputs = ['/permission', '/permission fixture-read', 'open-fixture', 'notice-fixture', 'exit-fixture', 'check-restored'];
      const openRequested = Promise.withResolvers();
      const releaseOpen = Promise.withResolvers();
      try {
        await mkdir(cwd);
        await writeFile(patch, '- insert:\n    - id: commands\n      name: ' + JSON.stringify(commandsPlugin)
          + '\n    - id: bash-sandbox\n      name: ' + JSON.stringify(shellPlugin)
          + '\n    - id: approval\n      name: "@deepseek-ai/dsh-user-approval"\n'
          + '    - id: permission\n      name: ' + JSON.stringify(permissionPlugin)
          + '\n      config:\n        defaultPreset: fixture-read\n        presets:\n'
          + '          fixture-read: {sandbox: read-only, approval: ask}\n'
          + '          fixture-write: {sandbox: workspace-write, approval: ask}\n'
          + '          fixture-quiet: {sandbox: workspace-write, approval: never}\n'
          + (original ? '- id: session-log-deepseek\n  disabled: true\n' : ''));
        await withModel(async (body, response) => {
          const text = textInputs.findLast(value => modelTexts({ body }).includes(value));
          assert.ok(text);
          const output = body.messages.at(-1).content.find(block => block.type === 'tool_result');
          if (bash.has(text) && !output) {
            if (text === 'open-fixture') {
              openRequested.resolve();
              await releaseOpen.promise;
            }
            return messagesToolCalls(response, [{ type: 'tool_use', id: text, name: 'bash', input: { command: bash.get(text) } }]);
          }
          messagesAnswer(response, 'CHECKED');
        }, async (env, requests) => {
          const boot = async run => {
            const sdk = await sdkProcess(port, { DSH_STORE: store, DSH_PROFILE: '', DSH_TELEMETRY_DISABLED: '1',
              DSH_HOME: home, DSH_AGENTS_HOME: join(root, 'agents'), DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
              DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t, ['--patch', patch]);
            try {
              await sdkOK(sdk, 'initialize', { cwd, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
              await run(sdk);
              await sdkOK(sdk, 'shutdown');
              assert.deepEqual(await sdk.closed, [0, null]);
            } finally { await sdk.close(); }
          };
          await boot(async sdk => {
            const prompt = async (method, text) => {
              const receipt = await sdkOK(sdk, method, sdkPrompt(scope.sessionId, text));
              if (method === 'session/query') assert.equal(receipt.kind, 'prompt');
              assert.ok(receipt.messageId);
              await sdkOK(sdk, 'session/wait', scope);
            };
            await prompt('session/query', '/permission');
            await prompt('session/prompt', '/permission fixture-read');
            assert.equal(requests.length, 2);
            const command = async (contentBlocks, kind, text) => {
              const frame = await sdk.request('session/query', { ...scope, contentBlocks });
              assert.ifError(frame.error);
              assert.equal(frame.result.kind, 'command');
              const { commandId, result } = frame.result.execution;
              assert.deepEqual(result, { kind, text });
              const completion = sdk.frames.findIndex(event => event.method === 'session.query.completed' && event.params.commandId === commandId);
              assert.ok(completion >= 0 && completion < sdk.frames.indexOf(frame));
              assert.deepEqual(sdk.frames[completion].params, { ...scope, commandId,
                finishReason: kind === 'success' ? 'completed' : 'error', finalResponse: text });
            };
            await command([textBlock('/permission unknown')], 'error', 'unknown preset "unknown" (available: fixture-read, fixture-write, fixture-quiet)');
            await command([imageBlock(), textBlock('/permission fixture-write')], 'error', '/permission does not accept attachments');
            assert.equal(requests.length, 2);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'open-fixture'));
            try {
              await openRequested.promise;
              assert.equal(requests.length, 3);
              await command([textBlock(' /权限　fixture-write ')], 'success', 'preset fixture-write');
              assert.equal(requests.length, 3);
            } finally { releaseOpen.resolve(); }
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(await readFile(join(cwd, 'live.fixture'), 'utf8'), 'LIVE');
            const completionCount = () => sdk.frames.filter(event => event.method === 'session.query.completed').length;
            const before = completionCount();
            const refused = await sdk.request('session/query', sdkPrompt(scope.sessionId, '/permission fixture-read'));
            assert.deepEqual(refused.error, { code: -32603, message: fence });
            assert.equal(completionCount(), before);
            await command([textBlock('/permission fixture-quiet')], 'success', 'preset fixture-quiet');
            await command([textBlock('/permission fixture-quiet')], 'success', 'preset fixture-quiet');
            assert.equal(requests.length, 4);
            await prompt('session/prompt', 'notice-fixture');
            const afterQuiet = modelTexts(requests[4]);
            assert.equal(afterQuiet.filter(text => text === quiet).length, 1);
            assert.ok(afterQuiet.indexOf(quiet) < afterQuiet.indexOf('notice-fixture'));
            await prompt('session/prompt', 'exit-fixture');
            await command([textBlock('/permission fixture-read')], 'success', 'preset fixture-read');
            assert.equal(requests.length, 7);
          });
          await boot(async sdk => {
            await sdkOK(sdk, 'session/resume', scope);
            assert.equal(requests.length, 7);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'check-restored'));
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(requests.length, 9);
            const restored = modelTexts(requests[7]);
            assert.ok(!restored.includes(ask));
            await assert.rejects(stat(join(cwd, 'blocked.fixture')), { code: 'ENOENT' });
          });
        });
        const events = [];
        const sessionRoot = original ? join(home, 'sessions') : join(store, '.sdk');
        for (const path of await readdir(sessionRoot, { recursive: true })) {
          if (!path.endsWith('.jsonl')) continue;
          events.push(...(await readFile(join(sessionRoot, path), 'utf8')).trimEnd().split('\n').flatMap(line => {
            const row = JSON.parse(line);
            return row.event ? [row.event, ...(row.beforeUser ?? []), ...(row.user ? [row.user] : []), ...(row.afterUser ?? [])] : [row];
          }));
        }
        const facts = events.filter(({ type }) => ['permission/preset', 'sandbox/mode', 'approval/policy'].includes(type))
          .map(({ type, data }) => type + ':' + Object.values(data)[0]);
        assert.deepEqual(facts, ['permission/preset:fixture-read', 'sandbox/mode:read-only', 'approval/policy:ask',
          'permission/preset:fixture-write', 'sandbox/mode:workspace-write', 'permission/preset:fixture-read',
          'permission/preset:fixture-quiet', 'approval/policy:never',
          'permission/preset:fixture-read', 'sandbox/mode:read-only', 'approval/policy:ask']);
        const notices = events.filter(event => event.type === 'user/message' && event.data.source?.kind === 'user-approval');
        assert.deepEqual(notices.map(event => event.data.content[0].text), [quiet]);
        assert.ok(events.some(event => event.type === 'agent/inbox/spliced' && event.data.target === 'next-step'
          && event.data.inserted.some(message => message.source?.kind === 'user-approval' && message.content[0].text === ask)));
        for (const notice of notices) {
          const queued = events.findIndex(event => event.type === 'agent/inbox/spliced' && event.data.target === 'next-step'
            && event.data.inserted.some(message => message.id === notice.data.id));
          assert.ok(queued >= 0 && queued < events.indexOf(notice));
        }
        const done = events.find(event => event.type === 'command/done' && event.data.text === fence);
        assert.ok(done && events.some(event => event.type === 'command/run' && event.data.commandId === done.data.commandId));
      } finally { await rm(root, { recursive: true, force: true }); }
    });
}

const originalGoalBin = process.env.DSH_TEST_GOAL_BIN;
const goalPorts = originalGoalBin ? [['Original', process.env.DSH_TEST_GOAL_NODE || process.execPath, [originalGoalBin]]] : ports;

async function writeGoalPatches(root, original, { maxRounds = 2, blockedAfter, compact } = {}) {
  const base = join(root, 'goal.yml'), driver = join(root, 'driver.yml');
  const plugin = id => JSON.stringify(original ? JSON.parse(process.env.DSH_TEST_GOAL_PLUGINS ?? '{}')[id] : '@deepseek-ai/dsh-' + id);
  const row = id => '    - id: ' + id + '\n      name: ' + plugin(id) + '\n';
  await writeFile(base, '- insert:\n' + row('commands') + row('goal') + '      config: {defaultMaxGoalRounds: ' + maxRounds + '}\n'
    + row('command-goal') + (blockedAfter === null ? '' : row('tool-goal')
      + (blockedAfter ? '      config: {blockedAfterConsecutiveRounds: ' + blockedAfter + '}\n' : ''))
    + (original && compact ? row('command-compact') + '- id: compaction-basic\n  config: {auto: false}\n' : '')
    + (original ? '- id: session-log-deepseek\n  disabled: true\n' : ''));
  await writeFile(driver, '- insert:\n' + row('goal-round-driver'));
  return [base, driver];
}

for (const port of goalPorts) {
  test(`chapter 59 ${port[0]} runs bounded goal rounds, rejects stale updates and rearms only on request`, { timeout: 35_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-goal-'));
    const original = port[0] === 'Original';
    const objective = { capped: 'Verify the two-round fixture.', completed: 'Confirm the synthetic completion.', restored: 'Finish the restored fixture.' };
    const requestsByGoal = new Map();
    let ref;
    try {
      const [base, driver] = await writeGoalPatches(root, original);
      await withModel((body, response) => {
        const texts = modelTexts({ body });
        const key = Object.keys(objective).find(key => texts.some(text => text.includes(JSON.stringify(objective[key]))));
        const blocks = body.messages.at(-1).content;
        const seen = requestsByGoal.get(key) ?? [];
        seen.push(texts);
        requestsByGoal.set(key, seen);
        const result = blocks.findLast(block => block.type === 'tool_result');
        const send = (id, name, input) => messagesToolCalls(response, [{ type: 'tool_use', id, name, input }]);
        if (key === 'completed') {
          if (seen.length === 1) return send('goal-get', 'get_goal', {});
          const text = typeof result?.content === 'string' ? result.content : result?.content?.map(block => block.text).join('');
          if (seen.length === 2) {
            const { goal, activation } = JSON.parse(text);
            assert.equal(goal.roundsStarted, 1);
            assert.equal(goal.revision, 1);
            assert.equal(activation, 'armed');
            ref = { goal_id: goal.id, revision: goal.revision, action: 'complete' };
            return send('goal-stale', 'update_goal', { ...ref, revision: ref.revision + 1 });
          }
          if (seen.length === 3) {
            assert.equal(result.is_error, true);
            assert.match(text, /stale goal ref/);
            return send('goal-complete', 'update_goal', ref);
          }
          const { goal, activation } = JSON.parse(text);
          assert.equal(goal.phase, 'complete');
          assert.equal(goal.revision, 2);
          assert.equal(activation, 'disarmed');
          assert.ok(texts.some(item => item.includes('<goal_complete>')));
        }
        messagesAnswer(response, key === undefined ? 'SEED' : key.toUpperCase() + '_' + seen.length);
      }, async env => {
        const boot = async (driving, run, runtime = port) => {
          const sdk = await sdkProcess(runtime, { DSH_STORE: join(root, 'store'), DSH_PROFILE: '', DSH_TELEMETRY_DISABLED: '1',
            DSH_HOME: join(root, 'home'), DSH_AGENTS_HOME: join(root, 'agents'), DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
            DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t, ['--patch', base, ...(driving ? ['--patch', driver] : [])]);
          try {
            await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
            await run(sdk);
            await sdkOK(sdk, 'shutdown');
            assert.deepEqual(await sdk.closed, [0, null]);
          } finally { await sdk.close(); }
        };
        const command = async (sdk, sessionId, text) => {
          const result = await sdkOK(sdk, 'session/query', sdkPrompt(sessionId, text));
          assert.equal(result.kind, 'command');
          return result.execution;
        };
        const completion = async (sdk, sessionId, started, reason, text) => {
          const signal = AbortSignal.any([t.signal, AbortSignal.timeout(6500)]);
          let done;
          while (!(done = sdk.frames.find(frame => frame.method === 'session.query.completed' && frame.params.commandId === started.commandId))) {
            await delay(10, undefined, { signal });
          }
          assert.deepEqual(done.params, { sessionId, commandId: started.commandId, finishReason: reason, finalResponse: text });
          await sdkOK(sdk, 'session/wait', { sessionId });
        };
        await boot(false, async sdk => {
          const started = await command(sdk, 'restored', '/goal ' + objective.restored);
          assert.match(started.result.text, /Activation: armed/);
          const paused = await command(sdk, 'restored', '/goal pause');
          assert.match(paused.result.text, /Status: paused/);
          const edited = await command(sdk, 'restored', '/goal edit ' + objective.restored);
          assert.match(edited.result.text, /Goal updated/);
          const rearmed = await command(sdk, 'restored', '/goal resume');
          assert.match(rearmed.result.text, /Activation: armed/);
          assert.equal(requestsByGoal.size, 0);
        });
        await boot(true, async sdk => {
          await sdkOK(sdk, 'session/resume', { sessionId: 'restored' });
          const view = await command(sdk, 'restored', '/goal');
          assert.match(view.result.text, /Status: active/);
          assert.match(view.result.text, /Activation: disarmed/);
          assert.equal(requestsByGoal.size, 0);
          const rearmed = await command(sdk, 'restored', '/goal resume');
          await completion(sdk, 'restored', rearmed, 'error', 'RESTORED_2');
          const capped = await command(sdk, 'capped', '/目标 ' + objective.capped);
          await completion(sdk, 'capped', capped, 'error', 'CAPPED_2');
          const cappedView = await command(sdk, 'capped', '/goal');
          assert.match(cappedView.result.text, /Blocker: round-limit: Goal reached its configured limit of 2 rounds\./);
          assert.match(cappedView.result.text, /Rounds: 2\/2/);
          const done = await command(sdk, 'completed', '/goal ' + objective.completed);
          await completion(sdk, 'completed', done, 'completed', 'COMPLETED_4');
          const completedView = await command(sdk, 'completed', '/goal');
          assert.match(completedView.result.text, /Status: complete/);
          assert.match(completedView.result.text, /Rounds: 1\/2/);
          const expected = { restored: [1, 2], capped: [1, 2], completed: [1] };
          for (const [id, rounds] of Object.entries(expected)) {
            const events = sdkEvents(sdk.frames, id);
            const admitted = events.filter(event => event.type === 'user/message' && event.data.source?.kind === 'goal');
            assert.deepEqual(admitted.map(event => event.data.source.round), rounds);
            assert.equal(new Set(admitted.map(event => event.data.source.goalId)).size, 1);
            const headers = events.filter(event => event.type === 'request/header');
            assert.deepEqual(headers.map(({ data }) => [data.reason, data.startsSeries ?? false]),
              [['initial', true], ...rounds.slice(1).map(() => ['series', false])]);
          }
          assert.deepEqual([...requestsByGoal].map(([key, seen]) => [key, seen.length]), [['restored', 2], ['capped', 2], ['completed', 4]]);
        });
        await boot(true, async sdk => {
          await sdkOK(sdk, 'session/resume', { sessionId: 'completed' });
          const restored = await command(sdk, 'completed', '/goal');
          assert.match(restored.result.text, /Status: complete/);
          assert.match(restored.result.text, /Rounds: 1\/2/);
          assert.match(restored.result.text, /Activation: disarmed/);
          await sdkOK(sdk, 'session/resume', { sessionId: 'capped' });
          const blocked = await command(sdk, 'capped', '/goal');
          assert.match(blocked.result.text, /Status: blocked/);
          assert.match(blocked.result.text, /Rounds: 2\/2/);
          const cleared = await command(sdk, 'completed', '/goal clear');
          assert.deepEqual(cleared.result, { kind: 'success', text: 'Goal cleared.' });
          assert.match((await command(sdk, 'completed', '/goal')).result.text, /No goal is currently set/);
          assert.deepEqual([...requestsByGoal].map(([key, seen]) => [key, seen.length]), [['restored', 2], ['capped', 2], ['completed', 4]]);
        }, original ? port : ports.find(other => other !== port));
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  test('chapter 60 ' + port[0] + ' settles each goal query on its own terminal outcome', { timeout: 32_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-goal-query-'));
    const waits = new Map();
    const wait = async check => {
      const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5000)]);
      let value;
      while (!(value = check())) await delay(10, undefined, { signal });
      return value;
    };
    try {
      const [base, driver] = await writeGoalPatches(root, port[0] === 'Original');
      await withModel((body, response) => {
        const round = modelTexts({ body }).findLast(text => text.startsWith('<goal_round>'));
        const objective = round?.split('\n')[1];
        assert.ok(objective && !waits.has(objective));
        waits.set(objective, response);
      }, async env => {
        const sdk = await sdkProcess(port, { DSH_STORE: join(root, 'store'), DSH_PROFILE: '', DSH_TELEMETRY_DISABLED: '1',
          DSH_HOME: join(root, 'home'), DSH_AGENTS_HOME: join(root, 'agents'), DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
          DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t, ['--patch', base, '--patch', driver]);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          const command = async (sessionId, text) => {
            const result = await sdkOK(sdk, 'session/query', sdkPrompt(sessionId, text));
            assert.equal(result.kind, 'command');
            return result.execution;
          };
          const completion = (sessionId, commandId) => wait(() => sdk.frames.find(frame => frame.method === 'session.query.completed'
            && frame.params.sessionId === sessionId && frame.params.commandId === commandId)).then(frame => frame.params);
          const pending = name => wait(() => waits.get('Objective: ' + JSON.stringify(name)));
          const old = await command('replacement', '/goal Old fixture');
          const oldRequest = await pending('Old fixture');
          const cleared = await command('replacement', '/goal clear');
          assert.deepEqual(cleared.result, { kind: 'success', text: 'Goal cleared.' });
          const replacement = await command('replacement', '/goal Replacement fixture');
          assert.match(replacement.result.text, /Objective: Replacement fixture/);
          assert.equal(oldRequest.destroyed, false);
          messagesAnswer(oldRequest, 'OLD_FINAL');
          const replacementRequest = await pending('Replacement fixture');
          assert.deepEqual(await completion('replacement', old.commandId), {
            sessionId: 'replacement', commandId: old.commandId, finishReason: 'aborted', finalResponse: 'OLD_FINAL',
          });
          messagesAnswer(replacementRequest, 'NEW_PARTIAL', 1, 'max_tokens');
          assert.deepEqual(await completion('replacement', replacement.commandId), {
            sessionId: 'replacement', commandId: replacement.commandId, finishReason: 'error', finalResponse: 'NEW_PARTIAL',
          });
          const stopped = await command('replacement', '/goal');
          assert.match(stopped.result.text, /Status: active/);
          assert.match(stopped.result.text, /Activation: disarmed/);
          assert.match(stopped.result.text, /Rounds: 1\/2/);

          const active = await command('pause', '/goal Paused fixture');
          const pausedRequest = await pending('Paused fixture');
          const paused = await command('pause', '/goal pause');
          assert.match(paused.result.text, /Status: paused/);
          assert.deepEqual(await completion('pause', active.commandId), {
            sessionId: 'pause', commandId: active.commandId, finishReason: 'aborted', finalResponse: '',
          });
          await wait(() => pausedRequest.destroyed);
          const turns = sdkEvents(sdk.frames, 'pause').filter(event => event.type === 'turn/end');
          assert.deepEqual(turns.map(event => event.data.reason), [{ kind: 'aborted', reason: { kind: 'user' } }]);
          assert.equal(waits.size, 3);
          await sdkOK(sdk, 'shutdown');
          assert.deepEqual(await sdk.closed, [0, null]);
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  test('chapter 61 ' + port[0] + ' rejects unauthorized goal mutations and blocks only after the configured round', { timeout: 25_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-goal-policy-'));
    const results = [];
    let ref, calls = 0, wrapup = false;
    try {
      const [base, driver] = await writeGoalPatches(root, port[0] === 'Original', { maxRounds: 3, blockedAfter: 2 });
      await withModel((body, response) => {
        const call = (id, name, input) => messagesToolCalls(response, [{ type: 'tool_use', id, name, input }]);
        const last = body.messages.at(-1).content.findLast(block => block.type === 'tool_result');
        const text = typeof last?.content === 'string' ? last.content : last?.content?.map(block => block.text).join('');
        if (last) results.push({ text, error: last.is_error ?? false });
        const blocked = () => call('report-blocker-' + calls, 'update_goal',
          { ...ref, action: 'blocked', blocked_reason: 'Missing synthetic input.' });
        switch (++calls) {
          case 1: return call('get-reference', 'get_goal', {});
          case 2: {
            const { goal } = JSON.parse(text);
            ref = { goal_id: goal.id, revision: goal.revision };
            return call('auto-pause', 'update_goal', { ...ref, revision: ref.revision + 1, action: 'pause' });
          }
          case 3: return blocked();
          case 4: return messagesAnswer(response, 'WAIT_FOR_NEXT_ROUND');
          case 5: return blocked();
          case 6:
            wrapup = modelTexts({ body }).some(text => text.includes('<goal_blocked>'));
            return messagesAnswer(response, 'BLOCKED_AT_SECOND');
          default: response.destroy();
        }
      }, async env => {
        const sdk = await sdkProcess(port, { DSH_STORE: join(root, 'store'), DSH_PROFILE: '', DSH_TELEMETRY_DISABLED: '1',
          DSH_HOME: join(root, 'home'), DSH_AGENTS_HOME: join(root, 'agents'), DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
          DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t, ['--patch', base, '--patch', driver]);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          const sessionId = 'blocked';
          const query = await sdkOK(sdk, 'session/query', sdkPrompt(sessionId, '/goal Verify data fixture.'));
          const { commandId } = query.execution;
          const signal = AbortSignal.any([t.signal, AbortSignal.timeout(6500)]);
          let done;
          while (!(done = sdk.frames.find(frame => frame.method === 'session.query.completed' && frame.params.commandId === commandId))) {
            await delay(10, undefined, { signal });
          }
          assert.deepEqual(done.params, { sessionId, commandId, finishReason: 'error', finalResponse: 'BLOCKED_AT_SECOND' });
          assert.equal(calls, 6);
          assert.equal(wrapup, true);
          const events = sdkEvents(sdk.frames, sessionId);
          const errors = events.filter(event => event.type === 'tool/result' && event.data.error);
          assert.deepEqual(errors.map(event => [event.data.error.name, event.data.error.code]), [
            ['HarnessError', 'GOAL_TOOL_AUTHORITY_REQUIRED'], ['HarnessError', 'GOAL_TOOL_BLOCK_THRESHOLD'],
          ]);
          assert.deepEqual(results.slice(1, 3), [
            { error: true, text: 'Error: this goal operation requires a direct human turn on a top-level agent' },
            { error: true, text: 'Error: blocked requires at least 2 consecutive goal rounds; current round is 1' },
          ]);
          const latest = JSON.parse(results[3].text);
          assert.deepEqual(latest, { goal: { id: ref.goal_id, revision: ref.revision + 1, objective: 'Verify data fixture.',
            phase: 'blocked', roundsStarted: 2, maxGoalRounds: 3,
            blockedReason: { code: 'model-reported', message: 'Missing synthetic input.' } }, activation: 'disarmed' });
          await sdkOK(sdk, 'shutdown');
          assert.deepEqual(await sdk.closed, [0, null]);
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const goalPolicy = rounds => 'create_goal may infer goal intent from a direct human request in any language. '
  + 'After session resume or fork, an active goal is disarmed: when '
  + 'a human asks to continue or resume in any wording or language, use update_goal action '
  + 'resume to rearm it. Mark complete only when the objective is actually achieved. Mark '
  + 'blocked only after the same blocking condition persists for at least ' + rounds + ' '
  + 'consecutive goal rounds, and report that concrete condition in blocked_reason; difficulty, uncertainty, '
  + 'or useful remaining work is not blocked.';
const goalPolicyReplacement = 'The following replaces the earlier instructions from tool:goal.';

for (const port of goalPorts) {
  test('chapter 62 ' + port[0] + ' projects named goal guidance across provider routes and restarts', { timeout: 45_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-goal-section-'));
    const original = port[0] === 'Original';
    const other = original ? port : ports.find(candidate => candidate !== port);
    const scope = { sessionId: 'goal-guidance' };
    const flash = 'deepseek-flash', pro = 'deepseek-v4-pro';
    try {
      const nativeTools = process.platform === 'win32' ? ['read_image'] : ['bash', 'read_image'];
      const goalTools = ['create_goal', 'get_goal', 'update_goal'];
      await withModel((body, response) => messagesAnswer(response, body.max_tokens === 65536 ? nativeCompactionSummary : 'received'),
        async (env, requests) => {
        const run = async (runtime, model, threshold, prompt, { resume = true, compact = false, deferred = false } = {}) => {
          const [base] = await writeGoalPatches(root, original, { blockedAfter: threshold, compact: true });
          const sdk = await sdkProcess(runtime, { DSH_STORE: join(root, 'store'), DSH_PROFILE: '', DSH_TELEMETRY_DISABLED: '1', DSH_SDK_COMMANDS: 'compact',
            DSH_HOME: join(root, 'home'), DSH_AGENTS_HOME: join(root, 'agents'), DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
            DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t, ['--patch', base]);
          try {
            await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model });
            const before = requests.length;
            if (resume) await sdkOK(sdk, 'session/resume', scope);
            assert.equal(requests.length, before);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, prompt));
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(requests.length, before + 1);
            const events = systemEvents(sdk, scope);
            const body = requests.at(-1).body;
            const names = (body.tools ?? []).map(tool => tool.name);
            if (threshold !== null) assert.deepEqual(body.tools.find(tool => tool.name === 'get_goal').input_schema,
              { type: 'object', properties: {} });
            const expected = threshold === null ? nativeTools : [...nativeTools, ...goalTools];
            assert.deepEqual(names, deferred ? expected : expected.toSorted());
            assert.deepEqual((body.tools ?? []).filter(tool => tool.defer_loading).map(tool => tool.name), deferred ? goalTools : []);
            let summary;
            if (compact) {
              assert.equal((await commandQuery(sdk, scope.sessionId, '/compact')).execution.result.kind, 'success');
              const summaryEvent = sdkEvents(sdk.frames, scope.sessionId).find(event => event.type === 'compaction/summary');
              assert.ok(summaryEvent);
              assert.equal(requests.length, before + 2);
              summary = requests.at(-1).body;
              assert.equal(summary.max_tokens, 65536);
            }
            await sdkOK(sdk, 'shutdown');
            return { events, body, summary };
          } finally { await sdk.close(); }
        };
        const goalSection = { name: 'tool:goal', order: 2400, state: 'active', contentIndex: 1 };
        const wireUpdates = body => body.messages.filter(message => message.role === 'system'
          && message.content.some(block => block.type === 'text'));
        const replacement = rounds => [goalPolicyReplacement, goalPolicy(rounds)].join('\n\n');
        const first = await run(port, flash, 2, nativeCompactionPrompt, { resume: false });
        assert.equal(first.events.length, 1);
        const head = first.events[0];
        const persona = head.data.message.content[0].text;
        assert.equal(head.surfaceOp, 'append');
        assert.deepEqual(head.data.message.source.sections, [
          { name: 'deployment:persona-prefix', order: 0, state: 'active', contentIndex: 0 }, goalSection,
        ]);
        assert.deepEqual(head.data.message.content, [textBlock(persona), textBlock(goalPolicy(2))]);
        const base = [persona, goalPolicy(2)].join('\n\n');
        assert.equal(first.body.system, base);
        assert.deepEqual(wireUpdates(first.body), []);

        const adjusted = await run(other, flash, 4, 'changed policy');
        assert.equal(adjusted.events.length, 1);
        assert.deepEqual(adjusted.events[0].data.message.source.sections, [{ ...goalSection, noticeIndex: [0] }]);
        assert.deepEqual(adjusted.events[0].data.message.content, [textBlock(goalPolicyReplacement), textBlock(goalPolicy(4))]);
        assert.equal(adjusted.body.system, base);
        assert.deepEqual(wireUpdates(adjusted.body), [{ role: 'system', content: [textBlock(replacement(4))] }]);

        const omitted = await run(port, pro, null, 'tool provider not installed');
        assert.deepEqual(omitted.events, []);
        assert.equal(omitted.body.system, [base, replacement(4)].join('\n\n'));
        assert.deepEqual(wireUpdates(omitted.body), []);

        const unchanged = await run(other, pro, 4, 'reinstall at the same threshold');
        assert.deepEqual(unchanged.events, []);
        assert.equal(unchanged.body.system, omitted.body.system);

        const restored = await run(port, flash, 2, 'return to early threshold', { compact: true, deferred: true });
        assert.equal(restored.events.length, 1);
        assert.deepEqual(restored.events[0].data.message.source.sections, [{ ...goalSection, noticeIndex: [0] }]);
        assert.equal(restored.body.system, base);
        assert.deepEqual(wireUpdates(restored.body), [4, 2].map(rounds => ({ role: 'system', content: [textBlock(replacement(rounds))] })));
        const systemBlocks = restored.body.messages.filter(message => message.role === 'system').flatMap(message => message.content);
        assert.deepEqual(systemBlocks, [textBlock(replacement(4)), ...goalTools.map(name => ({
          type: 'tool_addition', tool: { type: 'tool_reference', name },
        })), textBlock(replacement(2))]);
        assert.equal(restored.summary.system, base);

        const reset = await run(other, flash, null, 'after compact and omit');
        assert.equal(reset.events.at(-1).data.message.source.reset, true);
        assert.deepEqual(reset.events.at(-1).data.message.source.sections, [head.data.message.source.sections[0]]);
        assert.deepEqual(reset.events.at(-1).data.message.content, [textBlock(persona)]);
        assert.equal(reset.body.system, persona);
        assert.deepEqual(wireUpdates(reset.body), []);
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  test('chapter 63 ' + port[0] + ' settles a goal edit with an attachment from the admitted model turn', { timeout: 32_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-goal-attachment-'));
    let incoming;
    const wait = async check => {
      const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5500)]);
      let value;
      while (!(value = check())) await delay(10, undefined, { signal });
      return value;
    };
    try {
      const [base] = await writeGoalPatches(root, port[0] === 'Original', { blockedAfter: null });
      await withModel((body, response) => { incoming = { body, response }; }, async (env, requests) => {
        const sdk = await sdkProcess(port, { DSH_STORE: join(root, 'store'), DSH_PROFILE: '', DSH_TELEMETRY_DISABLED: '1',
          DSH_HOME: join(root, 'home'), DSH_AGENTS_HOME: join(root, 'agents'), DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
          DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t, ['--patch', base]);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          for (const finishReason of ['completed', 'error']) {
            incoming = undefined;
            const sessionId = 'goal-edit-' + finishReason;
            const query = (text, ...extra) => sdkOK(sdk, 'session/query', { sessionId,
              contentBlocks: [textBlock(text), ...extra] });
            const image = imageBlock(png, 'image/png', 'fixture.png');
            const created = await query('/goal Initial fixture objective');
            assert.equal(created.execution.result.kind, 'success');
            const edit = await query('/goal edit Revised fixture objective', image);
            assert.equal(edit.execution.result.kind, 'success');
            assert.match(edit.execution.result.text, /Goal updated/);
            const request = await wait(() => incoming);
            const completion = () => sdk.frames.find(frame => frame.method === 'session.query.completed'
              && frame.params.commandId === edit.execution.commandId);
            assert.equal(completion(), undefined, 'command receipt precedes the model result');
            assert.ok(modelTexts(request).includes('Reference attachments for the goal objective.'));
            const admitted = await wait(() => sdkEvents(sdk.frames, sessionId).find(event => event.type === 'user/message'
              && event.data.content.some(block => block.type === 'image')));
            assert.equal(admitted.data.source.kind, 'user');
            assert.deepEqual(admitted.data.content.map(block => block.type), ['image', 'text']);
            assert.equal(typeof admitted.data.content[0].attachment.attachmentId, 'string');

            if (finishReason === 'completed') messagesAnswer(request.response, 'ATTACHMENT_SETTLED');
            else {
              request.response.writeHead(400, { 'Content-Type': 'application/json' });
              request.response.end(JSON.stringify({ type: 'error', error: { type: 'invalid_request_error', message: 'synthetic rejection' } }));
            }
            const done = await wait(completion);
            assert.deepEqual(done.params, { sessionId, commandId: edit.execution.commandId, finishReason,
              finalResponse: finishReason === 'completed' ? 'ATTACHMENT_SETTLED' : '' });
            assert.ok(sdkEvents(sdk.frames, sessionId).some(event => event.type === 'turn/end' && event.data.reason.kind === finishReason));
            const status = await query('/goal');
            assert.match(status.execution.result.text, /Objective: Revised fixture objective/);
            const controls = await query('/goal pause', image);
            assert.equal(controls.execution.result.kind, 'error');
            assert.match(controls.execution.result.text, /Attachments only accompany a goal objective/);
          }
          assert.equal(requests.length, 2);
          await sdkOK(sdk, 'shutdown');
          assert.deepEqual(await sdk.closed, [0, null]);
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const planFixtureText = 'Outline the synthetic change before editing.';
const planPolicy = 'The following instructions apply only while plan mode is active.\n\n' + planFixtureText;
const planOn = 'Plan mode is active. Follow the plan-mode instructions.';
const planOff = 'Plan mode is inactive. The plan-mode instructions no longer apply.';
const planReview = '# Synthetic plan\n\n- Inspect the fixture.\n- Stop after verifying.';
const toolResultText = request => {
  const result = request.body.messages.at(-1).content.find(block => block.type === 'tool_result');
  return typeof result?.content === 'string' ? result.content : result?.content?.map(block => block.text).join('');
};

async function planFixturePatch(root, original, questions = true) {
  const patch = join(root, 'plan.yml');
  const names = original ? JSON.parse(process.env.DSH_TEST_GOAL_PLUGINS ?? '{}') : {};
  const plugin = id => '    - id: ' + id + '\n      name: ' + JSON.stringify(names[id] ?? '@deepseek-ai/dsh-' + id) + '\n';
  await writeFile(patch, '- insert:\n' + plugin('commands') + (questions ? plugin('user-questions') : '') + plugin('plan-mode')
    + '      config: {section: ' + JSON.stringify(planFixtureText) + '}\n'
    + (original ? '- id: session-log-deepseek\n  disabled: true\n' : ''));
  return patch;
}

function planSDKEnvironment(root, env) {
  return { DSH_STORE: join(root, 'store'), DSH_PROFILE: '', DSH_TELEMETRY_DISABLED: '1',
    DSH_HOME: join(root, 'home'), DSH_AGENTS_HOME: join(root, 'agents'), DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
    DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
}

async function waitForOriginalInboxWrite(root, messageId, target, signal) {
  const directory = join(root, 'home', 'sessions');
  const onDisk = async () => {
    for (const name of await readdir(directory, { recursive: true })) {
      if (!name.endsWith('.jsonl')) continue;
      for (const line of (await readFile(join(directory, name), 'utf8')).split('\n').slice(0, -1)) {
        const event = JSON.parse(line);
        if (event.type === 'agent/inbox/spliced' && event.data.target === target
          && event.data.inserted.some(message => message.id === messageId)) return true;
      }
    }
    return false;
  };
  while (!await onDisk()) await delay(20, undefined, { signal });
}

for (const port of goalPorts) {
  test('chapter 64 ' + port[0] + ' commits idle plan selections, defers busy selections and restores the offered tool', { timeout: 35_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-plan-mode-'));
    const original = port[0] === 'Original';
    const other = original ? port : ports.find(candidate => candidate !== port);
    let held;
    const planEvents = (sdk, sessionId) => sdkEvents(sdk.frames, sessionId).filter(event => event.type === 'plan/mode');
    const exitOffered = body => body.tools.some(tool => tool.name === 'exit_plan_mode');
    try {
      const patch = await planFixturePatch(root, original);
      await withModel((body, response) => {
        if (!held && modelTexts({ body }).some(text => text === 'hold ordinary request' || text === 'hold before steering')) held = response;
        else messagesAnswer(response, 'SETTLED');
      }, async (env, requests) => {
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const open = async runtime => {
          const sdk = await sdkProcess(runtime, planSDKEnvironment(root, env), t, ['--patch', patch]);
          await sdkOK(sdk, 'initialize', route);
          return sdk;
        };
        const prompt = async (sdk, sessionId, text) => {
          await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, text));
          await sdkOK(sdk, 'session/wait', { sessionId });
          return requests.at(-1).body;
        };
        const command = async (sdk, sessionId, text) => (await commandQuery(sdk, sessionId, text)).execution.result;
        const first = await open(port);
        try {
          const seed = await prompt(first, 'persist', 'before plan mode');
          assert.equal(exitOffered(seed), false);
          assert.equal(seed.system.includes(planPolicy), false);
          assert.deepEqual(await command(first, 'persist', '/计划'), { kind: 'success', text: 'Plan mode on. Use /plan off to leave.' });
          assert.deepEqual(planEvents(first, 'persist').map(event => event.data.active), [true]);
          assert.ok(planEvents(first, 'persist')[0].seq < sdkEvents(first.frames, 'persist').find(event => event.type === 'command/done').seq);
          assert.equal(requests.length, 1);
          const planning = await prompt(first, 'persist', 'while planning');
          assert.equal(exitOffered(planning), true);
          assert.ok(planning.system.includes(planPolicy));
          assert.ok(planning.system.includes(planOn));
          assert.ok(modelTexts({ body: planning }).includes('The user switched this session to plan mode.'));
          const planSystem = sdkEvents(first.frames, 'persist').findLast(event => event.type === 'system/message').data.message;
          const sections = planSystem.source.sections.filter(section => section.name.startsWith('plan:'));
          assert.deepEqual(sections.map(section => [section.name, section.order, planSystem.content[section.contentIndex].text]),
            [['plan:policy', 500, planPolicy], ['plan:status', 501, planOn]]);
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }

        const resumed = await open(other);
        try {
          await sdkOK(resumed, 'session/resume', { sessionId: 'persist' });
          assert.equal(requests.length, 2);
          const restored = await prompt(resumed, 'persist', 'planning after restart');
          assert.equal(exitOffered(restored), true);
          assert.ok(restored.system.includes(planOn));
          assert.deepEqual(planEvents(resumed, 'persist'), []);
          assert.deepEqual(await command(resumed, 'persist', '/plan off'), { kind: 'success', text: 'Plan mode off.' });
          assert.deepEqual(planEvents(resumed, 'persist').map(event => event.data.active), [false]);
          assert.equal(requests.length, 3);
          const inactive = await prompt(resumed, 'persist', 'after plan mode');
          assert.equal(exitOffered(inactive), true);
          assert.ok(inactive.system.includes(planOff));
          assert.ok(modelTexts({ body: inactive }).includes('The user switched this session back to the default mode.'));
          assert.equal(inactive.system.includes('The following replaces the earlier instructions from plan:status.'), false);
          const control = await sdkOK(resumed, 'session/query', { sessionId: 'persist', contentBlocks: [
            textBlock('/plan off'), imageBlock(png, 'image/png', 'fixture.png'),
          ] });
          assert.deepEqual(control.execution.result, { kind: 'error', text: 'Attachments cannot accompany /plan off.' });

          await sdkOK(resumed, 'session/prompt', sdkPrompt('busy', 'hold ordinary request'));
          const wait = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
          while (!held) await delay(10, undefined, { signal: wait });
          assert.deepEqual(await command(resumed, 'busy', '/plan'), {
            kind: 'success', text: 'Entering plan mode (applies from the next step). Use /plan off to leave.',
          });
          assert.deepEqual(planEvents(resumed, 'busy'), []);
          messagesAnswer(held, 'FIRST_DONE');
          await sdkOK(resumed, 'session/wait', { sessionId: 'busy' });
          assert.equal(requests.length, 5);
          assert.deepEqual(planEvents(resumed, 'busy'), []);
          const after = await prompt(resumed, 'busy', 'accept the pending plan selection');
          assert.equal(exitOffered(after), true);
          assert.ok(after.system.includes(planOn));
          assert.deepEqual(planEvents(resumed, 'busy').map(event => event.data.active), [true]);

          held = undefined;
          const beforeSteer = requests.length;
          await sdkOK(resumed, 'session/prompt', sdkPrompt('steer', 'hold before steering'));
          const steerWait = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
          while (!held) await delay(10, undefined, { signal: steerWait });
          const steered = await sdkOK(resumed, 'session/query', { sessionId: 'steer', contentBlocks: [
            textBlock('/plan inspect the synthetic attachment'), imageBlock(png, 'image/png', 'fixture.png'),
          ] });
          assert.equal(steered.execution.result.kind, 'success');
          assert.deepEqual(planEvents(resumed, 'steer'), []);
          assert.equal(requests.length, beforeSteer + 1);
          messagesAnswer(held, 'FIRST_DONE');
          await sdkOK(resumed, 'session/wait', { sessionId: 'steer' });
          assert.equal(requests.length, beforeSteer + 2);
          const request = requests.at(-1).body;
          assert.ok(exitOffered(request));
          assert.ok(modelTexts({ body: request }).includes('inspect the synthetic attachment'));
          const events = sdkEvents(resumed.frames, 'steer');
          const input = events.find(event => event.type === 'user/message' && event.data.content
            .some(block => block.text === 'inspect the synthetic attachment'));
          assert.deepEqual(input?.data.content.map(block => block.type), ['image', 'text']);
          assert.deepEqual(events.filter(event => event.type === 'step/start').map(({ data: { turn, step } }) => [turn, step]), [[1, 1], [1, 2]]);
          assert.deepEqual(planEvents(resumed, 'steer').map(event => event.data.active), [true]);
          const done = resumed.frames.find(frame => frame.method === 'session.query.completed' && frame.params.commandId === steered.execution.commandId);
          assert.equal(done?.params.finalResponse, 'SETTLED');

          held = undefined;
          await sdkOK(resumed, 'session/prompt', sdkPrompt('cancel-entry', 'hold before steering'));
          const cancelWait = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
          while (!held) await delay(10, undefined, { signal: cancelWait });
          await command(resumed, 'cancel-entry', '/plan');
          messagesAnswer(held, 'FIRST_DONE');
          await sdkOK(resumed, 'session/wait', { sessionId: 'cancel-entry' });
          assert.deepEqual(await command(resumed, 'cancel-entry', '/plan off'),
            { kind: 'success', text: 'Plan mode entry cancelled.' });
          assert.equal(exitOffered(await prompt(resumed, 'cancel-entry', 'continue without the cancelled entry')), false);
          assert.deepEqual(planEvents(resumed, 'cancel-entry'), []);
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 65 ' + port[0] + ' settles plan review approval, feedback and dismissal at the SDK boundary', { timeout: 35_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-plan-review-'));
    try {
      const patch = await planFixturePatch(root, port[0] === 'Original');
      await withModel((body, response) => {
        const texts = modelTexts({ body });
        const result = body.messages.at(-1).content.find(block => block.type === 'tool_result');
        if (texts.some(text => text.startsWith('Review fixture ')) && !result) {
          return messagesToolCalls(response, [{ type: 'tool_use', id: 'plan-review-call', name: 'exit_plan_mode', input: { plan: planReview } }]);
        }
        messagesAnswer(response, result ? 'AFTER_REVIEW' : 'BEFORE_REVIEW');
      }, async (env, requests) => {
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', capabilities: { userQuestions: true } };
        const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', route);
          for (const outcome of ['approve', 'revise', 'dismiss']) {
            const sessionId = 'review-' + outcome;
            await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'Seed SDK context'));
            await sdkOK(sdk, 'session/wait', { sessionId });
            const before = requests.length;
            const receipt = await commandQuery(sdk, sessionId, '/plan Review fixture ' + outcome);
            const commandId = receipt.execution.commandId;
            assert.equal(receipt.execution.result.kind, 'success');
            const wait = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
            let question;
            while (!(question = sdk.frames.find(frame => frame.method === 'user-question/ask' && frame.params.sessionId === sessionId))) {
              await delay(10, undefined, { signal: wait });
            }
            assert.equal(requests.length, before + 1);
            assert.ok(requests.at(-1).body.system.includes(planPolicy));
            assert.equal(sdk.frames.some(frame => frame.method === 'session.query.completed' && frame.params.commandId === commandId), false);
            assert.deepEqual(question.params.questions, [{ id: 'plan-review', header: 'Plan review',
              question: 'Approve this plan and leave plan mode?', detail: planReview,
              options: [{ label: 'Approve', description: 'Leave plan mode; the plan is carried out from the next step.' },
                { label: 'Keep planning', description: 'Stay in plan mode; feedback goes back to the model.' }],
              intent: { kind: 'plan-review', approve: 'Approve', callId: 'plan-review-call' } }]);
            sdk.reply(question.id, { result: outcome === 'dismiss' ? { cancelled: true } : { answers: [{
              id: 'plan-review', selected: [outcome === 'approve' ? 'Approve' : 'Keep planning'],
              ...(outcome === 'revise' ? { custom: 'Review the second step.' } : {}),
            }] } });
            await sdkOK(sdk, 'session/wait', { sessionId });
            let done;
            while (!(done = sdk.frames.find(frame => frame.method === 'session.query.completed' && frame.params.commandId === commandId))) {
              await delay(10, undefined, { signal: wait });
            }
            const events = sdkEvents(sdk.frames, sessionId);
            const modes = events.filter(event => event.type === 'plan/mode');
            const result = events.find(event => event.type === 'tool/result');
            assert.deepEqual(modes.map(event => event.data.active), outcome === 'approve' ? [true, false] : [true]);
            assert.equal(events.some(event => event.type === 'sandbox/mode' || event.type === 'approval/policy'), false);
            assert.equal(requests.length, before + (outcome === 'dismiss' ? 1 : 2));
            assert.equal(done.params.finishReason, 'completed',
              outcome + ': ' + JSON.stringify(events.findLast(event => event.type === 'turn/end')?.data.reason));
            assert.equal(done.params.finalResponse, outcome === 'dismiss' ? '' : 'AFTER_REVIEW');
            if (outcome === 'approve') {
              assert.ok(result.seq < modes[1].seq);
              assert.ok(requests.at(-1).body.system.includes(planOff));
              assert.match(toolResultText(requests.at(-1)), /^Plan approved/);
              assert.equal(events.filter(event => event.type === 'user/message' && event.data.source.kind === 'plan-mode').length, 1);
              assert.equal(events.findLast(event => event.type === 'step/start').data.turn, result.data.turn);
            } else if (outcome === 'revise') {
              assert.equal(result.data.error.code, 'PLAN_REVISION_REQUESTED');
              assert.match(toolResultText(requests.at(-1)), /Review the second step\./);
              assert.ok(requests.at(-1).body.system.includes(planOn));
            } else {
              assert.equal(result.data.error, undefined);
              assert.match(result.data.message.content[0].text, /dismissed the plan review/);
            }
          }
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }

        const nextPort = port[0] === 'Original' ? port : ports.find(candidate => candidate !== port);
        const resumed = await sdkProcess(nextPort, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(resumed, 'initialize', route);
          await sdkOK(resumed, 'session/resume', { sessionId: 'review-dismiss' });
          assert.equal(sdkEvents(resumed.frames, 'review-dismiss').some(event => event.type === 'tool/result'), false);
          await sdkOK(resumed, 'session/prompt', sdkPrompt('review-dismiss', 'continue in my own words'));
          await sdkOK(resumed, 'session/wait', { sessionId: 'review-dismiss' });
          assert.ok(requests.at(-1).body.system.includes(planOn));
          assert.equal(resumed.frames.some(frame => frame.method === 'user-question/ask'), false);
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 66 ' + port[0] + ' claims input steered during a dismissed plan review in the same turn', { timeout: 25_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-plan-review-steer-'));
    const sessionId = 'review-with-steering';
    try {
      const patch = await planFixturePatch(root, port[0] === 'Original');
      const followUp = 'Continue with a different synthetic plan.';
      await withModel((body, response) => {
        const texts = modelTexts({ body });
        if (texts.includes(followUp)) return messagesAnswer(response, 'HANDLED_STEER');
        if (texts.includes('Start the review.')) return messagesToolCalls(response,
          [{ type: 'tool_use', id: 'dismissed-review', name: 'exit_plan_mode', input: { plan: planReview } }]);
        messagesAnswer(response, 'SEED');
      }, async (env, requests) => {
        const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', capabilities: { userQuestions: true } });
          await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'Seed SDK context'));
          await sdkOK(sdk, 'session/wait', { sessionId });
          const start = await commandQuery(sdk, sessionId, '/plan Start the review.');
          const wait = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
          let review;
          while (!(review = sdk.frames.find(frame => frame.method === 'user-question/ask'))) {
            await delay(10, undefined, { signal: wait });
          }
          const proposed = await commandQuery(sdk, sessionId, '/plan ' + followUp);
          assert.equal(requests.length, 2);
          sdk.reply(review.id, { result: { cancelled: true } });
          await sdkOK(sdk, 'session/wait', { sessionId });
          assert.equal(requests.length, 3);
          const next = requests.at(-1).body;
          assert.ok(next.system.includes(planOn));
          assert.ok(modelTexts({ body: next }).includes(followUp));
          assert.ok(next.messages.flatMap(message => message.content).some(block => block.type === 'tool_result' &&
            (typeof block.content === 'string' ? block.content : block.content.map(part => part.text).join('')).includes('dismissed the plan review')));
          const events = sdkEvents(sdk.frames, sessionId);
          assert.deepEqual(events.filter(event => event.type === 'step/start').map(({ data: { turn, step } }) => [turn, step]),
            [[1, 1], [2, 1], [2, 2]]);
          assert.deepEqual(events.filter(event => event.type === 'plan/mode').map(event => event.data.active), [true]);
          for (const receipt of [start, proposed]) {
            const completion = sdk.frames.find(frame =>
              frame.method === 'session.query.completed' && frame.params.commandId === receipt.execution.commandId);
            assert.equal(completion?.params.finishReason, 'completed');
            assert.equal(completion?.params.finalResponse, 'HANDLED_STEER');
          }
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 67 ' + port[0] + ' validates the plan heading, committed mode and host question channel', { timeout: 35_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-plan-errors-'));
    const original = port[0] === 'Original';
    const validPlan = { plan: '# Synthetic heading' };
    const unicodePlan = { plan: '#\u00a0标题' };
    const badHeading = 'Error: invalid arguments: exit_plan_mode requires a non-empty markdown plan starting with a # heading';
    let input;
    try {
      await withModel((body, response) => {
        if (body.messages.at(-1).content.some(block => block.type === 'tool_result')) return messagesAnswer(response, 'AFTER_ERROR');
        assert.ok(body.tools.some(tool => tool.name === 'exit_plan_mode'));
        return messagesToolCalls(response, [{ type: 'tool_use', id: 'plan-validation', name: 'exit_plan_mode', input }]);
      }, async (env, requests) => {
        const groups = [
          { withQuestions: true, host: true, cases: [
            ['missing', {}, 'INVALID_ARGS', 'ToolArgsError', 'Error: invalid arguments: missing required property "plan"'],
            ['malformed', { plan: 'Plain paragraph' }, 'INVALID_ARGS', 'ToolArgsError', badHeading],
            ['inactive', validPlan, 'PLAN_NOT_ACTIVE', 'PlanModeError', 'Error: exit_plan_mode is only available in plan mode'],
            ['unicode', unicodePlan],
          ] },
          { withQuestions: false, host: true, cases: [
            ['missing-plugin', validPlan, 'TOOL_CONTEXT_UNAVAILABLE', 'ToolContextUnavailableError',
              'Error: no user-questions channel is available to review the plan; ask the user to switch the session mode instead'],
          ] },
          { withQuestions: true, host: false, cases: [
            ['no-host', validPlan, 'NO_PROVIDER', 'UserQuestionError', 'Error: no user-questions answerer accepted the request'],
          ] },
        ];
        for (const { withQuestions, host, cases } of groups) {
          const patch = await planFixturePatch(root, original, withQuestions);
          const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
          try {
            await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro',
              capabilities: { userQuestions: host } });
            for (const [sessionId, args, code, name, text] of cases) {
              input = args;
              await commandQuery(sdk, sessionId, '/plan');
              if (sessionId === 'inactive') await commandQuery(sdk, sessionId, '/plan off');
              const before = requests.length;
              await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'Request the validation tool.'));
              if (!code) {
                const wait = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
                let review;
                while (!(review = sdk.frames.find(frame => frame.method === 'user-question/ask' && frame.params.sessionId === sessionId))) {
                  assert.ok(requests.length <= before + 1, 'Expected the host review to handle the Unicode heading');
                  await delay(10, undefined, { signal: wait });
                }
                assert.equal(review.params.questions[0].detail, unicodePlan.plan);
                sdk.reply(review.id, { result: { cancelled: true } });
              }
              await sdkOK(sdk, 'session/wait', { sessionId });
              const events = sdkEvents(sdk.frames, sessionId);
              const result = events.find(event => event.type === 'tool/result');
              assert.equal(result.data.error?.code, code);
              assert.equal(result.data.error?.name, name);
              if (text) assert.equal(result.data.message.content[0].text, text);
              assert.equal(requests.length - before, code ? 2 : 1);
              assert.equal(sdk.frames.filter(frame => frame.method === 'user-question/ask' && frame.params.sessionId === sessionId).length, code ? 0 : 1);
              assert.deepEqual(events.filter(event => event.type === 'plan/mode').map(event => event.data.active),
                sessionId === 'inactive' ? [true, false] : [true]);
            }
            await sdkOK(sdk, 'shutdown');
          } finally { await sdk.close(); }
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 68 ' + port[0] + ' wakes on idle steering and preserves concurrent prompt order across recovery', { timeout: 30_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-plan-inbox-'));
    const sessionId = 'plan-inbox';
    const labels = new Map([['Inspect plan alpha', 'A'], ['Ordinary request bravo', 'B'],
      ['Steer plan charlie', 'C'], ['Continue after restart', 'D']]);
    const admission = Promise.withResolvers();
    const release = Promise.withResolvers();
    const original = port[0] === 'Original';
    const other = original ? port : ports.find(candidate => candidate !== port);
    const texts = request => modelTexts(request).flatMap(text => labels.has(text) ? [labels.get(text)] : []);
    try {
      const patch = await planFixturePatch(root, original);
      await withModel(async (body, response) => {
        const named = texts({ body });
        if (named.length === 1) {
          admission.resolve();
          await release.promise;
        }
        messagesAnswer(response, 'SETTLED_' + named.at(-1));
      }, async (env, requests) => {
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', route);
          const first = commandQuery(sdk, sessionId, '/plan Inspect plan alpha');
          const ordinary = sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'Ordinary request bravo'));
          const [opened, prompted] = await Promise.all([first, ordinary]);
          const deadline = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
          await Promise.race([admission.promise, new Promise((_, reject) =>
            deadline.addEventListener('abort', () => reject(new Error('first model request did not arrive')), { once: true }))]);
          assert.equal(requests.length, 1);
          const steered = await commandQuery(sdk, sessionId, '/plan Steer plan charlie');
          const completed = () => sdk.frames.filter(frame => frame.method === 'session.query.completed'
            && frame.params.sessionId === sessionId);
          assert.equal(completed().length, 0);
          release.resolve();
          await sdkOK(sdk, 'session/wait', { sessionId });
          assert.deepEqual(requests.map(texts), [['A'], ['A', 'C'], ['A', 'C', 'B']]);

          const events = sdkEvents(sdk.frames, sessionId);
          const enqueues = events.filter(event => event.type === 'agent/inbox/spliced')
            .flatMap(event => (event.data.inserted ?? []).flatMap(message => message.content
              .flatMap(block => labels.has(block.text) ? [{ target: event.data.target, label: labels.get(block.text), id: message.id }] : [])));
          assert.deepEqual(enqueues.map(({ target, label }) => [target, label]), [['next-step', 'A'], ['next-turn', 'B'], ['next-step', 'C']]);
          assert.equal(enqueues[1].id, prompted.messageId);
          assert.deepEqual(sdkPromptEvents(events).map(event => event.data.id), [enqueues[0].id, enqueues[2].id, enqueues[1].id]);
          assert.deepEqual(events.filter(event => event.type === 'step/start').map(event => [event.data.turn, event.data.step]),
            [[1, 1], [1, 2], [2, 1]]);
          for (const receipt of [opened, steered]) {
            const done = completed().find(frame => frame.params.commandId === receipt.execution.commandId);
            assert.equal(done?.params.finishReason, 'completed');
            assert.equal(done?.params.finalResponse, 'SETTLED_B');
          }
          await sdkOK(sdk, 'shutdown');
        } finally {
          release.resolve();
          await sdk.close();
        }

        const resumed = await sdkProcess(other, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(resumed, 'initialize', route);
          await sdkOK(resumed, 'session/resume', { sessionId });
          assert.equal(requests.length, 3);
          await sdkOK(resumed, 'session/prompt', sdkPrompt(sessionId, 'Continue after restart'));
          await sdkOK(resumed, 'session/wait', { sessionId });
          assert.deepEqual(requests.map(texts).at(-1), ['A', 'C', 'B', 'D']);
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 68 ' + port[0] + ' restores unclaimed steering before a fresh ordinary prompt', { timeout: 25_000, skip: process.platform === 'win32' }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-plan-inbox-crash-'));
    const sessionId = 'pending-steer';
    const original = port[0] === 'Original';
    const other = original ? port : ports.find(candidate => candidate !== port);
    const pending = 'Continue the plan after recovery';
    const fresh = 'New ordinary request after recovery';
    try {
      const patch = await planFixturePatch(root, original);
      await withModel((body, response) => {
        if (modelTexts({ body }).includes(fresh)) messagesAnswer(response, 'RESUMED');
      }, async (env, requests) => {
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        let pendingId;
        try {
          await sdkOK(sdk, 'initialize', route);
          await commandQuery(sdk, sessionId, '/plan Start before interruption');
          const deadline = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
          while (!requests.length) await delay(10, undefined, { signal: deadline });
          await commandQuery(sdk, sessionId, '/plan ' + pending);
          const events = sdkEvents(sdk.frames, sessionId);
          const queued = events.find(event => event.type === 'agent/inbox/spliced'
            && event.data.inserted?.some(message => message.content.some(block => block.text === pending)));
          assert.equal(queued?.data.target, 'next-step');
          pendingId = queued.data.inserted[0].id;
          assert.equal(sdkPromptEvents(events).some(event => event.data.id === pendingId), false);
          if (original) {
            // Original notification delivery can precede the JSONL writer.
            await waitForOriginalInboxWrite(root, pendingId, 'next-step', deadline);
          }
        } finally { await sdk.close(); }
        assert.deepEqual(await sdk.closed, [null, 'SIGKILL']);

        const resumed = await sdkProcess(other, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(resumed, 'initialize', route);
          await sdkOK(resumed, 'session/resume', { sessionId });
          await sdkOK(resumed, 'session/wait', { sessionId });
          assert.equal(requests.length, 1);
          const receipt = await sdkOK(resumed, 'session/prompt', sdkPrompt(sessionId, fresh));
          await sdkOK(resumed, 'session/wait', { sessionId });
          assert.equal(requests.length, 2);
          const projected = modelTexts(requests[1]).filter(text => [pending, fresh, 'Start before interruption'].includes(text));
          assert.deepEqual(projected, ['Start before interruption', pending, fresh]);
          const events = sdkEvents(resumed.frames, sessionId);
          assert.deepEqual(sdkPromptEvents(events).map(event => event.data.id), [pendingId, receipt.messageId]);
          assert.deepEqual(events.filter(event => event.type === 'step/start').map(event => [event.data.turn, event.data.step]), [[2, 1]]);
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  for (const holdBeforeSteering of [false, true]) test('chapter 69 ' + port[0] + ' freezes a received prompt step before late plan steering' +
    (holdBeforeSteering ? ' with the first request already sent' : ''), { timeout: 25_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-late-plan-steering-'));
    const sessionId = 'late-plan';
    const ordinary = 'Ordinary input has a receipt';
    const late = 'Plan sent after the receipt';
    const last = 'Plan sent while the request is held';
    const notice = 'The user switched this session to plan mode.';
    const original = port[0] === 'Original';
    const other = original ? port : ports.find(candidate => candidate !== port);
    let hold;
    try {
      const patch = await planFixturePatch(root, original);
      await withModel((body, response) => {
        if (!hold) hold = response;
        else messagesAnswer(response, 'CONTINUED');
      }, async (env, requests) => {
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', route);
          const prompt = await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, ordinary));
          const deadline = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
          const waitForFirstRequest = async () => {
            while (!hold) await delay(10, undefined, { signal: deadline });
          };
          if (holdBeforeSteering) await waitForFirstRequest();
          const first = await commandQuery(sdk, sessionId, '/plan ' + late);
          assert.equal(first.execution.result.text, 'Entering plan mode (applies from the next step). Use /plan off to leave.');
          await waitForFirstRequest();
          const second = await commandQuery(sdk, sessionId, '/plan ' + last);
          assert.equal(requests.length, 1);
          messagesAnswer(hold, 'FIRST');
          await sdkOK(sdk, 'session/wait', { sessionId });
          const labels = [ordinary, late, last];
          assert.deepEqual(requests.map(request => modelTexts(request).filter(text => labels.includes(text))),
            [[ordinary], [ordinary, late, last]]);
          assert.deepEqual(requests.map(request => request.body.system.includes(planOn)), [false, true]);
          assert.deepEqual(requests.map(request => request.body.tools.some(tool => tool.name === 'exit_plan_mode')), [false, true]);
          const events = sdkEvents(sdk.frames, sessionId);
          const steps = events.filter(event => event.type === 'step/start');
          assert.deepEqual(steps.map(event => [event.data.turn, event.data.step]), [[1, 1], [1, 2]]);
          const admitted = sdkPromptEvents(events);
          assert.equal(admitted[0].data.id, prompt.messageId);
          assert.ok(admitted[0].seq < steps[1].seq && admitted[1].seq > steps[1].seq && admitted[2].seq > steps[1].seq);
          const modes = events.filter(event => event.type === 'plan/mode');
          assert.deepEqual(modes.map(event => event.data.active), [true]);
          assert.ok(modes[0].seq < steps[1].seq);
          const modeChangedBeforeFirstStep = modes[0].seq < steps[0].seq;
          if (holdBeforeSteering) assert.equal(modeChangedBeforeFirstStep, false);
          assert.deepEqual(requests.map(request => modelTexts(request).filter(text => text === notice).length),
            [modeChangedBeforeFirstStep ? 1 : 0, 1]);
          const narrated = events.filter(event => event.type === 'user/message' && event.data.source.kind === 'plan-mode');
          assert.equal(narrated.length, 1);
          assert.ok(admitted[0].seq < narrated[0].seq && modes[0].seq < narrated[0].seq);
          assert.equal(narrated[0].seq < steps[1].seq, modeChangedBeforeFirstStep);
          assert.ok(!events.some(event => event.type === 'agent/inbox/spliced'
            && event.data.inserted.some(message => message.id === narrated[0].data.id)));
          for (const receipt of [first, second]) {
            const done = sdk.frames.find(frame => frame.method === 'session.query.completed'
              && frame.params.commandId === receipt.execution.commandId);
            assert.equal(done?.params.finalResponse, 'CONTINUED');
          }
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }

        const resumed = await sdkProcess(other, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(resumed, 'initialize', route);
          await sdkOK(resumed, 'session/resume', { sessionId });
          assert.equal(requests.length, 2);
          await sdkOK(resumed, 'session/prompt', sdkPrompt(sessionId, 'Continue after restoring the plan'));
          await sdkOK(resumed, 'session/wait', { sessionId });
          assert.equal(requests.length, 3);
          assert.equal(modelTexts(requests[2]).filter(text => text === notice).length, 1);
          assert.ok(requests[2].body.system.includes(planOn));
          assert.ok(requests[2].body.tools.some(tool => tool.name === 'exit_plan_mode'));
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 70 ' + port[0] + ' admits a ready plan ahead of an unacknowledged prompt from the same input chunk', { timeout: 30_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-pipelined-admission-'));
    const a = 'Plan starts the fixture';
    const b = 'Ordinary input in the same write';
    const c = 'Steer while the first request is open';
    const original = port[0] === 'Original';
    let hold;
    let offset;
    try {
      const patch = await planFixturePatch(root, original);
      await withModel((body, response) => {
        if (!hold) hold = response;
        else if (modelTexts({ body }).includes(b)) messagesAnswer(response, 'ORDINARY_DONE');
        else messagesAnswer(response, 'STEERING_DONE');
      }, async (env, requests) => {
        const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          for (const [sessionId, method, images = []] of [
            ['cold-inbox', 'session/prompt'], ['warm-inbox', 'session/query'],
            ['image-inbox', 'session/prompt', [imageBlock()]],
          ]) {
            hold = undefined;
            offset = requests.length;
            if (sessionId === 'warm-inbox') await commandQuery(sdk, sessionId, '/plan off');
            const [ordinary, plan] = await sdk.requestBatch([method, { sessionId, contentBlocks: [textBlock(b), ...images] }],
              ['session/query', sdkPrompt(sessionId, '/plan ' + a)]);
            assert.equal(ordinary.error, undefined);
            assert.equal(plan.error, undefined);
            if (method === 'session/query') assert.equal(ordinary.result.kind, 'prompt');
            const deadline = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
            while (!hold) await delay(10, undefined, { signal: deadline });
            const steer = await commandQuery(sdk, sessionId, '/plan ' + c);
            assert.equal(requests.length - offset, 1);
            messagesAnswer(hold, 'FIRST');
            await sdkOK(sdk, 'session/wait', { sessionId });
            const labels = [a, b, c];
            assert.deepEqual(requests.slice(offset).map(request => modelTexts(request).filter(text => labels.includes(text))),
              [[a], [a, c], [a, c, b]]);
            const events = sdkEvents(sdk.frames, sessionId);
            assert.deepEqual(events.filter(event => event.type === 'step/start').map(event => [event.data.turn, event.data.step]),
              [[1, 1], [1, 2], [2, 1]]);
            const enqueues = events.filter(event => event.type === 'agent/inbox/spliced')
              .flatMap(event => event.data.inserted.flatMap(message => message.content
                .flatMap(block => labels.includes(block.text) ? [[event.data.target, block.text, message.id]] : [])));
            assert.deepEqual(enqueues.map(([target, text]) => [target, text]), [['next-step', a], ['next-turn', b], ['next-step', c]]);
            assert.equal(enqueues[1][2], ordinary.result.messageId);
            const accepted = sdkPromptEvents(events).find(event => event.data.id === ordinary.result.messageId);
            assert.deepEqual(accepted.data.content.map(block => block.type), images.length ? ['text', 'image'] : ['text']);
            for (const receipt of [plan.result, steer]) {
              const done = sdk.frames.find(frame => frame.method === 'session.query.completed'
                && frame.params.commandId === receipt.execution.commandId);
              assert.equal(done?.params.finishReason, 'completed');
              assert.equal(done?.params.finalResponse, 'ORDINARY_DONE');
            }
          }
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 71 ' + port[0] + ' records native command submission before attachment preparation', { timeout: 25_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-command-attachment-admission-'));
    const ordinary = 'Ordinary prompt while the plan image is prepared';
    const plan = 'Plan input with the prepared image';
    let hold;
    try {
      const patch = await planFixturePatch(root, port[0] === 'Original');
      await withModel((body, response) => {
        if (!hold) hold = response;
        else messagesAnswer(response, 'PLAN_WITH_IMAGE_DONE');
      }, async (env, requests) => {
        const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          for (const [sessionId, image, succeeds] of [
            ['valid-plan', imageBlock(), true], ['invalid-plan', imageBlock('AAAA!'), false],
          ]) {
            const offset = requests.length;
            hold = undefined;
            const [command, prompt] = await sdk.requestBatch(
              ['session/query', { sessionId, contentBlocks: [textBlock('/plan ' + plan), image] }],
              ['session/prompt', sdkPrompt(sessionId, ordinary)]);
            assert.equal(command.error, undefined);
            assert.equal(prompt.error, undefined);
            const { commandId, result } = command.result.execution;
            assert.equal(result.kind, succeeds ? 'success' : 'error');
            if (!succeeds) assert.equal(result.text, 'Image upload is not canonical base64.');
            const deadline = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
            while (!hold) await delay(10, undefined, { signal: deadline });
            assert.equal(requests.length - offset, 1);
            messagesAnswer(hold, 'ORDINARY_DONE');
            await sdkOK(sdk, 'session/wait', { sessionId });
            assert.deepEqual(requests.slice(offset).map(request => modelTexts(request).filter(text => text === plan || text === ordinary)),
              succeeds ? [[ordinary], [ordinary, plan]] : [[ordinary]]);
            const events = sdkEvents(sdk.frames, sessionId);
            const eventsForCommand = events.filter(event => event.data.commandId === commandId);
            assert.deepEqual(eventsForCommand.map(event => event.type), ['command/run', 'command/done']);
            const enqueue = id => events.find(event => event.type === 'agent/inbox/spliced'
              && event.data.inserted.some(message => message.id === id));
            const ordinaryEnqueue = enqueue(prompt.result.messageId);
            assert.ok(eventsForCommand[0].seq < ordinaryEnqueue.seq);
            const admitted = sdkPromptEvents(events);
            assert.equal(admitted[0].data.id, prompt.result.messageId);
            if (succeeds) {
              assert.deepEqual(admitted[1].data.content.map(block => block.type), ['image', 'text']);
              const planEnqueue = enqueue(admitted[1].data.id);
              assert.equal(planEnqueue.data.target, 'next-step');
              assert.ok(ordinaryEnqueue.seq < planEnqueue.seq && planEnqueue.seq < eventsForCommand[1].seq);
            } else {
              assert.equal(admitted.length, 1);
              assert.ok(!events.some(event => event.type === 'plan/mode'));
            }
            const completion = sdk.frames.find(frame => frame.method === 'session.query.completed' && frame.params.commandId === commandId);
            assert.equal(completion?.params.finishReason, succeeds ? 'completed' : 'error');
            assert.equal(completion?.params.finalResponse, succeeds ? 'PLAN_WITH_IMAGE_DONE' : result.text);
          }
          const control = await sdkOK(sdk, 'session/query', { sessionId: 'invalid-control',
            contentBlocks: [textBlock('/plan off'), imageBlock('AAAA!')] });
          assert.deepEqual(control.execution.result, { kind: 'error', text: 'Image upload is not canonical base64.' });
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 72 ' + port[0] + ' cancels a plan before admission when shutdown arrives in the same input chunk', { timeout: 25_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-shutdown-admission-'));
    const original = port[0] === 'Original';
    const other = original ? port : ports.find(candidate => candidate !== port);
    try {
      const patch = await planFixturePatch(root, original);
      await withModel((_body, response) => messagesAnswer(response, 'RESUMED'), async (env, requests) => {
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        for (const warm of [false, true]) {
          const sessionId = warm ? 'warm-disposal' : 'cold-disposal';
          const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
          try {
            await sdkOK(sdk, 'initialize', route);
            if (warm) await commandQuery(sdk, sessionId, '/plan off');
            const offset = sdk.frames.length;
            const [command, shutdown] = await sdk.requestBatch(
              ['session/query', sdkPrompt(sessionId, '/plan Check a synthetic sample')], ['shutdown']);
            assert.equal(command.result, undefined);
            assert.deepEqual(command.error, { code: -32603, message: 'SDK server is shutting down' });
            assert.deepEqual(shutdown.result, {});
            assert.deepEqual(await sdk.closed, [0, null]);
            const events = sdkEvents(sdk.frames.slice(offset), sessionId);
            assert.ok(!events.some(event => ['command/run', 'command/done', 'plan/mode', 'agent/inbox/spliced'].includes(event.type)));
            assert.equal(requests.length, 0);
          } finally { await sdk.close(); }
        }
        const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', route);
          await commandQuery(sdk, 'acknowledged', '/plan');
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }

        const resumed = await sdkProcess(other, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          await sdkOK(resumed, 'initialize', route);
          for (const [sessionId, active] of [['warm-disposal', false], ['acknowledged', true]]) {
            await sdkOK(resumed, 'session/resume', { sessionId });
            await sdkOK(resumed, 'session/prompt', sdkPrompt(sessionId, 'Review the restored mode'));
            await sdkOK(resumed, 'session/wait', { sessionId });
            const request = requests.at(-1).body;
            assert.equal(request.system.includes(planOn), active);
            assert.equal(request.tools.some(tool => tool.name === 'exit_plan_mode'), active);
          }
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 73 ' + port[0] + ' requires initialization to finish before admitting session requests', deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-initialize-admission-'));
    try {
      const patch = await planFixturePatch(root, port[0] === 'Original');
      await withModel((_body, response) => messagesAnswer(response, 'READY'), async (env, requests) => {
        const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        try {
          const sessionId = 'starts-after-initialize';
          const session = { sessionId };
          const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
          const notReady = { code: -32603, message: 'SDK server is not initialized' };
          const failed = await sdk.request('initialize', { ...route, approvalRequests: 'true' });
          assert.equal(failed.error?.message, 'initialize approvalRequests must be a boolean');
          const afterFailure = await sdk.request('session/query', sdkPrompt(sessionId, '/plan'));

          const [initialized, ...early] = await sdk.requestBatch(
            ['initialize', route],
            ['session/query', sdkPrompt(sessionId, '/plan')],
            ['session/prompt', sdkPrompt(sessionId, 'Too early')],
            ['session/resume', session], ['session/wait', session],
            ['session/working-directory/get', session], ['session/working-directory/set', { ...session, path: root }]);
          assert.equal(initialized.result?.serverInfo.name, 'deepseek-harness-sdk-runtime');
          for (const response of early) assert.deepEqual(response.error, notReady);
          assert.deepEqual(afterFailure.error, notReady);
          assert.deepEqual(sdkEvents(sdk.frames, sessionId), []);
          assert.equal(requests.length, 0);

          const directory = await sdkOK(sdk, 'session/working-directory/get', session);
          assert.equal(directory.cwd, await realpath(root));
          await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'After initialization'));
          await sdkOK(sdk, 'session/wait', session);
          assert.equal(requests.length, 1);
          assert.deepEqual(modelTexts(requests[0]).filter(text => ['Too early', 'After initialization'].includes(text)),
            ['After initialization']);
          assert.ok(!sdkEvents(sdk.frames, sessionId).some(event => event.type === 'plan/mode' || event.type === 'command/run'));
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 74 ' + port[0] + ' validates wait and working directory before resolving session ownership', deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-session-dispatch-'));
    try {
      const patch = await planFixturePatch(root, port[0] === 'Original');
      await withModel((_body, response) => messagesAnswer(response, 'COMPLETED'), async (env, requests) => {
        const start = () => sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        const sdk = await start();
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const session = { sessionId: 'existing' };
        const unknown = 'unknown SDK session: ' + session.sessionId;
        const malformed = [
          ['session/wait', {}, 'session/wait requires a sessionId string'],
          ['session/wait', { sessionId: 7 }, 'session/wait requires a sessionId string'],
          ['session/working-directory/get', { sessionId: '' }, 'working-directory requests require a non-empty sessionId'],
          ['session/working-directory/set', { ...session, path: null }, 'working-directory set requires a path string'],
          ['session/unregistered-fixture', {}, 'unknown DeepSeek Harness SDK runtime method: session/unregistered-fixture'],
        ];
        const reject = async (client, method, params, message) => {
          const response = await client.request(method, params);
          assert.deepEqual(response.error, { code: -32603, message });
        };
        try {
          for (const row of malformed) await reject(sdk, ...row);
          await sdkOK(sdk, 'initialize', route);
          for (const row of malformed) await reject(sdk, ...row);
          await reject(sdk, 'session/wait', { sessionId: '' }, 'unknown SDK session: ');
          await reject(sdk, 'session/wait', session, unknown);
          assert.deepEqual(sdkEvents(sdk.frames, session.sessionId), []);
          assert.equal(requests.length, 0);
          await sdkOK(sdk, 'session/prompt', sdkPrompt(session.sessionId, 'Create a synthetic conversation'));
          await sdkOK(sdk, 'session/wait', session);
          assert.equal(requests.length, 1);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }

        const reopened = await start();
        try {
          await sdkOK(reopened, 'initialize', route);
          await reject(reopened, 'session/wait', session, unknown);
          assert.deepEqual(sdkEvents(reopened.frames, session.sessionId), []);
          await sdkOK(reopened, 'session/resume', session);
          await sdkOK(reopened, 'session/wait', session);
          assert.equal(requests.length, 1);
          await sdkOK(reopened, 'shutdown');
        } finally { await reopened.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 75 ' + port[0] + ' records canonical prompt time zones and rejects unusable explicit values', deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-time-zone-'));
    try {
      const patch = await planFixturePatch(root, port[0] === 'Original');
      await withModel((_body, response) => messagesAnswer(response, 'ZONED'), async (env, requests) => {
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const start = zone => sdkProcess(port, { ...planSDKEnvironment(root, env), TZ: zone }, t, ['--patch', patch]);
        const readPrompt = async (sdk, method, params) => {
          const receipt = await sdkOK(sdk, method, params);
          await sdkOK(sdk, 'session/wait', { sessionId: params.sessionId });
          const event = sdkPromptEvents(sdkEvents(sdk.frames, params.sessionId)).find(event => event.data.id === receipt.messageId);
          assert.ok(event);
          return event.data.source;
        };
        const sdk = await start('America/Toronto');
        try {
          const invalidPlan = sdkPrompt('invalid-zone', '/plan');
          const wrongType = (method, value) => [method, value, method + ' timeZone must be a string'];
          const invalidName = (method, name) => [method, name, `timeZone must be UTC or a valid IANA Area/Location name: ${JSON.stringify(name)}`];
          const reject = async ([method, timeZone, message]) => {
            const response = await sdk.request(method, { ...invalidPlan, timeZone });
            assert.deepEqual(response.error, { code: -32603, message });
          };
          const cold = await sdk.request('session/prompt', { ...invalidPlan, timeZone: 4 });
          await sdkOK(sdk, 'initialize', route);
          const scope = sdkPrompt('zone-source', 'Synthetic time-zone prompt');
          const sources = [await readPrompt(sdk, 'session/prompt', scope)];
          for (const timeZone of ['Asia/Chongqing', 'us/pacific', 'Europe/Kyiv', 'UTC']) {
            sources.push(await readPrompt(sdk, 'session/query', { ...scope, timeZone }));
          }
          assert.deepEqual(sources, ['America/Toronto', 'Asia/Shanghai', 'America/Los_Angeles', 'Europe/Kiev', 'UTC']
            .map(clientTimeZone => ({ kind: 'user', clientTimeZone })));
          assert.deepEqual(cold.error, { code: -32603, message: 'session/prompt timeZone must be a string' });
          await reject(wrongType('session/query', null));
          await reject(wrongType('session/prompt', []));
          for (const name of ['', ' UTC', 'GMT', 'Not/A_Real_Zone']) await reject(invalidName('session/query', name));
          assert.deepEqual(sdkEvents(sdk.frames, 'invalid-zone'), []);
          assert.equal(requests.length, 5);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }

        for (const [index, zone, expected] of [['unknown', 'Not/A_Real_Zone', undefined], ['offset', 'GMT', undefined], ['alias', 'Japan', 'Asia/Tokyo']]) {
          const process = await start(zone);
          try {
            await sdkOK(process, 'initialize', route);
            const source = await readPrompt(process, 'session/prompt', sdkPrompt('environment-' + index, 'Without an explicit time-zone'));
            assert.deepEqual(source, expected ? { kind: 'user', clientTimeZone: expected } : { kind: 'user' });
            await sdkOK(process, 'shutdown');
          } finally { await process.close(); }
        }
        assert.equal(requests.length, 8);
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 75 ' + port[0] + ' replays a queued prompt with the zone sampled before a crash',
    { timeout: 25_000, skip: process.platform === 'win32' }, async t => {
      const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-time-zone-replay-'));
      const original = port[0] === 'Original';
      const other = original ? port : ports.find(candidate => candidate !== port);
      const sessionId = 'queued-zone';
      let first = true;
      try {
        const patch = await planFixturePatch(root, original);
        await withModel((_body, response) => {
          if (first) first = false;
          else messagesAnswer(response, 'RESUMED');
        }, async (env, requests) => {
          const start = (target, TZ) => sdkProcess(target, { ...planSDKEnvironment(root, env), TZ }, t, ['--patch', patch]);
          const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
          const writer = await start(port, 'Asia/Chongqing');
          let queued;
          try {
            await sdkOK(writer, 'initialize', route);
            await sdkOK(writer, 'session/prompt', sdkPrompt(sessionId, 'Hold the request'));
            const deadline = AbortSignal.any([t.signal, AbortSignal.timeout(6000)]);
            while (requests.length === 0) await delay(10, undefined, { signal: deadline });
            queued = await sdkOK(writer, 'session/prompt', sdkPrompt(sessionId, 'Queued before crash'));
            if (original) await waitForOriginalInboxWrite(root, queued.messageId, 'next-turn', deadline);
            assert.ok(!sdkPromptEvents(sdkEvents(writer.frames, sessionId)).some(event => event.data.id === queued.messageId));
          } finally { await writer.close(); }
          assert.deepEqual(await writer.closed, [null, 'SIGKILL']);

          const reader = await start(other, 'America/Toronto');
          try {
            await sdkOK(reader, 'initialize', route);
            await sdkOK(reader, 'session/resume', { sessionId });
            await sdkOK(reader, 'session/wait', { sessionId });
            assert.equal(requests.length, 1);
            const fresh = await sdkOK(reader, 'session/prompt', sdkPrompt(sessionId, 'New prompt after restart'));
            await sdkOK(reader, 'session/wait', { sessionId });
            const events = sdkPromptEvents(sdkEvents(reader.frames, sessionId));
            assert.deepEqual(events.map(event => [event.data.id, event.data.source.clientTimeZone]),
              [[queued.messageId, 'Asia/Shanghai'], [fresh.messageId, 'America/Toronto']]);
            assert.equal(requests.length, 3);
            await sdkOK(reader, 'shutdown');
          } finally { await reader.close(); }
        });
      } finally { await rm(root, { recursive: true, force: true }); }
    });

  test('chapter 76 ' + port[0] + ' validates the query envelope and routing blocks before opening a session', deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-query-shape-'));
    const envelope = 'session/query requires a non-empty sessionId and contentBlocks, with an optional timeZone';
    const blockType = 'SDK content blocks require a string type';
    const invalidText = 'SDK text blocks require only type and string text';
    const invalidImage = 'SDK encoded images require string data, a supported mimeType and an optional string name';
    const missingImage = 'SDK image blocks require encoded data or a durable attachment reference';
    try {
      const patch = await planFixturePatch(root, port[0] === 'Original');
      await withModel((_body, response) => messagesAnswer(response, 'FALLBACK'), async (env, requests) => {
        const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        const key = 'query-boundary';
        const plan = sdkPrompt(key, '/plan');
        const cases = [
          [{ contentBlocks: plan.contentBlocks }, envelope],
          [{ ...plan, sessionId: '' }, envelope],
          [{ ...plan, timeZone: null, unrecognized: true }, envelope],
          [{ ...plan, timeZone: null, contentBlocks: [] }, 'session/query timeZone must be a string'],
          [{ sessionId: key }, 'session/query requires a non-empty contentBlocks array'],
          [{ ...plan, contentBlocks: [] }, 'session/query requires a non-empty contentBlocks array'],
          [{ ...plan, contentBlocks: {} }, 'session/query requires a non-empty contentBlocks array'],
          [{ ...plan, contentBlocks: [null] }, blockType],
          [{ ...plan, contentBlocks: [{ type: false }] }, blockType],
          [{ ...plan, contentBlocks: [{ type: 'text', text: 1 }] }, invalidText],
          [{ ...plan, contentBlocks: [{ ...textBlock('/plan'), marker: true }] }, invalidText],
          [{ ...plan, contentBlocks: [textBlock(' \ufeff ')] }, 'session/query requires non-blank text or non-text content'],
          [{ ...plan, contentBlocks: [textBlock('/plan'), { ...imageBlock(), mimeType: 'image/bmp' }] }, invalidImage],
          [{ ...plan, contentBlocks: [textBlock('/plan'), { ...imageBlock(), name: null }] }, invalidImage],
          [{ ...plan, contentBlocks: [textBlock('/plan'), { type: 'image', attachment: null }] }, missingImage],
          [{ ...plan, contentBlocks: [textBlock('/plan'), { type: 'image' }] }, missingImage],
        ];
        const commandBlocks = [textBlock('extra'), { type: 'image', attachment: {} }, { type: 'document' }];
        const reject = async ([params, message]) => {
          const reply = await sdk.request('session/query', params);
          assert.deepEqual(reply.error, { code: -32603, message });
        };
        try {
          for (const entry of cases) await reject(entry);
          for (const block of commandBlocks) await reject([{ ...plan, contentBlocks: [textBlock('/plan'), block] },
            'SDK server is not initialized']);
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          for (const entry of cases) await reject(entry);
          await reject([{ ...plan, timeZone: 'invalid', contentBlocks: [] }, 'session/query requires a non-empty contentBlocks array']);
          for (const block of commandBlocks) await reject([{ ...plan, contentBlocks: [textBlock('/plan'), block] },
            'Native SDK commands require one text block and optional encoded image blocks']);
          assert.deepEqual(sdkEvents(sdk.frames, key), []);
          assert.equal(requests.length, 0);
          const fallback = await sdkOK(sdk, 'session/query', sdkPrompt(key, 'Healthy ordinary query'));
          assert.equal(fallback.kind, 'prompt');
          await sdkOK(sdk, 'session/wait', { sessionId: key });
          const command = await sdkOK(sdk, 'session/query', plan);
          assert.equal(command.execution.result.kind, 'success');
          assert.equal(requests.length, 1);
          assert.equal(sdkEvents(sdk.frames, key).filter(event => event.type === 'command/run').length, 1);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 77 ' + port[0] + ' preserves ordinary prompt blocks until Messages projection', deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-prompt-shape-'));
    const marker = 'Synthetic text with an optional attribute';
    const extension = { type: 'document', name: 'synthetic.txt' };
    const extra = { ...textBlock(marker), annotation: { source: 'fixture' } };
    const malformed = [
      [undefined, "Cannot read properties of undefined (reading 'filter')"],
      [null, "Cannot read properties of null (reading 'filter')"],
      [{}, 'blocks.filter is not a function'],
      [[null], "Cannot read properties of null (reading 'type')"],
    ];
    const original = port[0] === 'Original';
    const other = original ? port : ports.find(candidate => candidate !== port);
    try {
      const patch = await planFixturePatch(root, original);
      await withModel((_body, response) => messagesAnswer(response, 'PROMPT_SETTLED'), async (env, requests) => {
        const start = target => sdkProcess(target, planSDKEnvironment(root, env), t, ['--patch', patch]);
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const cases = [
          ['empty', [], [], 'session/prompt'],
          ['blank', [textBlock(' ')], [textBlock(' ')], 'session/prompt'],
          ['decorated', [extra, textBlock(''), textBlock('Tail')], [textBlock(marker), textBlock('Tail')], 'session/prompt'],
          ['ignored', [textBlock(marker), { type: 'reasoning', text: 'Local fixture only' },
            { type: 'tool-call', id: 'inert', name: 'synthetic', arguments: '{}' }], [textBlock(marker)], 'session/query'],
          ['extension', [textBlock(marker), extension], undefined, 'session/query'],
        ];
        const wire = request => request.body.messages.filter(message => message.role === 'user')
          .flatMap(message => message.content).filter(block => [marker, '', ' ', 'Tail'].includes(block.text) || block.type !== 'text');
        const prompt = async (sdk, sessionId, contentBlocks, method = 'session/prompt') => {
          const receipt = await sdkOK(sdk, method, { sessionId, contentBlocks });
          await sdkOK(sdk, 'session/wait', { sessionId });
          const events = sdkEvents(sdk.frames, sessionId);
          const user = sdkPromptEvents(events).find(event => event.data.id === receipt.messageId);
          assert.deepEqual(user?.data.content, contentBlocks);
          return events.findLast(event => event.type === 'turn/end')?.data.reason;
        };
        const first = await start(port);
        try {
          await sdkOK(first, 'initialize', route);
          for (const [index, [contentBlocks, message]] of malformed.entries()) {
            const sessionId = 'malformed-prompt-' + index;
            const response = await first.request('session/prompt', { sessionId, contentBlocks });
            assert.deepEqual(response.error, { code: -32603, message });
            await sdkOK(first, 'session/wait', { sessionId });
            assert.ok(!sdkEvents(first.frames, sessionId).some(event => ['agent/inbox/spliced', 'user/message'].includes(event.type)));
          }
          assert.equal(requests.length, 0);
          for (const [sessionId, content, expected, method] of cases) {
            const before = requests.length;
            const reason = await prompt(first, sessionId, content, method);
            if (expected) {
              assert.equal(reason?.kind, 'completed');
              assert.equal(requests.length, before + 1);
              assert.deepEqual(wire(requests.at(-1)), expected);
            } else {
              assert.equal(reason?.kind, 'error');
              assert.equal(reason.error?.code, 'UNSUPPORTED_CONTENT');
              assert.equal(reason.error?.message, 'DeepSeek Messages cannot represent user/tool-result content document');
              assert.equal(requests.length, before);
            }
          }
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }

        const second = await start(other);
        try {
          await sdkOK(second, 'initialize', route);
          for (const [sessionId, previous] of [['empty', []], ['decorated', [textBlock(marker), textBlock('Tail')]]]) {
            await sdkOK(second, 'session/resume', { sessionId });
            const before = requests.length;
            assert.equal((await prompt(second, sessionId, [textBlock('Follow-up fixture')]))?.kind, 'completed');
            assert.equal(requests.length, before + 1);
            assert.deepEqual(wire(requests.at(-1)), previous);
          }
          await sdkOK(second, 'session/resume', { sessionId: 'extension' });
          const before = requests.length;
          const reason = await prompt(second, 'extension', [textBlock('Follow-up after projection failed')]);
          assert.equal(reason?.kind, 'error');
          assert.equal(reason.error?.code, 'UNSUPPORTED_CONTENT');
          assert.equal(requests.length, before);
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 78 ' + port[0] + ' decodes the whole image batch before validating and publishing it', deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-encoded-batch-'));
    const original = port[0] === 'Original';
    const store = join(root, 'home', 'attachments', 'v1', 'objects');
    const objects = async () => (await readdir(store, { recursive: true }).catch(error => {
      if (error.code === 'ENOENT') return [];
      throw error;
    })).filter(name => /^[a-f0-9]{64}$/.test(basename(name)));
    const base64Error = 'Image upload is not canonical base64.';
    const mimeError = media => `Image type ${media} is not accepted by this deployment.`;
    const queryError = 'SDK encoded images require string data, a supported mimeType and an optional string name';
    const badMIME = imageBlock(png, 'image/bmp');
    const badBase64 = imageBlock('AAAA!');
    const good = imageBlock();
    const extra = { ...imageBlock(png, 'image/png', 'C:\\fixture\\sample.png'), annotation: true };
    const twenty = Array.from({ length: 20 }, () => good);
    try {
      const patch = await planFixturePatch(root, original);
      await withModel((_body, response) => messagesAnswer(response, 'IMAGE_BATCH_READY'), async (env, requests) => {
        const sdk = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        const sessionId = 'image-batch';
        const messages = () => sdkEvents(sdk.frames, sessionId);
        const reject = async (method, contentBlocks, message) => {
          const response = await sdk.request(method, { sessionId, contentBlocks });
          assert.deepEqual(response.error, { code: -32603, message });
          assert.equal(requests.length, 0);
          assert.ok(!messages().some(event => event.type === 'agent/inbox/spliced' || event.type === 'user/message'));
          assert.deepEqual(await objects(), []);
        };
        const prompt = async contentBlocks => {
          const receipt = await sdkOK(sdk, 'session/prompt', { sessionId, contentBlocks });
          await sdkOK(sdk, 'session/wait', { sessionId });
          const user = sdkPromptEvents(messages()).find(event => event.data.id === receipt.messageId);
          assert.equal(messages().findLast(event => event.type === 'turn/end')?.data.reason.kind, 'completed');
          return user.data.content;
        };
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          await reject('session/query', [extra], queryError);
          await reject('session/query', [badMIME, badBase64], queryError);
          await reject('session/query', [...twenty, badBase64], base64Error);
          await reject('session/prompt', [badMIME, badBase64], base64Error);
          await reject('session/prompt', [good, imageBlock(png, 'image/jpeg'), badBase64], base64Error);
          await reject('session/prompt', [...twenty, badBase64], base64Error);
          await reject('session/prompt', [...twenty, badMIME], 'Image batch exceeds the configured image-count limit.');
          await reject('session/prompt', [good, badMIME], mimeError('image/bmp'));
          await reject('session/prompt', [{ ...good, name: null }, badMIME], mimeError('image/bmp'));
          await reject('session/prompt', [{ type: 'image', data: png }], mimeError('undefined'));
          await reject('session/prompt', [{ ...good, name: null }], "Cannot read properties of null (reading 'slice')");
          await reject('session/prompt', [{ ...good, name: 7 }], 'value.lastIndexOf is not a function');
          await reject('session/prompt', [{ ...good, data: null }],
            'The first argument must be of type string or an instance of Buffer, ArrayBuffer, or Array or an Array-like Object. Received null');

          const [image] = await prompt([extra]);
          assert.deepEqual(Object.keys(image).sort(), ['attachment', 'type']);
          assert.equal(image.attachment.name, 'sample.png');
          assert.equal(image.attachment.attachmentId, imageID(png));
          assert.deepEqual((await objects()).map(name => basename(name)), [imageID(png).slice(7)]);
          // References already in the store do not consume this batch's encoded image slots.
          const mixed = await prompt([image, ...twenty]);
          assert.equal(mixed.length, 21);
          assert.ok(mixed.every(block => block.attachment.attachmentId === image.attachment.attachmentId));
          assert.equal(requests.length, 2);
          assert.equal((await objects()).length, 1);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 79 ' + port[0] + ' applies attachment-local intake limits at the batch and image boundaries', deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-image-limits-'));
    const size = Buffer.from(png, 'base64').length;
    const pngBlock = imageBlock();
    const batchCount = 'Image batch exceeds the configured image-count limit.';
    const batchBytes = 'Image batch exceeds the configured aggregate image-byte limit.';
    const imageBytes = 'Image exceeds the configured byte limit.';
    const base64Error = 'Image upload is not canonical base64.';
    try {
      const base = await planFixturePatch(root, port[0] === 'Original');
      const patch = async (name, config) => {
        const path = join(root, name + '.yml');
        await writeFile(path, '- id: attachment-local\n  config: ' + JSON.stringify(config) + '\n');
        return path;
      };
      const limited = await patch('limited', { maxImagesPerMessage: 2, maxMessageImageBytes: 2 * size - 1, maxImageBytes: size });
      const overlay = await patch('override-bytes', { maxMessageImageBytes: 2 * size });
      const reset = await patch('default-limits', {});
      await withModel((_body, response) => messagesAnswer(response, 'BOUNDED'), async (env, requests) => {
        const start = (...files) => sdkProcess(port, planSDKEnvironment(root, env), t,
          [base, ...files].flatMap(path => ['--patch', path]));
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const reject = async (sdk, sessionId, contentBlocks, message) => {
          const before = requests.length;
          const reply = await sdk.request('session/prompt', { sessionId, contentBlocks });
          assert.deepEqual(reply.error, { code: -32603, message });
          assert.equal(requests.length, before);
          assert.equal(sdkPromptEvents(sdkEvents(sdk.frames, sessionId)).length, 0);
        };
        const accept = async (sdk, sessionId, contentBlocks) => {
          const before = requests.length;
          const { messageId } = await sdkOK(sdk, 'session/prompt', { sessionId, contentBlocks });
          await sdkOK(sdk, 'session/wait', { sessionId });
          const event = sdkPromptEvents(sdkEvents(sdk.frames, sessionId)).find(row => row.data.id === messageId);
          assert.equal(event?.data.content.length, contentBlocks.length);
          assert.equal(requests.length, before + 1);
        };
        const first = await start(limited);
        try {
          await sdkOK(first, 'initialize', route);
          await reject(first, 'bad-before-count', [pngBlock, pngBlock, imageBlock('AB==')], base64Error);
          await reject(first, 'count-before-bytes', [pngBlock, pngBlock, pngBlock], batchCount);
          await reject(first, 'aggregate-before-mime', [pngBlock, imageBlock(png, 'image/bmp')], batchBytes);
          await reject(first, 'aggregate-before-image', [pngBlock, pngBlock], batchBytes);
          await reject(first, 'single-image', [imageBlock(Buffer.alloc(size + 1).toString('base64'))], imageBytes);
          const command = await sdkOK(first, 'session/query', { sessionId: 'plan-limit',
            contentBlocks: [textBlock('/plan Synthetic image limit'), pngBlock, pngBlock] });
          assert.deepEqual(command.execution.result, { kind: 'error', text: batchBytes });
          assert.equal(requests.length, 0);
          await accept(first, 'exact-single', [pngBlock]);
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }

        const second = await start(limited, overlay);
        try {
          await sdkOK(second, 'initialize', route);
          await accept(second, 'exact-aggregate', [pngBlock, pngBlock]);
          await reject(second, 'three-after-overlay', [pngBlock, pngBlock, pngBlock], batchBytes);
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }

        const third = await start(limited, reset);
        try {
          await sdkOK(third, 'initialize', route);
          await accept(third, 'three-after-reset', [pngBlock, pngBlock, pngBlock]);
          await sdkOK(third, 'shutdown');
        } finally { await third.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 80 ' + port[0] + ' accepts stored references before the model route decides whether to read them', { timeout: 45_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-stored-images-'));
    const original = port[0] === 'Original';
    const other = original ? port : ports.find(candidate => candidate !== port);
    const store = join(root, 'home', 'attachments', 'v1', 'objects');
    const attachment = (data, mediaType) => ({ attachmentId: imageID(data), mediaType, bytes: Buffer.from(data, 'base64').length, width: 1, height: 1 });
    const objectPath = ref => join(store, ref.attachmentId.slice(7, 9), ref.attachmentId.slice(7));
    const placeholder = ref => `[image omitted because this model accepts text only; attachment ${ref.attachmentId.slice(0, 15)}]`;
    const transport = { code: 'TRANSPORT', message: 'DeepSeek Messages transport failed' };
    let fileRequests = 0;
    try {
      const patch = await planFixturePatch(root, original);
      await withModel((_body, response) => messagesAnswer(response, 'REFERENCE_READY'), async (env, requests) => {
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const start = port => sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
        const cases = [
          ['missing', 'session/prompt', attachment(png, 'image/png')],
          ['corrupt', 'session/query', attachment(jpeg, 'image/jpeg')],
        ];
        // These objects and the link belong to this fixture alone. Course readers still enforce their local store boundary.
        if (!original && process.platform !== 'win32') {
          const ref = attachment(webp, 'image/webp');
          const target = join(root, 'linked-object');
          await writeFile(target, Buffer.from(webp, 'base64'));
          await mkdir(join(store, ref.attachmentId.slice(7, 9)), { recursive: true });
          await symlink(target, objectPath(ref));
          cases.push(['linked', 'session/prompt', ref]);
        }
        const seed = await start(port);
        try {
          await sdkOK(seed, 'initialize', route);
          await sdkOK(seed, 'session/prompt', { sessionId: 'seed', contentBlocks: [imageBlock(jpeg, 'image/jpeg')] });
          await sdkOK(seed, 'session/wait', { sessionId: 'seed' });
          const ref = sdkPromptEvents(sdkEvents(seed.frames, 'seed'))[0].data.content[0].attachment;
          cases[1][2] = ref;
          await unlink(objectPath(ref));
          await writeFile(objectPath(ref), Buffer.alloc(ref.bytes));
          for (const [label, method, ref] of cases) {
            const sessionId = 'text-' + label;
            const receipt = await sdkOK(seed, method, { sessionId, contentBlocks: [{ type: 'image', attachment: ref }] });
            await sdkOK(seed, 'session/wait', { sessionId });
            const events = sdkEvents(seed.frames, sessionId);
            assert.deepEqual(sdkPromptEvents(events).find(event => event.data.id === receipt.messageId).data.content,
              [{ type: 'image', attachment: ref }]);
            assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
            assert.ok(modelTexts(requests.at(-1)).includes(placeholder(ref)));
            assert.deepEqual(imageSources(requests.at(-1)), []);
          }
          assert.equal(requests.length, 1 + cases.length);
          await sdkOK(seed, 'shutdown');
        } finally { await seed.close(); }

        const vision = await start(port);
        try {
          await sdkOK(vision, 'initialize', { ...route, model: 'deepseek-flash' });
          await Promise.all(cases.map(async ([label, method, ref]) => {
            const sessionId = 'vision-' + label;
            const receipt = await sdkOK(vision, method, { sessionId, contentBlocks: [{ type: 'image', attachment: ref }] });
            assert.equal(typeof receipt.messageId, 'string');
            await sdkOK(vision, 'session/wait', { sessionId });
            const events = sdkEvents(vision.frames, sessionId);
            assert.deepEqual(sdkPromptEvents(events).find(event => event.data.id === receipt.messageId).data.content,
              [{ type: 'image', attachment: ref }]);
            assert.deepEqual(events.findLast(event => event.type === 'turn/end')?.data.reason, { kind: 'error', error: transport });
            assert.deepEqual(events.filter(event => event.type === 'llm/retry').map(event => event.data.retry), [1, 2, 3, 4, 5]);
            assert.deepEqual(events.filter(event => event.type === 'llm/retry-started').map(event => event.data.retry), [1, 2, 3, 4, 5]);
          }));
          assert.equal(requests.length, 1 + cases.length);
          assert.equal(fileRequests, 0);
          await sdkOK(vision, 'shutdown');
        } finally { await vision.close(); }

        const recovered = await start(other);
        try {
          await sdkOK(recovered, 'initialize', route);
          const sessionId = 'vision-missing';
          await sdkOK(recovered, 'session/resume', { sessionId });
          await sdkOK(recovered, 'session/prompt', sdkPrompt(sessionId, 'Follow-up on the text route'));
          await sdkOK(recovered, 'session/wait', { sessionId });
          assert.equal(requests.length, 2 + cases.length);
          assert.ok(modelTexts(requests.at(-1)).includes(placeholder(cases[0][2])));
          assert.ok(modelTexts(requests.at(-1)).includes('Follow-up on the text route'));
          assert.equal(fileRequests, 0);
          await sdkOK(recovered, 'shutdown');
        } finally { await recovered.close(); }
      }, (_request, response) => { fileRequests++; response.writeHead(404).end(); });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const originalApprovalBin = process.env.DSH_TEST_APPROVAL_BIN;
const approvalPorts = originalApprovalBin
  ? [['Original', process.env.DSH_TEST_APPROVAL_NODE || process.execPath, [originalApprovalBin]]]
  : ports;
for (const port of approvalPorts) {
  for (const mode of ['ask', 'no-host', 'never', 'arguments']) {
    const stage = mode === 'arguments' ? 54 : 53;
    test(`chapter ${stage} ${port[0]} applies PreToolUse approval policy ${mode} to each Bash call`,
      { timeout: 25_000, skip: process.platform === 'win32' }, async t => {
      const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-approval-'));
      const argumentErrors = {
        missing: 'Error: invalid arguments: missing required property "command"',
        'wrong-type': 'Error: invalid arguments: "command" must be a string',
        blank: 'Error: invalid arguments: command must be a non-empty string',
        'blank-bom': 'Error: invalid arguments: command must be a non-empty string',
      };
      const calls = mode === 'ask'
        ? [['allowed', 'allowed-once'], ['rejected', 'rejected'], ['cancelled', 'cancelled'], ['invalid', 'unavailable'], ['hook-deny', undefined]]
        : mode === 'arguments' ? [...Object.keys(argumentErrors), 'extra'].map(name => [name, 'allowed-once'])
          : [[mode, mode === 'never' ? 'rejected' : 'unavailable']];
      const reason = 'Synthetic fixture requires one-shot approval';
      const denialText = {
        rejected: 'Error: the user rejected tool "bash"',
        cancelled: 'Error: approval for tool "bash" was cancelled',
        unavailable: 'Error: tool "bash" requires approval, but no approval channel is available',
      };
      const hook = join(root, 'hook.mjs');
      const hooks = join(root, 'hooks.json');
      const patch = join(root, 'approval.yml');
      const command = name => `printf SYNTHETIC_APPROVAL > "${join(root, name + '.fixture')}"; printf BODY_EXECUTED`;
      const toolInput = name => {
        if (name === 'missing') return {};
        if (name === 'wrong-type') return { command: 7 };
        if (name === 'blank') return { command: '' };
        if (name === 'blank-bom') return { command: '\ufeff' };
        if (name === 'extra') return { command: command(name), lessonNote: 'extra input' };
        return { command: command(name) };
      };
      const exists = name => stat(join(root, name + '.fixture')).then(() => true, error => {
        if (error.code !== 'ENOENT') throw error;
        return false;
      });
      try {
        await writeFile(hook, `import { readFileSync, writeFileSync } from 'node:fs';
const input = JSON.parse(readFileSync(0, 'utf8'));
writeFileSync(input.tool_use_id + '.input.json', JSON.stringify({ ...input, projectDir: process.env.CLAUDE_PROJECT_DIR }));
const deny = input.tool_use_id === 'approval-hook-deny';
process.stdout.write(JSON.stringify({hookSpecificOutput: {hookEventName:'PreToolUse',
  permissionDecision: deny ? 'deny' : 'ask', permissionDecisionReason: deny ? 'fixture denied by hook' : ${JSON.stringify(reason)}}}));`);
        await writeFile(hooks, JSON.stringify({ hooks: { PreToolUse: [{ matcher: '^bash$',
          hooks: [{ type: 'command', command: `"${process.execPath}" "${hook}"` }] }] } }));
        const original = port[0] === 'Original';
        const module = original ? process.env.DSH_TEST_APPROVAL_HOOK : '@deepseek-ai/dsh-hooks-claude-code';
        assert.ok(module);
        await writeFile(patch, '- insert:\n    - id: approval\n      name: "@deepseek-ai/dsh-user-approval"\n'
          + `      config: { policy: ${mode === 'never' ? 'never' : 'ask'} }\n`
          + '    - id: bash-local\n      name: "@deepseek-ai/dsh-bash-local"\n'
          + `    - id: hooks-claude-code\n      name: ${JSON.stringify(module)}\n      config: { configPath: ${JSON.stringify(hooks)} }\n`
          + (original ? '- id: session-log-deepseek\n  disabled: true\n' : ''));
        const results = new Map();
        await withModel((body, response) => {
          const name = modelTexts({ body }).findLast(value => value === 'shutdown' || calls.some(([key]) => value === key));
          assert.ok(name);
          const result = body.messages.at(-1).content.find(block => block.type === 'tool_result');
          if (result) {
            results.set(name, result);
            return messagesAnswer(response, 'TURN_DONE');
          }
          assert.deepEqual(body.tools.map(tool => tool.name), ['bash', 'read_image']);
          messagesToolCalls(response, [{ type: 'tool_use', id: 'approval-' + name, name: 'bash', input: toolInput(name) }]);
        }, async env => {
          const childEnv = { DSH_STORE: join(root, 'store'), DSH_PROFILE: '',
            DSH_HOME: join(root, 'home'), DSH_AGENTS_HOME: join(root, 'agents'), DSH_TELEMETRY_DISABLED: '1',
            DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
          const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', approvalRequests: mode !== 'no-host' };
          const sdk = await sdkProcess(port, childEnv, t, ['--patch', patch]);
          const auditIds = new Set();
          try {
            await sdkOK(sdk, 'initialize', route);
            for (const [name, outcome] of calls) {
              const callId = 'approval-' + name;
              const from = sdk.frames.length;
              await sdkOK(sdk, 'session/prompt', sdkPrompt('approval', name));
              const waiting = sdkOK(sdk, 'session/wait', { sessionId: 'approval' });
              waiting.catch(() => {});
              let request;
              if ((mode === 'ask' || mode === 'arguments') && outcome) {
                const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5000)]);
                while (!(request = sdk.frames.slice(from).find(frame => frame.method === 'approval/request'))) {
                  await delay(10, undefined, { signal });
                }
                assert.match(request.id, /^req_[0-9a-f]{32}$/);
                assert.deepEqual(request.params, { sessionId: 'approval', toolName: 'bash', callId, reason });
                assert.equal(await exists(name), false);
                sdk.reply('req_00000000000000000000000000000000', { result: { outcome: 'allowed-once' } });
                sdk.reply(request.id, { result: { outcome: name === 'invalid' ? 'always-allow' : outcome } });
              }
              await waiting;
              const argumentError = argumentErrors[name];
              const executed = outcome === 'allowed-once' && !argumentError;
              assert.equal(await exists(name), executed);
              const hookInput = JSON.parse(await readFile(join(root, callId + '.input.json'), 'utf8'));
              const cwd = await realpath(root);
              assert.deepEqual(hookInput, { session_id: 'approval', transcript_path: '', hook_event_name: 'PreToolUse',
                tool_name: 'bash', tool_input: toolInput(name), tool_use_id: callId, cwd, projectDir: cwd });
              const frames = sdk.frames.slice(from);
              assert.equal(frames.filter(frame => frame.method === 'approval/request').length, request ? 1 : 0);
              const types = ['tool/call', 'hook/invoked', 'hook/result', ...(outcome ? ['approval/asked', 'approval/decided'] : []), 'tool/result'];
              const events = sdkEvents(frames, 'approval').filter(event => types.includes(event.type));
              assert.deepEqual(events.map(event => event.type), types);
              assert.equal(events[1].data.handlerId, events[2].data.handlerId);
              assert.equal(events[2].data.decision, outcome ? 'ask' : 'deny');
              if (outcome) {
                const audit = events[3].data;
                assert.match(audit.id, /^[0-9a-f-]{36}$/);
                assert.deepEqual(audit, { id: audit.id, toolName: 'bash', callId, reason });
                assert.ok(!auditIds.has(audit.id));
                auditIds.add(audit.id);
                assert.deepEqual(events[4].data, { id: audit.id, outcome });
              }
              const result = results.get(name);
              assert.equal(result.tool_use_id, callId);
              const text = typeof result.content === 'string' ? result.content : result.content.map(block => block.text).join('');
              assert.equal(result.is_error ?? false, !executed);
              assert.equal(text, argumentError ?? (executed ? 'BODY_EXECUTED\n[Command finished with exit code 0]'
                : outcome ? denialText[outcome] : 'Error: fixture denied by hook'));
              assert.deepEqual(events.at(-1).data.error, executed ? undefined
                : argumentError ? { name: 'ToolArgsError', code: 'INVALID_ARGS' }
                  : outcome ? { name: 'ApprovalError', code: 'APPROVAL_' + outcome.toUpperCase() }
                    : { name: 'HookError', code: 'HOOK_DENIED' });
            }
            if (mode === 'ask') {
              await sdkOK(sdk, 'session/prompt', sdkPrompt('approval', 'shutdown'));
              const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5000)]);
              while (!sdk.frames.some(frame => frame.method === 'approval/request' && frame.params.callId === 'approval-shutdown')) {
                await delay(10, undefined, { signal });
              }
              assert.equal(await exists('shutdown'), false);
            }
            await sdkOK(sdk, 'shutdown');
            assert.deepEqual(await sdk.closed, [0, null]);
            assert.equal(await exists('shutdown'), false);
            assert.equal(results.has('shutdown'), false);
          } finally { await sdk.close(); }
          if (mode === 'ask') {
            let files = [join(root, 'store', '.sdk', 'approval', 'events.jsonl')];
            if (original) {
              const directory = join(root, 'home', 'sessions');
              files = (await readdir(directory, { recursive: true })).filter(name => name.endsWith('.jsonl')).map(name => join(directory, name));
              assert.equal(files.length, 1);
            }
            const persisted = (await readFile(files[0], 'utf8')).trim().split('\n').map(line => {
              const row = JSON.parse(line);
              return row.event ?? row;
            });
            const asked = persisted.findLast(event => event.type === 'approval/asked');
            const decided = persisted.findLast(event => event.type === 'approval/decided');
            assert.equal(asked.data.callId, 'approval-shutdown');
            assert.deepEqual(decided.data, { id: asked.data.id, outcome: 'unavailable' });
            assert.equal(persisted.findLast(event => event.type === 'tool/result').data.error.code, 'APPROVAL_UNAVAILABLE');
          }
          if (mode === 'ask' && !original) {
            const restarted = await sdkProcess(port, childEnv, t, ['--patch', patch]);
            try {
              await sdkOK(restarted, 'initialize', route);
              await sdkOK(restarted, 'session/resume', { sessionId: 'approval' });
              await sdkOK(restarted, 'shutdown');
              assert.equal(restarted.frames.some(frame => frame.method === 'approval/request'), false);
              assert.equal(await exists('shutdown'), false);
            } finally { await restarted.close(); }
          }
        });
      } finally { await rm(root, { recursive: true, force: true }); }
    });
  }
}

for (const port of ports) {
  test(`chapter 40 ${port[0]} exposes the native tool catalog and owns a persistent Bash terminal per session`,
    { timeout: 20_000, skip: process.platform === 'win32' }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-persistent-bash-'));
    const workspace = join(root, 'workspace');
    const store = join(root, 'store');
    await mkdir(join(workspace, 'sub'), { recursive: true });
    try {
      await withModel((body, response) => {
        const { item, result } = bashRequest(body.messages);
        assert.ok(item);
        if (result) return messagesAnswer(response, 'sealed');
        return messagesToolCalls(response, [{ type: 'tool_use', id: `shell-${bashCases.indexOf(item)}`,
          name: 'bash', input: { command: item.command } }]);
      }, async (env, requests) => {
        const sdk = await sdkProcess(port, { DSH_STORE: store, DSH_PROFILE: '', DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
          DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t);
        try {
          await sdkOK(sdk, 'initialize', { cwd: workspace, provider: 'deepseek-official', model: 'deepseek-v4-pro', maxTokens: 256 });
          for (const item of bashCases) {
            const sessionId = item.sessionId ?? 'shell';
            await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, item.prompt));
            await sdkOK(sdk, 'session/wait', { sessionId });
            const request = requests.at(-2).body;
            const actual = requests.at(-1).body.messages.at(-1).content.find(block => block.type === 'tool_result');
            assert.deepEqual(request.tools.map(tool => tool.name), nativeToolNames);
            assert.deepEqual(request.tools.map(tool => Object.hasOwn(tool.input_schema, 'additionalProperties')), [false, false]);
            assert.equal(actual.content.map(block => block.text).join(''), bashResult(item), item.prompt);
            assert.equal(actual.is_error, false, item.prompt);
          }
          const events = sdkEvents(sdk.frames, 'shell');
          assert.equal(events.filter(event => event.type === 'tool/result').length, bashCases.length - 1);
          const breakdown = cli(port, ['usage', '--breakdown', 'shell'], { DSH_STORE: store });
          assert.equal(breakdown.status, 0);
          assert.equal(breakdown.output[0].toolsTokens, nativeToolTokens);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
  test(`chapter 40 ${port[0]} applies original Bash limits and resets a timed out shell`,
    { timeout: 20_000, skip: process.platform === 'win32' }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-bash-limits-'));
    const patch = join(root, 'bash.yml');
    await writeFile(patch, bashLimitsPatch);
    try {
      await withModel((body, response) => {
        const { item, result } = bashRequest(body.messages);
        assert.ok(item);
        if (result) return messagesAnswer(response, 'settled');
        return messagesToolCalls(response, [{ type: 'tool_use', id: `limit-${bashLimitCases.indexOf(item)}`,
          name: 'bash', input: { command: item.command } }]);
      }, async (env, requests) => {
        const sdk = await sdkProcess(port, { DSH_STORE: root, DSH_PROFILE: '', DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
          DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', maxTokens: 256 });
          for (const item of bashLimitCases) {
            await sdkOK(sdk, 'session/prompt', sdkPrompt('limits', item.prompt));
            await sdkOK(sdk, 'session/wait', { sessionId: 'limits' });
            const { result } = bashRequest(requests.at(-1).body.messages);
            assert.equal(result.content.map(block => block.text).join(''), bashResult(item), item.prompt);
            assert.equal(result.is_error, false, item.prompt);
          }
          const breakdown = cli(port, ['usage', '--breakdown', 'limits'], { DSH_STORE: root });
          assert.equal(breakdown.status, 0);
          assert.equal(breakdown.output[0].toolsTokens, patchedToolTokens);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
  for (const [stage, fixtures, behavior, patches] of [
    [41, bashOutputCases, 'normalizes the model-visible Bash transcript before clipping'],
    [42, bashScrollbackCases, 'applies the original terminal scrollback and page bounds'],
    ...Object.entries(bashTerminalScenarios).map(([name, scenario]) => [43, scenario.cases, name, scenario.patches]),
    [44, bashProtocolCases, 'returns terminal replies to foreground programs and isolates the emulator by session'],
    [45, bashInterruptCases, 'interrupts the foreground group and collects output before resetting the shell', () => [bashInterruptPatch]],
    [46, bashBackpressureCases, 'keeps reading Bash output while terminal replies are queued', () => [bashInterruptPatch]],
    ...Object.entries(bashPartialScenarios).map(([name, scenario]) => [50, scenario.cases, name, () => [scenario.patch]]),
    ...Object.entries(bashSendBufferScenarios).map(([name, scenario]) => [51, scenario.cases, name, () => [scenario.patch]]),
  ]) test(`chapter ${stage} ${port[0]} ${behavior}`,
    { timeout: stage === 45 ? 40_000 : stage >= 44 ? 18_000 : deadline.timeout, skip: process.platform === 'win32' }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-bash-transcript-'));
    try {
      const args = [];
      if (patches) {
        const executable = join(root, 'fixture-bash');
        await symlink('/bin/bash', executable);
        for (const patch of patches(executable)) {
          const path = join(root, `terminal-${args.length}.yml`);
          await writeFile(path, patch);
          args.push('--patch', path);
        }
      }
      await withModel((body, response) => {
        const { item, result } = bashRequest(body.messages);
        assert.ok(fixtures.includes(item));
        if (result) return messagesAnswer(response, 'settled');
        return messagesToolCalls(response, [{ type: 'tool_use', id: `transcript-${fixtures.indexOf(item)}`,
          name: 'bash', input: { command: item.command } }]);
      }, async (env, requests) => {
        const sdk = await sdkProcess(port, { DSH_STORE: root, DSH_PROFILE: '', DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
          DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t, args);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', maxTokens: 256 });
          for (const item of fixtures) {
            const sessionId = item.sessionId ?? 'transcript';
            await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, item.prompt));
            await sdkOK(sdk, 'session/wait', { sessionId });
            const { result } = bashRequest(requests.at(-1).body.messages);
            const actual = bashFixtureOutput(item, result.content.map(block => block.text).join(''));
            const expected = bashResult(item);
            const digest = value => createHash('sha256').update(value).digest('hex');
            assert.equal(expected.length > 4096 ? digest(actual) : actual, expected.length > 4096 ? digest(expected) : expected, item.prompt);
            assert.equal(result.is_error, item.isError ?? false, item.prompt);
          }
          assert.equal(requests.length, fixtures.length * 2);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
  for (const operation of ['shutdown', 'eof']) test(`chapter 46 ${port[0]} ${operation} interrupts raw Bash and persists the aborted turn`,
    { ...deadline, skip: process.platform === 'win32' }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-bash-shutdown-'));
    const workspace = join(root, 'workspace');
    const store = join(root, 'store');
    const sessionId = 'bash-fixture';
    try {
      await mkdir(workspace);
      await withModel((_body, response) => messagesToolCalls(response, [{ type: 'tool_use', id: 'foreground',
        name: 'bash', input: { command: bashShutdownCase.command } }]), async (env, requests) => {
        const sdk = await sdkProcess(port, { DSH_STORE: store, DSH_PROFILE: '', DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
          DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t);
        try {
          await sdkOK(sdk, 'initialize', { cwd: workspace, provider: 'deepseek-official', model: 'deepseek-v4-pro', maxTokens: 256 });
          await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, bashShutdownCase.prompt));
          await waitForBashForeground(workspace);
          if (operation === 'shutdown') {
            await sdkOK(sdk, 'shutdown');
            await assertBashShutdown(workspace, join(store, '.sdk', sessionId, 'events.jsonl'), requests);
          } else sdk.closeInput();
          assert.deepEqual(await sdk.closed, [0, null]);
          if (operation === 'eof') await assertBashShutdown(workspace, join(store, '.sdk', sessionId, 'events.jsonl'), requests);
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
  for (const [stage, name, scenario, behavior] of [
    ...Object.entries(bashStartupScenarios).map(([name, scenario]) => [47, name, scenario, 'gates commands on startup readiness']),
    ...Object.entries(bashDisposalScenarios).map(([name, scenario]) => [48, name, scenario, 'waits for terminal-owned processes to stop']),
    ...Object.entries(bashReadinessScenarios).map(([name, scenario]) => [49, name, scenario, 'applies prompt readiness to each Bash send']),
  ]) test(`chapter ${stage} ${port[0]} ${name} ${behavior}`,
    { timeout: 15_000, skip: process.platform === 'win32' || (scenario.macOSOnly && process.platform !== 'darwin') }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-bash-startup-'));
    const sessionId = 'bash-startup';
    const disposal = stage === 48;
    const readiness = stage === 49;
    let observed;
    try {
      const patch = join(root, 'startup.yml');
      const config = readiness ? await bashReadinessPatch(root, root, scenario)
        : disposal ? await bashDisposalPatch(root, root, scenario) : await bashStartupPatch(root, scenario);
      await writeFile(patch, config);
      await withModel(async (body, response) => {
        const { item, result } = bashRequest(body.messages);
        assert.ok(scenario.cases.includes(item));
        if (result) {
          if (disposal && scenario.startup && item === scenario.cases[0]) observed = await observeBashDisposal(root);
          if (readiness && item === scenario.cases[0]) observed = await observeBashReadiness(root, root);
          return messagesAnswer(response, 'settled');
        }
        return messagesToolCalls(response, [{ type: 'tool_use', id: `startup-${scenario.cases.indexOf(item)}`,
          name: 'bash', input: { command: item.command } }]);
      }, async (env, requests) => {
        const sdk = await sdkProcess(port, { DSH_STORE: root, DSH_PROFILE: '', DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
          DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', maxTokens: 256 });
          for (const item of scenario.cases) {
            await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, item.prompt));
            await sdkOK(sdk, 'session/wait', { sessionId });
            const { result } = bashRequest(requests.at(-1).body.messages);
            assert.equal(result.content.map(block => block.text).join(''), bashResult(item), item.prompt);
            assert.equal(result.is_error, item.isError ?? false, item.prompt);
            assertBashStartup(sdkEvents(sdk.frames, sessionId).findLast(event => event.type === 'tool/result'), item);
            if (disposal && scenario.startup && item === scenario.cases[0]) assertBashDisposal(observed, scenario);
            if (readiness && item === scenario.cases[0]) assertBashReadiness(observed, scenario);
          }
          assert.equal(requests.length, scenario.cases.length * 2);
          if (disposal && !scenario.startup) await waitForBashDisposalPrograms(root);
          await sdkOK(sdk, 'shutdown');
          if (disposal && !scenario.startup) assertBashDisposal(await observeBashDisposal(root), scenario);
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const sdkRoute = root => ({ cwd: root, provider: 'scripted', model: 'fixture' });
const sdkPrompt = (sessionId, text) => ({ sessionId, contentBlocks: [{ type: 'text', text }] });

const imageStore = root => join(root, '.attachments', 'v1', 'objects');
const imageObject = (root, id) => join(imageStore(root), id.slice(7, 9), id.slice(7));
const textBlock = text => ({ type: 'text', text });

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 16 ${origin[0]} to ${recovery[0]} replays committed and interrupted image prompts in order`, { timeout: 40_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-images-'));
    const scope = { sessionId: 'image-fixture' };
    const blocked = Promise.withResolvers();
    let requestsSeen = 0;
    let hold = true;
    try {
      await withModel((_body, response) => {
        if (++requestsSeen === 2 && hold) {
          blocked.resolve();
          return;
        }
        messagesAnswer(response, 'image acknowledged');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const first = await sdkProcess(origin, config, t);
        const id = imageID(png);
        try {
          await sdkOK(first, 'initialize', route);
          const receipt = await sdkOK(first, 'session/query', { ...scope,
            contentBlocks: [textBlock('before image'), imageBlock(png, 'image/png', 'C:\\synthetic\\marker.png'), textBlock('after image')] });
          assert.equal(receipt.kind, 'prompt');
          assert.equal((await readFile(imageObject(root, id))).toString('base64'), png);
          await sdkOK(first, 'session/wait', scope);
          const message = sdkPromptEvents(sdkEvents(first.frames, scope.sessionId)).find(event => event.data.id === receipt.messageId);
          const ref = { attachmentId: id, mediaType: 'image/png', bytes: Buffer.from(png, 'base64').length, width: 1, height: 1, name: 'marker.png' };
          assert.deepEqual(message.data.content, [textBlock('before image'), { type: 'image', attachment: ref }, textBlock('after image')]);
          const content = requests[0].body.messages[0].content;
          assert.equal(content[0].text, 'before image');
          assert.match(content[1].text, /^Image "marker\.png" \(sha256:/);
          assert.deepEqual(content[2], {type:'image', source:{type:'base64',media_type:'image/png',data:png}});
          assert.equal(content[3].text, 'after image');
          await sdkOK(first, 'session/prompt', { ...scope, contentBlocks: [imageBlock(png, 'image/png', 'again.png')] });
          await Promise.race([blocked.promise, first.closed.then(() => { throw new Error('runtime closed before image request'); })]);
          await first.close();
          assert.deepEqual(await first.closed, [null, 'SIGKILL']);
          assert.deepEqual((await readdir(join(imageStore(root), id.slice(7, 9)))).sort(), [id.slice(7)]);
        } finally { await first.close(); }
        hold = false;
        const resumed = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(resumed, 'initialize', route);
          await sdkOK(resumed, 'session/resume', scope);
          await sdkOK(resumed, 'session/prompt', sdkPrompt(scope.sessionId, 'after restart'));
          await sdkOK(resumed, 'session/wait', scope);
          const flat = requests[2].body.messages.flatMap(message => message.content);
          assert.deepEqual(flat.filter(block => block.type === 'image').map(block => block.source.data), [png, png]);
          assert.ok(flat.some(block => block.text?.startsWith('Image "again.png"')));
          assert.ok(flat.some(block => block.text === 'after restart'));
          const log = await readFile(join(root, '.sdk', scope.sessionId, 'events.jsonl'), 'utf8');
          const journal = await readFile(join(root, scope.sessionId, '00000001.json'), 'utf8');
          assert.ok(!log.includes(png) && !journal.includes(png));
          assert.ok(!log.includes('synthetic'));
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }
        const textOnly = await sdkProcess(origin, config, t);
        try {
          await sdkOK(textOnly, 'initialize', { ...route, model: 'deepseek-v4-pro' });
          await sdkOK(textOnly, 'session/resume', scope);
          await sdkOK(textOnly, 'session/query', sdkPrompt(scope.sessionId, 'use the text route'));
          await sdkOK(textOnly, 'session/wait', scope);
          const flat = requests[3].body.messages.flatMap(message => message.content);
          assert.equal(flat.filter(block => block.type === 'image').length, 0);
          assert.equal(flat.filter(block => block.text === `[image omitted because this model accepts text only; attachment ${id.slice(0, 15)}]`).length, 2);
          await sdkOK(textOnly, 'shutdown');
        } finally { await textOnly.close(); }
        const savedImage = imageObject(root, id);
        await unlink(savedImage);
        await writeFile(savedImage, Buffer.alloc(Buffer.from(png, 'base64').length));
        const corrupted = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(corrupted, 'initialize', route);
          await sdkOK(corrupted, 'session/resume', scope);
          await sdkOK(corrupted, 'session/prompt', sdkPrompt(scope.sessionId, 'must verify the blob'));
          await sdkOK(corrupted, 'session/wait', scope);
          assert.deepEqual(sdkEvents(corrupted.frames, scope.sessionId).findLast(event => event.type === 'turn/end').data.reason.error,
            { code: 'TRANSPORT', message: 'DeepSeek Messages transport failed' });
          assert.equal(requests.length, 4, 'corrupted content must never reach provider');
          await sdkOK(corrupted, 'shutdown');
        } finally { await corrupted.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 16 ${port[0]} validates whole image batches and keeps uploads out of native commands`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-image-admission-'));
    try {
      const sdk = await sdkProcess(port, { DSH_STORE: root, DSH_SDK_COMMANDS: 'compact' }, t);
      try {
        await sdkOK(sdk, 'initialize', sdkRoute(root));
        const scope = {sessionId: 'batch'};
        for (const [contentBlocks, error] of [
          [[imageBlock(), imageBlock('AAAA!')], 'Image upload is not canonical base64.'],
          [[imageBlock(), imageBlock(png, 'image/jpeg')], 'Declared image type does not match its bytes.'],
          [Array.from({length: 21}, () => imageBlock()), 'Image batch exceeds the configured image-count limit.'],
          [[{ type: 'image', attachment: { attachmentId: 'sha256:../etc' } }], 'invalid_attachment_ref'],
        ]) {
          const bad = await sdk.request('session/query', { ...scope, contentBlocks });
          assert.equal(bad.error?.message, error);
        }
        const command = await sdkOK(sdk, 'session/query', { ...scope, contentBlocks: [imageBlock(), textBlock('/compact')] });
        assert.equal(command.execution.result.kind, 'error');
        assert.equal(command.execution.result.text, '/compact does not accept attachments');
        assert.deepEqual(await readdir(imageStore(root), { recursive: true }).catch(error => error.code === 'ENOENT' ? [] : Promise.reject(error)), []);
        const formats = [imageBlock(), imageBlock(jpeg, 'image/jpeg'), imageBlock(webp, 'image/webp'), imageBlock(gif, 'image/gif')];
        await sdkOK(sdk, 'session/query', { ...scope, contentBlocks: formats });
        await sdkOK(sdk, 'session/wait', scope);
        const actual = sdkPromptEvents(sdkEvents(sdk.frames, 'batch')).at(-1).data.content.map(block => block.attachment);
        assert.deepEqual(actual.map(ref => [ref.mediaType, ref.width, ref.height]), [
          ['image/png', 1, 1], ['image/jpeg', 1, 1], ['image/webp', 1, 1], ['image/jpeg', 1, 1],
        ]);
        assert.ok(actual.every(ref => /^sha256:[a-f0-9]{64}$/.test(ref.attachmentId)));
        const withComment = pngWithComment(900 << 10);
        assert.ok(withComment.length > 1 << 20);
        await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks: [imageBlock(withComment)] });
        await sdkOK(sdk, 'session/wait', scope);
        const cleaned = sdkPromptEvents(sdkEvents(sdk.frames, 'batch')).at(-1).data.content[0].attachment;
        assert.ok(cleaned.bytes < 1024);
        assert.notEqual(cleaned.attachmentId, imageID(withComment));
        const { default: sharp } = await import('sharp');
        const rotated = await sharp({ create: { width: 2, height: 3, channels: 3, background: '#ff0000' } })
          .withMetadata({ orientation: 6 }).jpeg().toBuffer();
        await sdkOK(sdk, 'session/query', { ...scope, contentBlocks: [imageBlock(rotated.toString('base64'), 'image/jpeg')] });
        await sdkOK(sdk, 'session/wait', scope);
        const oriented = sdkPromptEvents(sdkEvents(sdk.frames, 'batch')).at(-1).data.content[0].attachment;
        assert.deepEqual([oriented.width, oriented.height], [3, 2]);
        assert.equal((await sharp(await readFile(imageObject(root, oriented.attachmentId))).metadata()).orientation, undefined);
        const reference = { type: 'image', attachment: oriented };
        await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks: [reference] });
        await sdkOK(sdk, 'session/wait', scope);
        const reused = sdkPromptEvents(sdkEvents(sdk.frames, 'batch')).at(-1).data.content[0];
        assert.deepEqual(reused, reference);
        if (process.platform !== 'win32') {
          const bucket = join(imageStore(root), oriented.attachmentId.slice(7, 9));
          const moved = join(root, 'moved-image-bucket');
          await rename(bucket, moved);
          await symlink(moved, bucket);
          const linked = await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks: [reference] });
          await sdkOK(sdk, 'session/wait', scope);
          assert.deepEqual(sdkPromptEvents(sdkEvents(sdk.frames, scope.sessionId)).find(event => event.data.id === linked.messageId).data.content,
            [reference]);
        }
        await sdkOK(sdk, 'shutdown');
      } finally { await sdk.close(); }
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const imageSources = request => request.body.messages.flatMap(message =>
  message.content.filter(block => block.type === 'image').map(block => block.source));
const fileSource = id => ({ type: 'file', file_id: 'file-fixture-' + id });

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 17 ${origin[0]} to ${recovery[0]} reuses the Files index and replaces only the stale id`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-files-'));
    const scope = { sessionId: 'files-fixture' };
    const uploads = [];
    let requestCount = 0;
    try {
      await withModel((_body, response) => {
        if (++requestCount === 2) rejectFileId(response, 'file-fixture-1');
        else messagesAnswer(response, 'received');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const first = await sdkProcess(origin, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          await sdkOK(first, 'session/prompt', { ...scope,
            contentBlocks: [imageBlock(png), imageBlock(webp, 'image/webp'), imageBlock(png)] });
          await sdkOK(first, 'session/wait', scope);
          assert.equal(uploads.length, 2, 'distinct normalized byte streams must upload once');
          const pngId = uploads.findIndex(upload => upload.data === png) + 1;
          const webpId = uploads.findIndex(upload => upload.data === webp) + 1;
          assert.ok(pngId && webpId);
          assert.deepEqual(imageSources(requests[0]), [fileSource(pngId), fileSource(webpId), fileSource(pngId)]);
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }
        const next = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(next, 'initialize', route);
          await sdkOK(next, 'session/resume', scope);
          await sdkOK(next, 'session/prompt', sdkPrompt(scope.sessionId, 'after restart'));
          await sdkOK(next, 'session/wait', scope);
          assert.equal(uploads.length, 3);
          assert.deepEqual(uploads[2].data, uploads[0].data);
          assert.deepEqual(imageSources(requests[1]), imageSources(requests[0]));
          assert.deepEqual(imageSources(requests[2]), imageSources(requests[0]).map(source =>
            source.file_id === 'file-fixture-1' ? fileSource(3) : source));
          assert.deepEqual(requests.map(request => request.beta), [filesBeta, filesBeta, filesBeta]);
          await sdkOK(next, 'shutdown');
        } finally { await next.close(); }
        const otherKey = await sdkProcess(origin, { ...config, DEEPSEEK_API_KEY: 'other-synthetic-fixture' }, t);
        try {
          await sdkOK(otherKey, 'initialize', route);
          await sdkOK(otherKey, 'session/resume', scope);
          await sdkOK(otherKey, 'session/prompt', sdkPrompt(scope.sessionId, 'new credential'));
          await sdkOK(otherKey, 'session/wait', scope);
          assert.equal(uploads.length, 5);
          assert.deepEqual(new Set(imageSources(requests[3]).map(source => source.file_id)), new Set(['file-fixture-4', 'file-fixture-5']));
          await sdkOK(otherKey, 'shutdown');
        } finally { await otherKey.close(); }
      }, (req, res, body) => acceptFile(req, res, body, uploads));
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 17 ${recovery[0]} takes over a Files upload lock after ${origin[0]} is killed`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-files-lock-'));
    const held = Promise.withResolvers();
    const requestedAgain = Promise.withResolvers();
    const remoteClosed = Promise.withResolvers();
    const uploads = [];
    let calls = 0;
    try {
      await withModel((_body, response) => messagesAnswer(response, 'received'), async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const configRoute = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const first = await sdkProcess(origin, config, t);
        const second = await sdkProcess(recovery, config, t);
        try {
          await Promise.all([sdkOK(first, 'initialize', configRoute), sdkOK(second, 'initialize', configRoute)]);
          const contentBlocks = [imageBlock(png)];
          await sdkOK(first, 'session/prompt', { sessionId: 'blocking-owner', contentBlocks });
          await held.promise;
          await sdkOK(second, 'session/prompt', { sessionId: 'waiting-peer', contentBlocks });
          const beforeCrash = await Promise.race([requestedAgain.promise.then(() => true), delay(125, false)]);
          assert.equal(beforeCrash, false, 'the waiting process must not start a parallel upload of the same object');

          await first.close();
          assert.deepEqual(await first.closed, [null, 'SIGKILL']);
          await remoteClosed.promise;
          await sdkOK(second, 'session/wait', { sessionId: 'waiting-peer' });
          assert.equal(calls, 2);
          assert.equal(uploads.length, 1);
          assert.deepEqual(requests.map(imageSources), [[fileSource(1)]]);
          await sdkOK(second, 'shutdown');
        } finally { await Promise.all([first.close(), second.close()]); }
      }, async (req, res, body) => {
        if (++calls === 1) {
          res.once('close', remoteClosed.resolve);
          held.resolve();
          return;
        }
        requestedAgain.resolve();
        await acceptFile(req, res, body, uploads);
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 17 ${port[0]} falls back as a whole when a file replacement fails`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-files-fallback-'));
    const uploads = [];
    let count = 0;
    try {
      await withModel((_body, response) => {
        if (++count === 2) rejectFileId(response, uploads.find(upload => upload.type === 'image/png').id);
        else messagesAnswer(response, 'received');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const sdk = await sdkProcess(port, config, t);
        const scope = { sessionId: 'fallback' };
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' });
          await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks: [imageBlock(png), imageBlock(webp, 'image/webp')] });
          await sdkOK(sdk, 'session/wait', scope);
          assert.deepEqual(imageSources(requests[0]).map(source => source.type), ['file', 'file']);
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'show both'));
          await sdkOK(sdk, 'session/wait', scope);
          assert.equal(uploads.length, 3);
          assert.equal(uploads.at(-1).data, png);
          assert.deepEqual(imageSources(requests[1]), imageSources(requests[0]));
          assert.deepEqual(imageSources(requests[2]), [png, webp].map((data, i) =>
            ({ type: 'base64', media_type: i === 0 ? 'image/png' : 'image/webp', data })));
          assert.deepEqual(requests.map(request => request.beta), [filesBeta, filesBeta, undefined]);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      }, (req, res, body) => acceptFile(req, res, body, uploads, uploads.length < 2 ? 200 : 404));
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 17 ${port[0]} bounds rate-limited upload and stale-id retries`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-files-retry-'));
    const uploads = [];
    let count = 0;
    try {
      await withModel((body, response) => {
        if ([2, 3].includes(++count)) {
          const id = imageSources({body})[0].file_id;
          rejectFileId(response, id);
        } else messagesAnswer(response, 'received');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const sdk = await sdkProcess(port, config, t);
        const scope = { sessionId: 'files-retry' };
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' });
          await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks: [imageBlock(png)] });
          await sdkOK(sdk, 'session/wait', scope);
          assert.equal(uploads.length, 3);
          assert.deepEqual(imageSources(requests[0]), [fileSource(3)]);
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'server rejects both versions'));
          await sdkOK(sdk, 'session/wait', scope);
          const turnEnd = sdkEvents(sdk.frames, scope.sessionId).findLast(event => event.type === 'turn/end');
          assert.deepEqual(turnEnd.data.reason.error, { code: 'INVALID_REQUEST', status: 400, message: 'DeepSeek Messages request failed (400)' });
          assert.deepEqual(requests.map(imageSources), [[fileSource(3)], [fileSource(3)], [fileSource(4)]]);
          assert.equal(uploads.length, 4);
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'next turn obtains a fresh id'));
          await sdkOK(sdk, 'session/wait', scope);
          assert.equal(uploads.length, 5);
          assert.deepEqual(imageSources(requests[3]), [fileSource(5)]);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      }, (req, res, body) => acceptFile(req, res, body, uploads, uploads.length < 2 ? 429 : 200));
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const omission = name => '[image omitted to fit request image limits; "' + name + '"';
const offloadEvents = (sdk, scope) => sdkEvents(sdk.frames, scope.sessionId).filter(event => event.type === 'image/offload');

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 18 ${origin[0]} to ${recovery[0]} recovers an offload decision made before a killed HTTP request`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-image-offload-'));
    const scope = { sessionId: 'durable-omission' };
    const blocked = Promise.withResolvers();
    let calls = 0;
    try {
      await withModel((_body, response) => {
        if (++calls === 1) {
          blocked.resolve(true);
          return;
        }
        messagesAnswer(response, 'received');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const first = await sdkProcess(origin, { ...config, DSH_MAX_IMAGES_PER_REQUEST: '2', DSH_IMAGE_OFFLOAD_COUNT_QUANTUM: '1' }, t);
        try {
          await sdkOK(first, 'initialize', route);
          const contentBlocks = [textBlock('look in order'), ...['old.png', 'middle.png', 'latest.png'].map(name => imageBlock(png, 'image/png', name))];
          const receipt = await sdkOK(first, 'session/prompt', { ...scope, contentBlocks });
          const settled = sdkOK(first, 'session/wait', scope);
          settled.catch(() => {});
          assert.ok(await Promise.race([blocked.promise, settled.then(() => false)]),
            'model request should start after recording the image offload');
          const user = sdkPromptEvents(sdkEvents(first.frames, scope.sessionId)).find(event => event.data.id === receipt.messageId);
          assert.deepEqual(offloadEvents(first, scope).map(event => event.data), [{ targets: [{ seq: user.seq, imageIndexes: [0] }] }]);
          assert.ok(!JSON.stringify(user.data).includes('offloaded'));
          assert.match(modelTexts(requests[0]).find(text => text.startsWith(omission('old.png'))),
            /Normalized copy \(read-only;/);
          assert.equal(imageSources(requests[0]).length, 2);
          await first.close();
          assert.deepEqual(await first.closed, [null, 'SIGKILL']);
        } finally { await first.close(); }

        const second = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(second, 'initialize', route);
          await sdkOK(second, 'session/resume', scope);
          await sdkOK(second, 'session/prompt', { ...scope, contentBlocks: [imageBlock(png, 'image/png', 'new-occurrence.png')] });
          await sdkOK(second, 'session/wait', scope);
          assert.ok(modelTexts(requests[1]).some(text => text.startsWith(omission('old.png'))));
          assert.ok(modelTexts(requests[1]).some(text => text.startsWith('Image "new-occurrence.png"')));
          assert.equal(imageSources(requests[1]).length, 3, 'a repeated attachment in a new occurrence must remain an image');
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }

        const textOnly = await sdkProcess(origin, config, t);
        try {
          await sdkOK(textOnly, 'initialize', { ...route, model: 'deepseek-v4-pro' });
          await sdkOK(textOnly, 'session/resume', scope);
          await sdkOK(textOnly, 'session/query', sdkPrompt(scope.sessionId, 'use the text route'));
          await sdkOK(textOnly, 'session/wait', scope);
          assert.equal(imageSources(requests[2]).length, 0);
          const placeholders = modelTexts(requests[2]).filter(text => text.startsWith('[image omitted'));
          const textOnlyPlaceholder = `[image omitted because this model accepts text only; attachment ${imageID(png).slice(0, 15)}]`;
          assert.deepEqual(placeholders, Array(4).fill(textOnlyPlaceholder));
          await sdkOK(textOnly, 'shutdown');
        } finally { await textOnly.close(); }

        const visionAgain = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(visionAgain, 'initialize', route);
          await sdkOK(visionAgain, 'session/resume', scope);
          await sdkOK(visionAgain, 'session/prompt', sdkPrompt(scope.sessionId, 'return to the image route'));
          await sdkOK(visionAgain, 'session/wait', scope);
          assert.ok(modelTexts(requests[3]).some(text => text.startsWith(omission('old.png'))));
          assert.equal(imageSources(requests[3]).length, 3);
          await sdkOK(visionAgain, 'shutdown');
        } finally { await visionAgain.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 18 ${port[0]} offloads an inline overflow within the same native compaction`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-offload-compaction-'));
    const scope = { sessionId: 'summary-omission' };
    let files = 0;
    try {
      await withModel((body, response) => {
        messagesAnswer(response, body.max_tokens === 65536 ? nativeCompactionSummary : 'received');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const first = await sdkProcess(port, config, t);
        let userSeq;
        try {
          await sdkOK(first, 'initialize', route);
          await sdkOK(first, 'session/prompt', { ...scope, contentBlocks: [textBlock(nativeCompactionPrompt),
            imageBlock(png, 'image/png', 'old.png'), imageBlock(png, 'image/png', 'new.png')] });
          await sdkOK(first, 'session/wait', scope);
          userSeq = sdkPromptEvents(sdkEvents(first.frames, scope.sessionId))[0].seq;
          await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, 'retain this tail'));
          await sdkOK(first, 'session/wait', scope);
          assert.equal(imageSources(requests[0]).length, 2);
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }
        const summary = await sdkProcess(port, { ...config, DSH_SDK_COMMANDS: 'compact',
          DSH_MAX_INLINE_REQUEST_IMAGE_BYTES: String(png.length), DSH_INLINE_IMAGE_OFFLOAD_BYTE_QUANTUM: '1' }, t);
        try {
          await sdkOK(summary, 'initialize', route);
          await sdkOK(summary, 'session/resume', scope);
          const result = await commandQuery(summary, scope.sessionId, '/compact');
          assert.equal(result.execution.result.kind, 'success');
          assert.equal(requests.length, 3, 'rejected image projection must not dispatch Messages');
          assert.equal(requests[2].body.max_tokens, 65536);
          assert.equal(imageSources(requests[2]).length, 1);
          assert.ok(modelTexts(requests[2]).some(text => text.startsWith(omission('old.png'))));
          assert.deepEqual(offloadEvents(summary, scope).map(event => event.data), [{ targets: [{ seq: userSeq, imageIndexes: [0] }] }]);
          const relevant = sdkEvents(summary.frames, scope.sessionId).filter(event =>
            event.type.startsWith('compaction/') || event.type === 'image/offload' || event.type === 'assistant/attempt');
          assert.deepEqual(relevant.map(event => event.type), ['compaction/start', 'image/offload', 'compaction/summary', 'compaction/end']);
          assert.equal(files, 4, 'inline budget is checked only after Files API failure');
          await sdkOK(summary, 'shutdown');
        } finally { await summary.close(); }
      }, (_req, response) => {
        files++;
        response.writeHead(404).end();
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 18 ${port[0]} keeps image ordinals through separate budget reductions and a tool step`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-offload-steps-'));
    const scope = { sessionId: 'offload-steps' };
    let messages = 0;
    let files = 0;
    try {
      await withModel((_body, response) => {
        if (++messages > 1) return messagesAnswer(response, 'received');
        const events = [
          { type: 'message_start', message: { id: 'fixture', model: 'deepseek-flash', content: [], usage: { input_tokens: 1 } } },
          { type: 'content_block_start', index: 0, content_block: { type: 'tool_use', id: 'offloaded-tool', name: 'catalog_status', input: {} } },
          { type: 'content_block_stop', index: 0 },
          { type: 'message_delta', delta: { stop_reason: 'tool_use' }, usage: { output_tokens: 1 } },
          { type: 'message_stop' },
        ];
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        response.end(events.map(event => `event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`).join(''));
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY,
          DSH_MAX_IMAGES_PER_REQUEST: '4', DSH_IMAGE_OFFLOAD_COUNT_QUANTUM: '2',
          DSH_MAX_INLINE_REQUEST_IMAGE_BYTES: String(2 * png.length), DSH_INLINE_IMAGE_OFFLOAD_BYTE_QUANTUM: '1' };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const sdk = await sdkProcess(port, config, t);
        try {
          await sdkOK(sdk, 'initialize', route);
          const contentBlocks = [textBlock('look in order'), ...Array.from({ length: 5 }, (_, i) => imageBlock(png, 'image/png', `img-${i}.png`))];
          await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks });
          await sdkOK(sdk, 'session/wait', scope);
          const events = sdkEvents(sdk.frames, scope.sessionId);
          const user = sdkPromptEvents(events)[0];
          assert.deepEqual(offloadEvents(sdk, scope).map(event => event.data),
            [{ targets: [{ seq: user.seq, imageIndexes: [0, 1] }] }, { targets: [{ seq: user.seq, imageIndexes: [2] }] }]);
          assert.deepEqual(requests.map(request => imageSources(request).length), [2, 2]);
          assert.deepEqual(requests.map(request => modelTexts(request).filter(text => text.startsWith('[image omitted to fit')).length), [3, 3]);
          assert.equal(events.filter(event => event.type === 'step/start').length, 2);
          assert.ok(events.some(event => event.type === 'tool/result'));
          assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
          assert.equal(files, 3);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
        const log = join(root, '.sdk', scope.sessionId, 'events.jsonl');
        const rows = (await readFile(log, 'utf8')).trimEnd().split('\n').map(line => JSON.parse(line));
        rows.findLast(row => row.event.type === 'image/offload').event.data.targets[0].imageIndexes = [1];
        await writeFile(log, rows.map(row => JSON.stringify(row)).join('\n') + '\n');
        const corrupt = await sdkProcess(port, config, t);
        try {
          await sdkOK(corrupt, 'initialize', route);
          const resume = await corrupt.request('session/resume', scope);
          assert.equal(resume.error?.message, 'session_corrupt');
          assert.equal(requests.length, 2);
          await sdkOK(corrupt, 'shutdown');
        } finally { await corrupt.close(); }
      }, (_req, response) => {
        files++;
        response.writeHead(404).end();
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const imageBudgetEvents = [
  'step/start', 'request/header', 'assistant/attempt', 'image/offload', 'assistant/message', 'step/end',
  'llm/retry', 'llm/retry-started',
];

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 31 ${origin[0]} to ${recovery[0]} keeps both image budget failures through a killed request`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-image-budget-attempts-'));
    const scope = { sessionId: 'image-budget-attempts' };
    const arrived = Promise.withResolvers();
    let calls = 0;
    try {
      await withModel((_body, response) => {
        if (++calls === 1) {
          arrived.resolve(true);
          return;
        }
        messagesAnswer(response, 'received');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const first = await sdkProcess(origin, { ...config, DSH_MAX_IMAGES_PER_REQUEST: '4', DSH_IMAGE_OFFLOAD_COUNT_QUANTUM: '2',
          DSH_MAX_INLINE_REQUEST_IMAGE_BYTES: String(2 * png.length), DSH_INLINE_IMAGE_OFFLOAD_BYTE_QUANTUM: '1' }, t);
        let attempts;
        try {
          await sdkOK(first, 'initialize', route);
          const contentBlocks = [textBlock('Keep five occurrences of the synthetic image.'),
            ...Array.from({ length: 5 }, (_, i) => imageBlock(png, 'image/png', `fixture-${i}.png`))];
          await sdkOK(first, 'session/prompt', { ...scope, contentBlocks });
          const settled = sdkOK(first, 'session/wait', scope);
          settled.catch(() => {});
          assert.ok(await Promise.race([arrived.promise, settled.then(() => false)]), 'the final projection must reach Messages');
          const events = sdkEvents(first.frames, scope.sessionId);
          const trace = events.filter(event => imageBudgetEvents.includes(event.type));
          assert.deepEqual(trace.map(event => event.type), ['step/start', 'request/header',
            'assistant/attempt', 'image/offload', 'request/header', 'assistant/attempt', 'image/offload', 'request/header']);
          assert.deepEqual(trace.filter(event => event.type === 'request/header').map(event => event.data.reason), ['initial', 'series', 'series']);
          attempts = trace.filter(event => event.type === 'assistant/attempt');
          for (const [index, expected] of [expectedImageBudgetFailure('raw', 2), expectedImageBudgetFailure('base64', 1)].entries()) {
            const attempt = attempts[index];
            assert.equal(attempt.surfaceOp, undefined);
            const [record] = attempt.data.stream;
            assert.ok(Number.isSafeInteger(record.time) && record.time > 0);
            assert.deepEqual(attempt.data, { turn: 1, step: 1, stream: [{ type: 'chunk', time: record.time,
              chunk: { type: 'finish', reason: { kind: 'error', failure: expected } } }] });
          }
          const user = sdkPromptEvents(events)[0];
          assert.deepEqual(offloadEvents(first, scope).map(event => event.data), [
            { targets: [{ seq: user.seq, imageIndexes: [0, 1] }] }, { targets: [{ seq: user.seq, imageIndexes: [2] }] },
          ]);
          assert.equal(requests.length, 1);
          await first.close();
          assert.deepEqual(await first.closed, [null, 'SIGKILL']);
        } finally { await first.close(); }
        const log = join(root, '.sdk', scope.sessionId, 'events.jsonl');
        const onDisk = async () => (await readFile(log, 'utf8')).trimEnd().split('\n')
          .map(line => JSON.parse(line).event).filter(event => event.type === 'assistant/attempt');
        assert.deepEqual(await onDisk(), attempts);

        const second = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(second, 'initialize', route);
          await sdkOK(second, 'session/resume', scope);
          await sdkOK(second, 'session/wait', scope);
          assert.equal(requests.length, 1);
          await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, 'Continue from the previous image decisions.'));
          await sdkOK(second, 'session/wait', scope);
          assert.deepEqual(requests.map(request => imageSources(request).length), [2, 2]);
          assert.deepEqual(requests.map(request => modelTexts(request).filter(text => text.startsWith('[image omitted to fit')).length), [3, 3]);
          assert.ok(modelTexts(requests[1]).every(text => !text.includes('IMAGE_OFFLOAD_REQUIRED')));
          assert.equal(sdkEvents(second.frames, scope.sessionId).findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
          assert.deepEqual(await onDisk(), attempts, 'recovery does not recreate the attempts');
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
      }, (_request, response) => response.writeHead(405).end());
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const toolImages = request => request.body.messages.flatMap(message => message.content.flatMap(block =>
  block.type === 'tool_result' ? block.content.filter(item => item.type === 'image') : []));
const readImageCall = (id, path) => ({ type: 'tool_use', id, name: 'read_image', input: { file_path: path } });

for (const port of goalPorts) {
  const paths = port[0] === 'Original'
    ? [[port, port], ...ports.map(course => [course, port]), ...ports.map(course => [port, course])]
    : [[port, ports.find(other => other !== port)]];
  for (const [writer, restorer] of paths) {
    const title = `chapter 90 ${port[0]} compares ${writer[0]} to ${restorer[0]} for the hidden restore boundary and pending model selection`;
    test(title, { timeout: 40_000 }, async t => {
      const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-v4-model-selection-')));
      const home = join(root, 'home');
      const store = join(home, 'sessions');
      const patch = join(root, 'offline.yml');
      const scope = { sessionId: 'native-restore-marker' };
      const initial = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
      const changed = { ...initial, model: 'deepseek-v4-pro' };
      const savedText = 'Retain this synthetic record across a change of route.';
      try {
        await writeFile(patch, '- id: session-log-deepseek\n  disabled: true\n');
        await withModel((_body, response) => messagesAnswer(response, 'V4_SELECTION'), async (env, requests) => {
          const config = { ...planSDKEnvironment(root, env), DSH_HOME: home, DSH_STORE: '' };
          const inProcess = async (route, run, target = writer) => {
            const options = target[0] === 'Original' ? ['--patch', patch] : [];
            const sdk = await sdkProcess(target, config, t, options);
            try {
              await sdkOK(sdk, 'initialize', route);
              return await run(sdk);
            } finally { await sdk.close(); }
          };
          await inProcess({ ...initial, reasoningEffort: 'high' }, async sdk => {
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, savedText));
            await sdkOK(sdk, 'session/wait', scope);
            await sdkOK(sdk, 'shutdown');
          });
          const [file] = (await readdir(store, { recursive: true })).filter(path => basename(path) === 'session.v4.jsonl');
          const log = join(store, file);
          let previous = await readFile(log, 'utf8');
          const persisted = async expected => {
            const current = await readFile(log, 'utf8');
            assert.ok(current.startsWith(previous));
            const first = previous.trimEnd().split('\n').length - 1;
            const tail = current.slice(previous.length).trimEnd().split('\n').filter(Boolean).map(JSON.parse);
            assert.deepEqual(tail.map(event => event.type), expected);
            assert.deepEqual(tail.map(event => event.seq), tail.map((_, index) => first + index));
            previous = current;
            return tail;
          };
          for (const expected of [['session/end-seed'], []]) {
            await inProcess(initial, async sdk => {
              await sdkOK(sdk, 'session/resume', scope);
              assert.deepEqual(sdkEvents(sdk.frames, scope.sessionId), []);
              assert.equal(requests.length, 1);
              await sdkOK(sdk, 'shutdown');
            });
            const rows = await persisted(expected);
            if (rows.length) assert.deepEqual(rows[0].data, {});
          }
          await inProcess({ ...changed, reasoningEffort: 'off' }, async sdk => {
            await sdkOK(sdk, 'session/resume', scope);
            const [event] = sdkEvents(sdk.frames, scope.sessionId);
            assert.equal(event?.type, 'model/selection');
            assert.deepEqual(event?.data, { provider: changed.provider, model: changed.model, reasoningEffort: 'off' });
            assert.equal(requests.length, 1);
            await sdkOK(sdk, 'shutdown');
            assert.deepEqual(await persisted(['model/selection']), [event]);
          });
          await inProcess(changed, async sdk => {
            await sdkOK(sdk, 'session/resume', scope);
            assert.deepEqual(sdkEvents(sdk.frames, scope.sessionId), []);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'Use the pending restored route.'));
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(requests.length, 2);
            const next = requests.at(-1);
            assert.equal(next.body.model, changed.model);
            assert.equal(next.body.thinking.type, 'disabled');
            assert.equal(modelTexts(next).filter(text => text === savedText).length, 1);
            await sdkOK(sdk, 'shutdown');
          }, restorer);
          const latest = await readFile(log, 'utf8');
          assert.ok(latest.startsWith(previous));
          const tail = latest.slice(previous.length).trimEnd().split('\n').map(JSON.parse);
          assert.deepEqual([tail[0].type, tail[0].data], ['session/end-seed', {}]);
          assert.ok(tail.every(event => event.type !== 'model/selection'));

          // Leave the writer's last step open without another live model call.
          const { seq, time } = tail.at(-1);
          const turn = tail.at(-1).data.turn + 1;
          await appendFile(log, [
            { seq: seq + 1, time, type: 'turn/start', data: { turn } },
            { seq: seq + 2, time, type: 'step/start', data: { turn, step: 1 } },
          ].map(event => JSON.stringify(event) + '\n').join(''));
          previous = await readFile(log, 'utf8');
          await inProcess(changed, async sdk => {
            await sdkOK(sdk, 'session/resume', scope);
            assert.deepEqual(sdkEvents(sdk.frames, scope.sessionId), []);
            assert.equal(requests.length, 2);
            await sdkOK(sdk, 'shutdown');
          }, restorer);
          const [stepEnd, turnEnd] = await persisted(['step/end', 'turn/end', 'session/end-seed']);
          assert.deepEqual([stepEnd.time, turnEnd.time], [time, time]);
          assert.deepEqual(stepEnd.data, { turn, step: 1 });
          assert.deepEqual(turnEnd.data, { turn, reason: { kind: 'interrupted' } });
        });
      } finally { await rm(root, { recursive: true, force: true }); }
    });
  }
}

for (const entry of goalPorts) for (const port of entry[0] === 'Original' ? [entry, ...ports] : [entry]) {
  test(`chapter 91 ${entry[0]} checks ${port[0]} publishing a separate V4 generation for a settled V3 restart`, {
    timeout: 35_000, skip: !zlib.zstdCompressSync,
  }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-v3-restart-migration-')));
    const scope = { sessionId: 'v3-restart' };
    const user = { id: 'msg-0123456789abcdef0123456789abcdef', role: 'user', source: { kind: 'user' },
      content: [textBlock('Remember the synthetic V3 record.')] };
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    const header = { type: 'session', version: 3, id: scope.sessionId, cwd: root, createdAt: 1, isSeeded: false, delegationDepth: 0 };
    const restartRows = [
      { type: 'turn/start', data: { turn: 1 } },
      { type: 'step/start', data: { turn: 1, step: 1 } },
      { type: 'step/end', data: { turn: 1, step: 1 } },
      { type: 'agent/inbox/spliced', data: { target: 'next-turn', start: 0, inserted: [user] } },
      { type: 'turn/start', data: { turn: 2 } },
      { type: 'agent/inbox/spliced', data: { target: 'next-turn', start: 0, removedCount: 1, inserted: [] } },
      { type: 'step/start', data: { turn: 2, step: 1 } },
      { type: 'user/message', data: user, surfaceOp: 'append' },
      { type: 'step/end', data: { turn: 2, step: 1 } },
      { type: 'session/title', data: { title: 'Synthetic V3 record', source: { kind: 'fallback' }, messageSeqs: [7] } },
      { type: 'turn/end', data: { turn: 2, reason: { kind: 'completed' } } },
    ];
    const jsonLines = rows => rows.map(row => JSON.stringify(row)).join('\n') + '\n';
    const checksums = { params: { [zlib.constants.ZSTD_c_checksumFlag]: 1 } };
    try {
      const offline = join(root, 'offline.yml');
      await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'V3_MIGRATED'), async (env, requests) => {
        for (const [mode, invalid] of [['none', false], ['zstd', false], ['none', true], ['zstd', true]]) {
          const store = join(root, `store-${mode}-${invalid}`);
          const patch = join(root, 'sessions.yml');
          const project = '--' + root.replace(/[\\/:]+/g, '-').replace(/^-+/, '') + '--';
          const directory = join(store, project, scope.sessionId);
          const suffix = mode === 'zstd' ? 'jsonl.zstd' : 'jsonl';
          const source = join(directory, 'session.v3.' + suffix);
          const target = join(directory, 'session.v4.' + suffix);
          let rows = restartRows;
          if (invalid) {
            rows = rows.filter((_, index) => index !== 2);
            rows = rows.map(row => row.type === 'session/title'
              ? { ...row, data: { ...row.data, messageSeqs: [6] } } : row);
          }
          const head = jsonLines([header]);
          const body = jsonLines(rows.map((row, seq) => ({ ...row, seq, time: seq + 10 })));
          const bytes = mode === 'none' ? Buffer.from(head + body)
            : Buffer.concat([zlib.zstdCompressSync(head, checksums), zlib.zstdCompressSync(body, checksums)]);
          await mkdir(directory, { recursive: true });
          await writeFile(source, bytes);
          await writeFile(patch, `- id: sessions\n  config: {root: ${store}, compression: ${mode}}\n`);
          const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
          const options = [...(port[0] === 'Original' ? ['--patch', offline] : []), '--patch', patch];
          const client = await sdkProcess(port, config, t, options);
          const count = requests.length;
          try {
            await sdkOK(client, 'initialize', route);
            const response = await client.request('session/resume', scope);
            if (invalid) {
              assert.match(response.error?.message ?? '', /turn\/start|session_corrupt/);
              await assert.rejects(stat(target), { code: 'ENOENT' });
            } else {
              assert.equal(response.error, undefined);
              assert.equal(requests.length, count);
              const v4 = await readFile(target);
              const [current, ...events] = mode === 'none' ? v4.toString().trimEnd().split('\n').map(JSON.parse) : zstdSessionRows(v4);
              assert.deepEqual(current, { ...header, version: 4 });
              assert.deepEqual(events[4], { type: 'turn/end', seq: 4, time: 14, data: { turn: 1, reason: { kind: 'interrupted' } } });
              assert.equal(events[8].data.id, user.id);
              assert.deepEqual(events.find(event => event.type === 'session/title').data.messageSeqs, [8]);
              assert.ok(events.every((event, index) => event.seq === index));
              await sdkOK(client, 'session/prompt', sdkPrompt(scope.sessionId, 'Continue the synthetic V4 record.'));
              await sdkOK(client, 'session/wait', scope);
              assert.equal(modelTexts(requests.at(-1)).filter(text => text === user.content[0].text).length, 1);
            }
            assert.ok((await readFile(source)).equals(bytes), 'the source generation remains byte-for-byte intact');
            await sdkOK(client, 'shutdown');
          } finally { await client.close(); }
          if (!invalid) {
            const successor = entry[0] === 'Original' && port !== entry ? entry : ports.find(candidate => candidate !== port);
            const saved = await readFile(target);
            const continued = mode === 'none' ? saved.toString().trimEnd().split('\n').map(JSON.parse) : zstdSessionRows(saved);
            const lateSystemMessage = continued.some(event => event.type === 'system/message');
            if (port[0] !== 'Original') {
              assert.equal(lateSystemMessage, false, 'a preexisting first user message precludes a new protected system head');
            }
            const observer = await sdkProcess(successor, config, t, [
              ...(successor[0] === 'Original' ? ['--patch', offline] : []), '--patch', patch,
            ]);
            try {
              await sdkOK(observer, 'initialize', route);
              const before = requests.length;
              await sdkOK(observer, 'session/resume', scope);
              assert.equal(requests.length, before);
              assert.equal((await sdkOK(observer, 'session/working-directory/get', scope)).cwd, root);
              await sdkOK(observer, 'shutdown');
            } finally { await observer.close(); }
            assert.ok((await readFile(target)).subarray(0, saved.length).equals(saved));
            assert.ok((await readFile(source)).equals(bytes));
            if (port[0] === 'Original' && lateSystemMessage) {
              const originalReader = await sdkProcess(port, config, t, options);
              try {
                await sdkOK(originalReader, 'initialize', route);
                const response = await originalReader.request('session/resume', scope);
                assert.match(response.error?.message ?? '', /protected first surface head/);
                await sdkOK(originalReader, 'shutdown');
              } finally { await originalReader.close(); }
            }
          }
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  test(`chapter 91 ${port[0]} migrates a wrapped tool result without losing its call or extensions`, { timeout: 35_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-v3-tool-wrapper-')));
    const scope = { sessionId: 'v3-tool-wrapper' };
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    const offline = join(root, 'offline.yml');
    const call = readImageCall('v3-image-call', 'missing-fixture.png');
    try {
      await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
      let count = 0;
      await withModel((_body, response) => ++count === 1 ? messagesToolCalls(response, [call]) : messagesAnswer(response, 'V3_TOOL'), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '', DSH_PROFILE: '' };
        const seed = await sdkProcess(ports[0], config, t);
        try {
          await sdkOK(seed, 'initialize', route);
          await sdkOK(seed, 'session/prompt', sdkPrompt(scope.sessionId, 'Read the missing synthetic image.'));
          await sdkOK(seed, 'session/wait', scope);
          await sdkOK(seed, 'shutdown');
        } finally { await seed.close(); }
        const sessions = join(config.DSH_HOME, 'sessions');
        const [name] = (await readdir(sessions, { recursive: true })).filter(path => basename(path) === 'session.v4.jsonl');
        const [header, ...events] = (await readFile(join(sessions, name), 'utf8')).trimEnd().split('\n').map(JSON.parse);
        const originalTool = events.find(event => event.type === 'tool/result');
        assert.equal(originalTool.data.message.isError, true);
        const { role, toolCallId, isError, content, ...retained } = originalTool.data.message;
        assert.equal(role, 'tool');
        for (const invalid of [true, false]) {
          const store = join(root, invalid ? 'broken' : 'historical');
          const patch = join(root, 'mounted.yml');
          await writeFile(patch, `- id: sessions\n  config: {root: ${store}, compression: none}\n`);
          const target = join(store, name);
          const source = target.replace('session.v4.jsonl', 'session.v3.jsonl');
          await mkdir(dirname(target), { recursive: true });
          const wrapped = { ...originalTool, data: { ...originalTool.data, message: { ...retained, role: 'user',
            retainedOuter: { key: 12 }, content: [{ type: 'tool-result', toolCallId: invalid ? 'unmatched' : toolCallId,
              content, isError, retainedInner: [3, 'v3'] }] } } };
          const oldSource = source => ({ ...source, kind: 'plugin', plugin: '@deepseek-ai/dsh-system-prompt' });
          const archivedEvents = events.map(event => {
            if (event === originalTool) return wrapped;
            if (event.type === 'system/message') {
              const message = event.data.message;
              return { ...event, data: { ...event.data, message: { ...message, source: oldSource(message.source) } } };
            }
            if (event.type === 'user/message' && event.data.source.kind === 'runtime-context') {
              return { ...event, data: { ...event.data, source: oldSource(event.data.source) } };
            }
            return event;
          });
          const sourceBytes = [{ ...header, version: 3 }, ...archivedEvents].map(event => JSON.stringify(event) + '\n').join('');
          await writeFile(source, sourceBytes);
          const options = [...(port[0] === 'Original' ? ['--patch', offline] : []), '--patch', patch];
          const sdk = await sdkProcess(port, config, t, options);
          try {
            await sdkOK(sdk, 'initialize', route);
            const restore = await sdk.request('session/resume', scope);
            assert.equal(requests.length, 2);
            if (invalid) {
              assert.match(restore.error?.message ?? '', /tool-result|session_corrupt/);
              await assert.rejects(stat(target), { code: 'ENOENT' });
            } else {
              assert.equal(restore.error, undefined);
              const current = (await readFile(target, 'utf8')).trimEnd().split('\n').map(JSON.parse);
              const result = current.find(event => event.type === 'tool/result');
              assert.deepEqual(result, { ...originalTool, data: { ...originalTool.data, message: { ...originalTool.data.message,
                'plugin:message:retainedOuter': { key: 12 }, 'plugin:result:retainedInner': [3, 'v3'] } } });
              for (const event of events.filter(event => event.type === 'system/message' ||
                event.type === 'user/message' && event.data.source.kind === 'runtime-context')) {
                assert.deepEqual(current[event.seq + 1], event);
              }
              await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'Use the error saved with the old call.'));
              await sdkOK(sdk, 'session/wait', scope);
              const replayed = requests.at(-1).body.messages.flatMap(message => message.content)
                .filter(block => block.type === 'tool_result' && block.tool_use_id === toolCallId);
              assert.equal(replayed.length, 1);
              assert.equal(replayed[0].is_error, true);
            }
            await sdkOK(sdk, 'shutdown');
          } finally { await sdk.close(); }
          assert.equal(await readFile(source, 'utf8'), sourceBytes);
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

function zstdSessionFrameRanges(buffer) {
  const ranges = [];
  for (let offset = 0; offset < buffer.length;) {
    const start = offset;
    assert.equal(buffer.readUInt32LE(offset), 0xfd2fb528);
    const descriptor = buffer[offset + 4];
    const fcs = descriptor >>> 6;
    const single = Boolean(descriptor & 0x20);
    const dictionary = descriptor & 3;
    offset += 5 + (single ? 0 : 1) + (dictionary === 3 ? 4 : dictionary) + (fcs ? 1 << fcs : Number(single));
    for (;;) {
      const block = buffer.readUIntLE(offset, 3);
      offset += 3 + (((block >>> 1) & 3) === 1 ? 1 : block >>> 3);
      if (block & 1) break;
    }
    assert.equal(descriptor & 4, 4, 'published frames use checksums');
    offset += 4;
    assert.ok(offset <= buffer.length);
    ranges.push([start, offset]);
  }
  return ranges;
}

function zstdSessionRows(contents) {
  const frames = zstdSessionFrameRanges(contents).map(([start, end]) => zlib.zstdDecompressSync(contents.subarray(start, end)));
  assert.ok(frames.length > 1);
  assert.equal(frames[0].toString().trimEnd().split('\n').length, 1);
  return Buffer.concat(frames).toString().trimEnd().split('\n').map(JSON.parse);
}

function zstdTornRawLine(line) {
  const plaintext = Buffer.from(JSON.stringify(line) + '\n{"seq":');
  assert.ok(plaintext.length < 256);
  const header = Buffer.from([0x28, 0xb5, 0x2f, 0xfd, 0x20, plaintext.length, 0, 0, 0]);
  header.writeUIntLE((plaintext.length << 3) | 1, 6, 3);
  return Buffer.concat([header, plaintext.subarray(0, -2)]);
}

for (const entry of goalPorts) for (const port of entry[0] === 'Original' ? [entry, ...ports] : [entry]) {
  test(`chapter 92 ${entry[0]} checks ${port[0]} retaining opaque V3 events without interpreting their coordinates`, { timeout: 35_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-v3-opaque-')));
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    const offline = join(root, 'offline.yml');
    const user = { id: 'msg-23456789012345678901234567890123', role: 'user', source: { kind: 'user' },
      content: [textBlock('Historical V3 input stays readable.')] };
    const restartRows = [
      { type: 'turn/start', data: { turn: 1 } },
      { type: 'step/start', data: { turn: 1, step: 1 } },
      { type: 'system/message', surfaceOp: 'append', data: { turn: 1, step: 1, message: {
        id: 'msg-34567890123456789012345678901234', role: 'system', content: [],
        source: { kind: 'plugin', plugin: '@deepseek-ai/dsh-system-prompt', sections: [] },
      } } },
      { type: 'step/end', data: { turn: 1, step: 1 } },
      { type: 'agent/inbox/spliced', data: { target: 'next-turn', start: 0, inserted: [user] } },
      { type: 'turn/start', data: { turn: 2 } },
      { type: 'agent/inbox/spliced', data: { target: 'next-turn', start: 0, removedCount: 1, inserted: [] } },
      { type: 'step/start', data: { turn: 2, step: 1 } },
      { type: 'user/message', data: user, surfaceOp: 'append' },
      { type: 'step/end', data: { turn: 2, step: 1 } },
      { type: 'turn/end', data: { turn: 2, reason: { kind: 'completed' } } },
    ];
    const opaque = [
      { type: 'plugin:example-note', ignorable: true, data: null, sourceEventSeqs: [4, [6, 7]],
        surfaceOp: { future: { ref: 50 } } },
      { type: 'developer/message', ignorable: true, data: { headerSeq: 200, content: ['historical extension'] }, surfaceOp: 'append' },
    ];
    try {
      await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'OPAQUE_REPLAY'), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
        for (const [id, additions, error] of [
          ['opaque', opaque],
          ['required', [{ type: 'external/required', data: {} }], /unknown event type|session_format_unsupported/],
          ['known', [{ type: 'session/title', ignorable: true, data: null }], /reference container|session_corrupt/],
        ]) {
          const scope = { sessionId: id };
          const dir = join(config.DSH_HOME, 'sessions', '--' + root.replace(/[\\/:]+/g, '-').replace(/^-+/, '') + '--', id);
          const source = join(dir, 'session.v3.jsonl');
          const target = join(dir, 'session.v4.jsonl');
          await mkdir(dir, { recursive: true });
          const input = Buffer.from([{ type: 'session', version: 3, id, cwd: root, createdAt: 1, isSeeded: false, delegationDepth: 0 },
            ...[...restartRows, ...additions, { type: 'session/title', data: { title: 'Opaque successor', source: { kind: 'fallback' }, messageSeqs: [8] } }].map((row, seq) => ({ ...row, seq, time: seq + 10 })),
          ].map(row => JSON.stringify(row)).join('\n') + '\n');
          await writeFile(source, input);
          const options = candidate => candidate[0] === 'Original' ? ['--patch', offline] : [];
          const client = await sdkProcess(port, config, t, options(port));
          try {
            await sdkOK(client, 'initialize', route);
            const response = await client.request('session/resume', scope);
            if (error) {
              assert.match(response.error?.message ?? '', error);
              await assert.rejects(stat(target), { code: 'ENOENT' });
            } else {
              assert.equal(response.error, undefined, response.error?.message);
              const [header, ...events] = (await readFile(target, 'utf8')).trimEnd().split('\n').map(JSON.parse);
              assert.equal(header.version, 4);
              assert.deepEqual(events.slice(12, 14), opaque.map((row, index) => ({
                ...row, ...(row.sourceEventSeqs ? { sourceEventSeqs: [4, 6, 7] } : {}), seq: 12 + index, time: 21 + index, type: 'plugin:' + row.type,
              })));
              assert.equal(events[5].data.reason.kind, 'interrupted');
              assert.equal(events[9].data.id, user.id);
              assert.deepEqual(events[14].data.messageSeqs, [9]);
            }
            await sdkOK(client, 'shutdown');
          } finally { await client.close(); }
          assert.ok((await readFile(source)).equals(input));
          if (error) continue;
          const successor = entry[0] === 'Original' ? entry : ports.find(candidate => candidate !== port);
          const reader = await sdkProcess(successor, config, t, options(successor));
          try {
            await sdkOK(reader, 'initialize', route);
            await sdkOK(reader, 'session/resume', scope);
            assert.equal((await sdkOK(reader, 'session/working-directory/get', scope)).cwd, root);
            const before = requests.length;
            await sdkOK(reader, 'session/prompt', sdkPrompt(id, 'Continue after the opaque V3 extension.'));
            await sdkOK(reader, 'session/wait', scope);
            assert.equal(requests.length, before + 1);
            const sent = modelTexts(requests.at(-1));
            assert.equal(sent.filter(text => text === user.content[0].text).length, 1);
            assert.ok(!sent.join('\n').includes('historical extension'));
            await sdkOK(reader, 'shutdown');
          } finally { await reader.close(); }
        }
        assert.equal(requests.length, 1);
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  test(`chapter 93 ${port[0]} migrates opaque message content and refuses V4-only tool fields in V3`, { timeout: 35_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-v3-content-')));
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    const scope = { sessionId: 'v3-content' };
    const offline = join(root, 'offline.yml');
    const original = port[0] === 'Original';
    const text = 'Remember the ordinary historical user message.';
    const opaque = JSON.parse('{"type":"tool-addition","toolName":"not_a_tool_definition","metadata":{"type":"untouched"},"__proto__":{"value":1}}');
    const ordinaryTool = { name: 'historical', description: 'A synthetic tool declaration', parameters: {
      type: 'object', properties: {}, examples: [{ type: 'tool-addition' }], deferLoading: true,
    } };
    try {
      await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'OLD_CONTENT'), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '', DSH_PROFILE: '' };
        const seed = await sdkProcess(ports[0], config, t);
        try {
          await sdkOK(seed, 'initialize', route);
          await sdkOK(seed, 'session/prompt', sdkPrompt(scope.sessionId, text));
          await sdkOK(seed, 'session/wait', scope);
          await sdkOK(seed, 'shutdown');
        } finally { await seed.close(); }
        const sessions = join(config.DSH_HOME, 'sessions');
        const [name] = (await readdir(sessions, { recursive: true })).filter(path => basename(path) === 'session.v4.jsonl');
        const [header, ...events] = (await readFile(join(sessions, name), 'utf8')).trimEnd().split('\n').map(JSON.parse);
        const updateMessage = message => message.source?.kind === 'user' && message.content.some(block => block.text === text)
          ? { ...message, content: [...message.content, opaque] }
          : message.source?.kind === 'system-prompt' || message.source?.kind === 'runtime-context'
            ? { ...message, source: { ...message.source, kind: 'plugin', plugin: '@deepseek-ai/dsh-system-prompt' } }
            : message;
        for (const [scenario, extra] of [['blocks', {}], ['deferred', { deferLoading: false }]]) {
          const store = join(root, scenario);
          const patch = join(root, 'mounted.yml');
          await writeFile(patch, `- id: sessions\n  config: {root: ${store}, compression: none}\n`);
          const target = join(store, name);
          const source = target.replace('session.v4.jsonl', 'session.v3.jsonl');
          await mkdir(dirname(target), { recursive: true });
          const archivedEvents = events.map(event => {
            if (event.type === 'user/message') return { ...event, data: updateMessage(event.data) };
            if (event.type === 'system/message') return { ...event, data: { ...event.data, message: updateMessage(event.data.message) } };
            if (event.type === 'agent/inbox/spliced') return { ...event, data: { ...event.data, inserted: event.data.inserted.map(updateMessage) } };
            if (event.type === 'request/header') return { ...event, data: { ...event.data,
              header: { ...event.data.header, tools: [{ ...ordinaryTool, ...extra }] } } };
            return event;
          });
          const sourceBytes = [{ ...header, version: 3 }, ...archivedEvents].map(event => JSON.stringify(event) + '\n').join('');
          await writeFile(source, sourceBytes);
          const options = [...(original ? ['--patch', offline] : []), '--patch', patch];
          const sdk = await sdkProcess(port, config, t, options);
          try {
            await sdkOK(sdk, 'initialize', route);
            const restore = await sdk.request('session/resume', scope);
            assert.equal(requests.length, 1);
            if (scenario === 'deferred') {
              assert.match(restore.error?.message ?? '', /deferLoading|session_format_unsupported/);
              await assert.rejects(stat(target), { code: 'ENOENT' });
            } else {
              assert.equal(restore.error, undefined, restore.error?.message);
              const [, ...current] = (await readFile(target, 'utf8')).trimEnd().split('\n').map(JSON.parse);
              for (const message of [
                current.find(event => event.type === 'user/message' && event.data.source.kind === 'user').data,
                current.find(event => event.type === 'agent/inbox/spliced' && event.data.inserted.length).data.inserted[0],
              ]) {
                assert.deepEqual(message.content, [textBlock(text), { ...opaque, type: 'plugin:tool-addition' }]);
                assert.ok(Object.hasOwn(message.content[1], '__proto__'));
              }
              assert.deepEqual(current.find(event => event.type === 'request/header').data.header.tools, [ordinaryTool]);
              await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'Continue after migrating the content.'));
              await sdkOK(sdk, 'session/wait', scope);
              const reason = sdkEvents(sdk.frames, scope.sessionId).findLast(event => event.type === 'turn/end')?.data.reason;
              assert.equal(reason?.kind, 'error');
              assert.equal(reason.error?.code, 'UNSUPPORTED_CONTENT');
              assert.match(reason.error?.message ?? '', /plugin:tool-addition/);
              assert.equal(requests.length, 1);
            }
            await sdkOK(sdk, 'shutdown');
          } finally { await sdk.close(); }
          assert.equal(await readFile(source, 'utf8'), sourceBytes);
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const entry of goalPorts) for (const port of entry[0] === 'Original' ? [entry, ...ports] : [entry]) {
  test(`chapter 94 ${entry[0]} checks ${port[0]} rebuilding an unsectioned historical system head before requesting a model`, { timeout: 35_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-legacy-system-')));
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    const offline = join(root, 'offline.yml');
    const original = port[0] === 'Original';
    const oldText = '  Whole historical system prompt from V2.  ';
    const oldID = 'v2-to-v3-system-' + '5'.repeat(64);
    try {
      await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'SYSTEM_REBUILT'), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
        for (const version of [3, 4]) {
          const scope = { sessionId: 'legacy-system-v' + version };
          const dir = join(config.DSH_HOME, 'sessions', '--' + root.replace(/[\\/:]+/g, '-').replace(/^-+/, '') + '--', scope.sessionId);
          const target = join(dir, 'session.v4.jsonl');
          const source = join(dir, 'session.v' + version + '.jsonl');
          await mkdir(dir, { recursive: true });
          const header = { type: 'session', version, id: scope.sessionId, cwd: root, createdAt: 1, isSeeded: false, delegationDepth: 0 };
          const message = { id: oldID, role: 'system', content: [textBlock(oldText)], source: version === 3
            ? { kind: 'plugin', plugin: '@deepseek-ai/dsh-system-prompt' } : { kind: 'system-prompt' } };
          const historical = [
            { type: 'turn/start', data: { turn: 1 } },
            { type: 'step/start', data: { turn: 1, step: 1 } },
            { type: 'system/message', surfaceOp: 'append', data: { turn: 1, step: 1, message } },
            { type: 'step/end', data: { turn: 1, step: 1 } },
            { type: 'turn/end', data: { turn: 1, reason: { kind: 'completed' } } },
          ].map((event, seq) => ({ ...event, seq, time: seq + 10 }));
          const input = Buffer.from([header, ...historical].map(row => JSON.stringify(row)).join('\n') + '\n');
          await writeFile(source, input);
          const options = original ? ['--patch', offline] : [];
          const sdk = await sdkProcess(port, config, t, options);
          try {
            await sdkOK(sdk, 'initialize', route);
            const before = requests.length;
            await sdkOK(sdk, 'session/resume', scope);
            assert.equal(requests.length, before);
            const migrated = await readFile(target);
            const prior = migrated.toString().trimEnd().split('\n').map(JSON.parse);
            assert.deepEqual(prior[3].data.message, { ...message, source: { kind: 'system-prompt' } });
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'Continue with the current system prompt.'));
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(requests.length, before + 1);
            assert.ok(!JSON.stringify(requests.at(-1).body).includes(oldText.trim()));
            await sdkOK(sdk, 'shutdown');
            const final = await readFile(target);
            assert.ok(final.subarray(0, migrated.length).equals(migrated));
            const after = final.subarray(migrated.length).toString().trimEnd().split('\n').map(JSON.parse);
            const replacements = after.filter(event => event.type === 'system/message');
            assert.equal(replacements.length, 1);
            assert.deepEqual(replacements[0].surfaceOp, { op: 'replace', startSeq: 2, endSeq: 2 });
            assert.deepEqual(replacements[0].sourceEventSeqs, [2]);
            assert.equal(replacements[0].data.message.source.reset, true);
            assert.ok(Array.isArray(replacements[0].data.message.source.sections));
          } finally { await sdk.close(); }
          if (version === 3) assert.ok((await readFile(source)).equals(input));
          const successor = entry[0] === 'Original' && port !== entry ? entry : ports.find(candidate => candidate !== port);
          const reader = await sdkProcess(successor, config, t, successor[0] === 'Original' ? ['--patch', offline] : []);
          try {
            const before = requests.length;
            await sdkOK(reader, 'initialize', route);
            await sdkOK(reader, 'session/resume', scope);
            assert.equal(requests.length, before);
            await sdkOK(reader, 'shutdown');
          } finally { await reader.close(); }
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const entry of goalPorts) for (const port of entry[0] === 'Original' ? [entry, ...ports] : [entry]) {
  test(`chapter 95 ${entry[0]} checks ${port[0]} promoting historical V2 request prompts into a protected V4 system head`, { timeout: 35_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-v2-history-')));
    const cwd = root;
    const offline = join(root, 'offline.yml');
    const original = port[0] === 'Original';
    const route = { cwd, provider: 'deepseek-official', model: 'deepseek-flash' };
    const oldSystem = '  Historical V2 request instructions.  ';
    const oldUser = 'Remember the known V2 user message.';
    const input = { id: 'msg-67890123456789012345678901234567', role: 'user', content: [textBlock(oldUser)], source: { kind: 'user' } };
    const archivedHeader = { type: 'request/header', data: { reason: 'initial',
      header: { config: { provider: route.provider, model: route.model }, system: oldSystem, tools: [], adapterDefaults: {} } } };
    try {
      await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'V2_PROMOTED'), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
        for (const valid of [true, false]) {
          const id = valid ? 'v2-system.&archive' : 'v2-early-system';
          const scope = { sessionId: id };
          const project = '--' + root.replace(/[\\/:]+/g, '-').replace(/^-+/, '') + '--';
          const segment = id.replace('&', '~0026');
          const directory = join(config.DSH_HOME, 'sessions', project, segment);
          const source = join(directory, 'session.v2.jsonl');
          const target = join(directory, 'session.v4.jsonl');
          await mkdir(directory, { recursive: true });
          const rows = [
            { type: 'agent/inbox/spliced', data: { target: 'next-turn', start: 0, inserted: [input] } },
            { type: 'turn/start', data: { turn: 1 } },
            { type: 'agent/inbox/spliced', data: { target: 'next-turn', start: 0, removedCount: 1, inserted: [] } },
            { type: 'step/start', data: { turn: 1, step: 1 } },
            { type: 'user/message', surfaceOp: 'append', data: input },
            archivedHeader,
            { type: 'step/end', data: { turn: 1, step: 1 } },
            { type: 'session/title', data: { title: 'Synthetic V2 title', source: { kind: 'fallback' }, messageSeqs: [4] } },
            { type: 'turn/end', data: { turn: 1, reason: { kind: 'completed' } } },
          ];
          if (!valid) rows.splice(2, 0, rows.splice(5, 1)[0]);
          const header = { type: 'session', version: 2, id, cwd, createdAt: 1, isSeeded: false, delegationDepth: 0, agentPreset: 'code' };
          const bytes = Buffer.from([header, ...rows.map((row, seq) => ({ ...row, seq, time: 20 + seq }))].map(row => JSON.stringify(row)).join('\n') + '\n');
          await writeFile(source, bytes);
          const before = requests.length;
          const sdk = await sdkProcess(port, config, t, original ? ['--patch', offline] : []);
          try {
            await sdkOK(sdk, 'initialize', route);
            const response = await sdk.request('session/resume', scope);
            assert.equal(requests.length, before);
            if (!valid) {
              assert.match(response.error?.message ?? '', /outside an open step|session_format_unsupported/);
              await assert.rejects(stat(target), { code: 'ENOENT' });
              await sdkOK(sdk, 'shutdown');
              continue;
            }
            assert.equal(response.error, undefined, response.error?.message);
            const migrated = await readFile(target);
            const [next, ...events] = migrated.toString().trimEnd().split('\n').map(JSON.parse);
            assert.deepEqual(next, { ...header, version: 4, agentPreset: 'ptc' });
            const identity = (sourceSeq, type) => 'v2-to-v3-system-' + createHash('sha256')
              .update(JSON.stringify(['session-format-v2-to-v3', id, sourceSeq, type])).digest('hex');
            const intent = { kind: 'system-prompt' };
            assert.deepEqual([events[4], events[6]], [
              { type: 'system/message', seq: 4, time: 23, surfaceOp: 'append', data: { turn: 1, step: 1,
                message: { id: identity(3, 'step/start'), role: 'system', source: intent, content: [] } } },
              { type: 'system/message', seq: 6, time: 25, surfaceOp: { op: 'replace', startSeq: 4, endSeq: 4 }, sourceEventSeqs: [4],
                data: { turn: 1, step: 1, message: { id: identity(5, 'request/header'), role: 'system', source: intent, content: [textBlock(oldSystem)] } } },
            ]);
            assert.equal(events[5].data.id, input.id);
            assert.deepEqual(events[7].data.header, { config: { provider: route.provider, model: route.model } });
            assert.deepEqual(events[9].data.messageSeqs, [5]);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(id, 'Continue after migrating V2.'));
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(requests.length, before + 1);
            assert.equal(modelTexts(requests.at(-1)).filter(text => text === oldUser).length, 1);
            assert.ok(!JSON.stringify(requests.at(-1).body).includes(oldSystem.trim()));
            await sdkOK(sdk, 'shutdown');
            const saved = await readFile(target);
            assert.ok(saved.subarray(0, migrated.length).equals(migrated));
            const continued = saved.toString().trimEnd().split('\n').map(JSON.parse).slice(1);
            const developer = continued.find(event => event.type === 'developer/message');
            assert.ok(developer, 'reopening with the default tools records a tool addition');
            assert.equal(developer.data.headerSeq + 1, developer.seq);
            assert.equal(continued[developer.data.headerSeq].type, 'request/header');
          } finally {
            await sdk.close();
            assert.ok((await readFile(source)).equals(bytes));
          }
          const successor = entry[0] === 'Original' && port !== entry ? entry : ports.find(candidate => candidate !== port);
          const reader = await sdkProcess(successor, config, t, successor[0] === 'Original' ? ['--patch', offline] : []);
          try {
            await sdkOK(reader, 'initialize', route);
            await sdkOK(reader, 'session/resume', scope);
            assert.equal(requests.length, before + 1);
            await sdkOK(reader, 'shutdown');
          } finally { await reader.close(); }
          if (entry[0] !== 'Original') {
            const compatibilityRoot = join(root, 'prior-course-' + port[0]);
            const prior = join(compatibilityRoot, project, segment, 'session.v4.jsonl');
            const compatibilityPatch = join(root, 'prior-course.yml');
            await mkdir(dirname(prior), { recursive: true });
            const historicalRows = (await readFile(target, 'utf8')).trimEnd().split('\n').map(JSON.parse);
            const oldOffset = historicalRows.find(event => event.type === 'developer/message');
            oldOffset.data.headerSeq = oldOffset.seq;
            const oldPrefix = Buffer.from(historicalRows.map(row => JSON.stringify(row) + '\n').join(''));
            await writeFile(prior, oldPrefix);
            await writeFile(compatibilityPatch, `- id: sessions\n  config: {root: ${compatibilityRoot}, compression: none}\n`);
            const reader = await sdkProcess(successor, config, t, ['--patch', compatibilityPatch]);
            try {
              await sdkOK(reader, 'initialize', route);
              await sdkOK(reader, 'session/resume', scope);
              assert.equal(requests.length, before + 1);
              await sdkOK(reader, 'shutdown');
              assert.ok((await readFile(prior)).subarray(0, oldPrefix.length).equals(oldPrefix));
            } finally { await reader.close(); }
          }
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const entry of goalPorts) for (const port of entry[0] === 'Original' ? [entry, ...ports] : [entry]) {
  test(`chapter 96 ${entry[0]} checks ${port[0]} migrating a packed V1 assistant stream into its completed message`, { timeout: 35_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-v1-text-run-')));
    const offline = join(root, 'offline.yml');
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    const user = { id: 'msg-78901234567890123456789012345678', role: 'user', source: { kind: 'user' },
      content: [textBlock('Store the packed assistant answer in the historical turn.')] };
    const assistant = { id: 'msg-89012345678901234567890123456789', role: 'assistant',
      source: { kind: 'model', provider: route.provider, model: route.model }, content: [textBlock('PACKED_HISTORY')] };
    const at = { turn: 1, step: 1 };
    const row = (seq, type, data, extras) => ({ seq, time: seq + 20, type, data, ...extras });
    const finish = { type: 'finish', reason: { kind: 'stop' } };
    try {
      await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'V1_RESTORED'), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
        for (const valid of [true, false]) {
          const scope = { sessionId: valid ? 'v1-packed' : 'v1-incomplete-citation' };
          const project = '--' + root.replace(/[\\/:]+/g, '-').replace(/^-+/, '') + '--';
          const dir = join(config.DSH_HOME, 'sessions', project, scope.sessionId);
          await mkdir(dir, { recursive: true });
          const source = join(dir, 'session.v1.jsonl');
          const target = join(dir, 'session.v4.jsonl');
          const input = Buffer.from([
            { type: 'session', version: 1, id: scope.sessionId, cwd: root, createdAt: 1, delegationDepth: 0 },
            row(0, 'agent/inbox/spliced', { target: 'next-turn', start: 0, inserted: [user] }),
            row(1, 'turn/start', { turn: 1 }),
            row(2, 'agent/inbox/spliced', { target: 'next-turn', start: 0, removedCount: 1, inserted: [] }),
            row(3, 'step/start', at),
            row(4, 'user/message', user, { surfaceOp: 'append' }),
            row(5, 'request/header', { reason: 'initial', header: { config: { provider: route.provider, model: route.model }, system: 'Old request prompt.' } }),
            { type: 'text-chunks', seq0: 6, time0: 26, data: { ...at, index: 0, dt: [1], texts: ['PACKED_', 'HIS'] } },
            row(8, 'assistant/chunk', { ...at, chunk: { type: 'text-delta', index: 0, text: 'TORY' } }),
            row(9, 'assistant/chunk', { ...at, chunk: finish }),
            row(10, 'assistant/message', { ...at, message: assistant }, { surfaceOp: 'append', sourceEventSeqs: [[6, valid ? 9 : 8]] }),
            row(11, 'step/end', at),
            row(12, 'session/title', { title: 'V1 history', source: { kind: 'fallback' }, messageSeqs: [4] }),
            row(13, 'turn/end', { turn: 1, reason: { kind: 'completed' } }),
          ].map(record => JSON.stringify(record)).join('\n') + '\n');
          await writeFile(source, input);
          const before = requests.length;
          const sdk = await sdkProcess(port, config, t, port[0] === 'Original' ? ['--patch', offline] : []);
          try {
            await sdkOK(sdk, 'initialize', route);
            const response = await sdk.request('session/resume', scope);
            assert.equal(requests.length, before);
            if (!valid) {
              assert.match(response.error?.message ?? '', /complete ordered attempt|session_format_unsupported/);
              await assert.rejects(stat(target), { code: 'ENOENT' });
              await sdkOK(sdk, 'shutdown');
              continue;
            }
            assert.equal(response.error, undefined, response.error?.message);
            const migrated = await readFile(target);
            const [header, ...events] = migrated.toString().trimEnd().split('\n').map(JSON.parse);
            assert.deepEqual(header, { type: 'session', version: 4, id: scope.sessionId, cwd: root,
              createdAt: 1, isSeeded: false, delegationDepth: 0 });
            assert.equal(events[8].type, 'assistant/message');
            assert.deepEqual(events[8].data.message, assistant);
            assert.equal(events[8].sourceEventSeqs, undefined);
            assert.deepEqual(events[8].data.stream, [
              { type: 'text-chunks', time0: 26, index: 0, dt: [1, 1], texts: ['PACKED_', 'HIS', 'TORY'] },
              { type: 'chunk', time: 29, chunk: finish },
            ]);
            assert.deepEqual(events.find(event => event.type === 'session/title').data.messageSeqs, [5]);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'Continue after the packed V1 stream.'));
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(requests.length, before + 1);
            assert.equal(modelTexts(requests.at(-1)).filter(text => text === user.content[0].text).length, 1);
            assert.equal(requests.at(-1).body.messages.filter(item => item.role === 'assistant')
              .flatMap(item => item.content).filter(item => item.text === assistant.content[0].text).length, 1);
            await sdkOK(sdk, 'shutdown');
            assert.ok((await readFile(target)).subarray(0, migrated.length).equals(migrated));
          } finally {
            await sdk.close();
            assert.ok((await readFile(source)).equals(input));
          }
          const successor = entry[0] === 'Original' && port !== entry ? entry : ports.find(candidate => candidate !== port);
          const reader = await sdkProcess(successor, config, t, successor[0] === 'Original' ? ['--patch', offline] : []);
          try {
            await sdkOK(reader, 'initialize', route);
            await sdkOK(reader, 'session/resume', scope);
            assert.equal(requests.length, before + 1);
            await sdkOK(reader, 'shutdown');
          } finally { await reader.close(); }
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const entry of goalPorts) for (const port of entry[0] === 'Original' ? [entry, ...ports] : [entry]) {
  test(`chapter 97 ${entry[0]} checks ${port[0]} recovering a V0 turn with flat historical message records`, { timeout: 35_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-v0-flat-')));
    const offline = join(root, 'offline.yml');
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    const oldUser = 'Retain this V0 flat user message.';
    const oldAssistant = 'Retain this V0 flat assistant answer.';
    const provenance = { provider: route.provider, model: route.model };
    const at = { turn: 1, step: 1 };
    try {
      await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'V0_RESTORED'), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
        for (const valid of [true, false]) {
          const scope = { sessionId: valid ? 'v0-flat' : 'v0-fallback' };
          const project = '--' + root.replace(/[\\/:]+/g, '-').replace(/^-+/, '') + '--';
          const dir = join(config.DSH_HOME, 'sessions', project, scope.sessionId);
          await mkdir(dir, { recursive: true });
          const source = join(dir, 'session.jsonl');
          const target = join(dir, 'session.v4.jsonl');
          const input = Buffer.from([
            { type: 'session', version: 0, id: scope.sessionId, cwd: root, createdAt: 1, delegationDepth: 0 },
            ...[
              { type: 'turn/start', data: { turn: 1, trigger: { kind: 'prompt' } } },
              { type: 'step/start', data: at },
              { type: 'user/message', surfaceOp: 'append', data: { content: [textBlock(oldUser)], source: { kind: 'user' } } },
              { type: 'request/header', data: { reason: valid ? 'initial' : 'fallback', header: {
                config: { provider: route.provider, model: route.model }, system: 'Old V0 prompt.',
                messagePrefix: [{ role: 'user', content: [textBlock('Historical request metadata only.')] }],
              } } },
              { type: 'assistant/message', surfaceOp: 'append', data: { ...at, content: [textBlock(oldAssistant)], provenance } },
              { type: 'step/end', data: at },
              { type: 'session/title', data: { title: 'V0 history', source: { kind: 'fallback' }, messageSeqs: [2] } },
              { type: 'turn/end', data: { turn: 1, reason: { kind: 'completed' } } },
            ].map((row, seq) => ({ ...row, seq, time: seq + 20 })),
          ].map(row => JSON.stringify(row)).join('\n') + '\n');
          await writeFile(source, input);
          const before = requests.length;
          const sdk = await sdkProcess(port, config, t, port[0] === 'Original' ? ['--patch', offline] : []);
          try {
            await sdkOK(sdk, 'initialize', route);
            const response = await sdk.request('session/resume', scope);
            assert.equal(requests.length, before);
            if (!valid) {
              assert.match(response.error?.message ?? '', /reason "fallback"|session_format_unsupported/);
              await assert.rejects(stat(target), { code: 'ENOENT' });
              await sdkOK(sdk, 'shutdown');
              continue;
            }
            assert.equal(response.error, undefined, response.error?.message);
            const migrated = await readFile(target);
            const [header, ...events] = migrated.toString().trimEnd().split('\n').map(JSON.parse);
            assert.equal(header.version, 4);
            assert.deepEqual(events[0].data, { turn: 1 });
            assert.deepEqual(events.find(event => event.type === 'user/message').data,
              { role: 'user', id: 'legacy-message:' + scope.sessionId + ':2', source: { kind: 'user' }, content: [textBlock(oldUser)] });
            assert.deepEqual(events.find(event => event.type === 'assistant/message').data,
              { ...at, message: { role: 'assistant', id: 'legacy-message:' + scope.sessionId + ':4', source: { kind: 'model', ...provenance },
                content: [textBlock(oldAssistant)] }, stream: [] });
            assert.deepEqual(events.find(event => event.type === 'request/header').data.header, { config: provenance });
            assert.deepEqual(events.find(event => event.type === 'session/title').data.messageSeqs, [3]);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'Continue after recovering V0.'));
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(requests.length, before + 1);
            assert.equal(modelTexts(requests.at(-1)).filter(text => text === oldUser).length, 1);
            assert.equal(requests.at(-1).body.messages.filter(item => item.role === 'assistant')
              .flatMap(item => item.content).filter(item => item.text === oldAssistant).length, 1);
            assert.ok(!modelTexts(requests.at(-1)).includes('Historical request metadata only.'));
            await sdkOK(sdk, 'shutdown');
            assert.ok((await readFile(target)).subarray(0, migrated.length).equals(migrated));
          } finally {
            await sdk.close();
            assert.ok((await readFile(source)).equals(input));
          }
          const successors = entry[0] === 'Original'
            ? port === entry ? [entry, ...ports] : [entry]
            : [ports.find(candidate => candidate !== port)];
          for (const successor of successors) {
            const reader = await sdkProcess(successor, config, t, successor[0] === 'Original' ? ['--patch', offline] : []);
            try {
              await sdkOK(reader, 'initialize', route);
              await sdkOK(reader, 'session/resume', scope);
              assert.equal(requests.length, before + 1);
              await sdkOK(reader, 'shutdown');
            } finally { await reader.close(); }
          }
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const entry of goalPorts) for (const port of entry[0] === 'Original' ? [entry, ...ports] : [entry]) {
  test(`chapter 98 ${entry[0]} checks ${port[0]} remapping the inherited cut of a seeded V3 root`, { timeout: 35_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-v3-inherited-cut-')));
    const offline = join(root, 'offline.yml');
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    const parentSession = 'historical-parent';
    const user = { id: 'msg-78901234567890123456789012345678', role: 'user', source: { kind: 'user' },
      content: [textBlock('This fictitious turn is inherited from the parent.')] };
    const system = { id: 'msg-89012345678901234567890123456789', role: 'system', content: [],
      source: { kind: 'plugin', plugin: '@deepseek-ai/dsh-system-prompt', sections: [] } };
    try {
      await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'SEEDED_RESTART'), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
        for (const [id, valid, parent] of [['with-parent', true, { parentSession }], ['without-parent', true, {}],
          ['missing-seed-cut', false, { parentSession }]]) {
          const scope = { sessionId: id };
          const project = '--' + root.replace(/[\\/:]+/g, '-').replace(/^-+/, '') + '--';
          const dir = join(config.DSH_HOME, 'sessions', project, scope.sessionId);
          await mkdir(dir, { recursive: true });
          const source = join(dir, 'session.v3.jsonl');
          const target = join(dir, 'session.v4.jsonl');
          const header = { type: 'session', version: 3, id: scope.sessionId, cwd: root, createdAt: 1, delegationDepth: 0,
            isSeeded: true, ...parent };
          const rows = [
            { type: 'turn/start', data: { turn: 1 } },
            { type: 'step/start', data: { turn: 1, step: 1 } },
            { type: 'system/message', surfaceOp: 'append', data: { turn: 1, step: 1, message: system } },
            { type: 'step/end', data: { turn: 1, step: 1 } },
            { type: 'agent/inbox/spliced', data: { target: 'next-turn', start: 0, inserted: [user] } },
            { type: 'turn/start', data: { turn: 2 } },
            { type: 'agent/inbox/spliced', data: { target: 'next-turn', start: 0, removedCount: 1, inserted: [] } },
            { type: 'step/start', data: { turn: 2, step: 1 } },
            { type: 'user/message', surfaceOp: 'append', data: user },
            { type: 'step/end', data: { turn: 2, step: 1 } },
            { type: 'session/title', data: { title: 'Inherited title', messageSeqs: [8], source: { kind: 'fallback' } } },
            { type: 'turn/end', data: { turn: 2, reason: { kind: 'completed' } } },
          ];
          if (valid) rows.push({ type: 'session/end-seed', data: { inherited: true } });
          const input = Buffer.from([header, ...rows.map((event, seq) => ({ ...event, seq, time: 100 + seq }))]
            .map(row => JSON.stringify(row)).join('\n') + '\n');
          await writeFile(source, input);
          const before = requests.length;
          const sdk = await sdkProcess(port, config, t, port[0] === 'Original' ? ['--patch', offline] : []);
          try {
            await sdkOK(sdk, 'initialize', route);
            const response = await sdk.request('session/resume', scope);
            assert.equal(requests.length, before);
            if (!valid) {
              assert.match(response.error?.message ?? '', /inherited end-seed|inherited event count|session_corrupt/);
              await assert.rejects(stat(target), { code: 'ENOENT' });
              await sdkOK(sdk, 'shutdown');
              continue;
            }
            assert.equal(response.error, undefined, response.error?.message);
            const migrated = await readFile(target);
            const [current, ...events] = migrated.toString().trimEnd().split('\n').map(JSON.parse);
            assert.deepEqual(current, { ...header, version: 4 });
            assert.deepEqual(events[5].data.reason, { kind: 'interrupted' });
            assert.deepEqual(events[13], { seq: 13, time: 112, type: 'session/end-seed', data: { inherited: true } });
            assert.deepEqual(events.find(event => event.type === 'session/title').data.messageSeqs, [9]);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'Continue as a seeded session.'));
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(requests.length, before + 1);
            assert.equal(modelTexts(requests.at(-1)).filter(text => text === user.content[0].text).length, 1);
            await sdkOK(sdk, 'shutdown');
            assert.ok((await readFile(target)).subarray(0, migrated.length).equals(migrated));
          } finally {
            await sdk.close();
            assert.ok((await readFile(source)).equals(input));
          }
          const successor = entry[0] === 'Original'
            ? (port === entry ? ports[0] : entry) : ports.find(candidate => candidate !== port);
          const reader = await sdkProcess(successor, config, t, successor[0] === 'Original' ? ['--patch', offline] : []);
          try {
            await sdkOK(reader, 'initialize', route);
            await sdkOK(reader, 'session/resume', scope);
            assert.equal(requests.length, before + 1);
            await sdkOK(reader, 'shutdown');
          } finally { await reader.close(); }
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  test(`chapter 99 ${port[0]} reconstructs missing historical child catalog entries from retained headers`, { timeout: 35_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-v3-catalog-')));
    const offline = join(root, 'offline.yml');
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    const scope = { sessionId: 'catalog-parent' };
    try {
      await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'UNEXPECTED'), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
        const project = '--' + root.replace(/[\\/:]+/g, '-').replace(/^-+/, '') + '--';
        const directory = join(config.DSH_HOME, 'sessions', project);
        const base = { type: 'session', version: 3, cwd: root, isSeeded: false };
        const files = new Map();
        for (const [id, extra] of [[scope.sessionId, { createdAt: 5, delegationDepth: 0 }],
          ['z-child', { createdAt: 11, parentSession: scope.sessionId, origin: 'subagent', delegationDepth: 1 }],
          ['a-child', { createdAt: 11, parentSession: scope.sessionId, origin: 'subagent', delegationDepth: 1 }],
          ['early-child', { createdAt: 8, parentSession: scope.sessionId, origin: 'subagent', delegationDepth: 1 }],
          ['unrelated', { createdAt: 7, parentSession: 'different-parent', origin: 'subagent', delegationDepth: 1 }]]) {
          const filename = join(directory, id, 'session.v3.jsonl');
          await mkdir(dirname(filename), { recursive: true });
          const rows = [{ ...base, id, ...extra }];
          if (id === 'early-child') rows.push({ type: 'subagent/descriptor', seq: 0, time: 9,
            data: { version: 3, provider: 'spawn', mode: 'continuable', label: 'historical child' } });
          const payload = Buffer.from(rows.map(row => JSON.stringify(row) + '\n').join(''));
          files.set(filename, payload);
          await writeFile(filename, payload);
        }
        const sdk = await sdkProcess(port, config, t, port[0] === 'Original' ? ['--patch', offline] : []);
        try {
          await sdkOK(sdk, 'initialize', route);
          await sdkOK(sdk, 'session/resume', scope);
          assert.equal(requests.length, 0);
          const target = join(directory, scope.sessionId, 'session.v4.jsonl');
          const [header, ...events] = (await readFile(target, 'utf8')).trimEnd().split('\n').map(JSON.parse);
          assert.equal(header.version, 4);
          const unknown = (childId, childCreatedAt) => ({ version: 1, childId, childCreatedAt, mode: 'unknown' });
          assert.deepEqual(events.filter(event => event.type === 'subagent/catalog'), [
            { version: 0, childId: 'early-child', childCreatedAt: 8, mode: 'continuable', label: 'historical child' },
            unknown('a-child', 11), unknown('z-child', 11),
          ].map((data, seq) => ({ type: 'subagent/catalog', seq, time: 5, data })));
          assert.equal(events[3].type, 'session/end-seed');
          await sdkOK(sdk, 'shutdown');
          for (const [filename, payload] of files) {
            assert.ok((await readFile(filename)).equals(payload));
            if (!filename.includes(scope.sessionId)) await assert.rejects(stat(filename.replace('.v3.', '.v4.')), { code: 'ENOENT' });
          }
        } finally { await sdk.close(); }

        const conflicting = { sessionId: 'conflicting-parent' };
        const parent = join(directory, conflicting.sessionId, 'session.v3.jsonl');
        const child = join(directory, 'conflicting-child', 'session.v3.jsonl');
        await mkdir(dirname(parent), { recursive: true });
        await mkdir(dirname(child), { recursive: true });
        const parentRows = [{ ...base, id: conflicting.sessionId, createdAt: 5, delegationDepth: 0 },
          { type: 'subagent/catalog', seq: 0, time: 7,
            data: { version: 1, childId: 'conflicting-child', childCreatedAt: 9, mode: 'unknown' } }];
        const parentInput = Buffer.from(parentRows.map(row => JSON.stringify(row) + '\n').join(''));
        const childInput = Buffer.from(JSON.stringify({ ...base, id: 'conflicting-child', createdAt: 8, delegationDepth: 1,
          parentSession: conflicting.sessionId, origin: 'subagent' }) + '\n');
        await writeFile(parent, parentInput);
        await writeFile(child, childInput);
        const rejected = await sdkProcess(port, config, t, port[0] === 'Original' ? ['--patch', offline] : []);
        try {
          await sdkOK(rejected, 'initialize', route);
          assert.match((await rejected.request('session/resume', conflicting)).error?.message ?? '', /conflicts|session_format_unsupported/);
          await assert.rejects(stat(parent.replace('.v3.', '.v4.')), { code: 'ENOENT' });
          assert.ok((await readFile(parent)).equals(parentInput));
          assert.ok((await readFile(child)).equals(childInput));
          assert.equal(requests.length, 0);
          await sdkOK(rejected, 'shutdown');
        } finally { await rejected.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  test(`chapter 99 ${port[0]} refuses direct SDK resume of native subagent files before publication`, { timeout: 35_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-subagent-direct-')));
    const offline = join(root, 'offline.yml');
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    try {
      await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'UNEXPECTED'), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
        const project = '--' + root.replace(/[\\/:]+/g, '-').replace(/^-+/, '') + '--';
        for (const version of [3, 4]) {
          const scope = { sessionId: 'direct-child-' + version };
          const directory = join(config.DSH_HOME, 'sessions', project, scope.sessionId);
          await mkdir(directory, { recursive: true });
          const source = join(directory, 'session.v' + version + '.jsonl');
          const old = Buffer.from(JSON.stringify({ type: 'session', version, id: scope.sessionId, cwd: root,
            createdAt: 4, isSeeded: false, delegationDepth: 1, origin: 'subagent', parentSession: 'kept-parent' }) + '\n');
          await writeFile(source, old);
          let lease, sdk;
          try {
            if (process.platform !== 'win32') {
              const { open } = await import('node:fs/promises');
              const { default: native } = await import('koffi');
              const flock = native.load(null).func('int flock(int fd, int operation)');
              lease = await open(join(directory, 'session.lock'), 'a+');
              assert.equal(flock(lease.fd, 2 | 4), 0);
            }
            sdk = await sdkProcess(port, config, t, port[0] === 'Original' ? ['--patch', offline] : []);
            await sdkOK(sdk, 'initialize', route);
            assert.deepEqual((await sdk.request('session/resume', scope)).error, { code: -32603,
              message: `subagent session "${scope.sessionId}" cannot be resumed directly; resume its root session instead` });
            assert.equal(requests.length, 0);
            await sdkOK(sdk, 'shutdown');
          } finally {
            await sdk?.close();
            await lease?.close();
            assert.ok((await readFile(source)).equals(old));
            if (version === 3) await assert.rejects(stat(join(directory, 'session.v4.jsonl')), { code: 'ENOENT' });
          }
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  const comparisons = port[0] === 'Original'
    ? [[port, port], ...ports.map(course => [course, port]), ...ports.map(course => [port, course])]
    : [[port, ports.find(other => other !== port)]];
  for (const [writerPort, resumePort] of comparisons) {
    const description = `chapter 89 ${port[0]} compares ${writerPort[0]} to ${resumePort[0]} compressed V4 storage and torn event recovery`;
    test(description, { timeout: 50_000, skip: !zlib.zstdDecompressSync }, async t => {
      const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-zstd-v4-')));
      const home = join(root, 'home');
      const store = join(home, 'sessions');
      const scope = { sessionId: 'compressed-v4' };
      const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
      const patch = join(root, 'zstd.yml');
      const plain = join(root, 'plain.yml');
      try {
        const offline = join(root, 'offline.yml');
        await writeFile(offline, '- id: session-log-deepseek\n  disabled: true\n');
        await writeFile(patch, `- id: sessions\n  config: {root: ${store}, compression: zstd}\n`);
        await writeFile(plain, `- id: sessions\n  config: {root: ${store}, compression: none}\n`);
        await withModel((_body, response) => messagesAnswer(response, 'V4_COMPRESSED'), async (env, requests) => {
          const config = { ...planSDKEnvironment(root, env), DSH_HOME: home, DSH_STORE: '' };
          const start = async (target, path = patch) => {
            const options = [...(target[0] === 'Original' ? ['--patch', offline] : []), '--patch', path];
            const client = await sdkProcess(target, config, t, options);
            try { await sdkOK(client, 'initialize', route); return client; }
            catch (error) { await client.close(); throw error; }
          };
          const writer = await start(writerPort);
          const seed = 'Save the synthetic compressed record.';
          try {
            await sdkOK(writer, 'session/working-directory/get', scope);
            const early = await readdir(store, { recursive: true }).catch(error => error.code === 'ENOENT' ? [] : Promise.reject(error));
            assert.ok(early.every(candidate => !candidate.includes('session.v4')));
            await sdkOK(writer, 'session/prompt', sdkPrompt(scope.sessionId, seed));
            await sdkOK(writer, 'session/wait', scope);
            await sdkOK(writer, 'shutdown');
          } finally { await writer.close(); }
          const candidates = (await readdir(store, { recursive: true })).filter(path => basename(path) === 'session.v4.jsonl.zstd');
          assert.equal(candidates.length, 1);
          const path = join(store, candidates[0]);
          const prefix = await readFile(path);
          const rows = zstdSessionRows(prefix);
          assert.deepEqual([rows[0].type, rows[0].id, rows[0].version], ['session', scope.sessionId, 4]);
          assert.deepEqual(rows.slice(1).map(row => row.seq), rows.slice(1).map((_, index) => index));
          const firstUser = rows.find(row => row.type === 'user/message' && row.data.source.kind === 'user');
          const title = { type: 'session/title', seq: rows.length - 1, time: rows.at(-1).time,
            data: { title: 'Recovered synthetic label', source: { kind: 'fallback' }, messageSeqs: [firstUser.seq] } };
          const tornRaw = zstdTornRawLine(title);
          const incomplete = Buffer.concat([prefix, tornRaw]);
          await writeFile(path, incomplete);

          const alternative = await start(writerPort, plain);
          try {
            const unrelated = await alternative.request('session/working-directory/get', { sessionId: 'unrelated-compressed-id' });
            assert.match(unrelated.error?.message ?? '', /compression|session_format_unsupported/);
            const wrong = await alternative.request('session/resume', scope);
            assert.match(wrong.error?.message ?? '', /compression|session_format_unsupported/);
            assert.equal(requests.length, 1);
            await sdkOK(alternative, 'shutdown');
          } finally { await alternative.close(); }
          assert.deepEqual(await readFile(path), incomplete);

          const resume = await start(resumePort);
          try {
            await sdkOK(resume, 'session/resume', scope);
            assert.equal(requests.length, 1);
            const reloaded = await readFile(path);
            assert.ok(reloaded.subarray(0, prefix.length).equals(prefix));
          const persistedOnResume = zstdSessionRows(reloaded).slice(rows.length);
          assert.deepEqual(persistedOnResume[0], title);
          assert.deepEqual(persistedOnResume.map(event => event.type), ['session/title', 'session/end-seed']);
            await sdkOK(resume, 'session/prompt', sdkPrompt(scope.sessionId, 'Read the earlier synthetic record.'));
            await sdkOK(resume, 'session/wait', scope);
            await sdkOK(resume, 'shutdown');
            assert.equal(modelTexts(requests.at(-1)).filter(value => value === seed).length, 1);
            assert.equal(requests.length, 2);
            const updated = await readFile(path);
            assert.deepEqual(updated.subarray(0, prefix.length), prefix);
            assert.ok(updated.length > prefix.length);
            const decoded = zstdSessionRows(updated);
            assert.deepEqual(decoded[rows.length], title);
            assert.deepEqual(decoded.slice(1).map(row => row.seq), decoded.slice(1).map((_, index) => index));
          } finally { await resume.close(); }

          const checksums = { params: { [zlib.constants.ZSTD_c_checksumFlag]: 1 } };
          const checksum = zlib.zstdCompressSync(JSON.stringify(title) + '\n', checksums);
          checksum[checksum.length - 1] ^= 1;
          const partial = zlib.zstdCompressSync('{"seq":', checksums);
          for (const invalidFrame of [checksum, partial]) {
            const bad = Buffer.concat([prefix, invalidFrame]);
            await writeFile(path, bad);
            const verifier = await start(resumePort);
            try {
              const result = await verifier.request('session/resume', scope);
              assert.match(result.error?.message ?? '', /corrupt|torn JSONL/);
              assert.equal(requests.length, 2);
              assert.deepEqual(await readFile(path), bad);
              await sdkOK(verifier, 'shutdown');
            } finally { await verifier.close(); }
          }
        });
      } finally { await rm(root, { recursive: true, force: true }); }
    });
  }
}



for (const port of goalPorts) {
  test(`chapter 88 ${port[0]} materializes a new V4 session once and preserves its original identity`, { timeout: 50_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-new-v4-')));
    const cwd = join(root, '资料');
    const original = port[0] === 'Original';
    const launch = ([name, binary, args]) => [name, resolve(binary), args.map(value => resolve(value))];
    const route = { cwd, provider: 'deepseek-official', model: 'deepseek-flash' };
    const patch = join(root, 'sessions.yml');
    const originalPatch = join(root, 'original.yml');
    const identifier = 'sealed.é~v4';
    const abandoned = { sessionId: '未写.入' };
    const firstText = 'Preserve the synthetic first writer.';
    const rivalText = 'Work from a competing synthetic writer.';
    const files = async path => (await readdir(path, { recursive: true }).catch(error => {
      if (error.code === 'ENOENT') return [];
      throw error;
    })).filter(entry => basename(entry) === 'session.v4.jsonl');
    try {
      await mkdir(cwd);
      await writeFile(originalPatch, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'V4_CREATED'), async (env, requests) => {
        const cases = [{ writer: port, custom: false }, { writer: port, custom: true }];
        if (original) cases.push({ writer: ports[0], custom: false }, { writer: ports[1], custom: true });
        for (const [index, { custom, writer }] of cases.entries()) {
          const scope = { sessionId: custom ? `\r\n${identifier}\r\n` : identifier };
          const home = join(root, `case-${index}-home`);
          const config = { ...planSDKEnvironment(root, env), DSH_HOME: home, DSH_STORE: custom ? join(root, 'legacy') : '' };
          const customStore = `custom-sessions-${index}`;
          const store = custom ? join(root, customStore) : join(home, 'sessions');
          if (custom) await writeFile(patch, `- id: sessions\n  config: {root: ${customStore}, compression: none}\n`);
          const options = (target) => [...(target[0] === 'Original' ? ['--patch', originalPatch] : []), ...(custom ? ['--patch', patch] : [])];
          const start = async target => {
            const client = await sdkProcess(launch(target), config, t, options(target), root);
            try { await sdkOK(client, 'initialize', route); return client; }
            catch (error) { await client.close(); throw error; }
          };
          const first = await start(writer);
          const rival = await start(original && writer[0] !== 'Original' ? port : writer);
          let prefix;
          let path;
          try {
            assert.equal((await sdkOK(first, 'session/working-directory/get', scope)).cwd, cwd);
            assert.equal((await sdkOK(rival, 'session/working-directory/get', scope)).cwd, cwd);
            assert.equal((await sdkOK(rival, 'session/working-directory/get', abandoned)).cwd, cwd);
            assert.deepEqual(await files(store), []);
            const n = requests.length;
            const receipt = await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, firstText));
            await sdkOK(first, 'session/wait', scope);
            const created = await files(store);
            assert.equal(created.length, 1);
            const encoded = custom ? '~000D~000Asealed.~00E9~007Ev4~000D~000A' : 'sealed.~00E9~007Ev4';
            assert.equal(basename(resolve(store, created[0], '..')), encoded);
            assert.match(created[0], /~8D44~6599/);
            path = join(store, created[0]);
            const losingReceipt = await sdkOK(rival, 'session/prompt', sdkPrompt(scope.sessionId, rivalText));
            await sdkOK(rival, 'session/wait', scope);
            const losingEvents = sdkEvents(rival.frames, scope.sessionId);
            assert.ok(losingReceipt.messageId);
            assert.deepEqual(losingEvents.map(event => event.type),
              ['agent/inbox/spliced', 'turn/start', 'agent/inbox/spliced', 'agent/inbox/spliced', 'turn/end']);
            assert.deepEqual(losingEvents.at(-1).data.reason, { kind: 'error',
              error: { code: 'UNKNOWN', message: `session "${scope.sessionId}" is already owned by an active write handle` } });
            assert.equal(requests.length, n + 1, 'the competing turn did not reach the model');
            assert.equal(requests[n].sessionIdentifier, identifier);
            if (custom) await sdkOK(first, 'shutdown');
            const loserShutdown = await rival.request('shutdown');
            assert.deepEqual(loserShutdown.error, { code: -32603, message: custom
              ? `refusing to materialize "${scope.sessionId}": a log already exists on disk (open it instead)`
              : `session "${scope.sessionId}" is already owned by an active write handle` });
            if (!custom) await sdkOK(first, 'shutdown');
            prefix = await readFile(path, 'utf8');
            const [header, ...rows] = prefix.trimEnd().split('\n').map(JSON.parse);
            assert.deepEqual([header.type, header.id, header.version, header.cwd, header.isSeeded, header.delegationDepth],
              ['session', scope.sessionId, 4, cwd, false, 0]);
            assert.ok(header.createdAt <= rows[0].time);
            assert.deepEqual(rows.map(row => row.seq), rows.map((_, seq) => seq));
            assert.equal(rows.find(row => row.type === 'user/message' && row.data.source.kind === 'user').data.id, receipt.messageId);
            assert.ok(!prefix.includes(rivalText));
          } finally { await first.close(); await rival.close(); }
          const successor = writer[0] === 'Original' ? ports[custom ? 1 : 0] : original ? port : ports.find(target => target !== port);
          const resumed = await start(successor);
          try {
            assert.match((await resumed.request('session/resume', abandoned)).error?.message ?? '', /unknown_session|not found/);
            await sdkOK(resumed, 'session/resume', scope);
            await sdkOK(resumed, 'session/prompt', sdkPrompt(scope.sessionId, 'Continue the synthetic V4 session.'));
            await sdkOK(resumed, 'session/wait', scope);
            assert.equal(modelTexts(requests.at(-1)).filter(value => value === firstText).length, 1);
            assert.equal(requests.at(-1).sessionIdentifier, identifier);
            await sdkOK(resumed, 'shutdown');
            const updated = await readFile(path, 'utf8');
            assert.ok(updated.startsWith(prefix) && updated.length > prefix.length);
            assert.equal((await files(store)).length, 1);
            if (custom) assert.deepEqual(await files(join(home, 'sessions')), []);
          } finally { await resumed.close(); }
        }
        if (!original) {
          const home = join(root, 'preexisting-course-home');
          const legacy = join(home, 'lesson-sdk');
          const config = { ...planSDKEnvironment(root, env), DSH_HOME: home };
          const scope = { sessionId: 'preexisting-course' };
          const previous = await sdkProcess(launch(port), { ...config, DSH_STORE: legacy }, t, [], root);
          try {
            await sdkOK(previous, 'initialize', route);
            await sdkOK(previous, 'session/prompt', sdkPrompt(scope.sessionId, 'Keep the earlier course session.'));
            await sdkOK(previous, 'session/wait', scope);
            await sdkOK(previous, 'shutdown');
          } finally { await previous.close(); }
          const successor = ports.find(target => target !== port);
          const current = await sdkProcess(launch(successor), { ...config, DSH_STORE: '' }, t, [], root);
          try {
            await sdkOK(current, 'initialize', route);
            await sdkOK(current, 'session/resume', scope);
            await sdkOK(current, 'session/prompt', sdkPrompt(scope.sessionId, 'Read the earlier course session.'));
            await sdkOK(current, 'session/wait', scope);
            assert.ok(modelTexts(requests.at(-1)).includes('Keep the earlier course session.'));
            assert.deepEqual(await files(join(home, 'sessions')), []);
            await sdkOK(current, 'shutdown');
          } finally { await current.close(); }
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 88 ${port[0]} persists a Unicode session when the Messages header cannot encode it`, { timeout: 40_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-unicode-v4-')));
    const original = port[0] === 'Original';
    const patch = join(root, 'original.yml');
    const scope = { sessionId: '研.讨🧪' };
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    try {
      await writeFile(patch, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((_body, response) => messagesAnswer(response, 'UNEXPECTED_REQUEST'), async (env, requests) => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
        const run = await sdkProcess(port, config, t, original ? ['--patch', patch] : []);
        let result;
        try {
          await sdkOK(run, 'initialize', route);
          result = await sdkOK(run, 'session/prompt', sdkPrompt(scope.sessionId, 'Keep this synthetic Unicode identity.'));
          await sdkOK(run, 'session/wait', scope);
          const events = sdkEvents(run.frames, scope.sessionId);
          assert.deepEqual(events.findLast(event => event.type === 'turn/end').data.reason,
            { kind: 'error', error: { code: 'TRANSPORT', message: 'DeepSeek Messages transport failed' } });
          assert.equal(events.filter(event => event.type === 'assistant/attempt').length, 6);
          assert.equal(requests.length, 0);
          await sdkOK(run, 'shutdown');
        } finally { await run.close(); }
        const sessions = join(config.DSH_HOME, 'sessions');
        const paths = (await readdir(sessions, { recursive: true })).filter(path => basename(path) === 'session.v4.jsonl');
        assert.equal(paths.length, 1);
        assert.equal(basename(resolve(sessions, paths[0], '..')), '~7814.~8BA8~D83E~DDEA');
        const path = join(sessions, paths[0]);
        const before = await readFile(path, 'utf8');
        const [header, ...rows] = before.trimEnd().split('\n').map(JSON.parse);
        assert.equal(header.id, scope.sessionId);
        assert.equal(rows.find(event => event.type === 'user/message').data.id, result.messageId);
        const successor = original ? ports[0] : ports.find(target => target !== port);
        const reader = await sdkProcess(successor, config, t);
        try {
          await sdkOK(reader, 'initialize', route);
          await sdkOK(reader, 'session/resume', scope);
          assert.equal((await sdkOK(reader, 'session/working-directory/get', scope)).cwd, root);
          assert.equal(requests.length, 0);
          await sdkOK(reader, 'shutdown');
          const resumed = await readFile(path, 'utf8');
          assert.ok(resumed.startsWith(before));
          const boundary = JSON.parse(resumed.slice(before.length));
          assert.deepEqual([boundary.type, boundary.seq, boundary.data], ['session/end-seed', rows.length, {}]);
        } finally { await reader.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  test(`chapter 87 ${port[0]} hands off a native V4 session without copying its log`, { timeout: 50_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-native-session-')));
    const cwd = join(root, 'work');
    const startup = join(root, 'startup');
    const scope = { sessionId: 'shared-v4' };
    const origin = 'Remember the synthetic label TEAL.';
    const route = { cwd, provider: 'deepseek-official', model: 'deepseek-flash' };
    const patch = join(root, 'original.yml');
    const original = port[0] === 'Original';
    const startupPort = ([name, binary, args]) => [name, resolve(binary), args.map(path => resolve(path))];
    try {
      await mkdir(cwd);
      await mkdir(startup);
      await writeFile(join(cwd, 'synthetic.png'), Buffer.from(png, 'base64'));
      await writeFile(patch, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((body, response) => {
        const tail = body.messages.at(-1).content;
        if (tail.some(block => block.type === 'text' && block.text === 'Read the synthetic stored image.')) {
          return messagesToolCalls(response, [readImageCall('v4-image', 'synthetic.png')]);
        }
        if (tail.some(block => block.type === 'text' && block.text.startsWith('You are now acting as a compaction engine'))) {
          return messagesAnswer(response, 'V4_SYNTHETIC_CHECKPOINT');
        }
        messagesAnswer(response, 'V4_READY');
      }, async (env, requests) => {
        const config = planSDKEnvironment(root, env);
        const sessions = join(config.DSH_HOME, 'sessions');
        const seed = await sdkProcess(startupPort(port), original ? config : { ...config, DSH_HOME: '' }, t,
          original ? ['--patch', patch] : [], startup);
        let seedReceipt;
        try {
          await sdkOK(seed, 'initialize', route);
          seedReceipt = await sdkOK(seed, 'session/prompt', sdkPrompt(scope.sessionId, origin));
          await sdkOK(seed, 'session/wait', scope);
          if (original) {
            for (const target of ports) {
              const contender = await sdkProcess(startupPort(target), { ...config, DSH_STORE: join(root, 'unused-seed-lock') }, t, [], startup);
              try {
                await sdkOK(contender, 'initialize', route);
                const denied = await contender.request('session/resume', scope);
                assert.equal(denied.error?.message, 'session_already_open');
              } finally { await contender.close(); }
            }
          }
          await sdkOK(seed, 'shutdown');
        } finally { await seed.close(); }
        let log;
        if (original) {
          const candidates = (await readdir(sessions, { recursive: true })).filter(path => basename(path) === 'session.v4.jsonl');
          assert.equal(candidates.length, 1);
          log = join(sessions, candidates[0]);
        } else {
          const courseLog = join(config.DSH_STORE, '.sdk', scope.sessionId, 'events.jsonl');
          const rows = (await readFile(courseLog, 'utf8')).trimEnd().split('\n').map(JSON.parse);
          const events = rows.flatMap(row => [row.event, ...(row.beforeUser ?? []), ...(row.user ? [row.user] : []), ...(row.afterUser ?? [])]);
          const titleEvent = { type: 'session/title', time: events.at(-1).time, seq: events.length,
            data: { title: 'Synthetic label', source: { kind: 'fallback' }, messageSeqs: [events.find(event =>
              event.type === 'user/message' && event.data.id === seedReceipt.messageId).seq - 1] } };
          const directory = join(sessions, '--seed-project--', scope.sessionId);
          await mkdir(directory, { recursive: true });
          log = join(directory, 'session.v4.jsonl');
          const header = { type: 'session', version: 4, id: scope.sessionId, cwd, createdAt: events[0].time, isSeeded: false, delegationDepth: 0 };
          await writeFile(log, [header, ...events.map(event => ({ ...event, seq: event.seq - 1 })), titleEvent]
            .map(event => JSON.stringify(event)).join('\n') + '\n');
        }
        const prefix = await readFile(log, 'utf8');
        const participants = original ? [...ports, port] : [port, ports.find(target => target !== port), port];
        const prompts = ['Read the synthetic stored image.', 'Keep the synthetic archive.', 'Confirm the same history.'];
        let last = prefix;
        for (const [index, target] of participants.entries()) {
          if (index === 1) await appendFile(log, '{"seq":');
          const nativeConfig = { ...config, DSH_STORE: join(root, `course-unused-${index}`) };
          const peerRoute = { ...route, cwd: startup };
          const options = target[0] === 'Original' ? ['--patch', patch] : [];
          const client = await sdkProcess(startupPort(target), nativeConfig, t, options, startup);
          try {
            await sdkOK(client, 'initialize', peerRoute);
            const requestCount = requests.length;
            await sdkOK(client, 'session/resume', scope);
            assert.equal(requests.length, requestCount, 'resume alone should not call the model');
            const directory = await sdkOK(client, 'session/working-directory/get', scope);
            assert.equal(directory.cwd, cwd);
            if (index === 0) {
              const ownerPrefix = await readFile(log, 'utf8');
              const waiting = await sdkProcess(startupPort(original ? port : participants[1]), nativeConfig, t,
                original ? ['--patch', patch] : [], startup);
              try {
                await sdkOK(waiting, 'initialize', peerRoute);
                const denied = await waiting.request('session/resume', scope);
                assert.match(denied.error?.message ?? '', /session_already_open|already (owned|open)/i);
                assert.equal(await readFile(log, 'utf8'), ownerPrefix);
              } finally { await waiting.close(); }
            }
            const receipt = await sdkOK(client, 'session/prompt', sdkPrompt(scope.sessionId, prompts[index]));
            await sdkOK(client, 'session/wait', scope);
            const events = sdkEvents(client.frames, scope.sessionId);
            assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
            assert.equal(requests.length, requestCount + (index === 0 ? 2 : 1));
            for (const text of [origin, ...prompts.slice(0, index + 1)]) {
              assert.equal(modelTexts(requests.at(-1)).filter(value => value === text).length, 1, text);
            }
            await sdkOK(client, 'shutdown');
            const updated = await readFile(log, 'utf8');
            const rows = updated.trimEnd().split('\n').map(JSON.parse);
            assert.ok(updated.startsWith(last));
            assert.deepEqual(rows.slice(1).map(event => event.seq), rows.slice(1).map((_, ordinal) => ordinal));
            const stored = rows.find(event => event.type === 'user/message' && event.data.id === receipt.messageId);
            assert.equal(stored.seq, sdkPromptEvents(events).find(event => event.data.id === receipt.messageId).seq);
            const result = rows.find(event => event.type === 'tool/result');
            const call = rows.find(event => event.type === 'tool/call');
            assert.equal(result.data.message.isError, false);
            assert.deepEqual(result.sourceEventSeqs, [call.seq]);
            assert.ok(rows.some(event => event.type === 'user/message' && event.data.id === seedReceipt.messageId));
            assert.ok(rows.some(event => event.type === 'session/title'));
            assert.equal((await readdir(nativeConfig.DSH_STORE).catch(error => {
              if (error.code === 'ENOENT') return [];
              throw error;
            })).length, 0);
            last = updated;
          } finally { await client.close(); }
        }
        const compactor = await sdkProcess(startupPort(participants[0]), { ...config, DSH_SDK_COMMANDS: 'compact' }, t, [], startup);
        try {
          await sdkOK(compactor, 'initialize', route);
          await sdkOK(compactor, 'session/resume', scope);
          const result = await commandQuery(compactor, scope.sessionId, '/compact');
          assert.equal(result.execution.result.kind, 'success');
          assert.equal(requests.at(-1).sessionIdentifier, scope.sessionId, 'compaction uses the same Messages session header');
          await sdkOK(compactor, 'shutdown');
          last = await readFile(log, 'utf8');
          const rows = last.trimEnd().split('\n').map(JSON.parse);
          const events = sdkEvents(compactor.frames, scope.sessionId);
          const summary = rows.find(event => event.type === 'compaction/summary');
          assert.equal(result.execution.result.sourceEventSeq, summary.seq, 'command reply uses the native reference');
          assert.equal(events.find(event => event.type === 'compaction/summary').seq, summary.seq);
          assert.equal(rows.find(event => event.type === 'command/done').data.sourceEventSeq, summary.seq);
        } finally { await compactor.close(); }
        const verifier = original ? port : participants[1];
        const reader = await sdkProcess(startupPort(verifier), config, t, original ? ['--patch', patch] : [], startup);
        try {
          await sdkOK(reader, 'initialize', route);
          await sdkOK(reader, 'session/resume', scope);
          await sdkOK(reader, 'session/prompt', sdkPrompt(scope.sessionId, 'Check the synthetic checkpoint.'));
          await sdkOK(reader, 'session/wait', scope);
          assert.equal(sdkEvents(reader.frames, scope.sessionId).findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
          assert.ok(modelTexts(requests.at(-1)).some(text => text.includes('V4_SYNTHETIC_CHECKPOINT')));
          await sdkOK(reader, 'shutdown');
          const updated = await readFile(log, 'utf8');
          assert.ok(updated.startsWith(last));
          last = updated;
        } finally { await reader.close(); }
        const corruptLog = last + '{"seq":-1,"time":1,"type":"turn/end","data":{}}\n';
        await appendFile(log, corruptLog.slice(last.length));
        const invalid = await sdkProcess(startupPort(participants[1]), { ...config, DSH_STORE: join(root, 'unused-corrupt') }, t, [], startup);
        try {
          await sdkOK(invalid, 'initialize', route);
          assert.equal((await invalid.request('session/resume', scope)).error?.message, 'session_corrupt');
          assert.equal(await readFile(log, 'utf8'), corruptLog);
        } finally { await invalid.close(); }
        const future = join(resolve(log, '..'), 'session.v5.jsonl');
        await writeFile(future, '{}\n', { flag: 'wx' });
        const unsupported = await sdkProcess(startupPort(participants[1]), config, t, [], startup);
        try {
          await sdkOK(unsupported, 'initialize', route);
          assert.equal((await unsupported.request('session/resume', scope)).error?.message, 'session_format_unsupported');
          assert.equal(await readFile(log, 'utf8'), corruptLog);
          assert.equal(await readFile(future, 'utf8'), '{}\n');
        } finally { await unsupported.close(); }
      }, (_request, response) => response.writeHead(404).end());
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

async function assertManagedImage(ref, sent, data, objects, label) {
  const source = sharp(data, { failOn: 'error', limitInputPixels: false });
  const { autoOrient: dimensions, hasAlpha } = await source.metadata();
  const encode = (pipeline, alpha) => alpha ? pipeline.webp({ quality: 85, effort: 0 }).toBuffer()
    : pipeline.jpeg({ quality: 85 }).toBuffer();
  const expected = await encode(source.autoOrient().toColourspace('srgb').resize({
    width: dimensions.width / 2, height: dimensions.height / 2, fit: 'inside', withoutEnlargement: true,
  }), hasAlpha);
  const preview = sharp(expected, { failOn: 'error', limitInputPixels: false });
  const meta = await preview.metadata();
  const expectedPreview = await encode(preview.toColourspace('srgb').resize({
    width: meta.width / 2, height: meta.height / 2, fit: 'fill', withoutEnlargement: true,
  }), meta.hasAlpha);
  assert.equal(ref.attachmentId, imageID(expected.toString('base64')), `${label} stored object digest`);
  assert.deepEqual(ref.originalDimensions, dimensions, label);
  const hash = ref.attachmentId.slice(7);
  assert.deepEqual(await readFile(join(objects, hash.slice(0, 2), hash)), expected, `${label} stored bytes`);
  assert.equal(sent.type, 'base64', label);
  assert.deepEqual(Buffer.from(sent.data, 'base64'), expectedPreview, `${label} projected bytes`);
}

async function withManagedImageSDK(port, t, handleModel, run) {
  const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-managed-images-'));
  const objects = join(root, 'home', 'attachments', 'v1', 'objects');
  const original = port[0] === 'Original';
  const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
  const patch = join(root, 'images.yml');
  try {
    await writeFile(patch, (original ? '- id: session-log-deepseek\n  disabled: true\n' : '')
      + '- id: attachment-local\n  config: {normalizedImageMaxDimension: 48, maxImagePixels: 8192}\n'
      + imagePolicyPatch([{ id: route.model, inputModalities: ['text', 'image'], imagePixelBudget: 384 }]));
    await withModel(handleModel, async (env, requests) => {
      const client = await sdkProcess(port, planSDKEnvironment(root, env), t, ['--patch', patch]);
      try {
        await sdkOK(client, 'initialize', route);
        await run({ client, objects, original, requests, root });
        await sdkOK(client, 'shutdown');
      } finally { await client.close(); }
    }, (_request, response) => response.writeHead(404).end());
  } finally { await rm(root, { recursive: true, force: true }); }
}

async function animatedWebP(width, height) {
  const first = await sharp(Buffer.from(pngRaster(width, height, true), 'base64')).ensureAlpha().raw().toBuffer();
  const second = Buffer.from(first);
  for (let offset = 0; offset < second.length; offset += 4) second[offset] = 255 - second[offset];
  return sharp(Buffer.concat([first, second]), { raw: { width, height: height * 2, channels: 4, pageHeight: height } })
    .webp({ delay: [80, 90], loop: 0, quality: 88 }).toBuffer();
}

function invalidWebPFrames(data) {
  const frames = [];
  for (let offset = 12; offset + 8 <= data.length;) {
    const length = data.readUInt32LE(offset + 4);
    const end = offset + 8 + length + (length & 1);
    if (data.toString('ascii', offset, offset + 4) === 'ANMF') frames.push({ offset, end });
    offset = end;
  }
  assert.equal(frames.length, 2);
  const damaged = frames.map(({ offset, end }) => Buffer.from(data).fill(0, offset + 24, end));
  return [...damaged, data.subarray(0, frames[0].offset + 24)];
}

for (const port of goalPorts) {
  test(`chapter 86 ${port[0]} admits animated WebP only after decode and projects its first frame`, { timeout: 30_000 }, async t => {
    const animation = await animatedWebP(96, 64);
    const oversized = await animatedWebP(128, 80);
    const fixture = 'animated.webp';
    await withManagedImageSDK(port, t, (body, response) => {
      const tail = body.messages.at(-1).content;
      if (tail.some(block => block.type === 'text' && block.text === 'Read the synthetic animation.')) {
        return messagesToolCalls(response, [readImageCall('animation', fixture)]);
      }
      messagesAnswer(response, 'ANIMATION_READY');
    }, async ({ client, objects, original, requests, root }) => {
      const scope = { sessionId: 'admit-animation' };
      const prompt = (data, media = 'image/webp') => client.request('session/prompt', {
        ...scope, contentBlocks: [imageBlock(data.toString('base64'), media)],
      });
      for (const [index, damaged] of invalidWebPFrames(animation).entries()) {
        assert.equal((await prompt(damaged)).error?.message,
          original ? 'Unsupported or malformed image data.' : 'invalid_image', `damaged frame fixture ${index}`);
      }
      assert.equal((await prompt(oversized)).error?.message, 'Image exceeds the configured decoded-pixel limit.');
      const wrongType = await prompt(animation, 'image/png');
      assert.equal(wrongType.error?.message, 'Declared image type does not match its bytes.');
      assert.deepEqual(sdkPromptEvents(sdkEvents(client.frames, scope.sessionId)), []);
      assert.deepEqual(requests, []);
      const files = await readdir(objects, { recursive: true }).catch(error => {
        if (error.code === 'ENOENT') return [];
        throw error;
      });
      assert.equal(files.filter(path => /^[0-9a-f]{64}$/.test(basename(path))).length, 0);

      const receipt = await sdkOK(client, 'session/prompt', { ...scope,
        contentBlocks: [imageBlock(animation.toString('base64'), 'image/webp')],
      });
      await sdkOK(client, 'session/wait', scope);
      const events = sdkEvents(client.frames, scope.sessionId);
      const ref = sdkPromptEvents(events).find(event => event.data.id === receipt.messageId).data.content[0].attachment;
      assert.equal(requests.length, 1);
      await assertManagedImage(ref, imageSources(requests[0])[0], animation, objects, 'uploaded animation');
      assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');

      await writeFile(join(root, fixture), animation);
      const toolScope = { sessionId: 'read-animation' };
      await sdkOK(client, 'session/prompt', sdkPrompt(toolScope.sessionId, 'Read the synthetic animation.'));
      await sdkOK(client, 'session/wait', toolScope);
      const toolEvents = sdkEvents(client.frames, toolScope.sessionId);
      const tool = toolEvents.find(event => event.type === 'tool/result').data;
      assert.equal(tool.message.isError, false);
      const toolRef = tool.message.content.find(block => block.type === 'image').attachment;
      assert.equal(requests.length, 3);
      await assertManagedImage(toolRef, toolImages(requests[2])[0].source, animation, objects, 'tool animation');
      assert.equal(toolEvents.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
    });
  });

  test(`chapter 86 ${port[0]} applies ICC and default CMYK before resizing attachments`, { timeout: 30_000 }, async t => {
    const opaque = Buffer.from(pngRaster(96, 64), 'base64');
    const transparent = Buffer.from(pngRaster(96, 64, true), 'base64');
    const cases = [
      ['embedded-cmyk', 'image/jpeg', await sharp(opaque).toColourspace('cmyk').withIccProfile('cmyk').jpeg({ quality: 80 }).toBuffer()],
      ['default-cmyk', 'image/jpeg', await sharp(opaque).toColourspace('cmyk').jpeg({ quality: 80 }).toBuffer()],
      ['p3-webp', 'image/webp', await sharp(transparent).withIccProfile('p3').webp({ quality: 88 }).toBuffer()],
      ['p3-png8', 'image/png', await sharp(opaque).withIccProfile('p3').png().toBuffer()],
      ['p3-png16', 'image/png', await sharp(opaque).toColourspace('rgb16').withIccProfile('p3').png().toBuffer()],
    ];
    await withManagedImageSDK(port, t, (_body, response) => messagesAnswer(response, 'COLOR_READY'),
      async ({ client, objects, requests }) => {
        const receipt = await sdkOK(client, 'session/prompt', { sessionId: 'managed-color',
          contentBlocks: cases.map(([label, media, data]) => imageBlock(data.toString('base64'), media, label)),
        });
        await sdkOK(client, 'session/wait', { sessionId: 'managed-color' });
        const events = sdkEvents(client.frames, 'managed-color');
        const blocks = sdkPromptEvents(events).find(event => event.data.id === receipt.messageId).data.content;
        assert.equal(requests.length, 1);
        const sent = imageSources(requests[0]);
        assert.equal(sent.length, cases.length);
        for (const [index, [label, , data]] of cases.entries()) {
          assert.equal(blocks[index].attachment.name, label);
          await assertManagedImage(blocks[index].attachment, sent[index], data, objects, label);
        }
        assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
      });
  });
}

for (const port of goalPorts) {
  test(`chapter 85 ${port[0]} emits the original image bytes before and after request projection`, { timeout: 45_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-codec-parity-'));
    const original = port[0] === 'Original';
    const opaque = Buffer.from(pngRaster(96, 64), 'base64');
    const transparent = Buffer.from(pngRaster(96, 64, true), 'base64');
    const cases = [
      ['png', opaque], ['png-alpha', transparent],
      ['jpeg', await sharp(opaque).jpeg({ quality: 78 }).toBuffer()],
      ['jpeg-exif', await sharp(opaque).withMetadata({ orientation: 6 }).jpeg({ quality: 78 }).toBuffer()],
      ['webp', await sharp(opaque).webp({ quality: 87 }).toBuffer()],
      ['webp-alpha', await sharp(transparent).webp({ quality: 87 }).toBuffer()],
      ['gif', await sharp(opaque).gif().toBuffer()],
      ['png-16', await sharp(opaque).toColourspace('rgb16').png().toBuffer()],
    ];
    const encode = async (pipeline, alpha, limit) => {
      let smallest;
      for (const quality of [85, 75, 60]) {
        const raster = pipeline.clone();
        const candidate = await (alpha ? raster.webp({ quality, effort: 0 }) : raster.jpeg({ quality })).toBuffer();
        if (candidate.length <= limit) return candidate;
        if (!smallest || candidate.length < smallest.length) smallest = candidate;
      }
      return smallest;
    };
    try {
      for (const byteTarget of [4 * 1024 ** 2, 1]) {
        const directory = join(root, String(byteTarget));
        await mkdir(directory);
        const route = { cwd: directory, provider: 'deepseek-official', model: 'deepseek-flash' };
        const patch = join(directory, 'codec.yml');
        await writeFile(patch, (original ? '- id: session-log-deepseek\n  disabled: true\n' : '')
          + `- id: attachment-local\n  config: {normalizedImageMaxDimension: 48, normalizedImageMaxBytes: ${byteTarget}}\n`
          + imagePolicyPatch([{ id: route.model, inputModalities: ['text', 'image'], imagePixelBudget: 384, imageTargetBytes: byteTarget }]));
        await withModel((_body, response) => messagesAnswer(response, 'CODEC_READY'), async (env, requests) => {
          const process = await sdkProcess(port, planSDKEnvironment(directory, env), t, ['--patch', patch]);
          try {
            await sdkOK(process, 'initialize', route);
            for (const [label, data] of byteTarget === 1 ? cases.slice(0, 2) : cases) {
              const source = sharp(data, { failOn: 'error', limitInputPixels: false });
              const meta = await source.metadata();
              const { width, height } = meta.autoOrient;
              const normalized = source.rotate().toColourspace('srgb').resize({
                width: width / 2, height: height / 2, fit: 'inside', withoutEnlargement: true,
              });
              const expectedObject = await encode(normalized, meta.hasAlpha, byteTarget);
              const previewInput = sharp(expectedObject, { failOn: 'error', limitInputPixels: false }).toColourspace('srgb');
              const previewMeta = await previewInput.metadata();
              const expectedPreview = await encode(previewInput.resize(previewMeta.width / 2, previewMeta.height / 2, {
                fit: 'fill', withoutEnlargement: true,
              }), previewMeta.hasAlpha, byteTarget);
              const scope = { sessionId: 'codec-' + label };
              const receipt = await sdkOK(process, 'session/prompt', { ...scope,
                contentBlocks: [imageBlock(data.toString('base64'), meta.mediaType)],
              });
              await sdkOK(process, 'session/wait', scope);
              const events = sdkEvents(process.frames, scope.sessionId);
              const ref = sdkPromptEvents(events).find(event => event.data.id === receipt.messageId).data.content[0].attachment;
              assert.equal(ref.attachmentId, imageID(expectedObject.toString('base64')), `${label} stored object digest`);
              assert.deepEqual(ref.originalDimensions, { width, height }, label);
              const hash = ref.attachmentId.slice(7);
              const objects = join(directory, 'home', 'attachments', 'v1', 'objects');
              assert.ok((await readFile(join(objects, hash.slice(0, 2), hash))).equals(expectedObject), `${label} stored bytes`);
              const [sent] = imageSources(requests.at(-1));
              assert.equal(sent.type, 'base64');
              assert.ok(Buffer.from(sent.data, 'base64').equals(expectedPreview), `${label} projected bytes`);
              assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
            }
            await sdkOK(process, 'shutdown');
          } finally { await process.close(); }
        }, (_request, response) => response.writeHead(404).end());
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  test(`chapter 84 ${port[0]} writes new attachments to the default home and reads older course objects in place`,
    { timeout: 45_000 }, async t => {
      const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-default-home-'));
      const original = port[0] === 'Original';
      const previous = original ? port : ports.find(candidate => candidate !== port);
      const home = join(root, 'home');
      const journal = join(root, 'journal');
      const source = pngRaster(96, 64);
      const fresh = pngRaster(96, 64, true);
      const scope = { sessionId: 'mixed-attachments' };
      const patch = join(root, 'attachments.yml');
      const nativeObjects = join(home, 'attachments', 'v1', 'objects');
      const nativeCache = join(home, 'cache', 'attachments', 'request-images');
      const objectPath = (directory, id) => join(directory, id.slice(7, 9), id.slice(7));
      const nativeSource = objectPath(nativeObjects, imageID(source));
      const nativeFresh = objectPath(nativeObjects, imageID(fresh));
      const quoted = path => JSON.stringify(path);
      let fileRequests = 0;
      try {
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const configuration = imagePolicyPatch([{ id: route.model, inputModalities: ['text', 'image'], imagePixelBudget: 1536 }]);
        await writeFile(patch, (original ? '- id: session-log-deepseek\n  disabled: true\n' : '')
          + '- id: attachment-local\n  config: {maxImageBytes: 100000}\n' + configuration);
        await withModel((_body, response) => messagesAnswer(response, 'DEFAULT_HOME_READY'), async (env, requests) => {
          const context = { ...planSDKEnvironment(root, env), DSH_HOME: home, DSH_STORE: journal };
          let legacyRef, legacyVariant, legacyBytes, legacyMtime;
          if (!original) {
            const seed = await sdkProcess(previous, { ...context, DSH_HOME: '' }, t, ['--patch', patch]);
            try {
              await sdkOK(seed, 'initialize', route);
              const receipt = await sdkOK(seed, 'session/prompt', { ...scope, contentBlocks: [imageBlock(source)] });
              await sdkOK(seed, 'session/wait', scope);
              legacyRef = sdkPromptEvents(sdkEvents(seed.frames, scope.sessionId)).find(event => event.data.id === receipt.messageId)
                .data.content[0].attachment;
              await sdkOK(seed, 'shutdown');
            } finally { await seed.close(); }
            const legacyCache = join(journal, '.attachments', 'v1', 'request-images');
            const cacheEntries = (await readdir(legacyCache, { recursive: true })).filter(path => /^[0-9a-f]{64}$/.test(basename(path)));
            assert.equal(cacheEntries.length, 1);
            legacyVariant = join(legacyCache, cacheEntries[0]);
            legacyBytes = await readFile(legacyVariant);
            const earlier = new Date('2026-01-02T00:00:00Z');
            await utimes(legacyVariant, earlier, earlier);
            legacyMtime = (await stat(legacyVariant)).mtimeMs;
          }

          const active = await sdkProcess(port, context, t, ['--patch', patch]);
          try {
            await sdkOK(active, 'initialize', route);
            if (!original) await sdkOK(active, 'session/resume', scope);
            const receipt = await sdkOK(active, 'session/prompt', { ...scope, contentBlocks: [imageBlock(fresh)] });
            await sdkOK(active, 'session/wait', scope);
            const events = sdkEvents(active.frames, scope.sessionId);
            const ref = sdkPromptEvents(events).find(event => event.data.id === receipt.messageId).data.content[0].attachment;
            assert.equal(ref.attachmentId, imageID(fresh));
            assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
            assert.equal((await readFile(nativeFresh)).toString('base64'), fresh);
            const variants = (await readdir(nativeCache, { recursive: true })).filter(path => /^[0-9a-f]{64}$/.test(basename(path)));
            assert.equal(variants.length, 1);
            const projected = requests.at(-1);
            assert.ok(modelTexts(projected).some(text => text.includes(quoted(nativeFresh))));
            assert.equal(imageSources(projected).at(-1).data, (await readFile(join(nativeCache, variants[0]))).toString('base64'));
            await assert.rejects(stat(imageObject(journal, ref.attachmentId)), { code: 'ENOENT' });
            if (!original) {
              const legacySource = imageObject(await realpath(journal), legacyRef.attachmentId);
              assert.ok(modelTexts(projected).some(text => text.includes(quoted(legacySource))));
              assert.equal(imageSources(projected)[0].data, legacyBytes.toString('base64'));
              assert.equal((await stat(legacyVariant)).mtimeMs, legacyMtime);
              await assert.rejects(stat(nativeSource), { code: 'ENOENT' });

              await mkdir(join(nativeObjects, legacyRef.attachmentId.slice(7, 9)), { recursive: true });
              await writeFile(nativeSource, Buffer.alloc(legacyRef.bytes));
              const before = [requests.length, fileRequests];
              const broken = { sessionId: 'primary-is-corrupt' };
              await sdkOK(active, 'session/prompt', { ...broken, contentBlocks: [{ type: 'image', attachment: legacyRef }] });
              await sdkOK(active, 'session/wait', broken);
              const terminal = sdkEvents(active.frames, broken.sessionId).findLast(event => event.type === 'turn/end');
              assert.deepEqual(terminal.data.reason, { kind: 'error',
                error: { code: 'TRANSPORT', message: 'DeepSeek Messages transport failed' },
              });
              assert.deepEqual([requests.length, fileRequests], before);

              await unlink(nativeSource);
              const readded = { sessionId: 'reupload-legacy-bytes' };
              await sdkOK(active, 'session/prompt', { ...readded, contentBlocks: [imageBlock(source)] });
              await sdkOK(active, 'session/wait', readded);
              assert.equal((await readFile(nativeSource)).toString('base64'), source);
              assert.equal((await readFile(legacySource)).toString('base64'), source);
              assert.equal((await stat(legacyVariant)).mtimeMs, legacyMtime);
            }
            await sdkOK(active, 'shutdown');
          } finally { await active.close(); }
        }, (_request, response) => { fileRequests++; response.writeHead(404).end(); });
      } finally { await rm(root, { recursive: true, force: true }); }
    });
}

for (const port of goalPorts) {
  test(`chapter 83 ${port[0]} shares a configured attachment home without moving sessions or Files leases`, { timeout: 45_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-attachment-home-'));
    const original = port[0] === 'Original';
    const other = original ? port : ports.find(candidate => candidate !== port);
    const scope = { sessionId: 'external-attachments' };
    const startup = join(root, 'startup');
    const sessionDirectory = join(root, 'working');
    const home = join(root, 'harness-home');
    const journal = join(root, 'journal');
    const relative = join('custom', 'pictures');
    const displayPath = path => process.platform === 'win32' ? JSON.stringify(path).slice(1, -1) : path;
    const previewSource = pngRaster(4500, 20);
    const toolSource = pngRaster(3, 2);
    const uploads = [];
    const fsList = async directory => readdir(directory, { recursive: true }).catch(error => {
      if (error.code === 'ENOENT') return [];
      throw error;
    });
    const fixedPort = ([name, binary, args]) => [
      name, name === 'Go' ? resolve(binary) : binary, args.map(path => resolve(path)),
    ];
    const originalLogging = original ? '- id: session-log-deepseek\n  disabled: true\n' : '';
    try {
      await Promise.all([mkdir(startup), mkdir(sessionDirectory)]);
      const chosen = join(await realpath(startup), relative);
      const sources = join(chosen, 'attachments', 'v1', 'objects');
      const previews = join(chosen, 'cache', 'attachments', 'request-images');
      const lease = join(home, 'llm-deepseek', 'files-v3.json');
      const firstPatch = join(root, 'relative.yml');
      const nextPatch = join(root, 'absolute.yml');
      await writeFile(firstPatch, originalLogging + `- id: attachment-local\n  config: {dshHome: ${JSON.stringify(relative)}}\n`);
      await writeFile(nextPatch, originalLogging + `- id: attachment-local\n  config: {dshHome: ${JSON.stringify(chosen)}}\n`);
      await writeFile(join(sessionDirectory, 'fixture.png'), Buffer.from(toolSource, 'base64'));
      const previewHash = imageID(previewSource).slice(7);
      const toolHash = imageID(toolSource).slice(7);
      const expectedSource = join(sources, previewHash.slice(0, 2), previewHash);
      const expectedTool = join(sources, toolHash.slice(0, 2), toolHash);
      let requestCount = 0;
      await withModel((_body, response) => {
        if (++requestCount === 1) return messagesToolCalls(response, [readImageCall('from-working-dir', 'fixture.png')]);
        messagesAnswer(response, 'ATTACHMENT_HOME_READY');
      }, async (env, requests) => {
        const environment = { ...planSDKEnvironment(root, env), DSH_HOME: home, DSH_STORE: journal };
        const route = { cwd: sessionDirectory, provider: 'deepseek-official', model: 'deepseek-flash' };
        const first = await sdkProcess(fixedPort(port), environment, t, ['--patch', firstPatch], startup);
        let storedRef;
        try {
          await sdkOK(first, 'initialize', route);
          await sdkOK(first, 'session/prompt', { ...scope, contentBlocks: [imageBlock(previewSource, 'image/png', 'wide.png')] });
          await sdkOK(first, 'session/wait', scope);
          const events = sdkEvents(first.frames, scope.sessionId);
          storedRef = sdkPromptEvents(events)[0].data.content[0].attachment;
          assert.equal(storedRef.attachmentId, imageID(previewSource));
          const tool = events.find(event => event.type === 'tool/result').data;
          assert.equal(tool.message.isError, false);
          assert.equal(tool.message.content.at(-1).attachment.attachmentId, imageID(toolSource));
          assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
          assert.equal(requests.length, 2);
          assert.deepEqual(imageSources(requests[0]), [fileSource(1)]);
          assert.deepEqual(toolImages(requests[1]).map(block => block.source), [fileSource(2)]);
          assert.ok(modelTexts(requests[0]).some(text => text.includes(displayPath(expectedSource))));
          assert.equal((await readFile(expectedSource)).toString('base64'), previewSource);
          assert.equal((await readFile(expectedTool)).toString('base64'), toolSource);
          assert.deepEqual(await fsList(join(sessionDirectory, relative)), []);
          assert.deepEqual(await fsList(join(home, 'attachments')), []);
          assert.deepEqual(await fsList(join(home, 'cache', 'attachments')), []);
          assert.deepEqual(await fsList(join(journal, '.attachments')), []);
          assert.ok((await fsList(home)).includes(join('llm-deepseek', 'files-v3.json')));
          assert.deepEqual(await fsList(join(chosen, 'llm-deepseek')), []);
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }

        const derivedFiles = (await fsList(previews)).filter(path => /^[a-f0-9]{64}$/.test(basename(path)));
        assert.equal(derivedFiles.length, 1);
        const cached = join(previews, derivedFiles[0]);
        const preview = await readFile(cached);
        assert.equal(preview.toString('base64'), uploads[0].data);
        assert.equal(uploads[1].data, toolSource);
        const metadata = await sharp(preview).metadata();
        assert.ok(metadata.width < storedRef.width);
        const earlier = new Date('2026-01-02T00:00:00Z');
        await utimes(cached, earlier, earlier);
        const stamp = (await stat(cached)).mtimeMs;
        const indexBefore = await readFile(lease);
        const next = await sdkProcess(fixedPort(other), environment, t, ['--patch', nextPatch], sessionDirectory);
        try {
          await sdkOK(next, 'initialize', route);
          await sdkOK(next, 'session/resume', scope);
          const receipt = await sdkOK(next, 'session/prompt', { ...scope, contentBlocks: [
            { type: 'image', attachment: storedRef },
          ] });
          await sdkOK(next, 'session/wait', scope);
          const events = sdkEvents(next.frames, scope.sessionId);
          assert.deepEqual(sdkPromptEvents(events).find(event => event.data.id === receipt.messageId).data.content[0].attachment,
            storedRef);
          assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
          assert.equal(requests.length, 3);
          assert.equal(uploads.length, 2);
          assert.deepEqual(imageSources(requests[2]), [fileSource(1), fileSource(1)]);
          assert.deepEqual(toolImages(requests[2]).map(block => block.source), [fileSource(2)]);
          assert.ok(modelTexts(requests[2]).some(text => text.includes(displayPath(expectedSource))));
          assert.equal((await stat(cached)).mtimeMs, stamp);
          assert.deepEqual(await readFile(cached), preview);
          assert.deepEqual(await readFile(lease), indexBefore);
          await sdkOK(next, 'shutdown');
        } finally { await next.close(); }

        if (original) {
          const interopPatch = join(root, 'interop.yml');
          await writeFile(interopPatch, `- id: attachment-local\n  config: {dshHome: ${JSON.stringify(chosen)}}\n`);
          const returned = [];
          for (const [index, guest] of ports.entries()) {
            const data = pngRaster(5 + index, 2);
            const guestScope = { sessionId: 'course-attachment-exchange' };
            const guestEnvironment = { ...environment, DSH_STORE: join(root, 'course-journal-' + index) };
            const process = await sdkProcess(fixedPort(guest), guestEnvironment, t, ['--patch', interopPatch], sessionDirectory);
            try {
              await sdkOK(process, 'initialize', route);
              await sdkOK(process, 'session/prompt', { ...guestScope, contentBlocks: [
                { type: 'image', attachment: storedRef }, imageBlock(data),
              ] });
              await sdkOK(process, 'session/wait', guestScope);
              const events = sdkEvents(process.frames, guestScope.sessionId);
              const block = sdkPromptEvents(events)[0].data.content[1];
              assert.equal(block.attachment.attachmentId, imageID(data));
              assert.deepEqual(imageSources(requests.at(-1)), [fileSource(1), fileSource(3 + index)]);
              assert.equal(uploads.length, 3 + index);
              returned.push(block);
              await sdkOK(process, 'shutdown');
            } finally { await process.close(); }
          }
          const originalReader = await sdkProcess(fixedPort(port), environment, t, ['--patch', nextPatch], sessionDirectory);
          try {
            const target = { sessionId: 'original-attachment-exchange' };
            await sdkOK(originalReader, 'initialize', route);
            await sdkOK(originalReader, 'session/prompt', { ...target, contentBlocks: returned });
            await sdkOK(originalReader, 'session/wait', target);
            assert.equal(requests.length, 6);
            assert.deepEqual(imageSources(requests[5]), [fileSource(3), fileSource(4)]);
            assert.equal(uploads.length, 4);
            assert.equal((await stat(cached)).mtimeMs, stamp);
            await sdkOK(originalReader, 'shutdown');
          } finally { await originalReader.close(); }
        }
      }, (request, response, bytes) => acceptFile(request, response, bytes, uploads));
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  test(`chapter 82 ${port[0]} applies decoded-pixel and per-side limits before saving attachments`, { timeout: 20_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-source-dimensions-'));
    const original = port[0] === 'Original';
    const exact = imageBlock(pngRaster(3, 2));
    try {
      for (const [key, limit, over, rpcError, toolCode, toolDetail] of [
        ['maxImagePixels', 6, [3, 3], 'Image exceeds the configured decoded-pixel limit.',
          'IMAGE_TOO_MANY_PIXELS', 'the image exceeds the 6-pixel decoded-size limit'],
        ['maxImageDimension', 3, [4, 2], 'Image exceeds the configured per-side pixel limit.',
          'IMAGE_DIMENSION_TOO_LARGE', 'at least one image side exceeds the 3px limit'],
      ]) {
        const directory = join(root, key);
        await mkdir(directory);
        const patch = await planFixturePatch(directory, original);
        await appendFile(patch, `- id: attachment-local\n  config: {${key}: ${limit}}\n`);
        const data = pngRaster(...over);
        const path = join(directory, 'big.png');
        await writeFile(path, Buffer.from(data, 'base64'));
        const canonical = await realpath(path);
        let requestsSeen = 0;
        await withModel((_body, response) => {
          if (++requestsSeen === 2) return messagesToolCalls(response, [readImageCall('oversized', 'big.png')]);
          messagesAnswer(response, 'SIZE_LIMIT_READY');
        }, async (env, requests) => {
          const client = await sdkProcess(port, planSDKEnvironment(directory, env), t, ['--patch', patch]);
          try {
            const scope = { sessionId: 'source-limit' };
            await sdkOK(client, 'initialize', { cwd: directory, provider: 'deepseek-official', model: 'deepseek-flash' });
            const rejected = await client.request('session/prompt', {
              ...scope, contentBlocks: [exact, imageBlock(data, 'image/jpeg')],
            });
            assert.deepEqual(rejected.error, { code: -32603, message: rpcError });
            const plan = await sdkOK(client, 'session/query', { ...scope,
              contentBlocks: [textBlock('/plan Read the synthetic fixture'), imageBlock(data)],
            });
            assert.deepEqual(plan.execution.result, { kind: 'error', text: rpcError });
            assert.equal(requests.length, 0);
            assert.equal(sdkPromptEvents(sdkEvents(client.frames, scope.sessionId)).length, 0);
            const objects = join(directory, 'home', 'attachments', 'v1', 'objects');
            assert.deepEqual(await readdir(objects, { recursive: true }).catch(error => {
              if (error.code === 'ENOENT') return [];
              throw error;
            }), []);

            await sdkOK(client, 'session/query', { ...scope, contentBlocks: [exact] });
            await sdkOK(client, 'session/wait', scope);
            assert.equal(requests.length, 1);
            const saved = sdkPromptEvents(sdkEvents(client.frames, scope.sessionId)).at(-1).data.content[0].attachment;
            assert.deepEqual([saved.width, saved.height, saved.attachmentId], [3, 2, imageID(exact.data)]);
            assert.equal(saved.originalDimensions, undefined);
            await sdkOK(client, 'session/prompt', sdkPrompt(scope.sessionId, 'Read the oversized image.'));
            await sdkOK(client, 'session/wait', scope);
            const result = sdkEvents(client.frames, scope.sessionId).find(event => event.type === 'tool/result').data;
            assert.equal(result.error.code, toolCode);
            assert.deepEqual(result.message.content, [{ type: 'text',
              text: `Error: cannot read "${canonical}": ${toolDetail}; downscale the image and read the smaller copy`,
            }]);
            assert.equal(requests.length, 3);
            assert.deepEqual(toolImages(requests[2]), []);
            assert.deepEqual((await readdir(objects, { recursive: true })).map(name => basename(name))
              .filter(name => name.length === 64), [saved.attachmentId.slice(7)]);
            await sdkOK(client, 'shutdown');
          } finally { await client.close(); }
        }, (_request, response) => response.writeHead(404).end());
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 82 ${port[0]} normalizes stored images separately from source admission and route projection`, { timeout: 30_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-store-dimensions-'));
    const original = port[0] === 'Original';
    const other = original ? port : ports.find(candidate => candidate !== port);
    const cases = [
      { config: 'normalizedImageMaxPixels: 26', input: [10, 7], size: [6, 4], media: 'image/jpeg' },
      { config: 'normalizedImageMaxPixels: 40, normalizedImageMaxDimension: 5', input: [7, 11], size: [2, 3],
        media: 'image/webp', alpha: true, tool: true },
      { config: 'normalizedImageMaxDimension: 3', input: [6, 4], size: [3, 2], media: 'image/jpeg' },
      { config: 'normalizedImageMaxBytes: 1', input: [6, 4], size: [6, 4], media: 'image/jpeg',
        targetExceeded: true },
      { config: 'normalizedImageMaxDimension: 10000', input: [9000, 2], size: [9000, 2], media: 'image/png',
        recover: true },
    ];
    try {
      for (const [index, fixture] of cases.entries()) {
        const { config, input, size, media, alpha, tool, targetExceeded, recover } = fixture;
        const directory = join(root, String(index));
        await mkdir(directory);
        const patch = join(directory, 'limits.yml');
        const originalConfig = original ? '- id: session-log-deepseek\n  disabled: true\n' : '';
        await writeFile(patch, originalConfig + `- id: attachment-local\n  config: {${config}}\n`);
        const data = pngRaster(...input, alpha);
        const scope = { sessionId: 'normalize' };
        if (tool) await writeFile(join(directory, 'fixture.png'), Buffer.from(data, 'base64'));
        let requestsSeen = 0;
        await withModel((_body, response) => {
          if (++requestsSeen === 1 && tool) return messagesToolCalls(response, [readImageCall('normalized', 'fixture.png')]);
          messagesAnswer(response, 'NORMALIZED_READY');
        }, async (env, requests) => {
          const environment = planSDKEnvironment(directory, env);
          const route = { cwd: directory, provider: 'deepseek-official', model: 'deepseek-flash' };
          const client = await sdkProcess(port, environment, t, ['--patch', patch]);
          let saved;
          try {
            await sdkOK(client, 'initialize', route);
            const request = tool ? sdkPrompt(scope.sessionId, 'Read the synthetic transparent image.')
              : { ...scope, contentBlocks: [imageBlock(data)] };
            await sdkOK(client, 'session/prompt', request);
            await sdkOK(client, 'session/wait', scope);
            const events = sdkEvents(client.frames, scope.sessionId);
            const blocks = tool ? events.find(event => event.type === 'tool/result').data.message.content
              : sdkPromptEvents(events)[0].data.content;
            saved = blocks.find(block => block.type === 'image').attachment;
            assert.deepEqual([saved.width, saved.height, saved.mediaType], [...size, media]);
            const resized = size[0] !== input[0] || size[1] !== input[1];
            assert.deepEqual(saved.originalDimensions, resized ? { width: input[0], height: input[1] } : undefined);
            if (targetExceeded) assert.ok(saved.bytes > 1 && saved.attachmentId !== imageID(data));
            if (recover) assert.equal(saved.attachmentId, imageID(data));
            const objects = join(directory, 'home', 'attachments', 'v1', 'objects');
            const hash = saved.attachmentId.slice(7);
            const stored = await readFile(join(objects, hash.slice(0, 2), hash));
            assert.equal(createHash('sha256').update(stored).digest('hex'), hash);
            assert.equal(stored.length, saved.bytes);
            const meta = await sharp(stored).metadata();
            assert.deepEqual([meta.width, meta.height, meta.mediaType], [...size, media]);
            if (alpha) assert.equal(meta.hasAlpha, true);
            assert.equal(requests.length, tool ? 2 : 1);
            assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
            const inline = tool ? toolImages(requests.at(-1)) : imageSources(requests.at(-1));
            assert.equal(inline.length, 1);
            if (!recover) {
              const source = tool ? inline[0].source : inline[0];
              const sent = await sharp(Buffer.from(source.data, 'base64')).metadata();
              assert.deepEqual([sent.width, sent.height], size);
            }
            await sdkOK(client, 'shutdown');
          } finally { await client.close(); }

          if (recover) {
            const defaultPatch = join(directory, 'default.yml');
            await writeFile(defaultPatch, originalConfig);
            const next = await sdkProcess(other, environment, t, original ? ['--patch', defaultPatch] : []);
            try {
              await sdkOK(next, 'initialize', route);
              await sdkOK(next, 'session/resume', scope);
              const receipt = await sdkOK(next, 'session/prompt', { ...scope,
                contentBlocks: [{ type: 'image', attachment: saved }],
              });
              await sdkOK(next, 'session/wait', scope);
              const events = sdkEvents(next.frames, scope.sessionId);
              assert.deepEqual(sdkPromptEvents(events).find(event => event.data.id === receipt.messageId).data.content[0].attachment,
                saved);
              assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
              assert.equal(requests.length, 2);
              assert.equal(imageSources(requests[1]).length, 2);
              await sdkOK(next, 'shutdown');
            } finally { await next.close(); }
          }
        }, (_request, response) => response.writeHead(404).end());
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of goalPorts) {
  test(`chapter 81 ${port[0]} applies both attachment byte limits to read_image`, { timeout: 15_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-image-read-limits-'));
    const original = port[0] === 'Original';
    const exact = Buffer.from(png, 'base64');
    const over = Buffer.from(pngWithComment(1), 'base64');
    try {
      for (const [limit, spare] of [
        ['maxImageBytes', 'maxMessageImageBytes'],
        ['maxMessageImageBytes', 'maxImageBytes'],
      ]) {
        const directory = join(root, limit);
        const patch = join(directory, 'limits.yml');
        await mkdir(directory);
        await writeFile(patch, (original ? '- id: session-log-deepseek\n  disabled: true\n' : '')
          + `- id: attachment-local\n  config:\n    ${limit}: ${exact.length}\n    ${spare}: ${over.length}\n`);
        await writeFile(join(directory, 'exact.png'), exact);
        const oversized = join(directory, 'over.png');
        await writeFile(oversized, over);
        const canonical = await realpath(oversized);
        const scope = { sessionId: 'read-image-limit' };
        let requestsSeen = 0;
        await withModel((_body, response) => {
          if (++requestsSeen === 1) {
            return messagesToolCalls(response, [readImageCall('exact', 'exact.png'), readImageCall('over', 'over.png')]);
          }
          messagesAnswer(response, 'IMAGE_LIMIT_DONE');
        }, async (env, requests) => {
          const client = await sdkProcess(port, planSDKEnvironment(directory, env), t, ['--patch', patch]);
          try {
            await sdkOK(client, 'initialize', { cwd: directory, provider: 'deepseek-official', model: 'deepseek-flash' });
            await sdkOK(client, 'session/prompt', sdkPrompt(scope.sessionId, 'Read the two synthetic images.'));
            await sdkOK(client, 'session/wait', scope);
            const events = sdkEvents(client.frames, scope.sessionId);
            const [yes, no] = events.filter(event => event.type === 'tool/result').map(event => event.data);
            assert.equal(yes.message.toolCallId, 'exact');
            assert.equal(yes.message.isError, false);
            assert.equal(yes.message.content[1].attachment.attachmentId, imageID(png));
            assert.equal(no.message.toolCallId, 'over');
            assert.equal(no.message.isError, true);
            assert.equal(no.error.code, 'FS_TOO_LARGE');
            assert.deepEqual(no.message.content, [{
              type: 'text', text: `Error: cannot read "${canonical}": ${over.length} bytes exceeds the ${exact.length}-byte limit`,
            }]);
            const objects = join(directory, 'home', 'attachments', 'v1', 'objects');
            const hash = imageID(png).slice(7);
            assert.deepEqual((await readdir(objects, { recursive: true })).map(path => path.split(sep).join('/')).sort(),
              [hash.slice(0, 2), hash.slice(0, 2) + '/' + hash]);
            assert.equal(requests.length, 2);
            assert.deepEqual(toolImages(requests[1]).map(block => block.source.data), [png]);
            const toolResults = requests[1].body.messages.flatMap(message => message.content)
              .filter(block => block.type === 'tool_result');
            assert.deepEqual(toolResults.map(block => [block.tool_use_id, block.is_error]), [['exact', false], ['over', true]]);
            assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
            await sdkOK(client, 'shutdown');
          } finally { await client.close(); }
        });
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 19 ${origin[0]} to ${recovery[0]} replays a settled read_image result without reopening its source`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-read-image-'));
    const selected = join(root, 'selected');
    const scope = { sessionId: 'read-image' };
    const next = Promise.withResolvers();
    let messages = 0;
    try {
      await mkdir(selected);
      const fixture = join(selected, 'fixture-image');
      await writeFile(fixture, Buffer.from(png, 'base64'));
      const canonical = await realpath(fixture);
      await withModel((_body, response) => {
        switch (++messages) {
          case 1:
            return messagesToolCalls(response, [readImageCall('image-ok', 'fixture-image'), readImageCall('image-absent', 'absent.png')]);
          case 2:
            next.resolve(true);
            return;
          default:
            messagesAnswer(response, 'received');
        }
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const first = await sdkProcess(origin, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          await sdkOK(first, 'session/working-directory/set', { ...scope, path: 'selected' });
          await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, 'read image fixture'));
          const settled = sdkOK(first, 'session/wait', scope);
          settled.catch(() => {});
          assert.ok(await Promise.race([next.promise, settled.then(() => false)]));
          const schema = requests[0].body.tools.find(tool => tool.name === 'read_image')?.input_schema;
          assert.deepEqual(schema?.required, ['file_path']);
          assert.equal(schema.properties.file_path.type, 'string');
          const events = sdkEvents(first.frames, scope.sessionId);
          const results = events.filter(event => event.type === 'tool/result');
          assert.deepEqual(results.map(event => event.data.message.toolCallId), ['image-ok', 'image-absent']);
          const [ok, missing] = results.map(event => event.data);
          assert.deepEqual(ok.meta, { path: canonical });
          assert.match(ok.message.content[0].text, /<type>image<\/type>/);
          const ref = ok.message.content[1].attachment;
          assert.equal(ref.attachmentId, imageID(png));
          assert.equal(ref.name, 'fixture-image');
          assert.equal((await readFile(imageObject(root, ref.attachmentId))).toString('base64'), png);
          assert.equal(missing.message.isError, true);
          assert.equal(missing.error.code, 'FS_NOT_FOUND');
          assert.deepEqual(toolImages(requests[1]).map(block => block.source.data), [png]);
          const nested = requests[1].body.messages.flatMap(message => message.content).find(block => block.tool_use_id === 'image-ok');
          assert.equal(nested.is_error, false);
          assert.ok(nested.content.some(block => block.text?.includes('Normalized copy (read-only;')));
          await first.close();
          assert.deepEqual(await first.closed, [null, 'SIGKILL']);
        } finally { await first.close(); }
        await unlink(fixture);
        const second = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(second, 'initialize', route);
          await sdkOK(second, 'session/resume', scope);
          await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, 'review the image from history'));
          await sdkOK(second, 'session/wait', scope);
          assert.deepEqual(toolImages(requests[2]).map(block => block.source.data), [png]);
          assert.equal(sdkEvents(second.frames, scope.sessionId).filter(event => event.type === 'tool/call').length, 0);
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 19 ${port[0]} rejects read_image before touching the file on a text-only route`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-read-image-text-'));
    const scope = { sessionId: 'read-image-denied' };
    try {
      await withModel((body, response) => {
        if (body.messages.some(message => message.content.some(block => block.type === 'tool_result'))) {
          messagesAnswer(response, 'denied');
        } else {
          messagesToolCalls(response, [readImageCall('denied', 'missing.png'), readImageCall('bad-ext', 'missing.txt')]);
        }
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const sdk = await sdkProcess(port, config, t);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'try reading two images'));
          await sdkOK(sdk, 'session/wait', scope);
          const results = sdkEvents(sdk.frames, scope.sessionId).filter(event => event.type === 'tool/result');
          assert.deepEqual(results.map(event => event.data.error?.code), ['MODEL_DOES_NOT_SUPPORT_IMAGES', 'IMAGE_UNSUPPORTED_FORMAT']);
          assert.ok(results.every(event => event.data.message.isError && !event.data.meta));
          assert.equal(requests.length, 2);
          assert.equal(toolImages(requests[1]).length, 0);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 19 ${port[0]} offloads nested tool images and reads the normalized copy in a new occurrence`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-read-image-offload-'));
    const scope = { sessionId: 'tool-offload' };
    const uploads = [];
    let messages = 0;
    try {
      const file = join(root, 'a.png');
      const normalized = imageObject(await realpath(root), imageID(png));
      await writeFile(file, Buffer.from(png, 'base64'));
      await writeFile(join(root, 'b.webp'), Buffer.from(webp, 'base64'));
      await withModel(async (_body, response) => {
        if (++messages === 1) return messagesToolCalls(response, [readImageCall('old-tool', 'a.png'), readImageCall('new-tool', 'b.webp')]);
        if (messages === 2) {
          await unlink(file);
          return messagesToolCalls(response, [readImageCall('reopen-tool', normalized)]);
        }
        messagesAnswer(response, 'received');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY,
          DSH_MAX_IMAGES_PER_REQUEST: '1', DSH_IMAGE_OFFLOAD_COUNT_QUANTUM: '1' };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const toolResult = (request, id) => request.body.messages.flatMap(message => message.content)
          .find(block => block.type === 'tool_result' && block.tool_use_id === id);
        const sdk = await sdkProcess(port, config, t);
        try {
          await sdkOK(sdk, 'initialize', route);
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'inspect images'));
          await sdkOK(sdk, 'session/wait', scope);
          const events = sdkEvents(sdk.frames, scope.sessionId);
          const results = events.filter(event => event.type === 'tool/result');
          assert.equal(results.length, 3);
          assert.deepEqual(offloadEvents(sdk, scope).map(event => event.data), results.slice(0, 2).map(result =>
            ({ targets: [{ seq: result.seq, imageIndexes: [0] }] })));
          const old = toolResult(requests[1], 'old-tool');
          assert.ok(old.content.some(block => block.text?.startsWith(omission('a.png')) && block.text.includes(normalized)));
          assert.deepEqual(toolImages(requests[1]).map(block => block.source), [fileSource(1)]);
          assert.deepEqual(toolImages(requests[2]).map(block => block.source), [fileSource(2)]);
          assert.deepEqual(uploads.map(upload => upload.data), [webp, png]);
          assert.deepEqual(results[2].data.meta, { path: normalized });
          assert.equal(results[2].data.message.content[1].attachment.attachmentId, imageID(png));
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
        const stored = JSON.parse(await readFile(join(root, scope.sessionId, '00000001.json'), 'utf8'));
        assert.deepEqual(stored.messages.filter(message => message.role === 'tool')
          .map(message => message.tool_content_blocks[1].attachment.attachmentId), [imageID(png), imageID(webp), imageID(png)]);
        const textRoute = await sdkProcess(port, config, t);
        try {
          await sdkOK(textRoute, 'initialize', { ...route, model: 'deepseek-v4-pro' });
          await sdkOK(textRoute, 'session/resume', scope);
          await sdkOK(textRoute, 'session/prompt', sdkPrompt(scope.sessionId, 'describe the history'));
          await sdkOK(textRoute, 'session/wait', scope);
          assert.equal(toolImages(requests[3]).length, 0);
          const textOnlyPlaceholder = `[image omitted because this model accepts text only; attachment ${imageID(png).slice(0, 15)}]`;
          for (const id of ['old-tool', 'reopen-tool']) {
            const placeholders = toolResult(requests[3], id).content.filter(block => block.text?.startsWith('[image omitted'));
            assert.deepEqual(placeholders, [textBlock(textOnlyPlaceholder)]);
          }
          await sdkOK(textRoute, 'shutdown');
        } finally { await textRoute.close(); }
      }, (req, res, body) => acceptFile(req, res, body, uploads));
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const requestEvents = (sdk, scope, type) => sdkEvents(sdk.frames, scope.sessionId).filter(event => event.type === 'request/' + type);
const requestHeaders = (sdk, scope) => requestEvents(sdk, scope, 'header').map(event => event.data);
const generationControls = request => [request.body.max_tokens, request.body.thinking.type, request.body.output_config?.effort];

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 20 ${origin[0]} to ${recovery[0]} restores request headers and resolves SDK controls per route`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-request-header-'));
    const scope = { sessionId: 'headers' };
    try {
      await withModel((_body, response) => messagesAnswer(response, 'received'), async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const first = await sdkProcess(origin, config, t);
        try {
          const invalid = await first.request('initialize', { ...route, maxTokens: 0 });
          assert.match(invalid.error?.message, /maxTokens must be a positive safe integer/);
          await sdkOK(first, 'initialize', { ...route, reasoningEffort: 'low', maxTokens: 1536 });
          for (const prompt of ['first', 'second']) {
            await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, prompt));
            await sdkOK(first, 'session/wait', scope);
          }
          const headers = requestHeaders(first, scope);
          assert.deepEqual(headers.map(data => data.reason), ['initial']);
          assert.deepEqual(headers[0].header.config, { provider: route.provider, model: route.model, reasoningEffort: 'low', maxTokens: 1536 });
          assert.equal(headers[0].header.adapterDefaults, undefined);
          assert.deepEqual(headers[0].header.tools.map(tool => tool.name), requests[0].body.tools.map(tool => tool.name));
          const initial = requestEvents(first, scope, 'header')[0];
          const events = sdkEvents(first.frames, scope.sessionId);
          assert.ok(events.some(event => event.type === 'user/message' && event.seq < initial.seq));
          assert.ok(events.some(event => event.type === 'assistant/message' && event.seq > initial.seq));
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }

        const resumed = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(resumed, 'initialize', route);
          await sdkOK(resumed, 'session/resume', scope);
          assert.deepEqual(requestHeaders(resumed, scope), []);
          await sdkOK(resumed, 'session/prompt', sdkPrompt(scope.sessionId, 'same route'));
          await sdkOK(resumed, 'session/wait', scope);
          const [header] = requestHeaders(resumed, scope);
          assert.equal(header.reason, 'resume');
          assert.deepEqual(header.header.config, { provider: route.provider, model: route.model, reasoningEffort: 'low', maxTokens: 256000 });
          assert.deepEqual(header.header.adapterDefaults, { maxTokens: true });
          assert.deepEqual(requestEvents(resumed, scope, 'context'), []);
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }

        const switched = await sdkProcess(origin, config, t);
        try {
          await sdkOK(switched, 'initialize', { ...route, model: 'deepseek-flash' });
          await sdkOK(switched, 'session/resume', scope);
          await sdkOK(switched, 'session/prompt', sdkPrompt(scope.sessionId, 'new model'));
          await sdkOK(switched, 'session/wait', scope);
          const [header] = requestHeaders(switched, scope);
          assert.equal(header.reason, 'resume');
          assert.deepEqual(header.header.config, { provider: route.provider, model: 'deepseek-flash', reasoningEffort: 'high', maxTokens: 256000 });
          assert.deepEqual(header.header.adapterDefaults, { reasoningEffort: true, maxTokens: true });
          assert.deepEqual(requestEvents(switched, scope, 'context').map(event => event.data), [{
            provider: route.provider, model: 'deepseek-flash', contextWindow: 1048576, systemPromptUpdate: 'in-history',
          }]);
          assert.deepEqual(requests.map(generationControls),
            [[1536, 'enabled', 'low'], [1536, 'enabled', 'low'], [256000, 'enabled', 'low'], [256000, 'enabled', 'high']]);
          await sdkOK(switched, 'shutdown');
        } finally { await switched.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 20 ${port[0]} marks both image offload retry and compaction as new request series`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-request-series-'));
    try {
      await withModel((body, response) => messagesAnswer(response, body.max_tokens === 65536 ? nativeCompactionSummary : 'received'),
        async (env, requests) => {
          const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY,
            DSH_SDK_COMMANDS: 'compact', DSH_MAX_IMAGES_PER_REQUEST: '2', DSH_IMAGE_OFFLOAD_COUNT_QUANTUM: '1' };
          const sdk = await sdkProcess(port, config, t);
          const scope = { sessionId: 'series' };
          const delayed = { sessionId: 'first-step-after-summary' };
          const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash', reasoningEffort: 'off' };
          try {
            await sdkOK(sdk, 'initialize', route);
            await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks: [textBlock(nativeCompactionPrompt),
              ...['old.png', 'middle.png', 'latest.png'].map(name => imageBlock(png, 'image/png', name))] });
            await sdkOK(sdk, 'session/wait', scope);
            const first = requestEvents(sdk, scope, 'header');
            assert.deepEqual(first.map(event => event.data.reason), ['initial', 'series']);
            const [omitted] = offloadEvents(sdk, scope);
            assert.ok(first[0].seq < omitted.seq && omitted.seq < first[1].seq);
            assert.equal(sdkEvents(sdk.frames, scope.sessionId).filter(event => event.type === 'step/start').length, 1);
            assert.deepEqual(generationControls(requests[0]), [256000, 'disabled', undefined]);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'preserve this tail'));
            await sdkOK(sdk, 'session/wait', scope);
            const command = await commandQuery(sdk, scope.sessionId, '/compact');
            assert.equal(command.execution.result.kind, 'success');
            assert.equal(requestHeaders(sdk, scope).length, 2);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'after compact'));
            await sdkOK(sdk, 'session/wait', scope);
            assert.deepEqual(requestHeaders(sdk, scope).map(data => data.reason), ['initial', 'series', 'series']);
            assert.equal(requestEvents(sdk, scope, 'context').length, 1);
            assert.deepEqual(requests.map(request => request.body.max_tokens), [256000, 256000, 65536, 256000]);
            for (const text of [nativeCompactionPrompt, 'preserve the restart tail']) {
              await sdkOK(sdk, 'session/prompt', sdkPrompt(delayed.sessionId, text));
              await sdkOK(sdk, 'session/wait', delayed);
            }
            await sdkOK(sdk, 'shutdown');
          } finally { await sdk.close(); }
          const resumed = await sdkProcess(port, config, t);
          try {
            await sdkOK(resumed, 'initialize', route);
            await sdkOK(resumed, 'session/resume', delayed);
            assert.equal((await commandQuery(resumed, delayed.sessionId, '/compact')).execution.result.kind, 'success');
            assert.equal(requestHeaders(resumed, delayed).length, 0);
            await sdkOK(resumed, 'session/prompt', sdkPrompt(delayed.sessionId, 'first ordinary request after summary'));
            await sdkOK(resumed, 'session/wait', delayed);
            assert.deepEqual(requestHeaders(resumed, delayed).map(data => [data.reason, data.startsSeries]), [['resume', true]]);
            await sdkOK(resumed, 'shutdown');
          } finally { await resumed.close(); }
        });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const systemEvents = (sdk, scope) => sdkEvents(sdk.frames, scope.sessionId).filter(event => event.type === 'system/message');
const systemA = 'synthetic instruction A';
const systemB = 'synthetic instruction B';
const personaReplacement = 'The following replaces the earlier instructions from deployment:persona-prefix.';
const personaRemoval = 'The earlier instructions from deployment:persona-prefix no longer apply.';

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 21 ${origin[0]} to ${recovery[0]} restores system instructions and projects updates per route`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-system-prompt-'));
    const scope = { sessionId: 'system-prompt' };
    try {
      await withModel((_body, response) => messagesAnswer(response, 'received'), async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const run = async (port, persona, model, resume, prompts, inspect) => {
          const child = await sdkProcess(port, { ...config, DSH_SYSTEM_PROMPT: persona }, t);
          try {
            await sdkOK(child, 'initialize', { ...route, model });
            if (resume) await sdkOK(child, 'session/resume', scope);
            for (const text of prompts) {
              await sdkOK(child, 'session/prompt', sdkPrompt(scope.sessionId, text));
              await sdkOK(child, 'session/wait', scope);
            }
            inspect(child);
            await sdkOK(child, 'shutdown');
          } finally { await child.close(); }
        };
        await run(origin, `\uFEFF  ${systemA}\u3000`, route.model, false, ['first', 'steady'], child => {
          const events = sdkEvents(child.frames, scope.sessionId);
          const [head] = systemEvents(child, scope);
          assert.equal(systemEvents(child, scope).length, 1);
          assert.equal(head.surfaceOp, 'append');
          assert.equal(head.data.message.role, 'system');
          assert.deepEqual(head.data.message.content, [textBlock(systemA)]);
          assert.deepEqual(head.data.message.source, { kind: 'system-prompt', sections: [{
            name: 'deployment:persona-prefix', state: 'active', order: 0, contentIndex: 0,
          }] });
          assert.ok(head.seq < sdkPromptEvents(events)[0].seq);
          assert.ok(head.seq < requestEvents(child, scope, 'header')[0].seq);
          assert.deepEqual(requests.map(request => request.body.system), [systemA, systemA]);
        });
        await run(recovery, systemB, route.model, true, ['updated', 'still updated'], child => {
          const [delta] = systemEvents(child, scope);
          assert.equal(systemEvents(child, scope).length, 1);
          assert.deepEqual(delta.data.message.content, [textBlock(personaReplacement), textBlock(systemB)]);
          assert.deepEqual(delta.data.message.source.sections[0].noticeIndex, [0]);
          for (const request of requests.slice(2)) {
            assert.equal(request.body.system, systemA);
            assert.deepEqual(request.body.messages.filter(message => message.role === 'system'),
              [{ role: 'system', content: [textBlock(personaReplacement + '\n\n' + systemB)] }]);
          }
          assert.deepEqual(requests[2].body.messages.slice(-2).map(message => message.role), ['user', 'system']);
        });
        await run(origin, systemB, 'deepseek-v4-pro', true, ['switch model'], child => {
          assert.deepEqual(systemEvents(child, scope), []);
          assert.equal(requests[4].body.system, [systemA, personaReplacement, systemB].join('\n\n'));
          assert.ok(requests[4].body.messages.every(message => message.role !== 'system'));
        });
        await run(recovery, '', 'deepseek-v4-pro', true, ['clear the persona'], child => {
          const [delta] = systemEvents(child, scope);
          assert.deepEqual(delta.data.message.content, [textBlock(personaRemoval), textBlock('')]);
          assert.equal(requests[5].body.system, [systemA, personaReplacement, systemB, personaRemoval].join('\n\n'));
        });
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [port, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 21 ${port[0]} protects the system head during compaction and ${recovery[0]} rebuilds it on restart`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-system-rebuild-'));
    const scope = { sessionId: 'compacted-system' };
    try {
      await withModel((body, response) => messagesAnswer(response, body.max_tokens === 65536 ? nativeCompactionSummary : 'received'),
        async (env, requests) => {
          const config = { DSH_STORE: root, DSH_SDK_COMMANDS: 'compact',
            DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
          const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
          let head;
          const first = await sdkProcess(port, { ...config, DSH_SYSTEM_PROMPT: systemA }, t);
          try {
            await sdkOK(first, 'initialize', route);
            for (const prompt of [nativeCompactionPrompt, 'keep this tail']) {
              await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, prompt));
              await sdkOK(first, 'session/wait', scope);
            }
            head = systemEvents(first, scope)[0]?.seq;
            assert.ok(head);
            await sdkOK(first, 'shutdown');
          } finally { await first.close(); }
          const second = await sdkProcess(port, { ...config, DSH_SYSTEM_PROMPT: systemB }, t);
          try {
            await sdkOK(second, 'initialize', route);
            await sdkOK(second, 'session/resume', scope);
            await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, 'prompt after persona update'));
            await sdkOK(second, 'session/wait', scope);
            assert.equal((await commandQuery(second, scope.sessionId, '/compact')).execution.result.kind, 'success');
            const events = sdkEvents(second.frames, scope.sessionId);
            const summary = events.find(event => event.type === 'compaction/summary');
            assert.ok(!summary.data.shadowedSeqs.includes(head));
            assert.equal(requests[3].body.system, systemA);
            await sdkOK(second, 'shutdown');
          } finally { await second.close(); }
          const resumed = await sdkProcess(recovery, { ...config, DSH_SYSTEM_PROMPT: systemB }, t);
          try {
            await sdkOK(resumed, 'initialize', route);
            await sdkOK(resumed, 'session/resume', scope);
            await sdkOK(resumed, 'session/prompt', sdkPrompt(scope.sessionId, 'after system rebuild'));
            await sdkOK(resumed, 'session/wait', scope);
            const final = systemEvents(resumed, scope).at(-1);
            assert.deepEqual(final.surfaceOp, { op: 'replace', startSeq: head, endSeq: head });
            assert.deepEqual(final.sourceEventSeqs, [head]);
            assert.equal(final.data.message.source.reset, true);
            assert.deepEqual(final.data.message.content, [textBlock(systemB)]);
            assert.equal(requests[4].body.system, systemB);
            assert.ok(requests[4].body.messages.every(message => message.role !== 'system'));
            await sdkOK(resumed, 'shutdown');
          } finally { await resumed.close(); }
        });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 22 ${origin[0]} to ${recovery[0]} restores tool additions and rebuilds after removal`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-tool-updates-'));
    const toolChangesBeta = 'mid-conversation-tool-changes-2026-07-01';
    const uploads = [];
    const scope = { sessionId: 'tool-updates' };
    const changes = sdk => sdkEvents(sdk.frames, scope.sessionId).filter(event => event.type === 'developer/message');
    const declarations = request => request.body.tools.map(tool => [tool.name, tool.defer_loading]);
    const updates = request => request.body.messages.filter(message => message.role === 'system');
    try {
      await withModel((body, response) => {
        const latest = body.messages.at(-1)?.content ?? [];
        if (latest.some(block => block.text === 'remove tools')) {
          return messagesToolCalls(response, [{ type: 'tool_use', id: 'removed-tool', name: 'catalog_total', input: { quantity: 4 } }]);
        }
        messagesAnswer(response, 'received');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const run = async (port, profile, model, resume, prompts, inspect) => {
          const sdk = await sdkProcess(port, { ...config, DSH_PROFILE: profile }, t);
          try {
            await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model });
            if (resume) await sdkOK(sdk, 'session/resume', scope);
            for (const prompt of prompts) {
              await sdkOK(sdk, 'session/prompt', typeof prompt === 'string' ? sdkPrompt(scope.sessionId, prompt) : { ...scope, contentBlocks: prompt });
              await sdkOK(sdk, 'session/wait', scope);
            }
            inspect(sdk);
            await sdkOK(sdk, 'shutdown');
          } finally { await sdk.close(); }
        };
        const flash = 'deepseek-flash', pro = 'deepseek-v4-pro';
        const names = ['catalog_status', 'catalog_total', 'read_image'];
        const blocks = (type, tools) => tools.map(toolName => ({ type, toolName }));
        await run(origin, 'status-only', flash, false, ['tool baseline'], sdk => {
          assert.deepEqual(changes(sdk), []);
          assert.deepEqual(declarations(requests[0]), [[names[0], undefined]]);
        });
        await run(recovery, 'default', flash, true, ['tool addition', [textBlock('next step'), imageBlock(png, 'image/png', 'fixture.png')]], sdk => {
          const [added] = changes(sdk);
          assert.equal(changes(sdk).length, 1);
          assert.equal(added.surfaceOp, 'append');
          assert.equal(added.data.headerSeq, requestEvents(sdk, scope, 'header')[0].seq);
          assert.deepEqual(added.data.message.source, { kind: 'tool-registry' });
          assert.deepEqual(added.data.message.content, blocks('tool-addition', names.slice(1)));
          assert.deepEqual(declarations(requests[1]), [[names[0], undefined], [names[1], true], [names[2], true]]);
          const expected = [{ role: 'system', content: names.slice(1).map(name =>
            ({ type: 'tool_addition', tool: { type: 'tool_reference', name } })) }];
          assert.deepEqual(updates(requests[1]), expected);
          assert.deepEqual(updates(requests[2]), expected);
          assert.deepEqual(requests[1].body.messages.slice(-2).map(message => message.role), ['user', 'system']);
          assert.equal(requests[1].beta, toolChangesBeta);
          assert.equal(requests[2].beta, `${filesBeta},${toolChangesBeta}`);
        });
        await run(origin, 'default', pro, true, ['same registry on Pro'], sdk => {
          assert.deepEqual(changes(sdk), []);
          assert.deepEqual(declarations(requests[3]), names.map(name => [name, undefined]));
          assert.deepEqual(updates(requests[3]), []);
          assert.equal(requests[3].beta, undefined);
        });
        await run(recovery, 'status-only', flash, true, ['remove tools'], sdk => {
          const [removed] = changes(sdk);
          assert.equal(changes(sdk).length, 1);
          assert.equal(removed.data.headerSeq, undefined);
          assert.deepEqual(removed.data.message.content, blocks('tool-removal', names.slice(1)));
          assert.deepEqual(declarations(requests[4]), [[names[0], undefined]]);
          assert.deepEqual(updates(requests[4]), []);
          assert.equal(requests[4].beta, filesBeta);
          const [result] = sdkEvents(sdk.frames, scope.sessionId).filter(event => event.type === 'tool/result');
          assert.equal(result.data.message.isError, true);
          assert.equal(result.data.error.code, 'tool_denied');
          assert.ok(requests[5].body.messages.at(-1).content.some(block =>
            block.type === 'tool_result' && block.tool_use_id === 'removed-tool' && block.is_error));
        });
        await run(origin, 'default', flash, true, ['readd tools'], sdk => {
          assert.equal(changes(sdk).length, 1);
          assert.deepEqual(declarations(requests[6]), [[names[0], undefined], [names[1], true], [names[2], true]]);
          assert.equal(updates(requests[6]).length, 1);
        });
        assert.equal(uploads.length, 1);
        const log = join(root, '.sdk', scope.sessionId, 'events.jsonl');
        const rows = (await readFile(log, 'utf8')).trimEnd().split('\n').map(JSON.parse);
        const row = rows.find(entry => entry.afterUser?.[0]?.type === 'developer/message');
        row.afterUser[0].data.headerSeq = row.event.seq - 1;
        await writeFile(log, rows.map(row => JSON.stringify(row)).join('\n') + '\n');
        const corrupt = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(corrupt, 'initialize', { cwd: root, provider: 'deepseek-official', model: flash });
          assert.equal((await corrupt.request('session/resume', scope)).error?.message, 'session_corrupt');
          await sdkOK(corrupt, 'shutdown');
        } finally { await corrupt.close(); }
      }, (request, response, bytes) => acceptFile(request, response, bytes, uploads));
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 22 ${origin[0]} to ${recovery[0]} summarizes a prefix missing a pending tool activation`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-tool-summary-'));
    const scope = { sessionId: 'tool-summary' };
    try {
      await withModel((body, response) => {
        if (body.max_tokens === 65536) return messagesAnswer(response, nativeCompactionSummary);
        if (body.messages.at(-1)?.role === 'system') return response.writeHead(400).end();
        messagesAnswer(response, 'received');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY,
          DSH_SDK_COMMANDS: 'compact' };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const prompt = async (sdk, text) => {
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, text));
          await sdkOK(sdk, 'session/wait', scope);
        };
        const first = await sdkProcess(origin, { ...config, DSH_PROFILE: 'status-only' }, t);
        try {
          await sdkOK(first, 'initialize', route);
          await prompt(first, nativeCompactionPrompt);
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }
        const second = await sdkProcess(origin, { ...config, DSH_PROFILE: 'default' }, t);
        let activation;
        try {
          await sdkOK(second, 'initialize', route);
          await sdkOK(second, 'session/resume', scope);
          await prompt(second, 'provider stops after admitting the new registry');
          activation = sdkEvents(second.frames, scope.sessionId).find(event => event.type === 'developer/message');
          assert.ok(activation);
          assert.equal(requests[1].body.messages.at(-1).role, 'system');
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
        const resumed = await sdkProcess(recovery, { ...config, DSH_PROFILE: 'status-only' }, t);
        try {
          await sdkOK(resumed, 'initialize', route);
          await sdkOK(resumed, 'session/resume', scope);
          assert.equal((await commandQuery(resumed, scope.sessionId, '/compact')).execution.result.kind, 'success');
          const summary = sdkEvents(resumed.frames, scope.sessionId).find(event => event.type === 'compaction/summary');
          assert.ok(!summary.data.shadowedSeqs.includes(activation.seq));
          const auxiliary = requests[2].body;
          assert.deepEqual(auxiliary.tools.map(tool => [tool.name, tool.defer_loading]),
            [['catalog_status', undefined], ['catalog_total', undefined], ['read_image', undefined]]);
          assert.ok(auxiliary.messages.every(message => message.role !== 'system'));
          await prompt(resumed, 'continue after summary');
          assert.deepEqual(requestEvents(resumed, scope, 'header').map(event => [event.data.reason, event.data.startsSeries]), [['resume', true]]);
          assert.deepEqual(requests[3].body.tools.map(tool => tool.name), ['catalog_status']);
          assert.ok(requests[3].body.messages.every(message => message.role !== 'system'));
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 22 ${port[0]} keeps the scripted SDK prompt visible after a registry change`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-scripted-tool-update-'));
    const scope = { sessionId: 'scripted-tools' };
    try {
      for (const [profile, text] of [['status-only', 'status'], ['default', 'total 4']]) {
        const sdk = await sdkProcess(port, { DSH_STORE: root, DSH_PROFILE: profile }, t);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'scripted', model: 'fixture' });
          if (profile === 'default') await sdkOK(sdk, 'session/resume', scope);
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, text));
          await sdkOK(sdk, 'session/wait', scope);
          const events = sdkEvents(sdk.frames, scope.sessionId);
          const assistants = events.filter(event => event.type === 'assistant/message');
          assert.equal(assistants.at(-1).data.message.content[0].text, profile === 'default' ? 'total:28' : 'catalog:ok');
          assert.equal(events.filter(event => event.type === 'developer/message').length, profile === 'default' ? 1 : 0);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 23 ${origin[0]} records final usage and ${recovery[0]} replays only the settled prefix`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-usage-'));
    const scope = { sessionId: 'usage-history' };
    try {
      await withModel((body, response) => {
        const text = body.messages.at(-1)?.content.find(block => block.type === 'text')?.text;
        const capped = text === 'cap with tools' || text === 'cap without text';
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        response.end(usageSSE(capped ? 'max_tokens' : 'end_turn', { model: body.model,
          text: text === 'cap without text' ? null : 'synthetic text', invalid: text === 'invalid usage' }));
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', maxTokens: 64 };
        const rejected = { sessionId: 'invalid-usage' };
        const first = await sdkProcess(origin, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          for (const prompt of ['regular reply', 'cap with tools', 'cap without text']) {
            await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, prompt));
            await sdkOK(first, 'session/wait', scope);
          }
          const events = sdkEvents(first.frames, scope.sessionId);
          const answers = events.filter(event => event.type === 'assistant/message').map(event => event.data);
          assert.deepEqual(answers.map(answer => answer.usage), [expectedUsage, expectedUsage, expectedUsage]);
          assert.deepEqual(answers.map(answer => answer.message.content), [[textBlock('synthetic text')], [textBlock('synthetic text')], []]);
          assert.deepEqual(answers.map(answer => answer.message.source.replayState.blocks.length), [1, 1, 0]);
          assert.deepEqual(events.filter(event => event.type === 'turn/end').map(event => event.data.reason.kind),
            ['completed', 'max-tokens', 'max-tokens']);
          assert.equal(events.some(event => event.type === 'tool/call'), false);
          assert.deepEqual(requests.map(request => request.body.max_tokens), [64, 64, 64]);
          await sdkOK(first, 'session/prompt', sdkPrompt(rejected.sessionId, 'invalid usage'));
          await sdkOK(first, 'session/wait', rejected);
          const failed = sdkEvents(first.frames, rejected.sessionId);
          assert.ok(!failed.some(event => event.type === 'assistant/message'));
          assert.deepEqual(failed.find(event => event.type === 'turn/end').data.reason.error,
            { code: 'MALFORMED_RESPONSE', message: 'DeepSeek Messages stream: invalid output_tokens' });
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }
        const restored = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(restored, 'initialize', route);
          await sdkOK(restored, 'session/resume', scope);
          await sdkOK(restored, 'session/prompt', sdkPrompt(scope.sessionId, 'continue after cap'));
          await sdkOK(restored, 'session/wait', scope);
          const body = requests[4].body;
          assert.equal(body.messages.filter(message => message.role === 'assistant').flatMap(message => message.content).length, 2);
          assert.ok(body.messages.flatMap(message => message.content).every(block => block.type !== 'tool_use' && block.type !== 'tool_result'));
          await sdkOK(restored, 'shutdown');
        } finally { await restored.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 23 ${port[0]} records summary usage and keeps history when the summary is truncated`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-summary-usage-'));
    const scope = { sessionId: 'summary-usage' };
    let attempts = 0;
    try {
      await withModel((body, response) => {
        if (body.max_tokens !== 65536) return messagesAnswer(response, 'received');
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        response.end(usageSSE(++attempts === 1 ? 'max_tokens' : 'end_turn', { model: body.model, text: nativeCompactionSummary, tools: false }));
      }, async (env, requests) => {
        const sdk = await sdkProcess(port, { DSH_STORE: root, DSH_SDK_COMMANDS: 'compact',
          DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          for (const prompt of [nativeCompactionPrompt, 'keep this tail']) {
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, prompt));
            await sdkOK(sdk, 'session/wait', scope);
          }
          const events = () => sdkEvents(sdk.frames, scope.sessionId);
          assert.equal((await commandQuery(sdk, scope.sessionId, '/compact')).execution.result.kind, 'error');
          assert.ok(!events().some(event => event.type === 'compaction/summary'));
          assert.equal((await commandQuery(sdk, scope.sessionId, '/compact')).execution.result.kind, 'success');
          assert.deepEqual(events().find(event => event.type === 'compaction/summary').data.usage, expectedUsage);
          assert.deepEqual(requests[3].body.messages, requests[2].body.messages);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 23 ${port[0]} keeps max-tokens sticky when pending context adds another step`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-sticky-cap-'));
    const scope = { sessionId: 'capped-context' };
    const arrived = Promise.withResolvers(), release = Promise.withResolvers();
    let calls = 0;
    try {
      await mkdir(join(root, 'selected'));
      await withModel(async (body, response) => {
        const first = ++calls === 1;
        if (first) {
          arrived.resolve();
          await release.promise;
        }
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        response.end(usageSSE(first ? 'max_tokens' : 'end_turn', { model: body.model, text: first ? 'capped' : 'completed context' }));
      }, async env => {
        const sdk = await sdkProcess(port, { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'hold the first response'));
          await arrived.promise;
          await sdkOK(sdk, 'session/working-directory/set', { ...scope, path: 'selected' });
          release.resolve();
          await sdkOK(sdk, 'session/wait', scope);
          const events = sdkEvents(sdk.frames, scope.sessionId);
          assert.deepEqual(events.filter(event => event.type === 'assistant/message').map(({ data }) => data.message.content[0].text),
            ['capped', 'completed context']);
          assert.deepEqual(events.filter(event => event.type === 'turn/end').map(({ data }) => data.reason.kind), ['max-tokens']);
          await sdkOK(sdk, 'shutdown');
        } finally {
          release.resolve();
          await sdk.close();
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 24 ${origin[0]} persists SSE fragments and ${recovery[0]} excludes failed attempts from replay`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-assistant-stream-'));
    const scope = { sessionId: 'stream-history' };
    const phases = ['max_tokens', 'refusal', 'stream-closed', 'end_turn'];
    let request = 0;
    try {
      await withModel((body, response) => {
        const outcome = phases[request++];
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        response.end(usageSSE(outcome, { model: body.model, reasoning: outcome === 'max_tokens',
          text: outcome === 'refusal' || outcome === 'stream-closed' ? 'discard this prefix' : 'synthetic text' }));
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const sdk = await sdkProcess(origin, config, t);
        try {
          await sdkOK(sdk, 'initialize', route);
          for (const phase of phases.slice(0, -1)) {
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, phase));
            await sdkOK(sdk, 'session/wait', scope);
          }
          const events = sdkEvents(sdk.frames, scope.sessionId);
          const [success] = events.filter(event => event.type === 'assistant/message');
          assert.equal(events.filter(event => event.type === 'assistant/message').length, 1);
          const stream = success.data.stream;
          assert.deepEqual(stream.find(record => record.type === 'reasoning-chunks')?.texts, ['first ', 'thought']);
          assert.equal(stream.find(record => record.type === 'reasoning-chunks').index, 0);
          const text = stream.find(record => record.type === 'text-chunks');
          assert.deepEqual(text.texts, ['synthetic ', 'text']);
          assert.equal(text.index, 1);
          assert.ok(Number.isSafeInteger(text.time0) && text.time0 > 0);
          assert.equal(text.dt.length, 1);
          assert.ok(Number.isSafeInteger(text.dt[0]));
          assert.deepEqual(stream.filter(record => record.type === 'tool-call-chunks').map(record => [record.index, record.name, record.args]), [
            [2, 'catalog_total', ['']], [3, 'catalog_total', ['']], [3, undefined, ['{"quantity":']],
          ]);
          assert.deepEqual(stream.find(record => record.chunk?.type === 'usage').chunk.usage, expectedUsage);
          assert.equal(stream.at(-1).chunk.reason.kind, 'max-tokens');
          assert.equal(stream.at(-1).chunk.replayState.blocks.length, 4);
          assert.equal(success.data.message.source.replayState.blocks.length, 2);
          const attempts = events.filter(event => event.type === 'assistant/attempt');
          assert.equal(attempts.length, 2);
          for (const attempt of attempts) {
            assert.equal(attempt.surfaceOp, undefined);
            assert.deepEqual(attempt.data.stream.find(record => record.type === 'text-chunks').texts, ['discard ', 'this prefix']);
            assert.equal(attempt.data.stream.at(-1).chunk.reason.kind, 'error');
            assert.ok(attempt.seq < events.find(event => event.type === 'step/end' && event.data.turn === attempt.data.turn).seq);
          }
          assert.deepEqual(attempts[0].data.stream.find(record => record.chunk?.type === 'usage').chunk.usage, expectedUsage);
          assert.ok(!attempts[1].data.stream.some(record => record.chunk?.type === 'usage'));
          assert.deepEqual(events.filter(event => event.type === 'turn/end').map(event => event.data.reason.error?.code ?? event.data.reason.kind),
            ['max-tokens', 'CONTENT_REFUSED', 'STREAM_CLOSED']);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
        const resumed = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(resumed, 'initialize', route);
          await sdkOK(resumed, 'session/resume', scope);
          await sdkOK(resumed, 'session/prompt', sdkPrompt(scope.sessionId, 'inspect real replay'));
          await sdkOK(resumed, 'session/wait', scope);
          const assistants = requests[3].body.messages.filter(message => message.role === 'assistant');
          assert.deepEqual(assistants.flatMap(message => message.content).map(block => block.text ?? block.thinking), ['first thought', 'synthetic text']);
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 24 ${origin[0]} preserves the interrupted prefix for ${recovery[0]} without dispatching tools`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-interrupted-stream-'));
    const scope = { sessionId: 'interrupted-stream' };
    const sent = Promise.withResolvers();
    let calls = 0;
    try {
      await withModel((body, response) => {
        if (++calls > 1) return messagesAnswer(response, 'resumed');
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        const tool = { type: 'content_block_start', index: 9, content_block: {
          type: 'tool_use', id: 'interrupted-tool', name: 'catalog_total', input: { quantity: 4 },
        } };
        response.write(usageSSE('stream-closed', { model: body.model, text: 'keep this prefix', reasoning: true }) +
          `event: ${tool.type}\ndata: ${JSON.stringify(tool)}\n\n`, sent.resolve);
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const sdk = await sdkProcess(origin, config, t);
        try {
          await sdkOK(sdk, 'initialize', route);
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'shutdown during the response'));
          await sent.promise;
          // The original stdio profile does not acknowledge individual model fragments.
          await delay(125);
          await sdkOK(sdk, 'shutdown');
          assert.deepEqual(await sdk.closed, [0, null]);
        } finally { await sdk.close(); }
        const log = (await readFile(join(root, '.sdk', scope.sessionId, 'events.jsonl'), 'utf8')).trimEnd()
          .split('\n').map(JSON.parse).flatMap(row => [row.event, ...(row.beforeUser ?? []), ...(row.user ? [row.user] : []), ...(row.afterUser ?? [])]);
        const assistant = log.find(event => event.type === 'assistant/message');
        assert.equal(assistant.data.interrupted, true);
        assert.deepEqual(assistant.data.message.content, [
          { type: 'reasoning', text: 'first thought' }, textBlock('keep this prefix'),
        ]);
        assert.ok(assistant.data.stream.some(record => record.type === 'tool-call-chunks'));
        assert.ok(!log.some(event => event.type === 'tool/call'));
        assert.equal(log.find(event => event.type === 'turn/end').data.reason.kind, 'aborted');
        const resumed = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(resumed, 'initialize', route);
          await sdkOK(resumed, 'session/resume', scope);
          await sdkOK(resumed, 'session/prompt', sdkPrompt(scope.sessionId, 'continue with the interrupted prefix'));
          await sdkOK(resumed, 'session/wait', scope);
          const blocks = requests[1].body.messages.filter(message => message.role === 'assistant').flatMap(message => message.content);
          assert.deepEqual(blocks.map(block => block.text ?? block.thinking), ['first thought', 'keep this prefix']);
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const retryPolicyKey = '["normal",5,["EMPTY_RESPONSE","INVALID_TOOL_ARGUMENTS","RATE_LIMIT","SERVER","TIMEOUT","TRANSPORT"],500,10000,0.1]';

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 25 ${origin[0]} retries one SDK step and ${recovery[0]} restores its committed history`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-retry-'));
    const cases = new Map([
      ['recover promptly', { status: 429, type: 'rate_limit_error', after: '0.025', code: 'RATE_LIMIT', retries: 2, succeeds: true }],
      ['invalid credentials', { status: 401, type: 'authentication_error', code: 'AUTH', retries: 0 }],
      ['delay outside budget', { status: 429, type: 'rate_limit_error', after: '30', code: 'RATE_LIMIT', retries: 0 }],
      ['retry limit', { status: 503, type: 'overloaded_error', after: '0.001', code: 'SERVER', retries: 5 }],
      ['in band failure', { type: 'overloaded_error', code: 'SERVER', retries: 1, succeeds: true }],
      ['connection reset', { code: 'TRANSPORT', disconnect: true, retries: 1, succeeds: true }],
      ['stream connection reset', { code: 'TRANSPORT', disconnect: 'sse', retries: 1, succeeds: true }],
      ['context overflow', { status: 400, type: 'invalid_request_error', code: 'CONTEXT_WINDOW_EXCEEDED', retries: 0 }],
      ['balance unavailable', { status: 429, type: 'rate_limit_error', code: 'QUOTA', retries: 0 }],
    ]);
    const attempts = new Map();
    const sentinel = 'synthetic upstream echo should stay private';
    try {
      await withModel((body, response) => {
        // The auxiliary summary has its own lifetime and no ordinary retry budget.
        if (body.max_tokens === 65536) {
          response.writeHead(401, { 'Content-Type': 'application/json' });
          return response.end('{"error":{"type":"authentication_error"}}');
        }
        const prompt = body.messages.findLast(turn => turn.role === 'user')?.content.find(block => block.type === 'text')?.text;
        const spec = cases.get(prompt);
        if (!spec) return messagesAnswer(response, 'restored');
        const bodies = attempts.get(prompt) ?? [];
        bodies.push(body);
        attempts.set(prompt, bodies);
        if (spec.succeeds && bodies.length > spec.retries) return messagesAnswer(response, 'settled');
        if (spec.disconnect === 'sse') {
          response.writeHead(200, { 'Content-Type': 'text/event-stream' });
          response.write(usageSSE('stream-closed', { text: 'before reset' }), () => setTimeout(() => response.destroy(), 75));
          return;
        }
        if (spec.disconnect) return response.destroy();
        const detail = prompt === 'context overflow' ? 'maximum context window exceeded' : prompt === 'balance unavailable' ? 'insufficient balance' : '';
        const envelope = { type: 'error', error: { type: spec.type, message: `${detail} ${sentinel}` } };
        if (spec.status) {
          response.writeHead(spec.status, { 'Content-Type': 'application/json', ...(spec.after ? { 'Retry-After': spec.after } : {}) });
          return response.end(JSON.stringify(envelope));
        }
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        response.end(`event: error\ndata: ${JSON.stringify(envelope)}\n\n`);
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const first = await sdkProcess(origin, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          let index = 0;
          for (const [prompt, spec] of cases) {
            const scope = { sessionId: `failure-${index++}` };
            await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, prompt));
            await sdkOK(first, 'session/wait', scope);
            const events = sdkEvents(first.frames, scope.sessionId);
            const failures = events.filter(event => event.type === 'assistant/attempt');
            const retries = events.filter(event => event.type === 'llm/retry');
            const started = events.filter(event => event.type === 'llm/retry-started');
            assert.equal(retries.length, spec.retries);
            assert.equal(started.length, spec.retries);
            assert.equal(failures.length, spec.retries + (spec.succeeds ? 0 : 1));
            assert.equal(events.filter(event => event.type === 'step/start').length, 1);
            assert.equal(sdkPromptEvents(events).length, 1);
            assert.equal(events.filter(event => event.type === 'request/header').length, 1);
            const firstFailure = failures[0].data.stream.at(-1).chunk.reason.failure;
            assert.equal(firstFailure.code, spec.code);
            assert.equal(firstFailure.status, spec.status);
            assert.equal(firstFailure.providerRetryAfterMs, spec.after === undefined ? undefined : Number(spec.after) * 1000);
            if (spec.disconnect === 'sse') assert.deepEqual(failures[0].data.stream.find(record => record.type === 'text-chunks').texts, ['before ', 'reset']);
            for (const [i, retry] of retries.entries()) {
              assert.ok(failures[i].seq < retry.seq && retry.seq < started[i].seq);
              assert.equal(retry.data.policyKey, retryPolicyKey);
              assert.equal(retry.data.maxRetries, 5);
              assert.equal(retry.data.retryId, retries[0].data.retryId);
              assert.equal(retry.data.retry, i + 1);
              assert.deepEqual(retry.data.failure, firstFailure);
              assert.equal(started[i].data.retryId, retry.data.retryId);
              if (spec.after) assert.equal(retry.data.delayMs, Number(spec.after) * 1000);
              else assert.ok(retry.data.delayMs >= 450 && retry.data.delayMs <= 550);
            }
            assert.equal(events.find(event => event.type === 'turn/end').data.reason.kind, spec.succeeds ? 'completed' : 'error');
            if (!spec.succeeds) assert.deepEqual(events.find(event => event.type === 'turn/end').data.reason.error, firstFailure);
            assert.equal(attempts.get(prompt).length, spec.retries + 1);
            assert.ok(attempts.get(prompt).every(body => JSON.stringify(body) === JSON.stringify(attempts.get(prompt)[0])));
            assert.ok(!JSON.stringify(events).includes(sentinel));
          }
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }
        const resumed = await sdkProcess(recovery, config, t);
        try {
          const scope = { sessionId: 'failure-0' };
          await sdkOK(resumed, 'initialize', route);
          await sdkOK(resumed, 'session/resume', scope);
          await sdkOK(resumed, 'session/prompt', sdkPrompt(scope.sessionId, 'continue after recovery'));
          await sdkOK(resumed, 'session/wait', scope);
          const texts = requests.at(-1).body.messages.filter(message => message.role === 'assistant').flatMap(message => message.content);
          assert.deepEqual(texts, [textBlock('settled')]);
          await sdkOK(resumed, 'shutdown');
        } finally { await resumed.close(); }
        const log = join(root, '.sdk', 'failure-0', 'events.jsonl');
        const rows = (await readFile(log, 'utf8')).trimEnd().split('\n').map(JSON.parse);
        rows.find(row => row.event.type === 'llm/retry-started').event.data.retryId = 'mismatched-fixture';
        await writeFile(log, rows.map(row => JSON.stringify(row)).join('\n') + '\n');
        const corrupt = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(corrupt, 'initialize', route);
          assert.equal((await corrupt.request('session/resume', { sessionId: 'failure-0' })).error?.message, 'session_corrupt');
          await sdkOK(corrupt, 'shutdown');
        } finally { await corrupt.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 25 ${origin[0]} cancels backoff and ${recovery[0]} resumes without dispatching it`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-backoff-'));
    const scope = { sessionId: 'backoff' };
    let calls = 0;
    try {
      await withModel((_body, response) => {
        if (++calls > 1) return messagesAnswer(response, 'resumed');
        response.writeHead(429, { 'Content-Type': 'application/json', 'Retry-After': '5' });
        response.end('{"type":"error","error":{"type":"rate_limit_error"}}');
      }, async env => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const first = await sdkProcess(origin, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, 'stop while waiting to retry'));
          const end = Date.now() + 2000;
          while (!sdkEvents(first.frames, scope.sessionId).some(event => event.type === 'llm/retry') && Date.now() < end) await delay(10);
          assert.ok(sdkEvents(first.frames, scope.sessionId).some(event => event.type === 'llm/retry'));
          await sdkOK(first, 'shutdown');
          assert.deepEqual(await first.closed, [0, null]);
          assert.equal(calls, 1);
        } finally { await first.close(); }
        const log = await readFile(join(root, '.sdk', scope.sessionId, 'events.jsonl'), 'utf8');
        assert.ok(!log.includes('llm/retry-started'));
        assert.equal((log.trimEnd().split('\n').map(JSON.parse).at(-1)).event.data.reason.kind, 'aborted');
        const second = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(second, 'initialize', route);
          await sdkOK(second, 'session/resume', scope);
          assert.equal(calls, 1);
          await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, 'continue with a fresh input'));
          await sdkOK(second, 'session/wait', scope);
          assert.equal(calls, 2);
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

function sdkEvents(frames, session) {
  return frames.filter(frame => frame.method === 'session.event' && frame.params.sessionId === session)
    .map(frame => frame.params.event);
}

function sdkPromptEvents(events) {
  return events.filter(event => event.type === 'user/message' && event.data.source.kind === 'user');
}

const nativeCompactionPrompt = 'Preserve the public file format and check the synthetic result. '.repeat(80);
const nativeCompactionSummary = 'Preserve the public file format and check the synthetic result.';
const commandQuery = (sdk, session, text) => sdkOK(sdk, 'session/query', sdkPrompt(session, text));
const modelTexts = request => request.body.messages.flatMap(message =>
  message.content.filter(block => block.type === 'text').map(block => block.text));

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 27 ${origin[0]} compacts before step admission and ${recovery[0]} restores the result`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-pressure-'));
    const scope = { sessionId: 'pressure' };
    const tail = 'Keep this last reply.';
    const current = 'First request of the third turn.';
    try {
      for (const mode of ['estimated', 'provider usage', 'summary rejected']) {
        const seed = mode === 'provider usage' ? nativeCompactionPrompt : nativeCompactionPrompt.repeat(3);
        await withModel((body, response) => {
          const texts = modelTexts({ body });
          if (body.max_tokens === 65536) {
            if (mode === 'summary rejected') {
              response.writeHead(401, { 'Content-Type': 'application/json' });
              return response.end('{"error":{"type":"authentication_error"}}');
            }
            return messagesAnswer(response, nativeCompactionSummary);
          }
          if (texts.at(-1) === seed) return messagesAnswer(response, tail, mode === 'provider usage' ? 2800 : 1);
          return messagesAnswer(response, 'settled');
        }, async (env, requests) => {
          const config = { DSH_STORE: join(root, mode), DSH_COMPACTION_THRESHOLD_RATIO: '0.002',
            DSH_COMPACTION_RETAIN_TOKENS: '1', DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
          const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', maxTokens: 256 };
          const run = async (sdk, text) => {
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, text));
            await sdkOK(sdk, 'session/wait', scope);
          };
          const first = await sdkProcess(origin, config, t);
          try {
            await sdkOK(first, 'initialize', route);
            for (const text of ['Below the threshold.', seed, current]) await run(first, text);
            assert.deepEqual(requests.map(request => request.compact ?? false), [false, false, '1', false], mode);
            assert.ok(modelTexts(requests[2]).includes(seed));
            assert.ok(!modelTexts(requests[2]).includes(current));
            assert.ok(!modelTexts(requests[2]).includes(tail));
            const texts = modelTexts(requests[3]);
            assert.ok(texts.includes(current) && texts.includes(tail));
            assert.equal(texts.includes(nativeCompactionSummary), mode !== 'summary rejected');
            assert.equal(texts.includes(seed), mode === 'summary rejected');
            const events = sdkEvents(first.frames, scope.sessionId);
            const start = events.find(event => event.type === 'compaction/start');
            const end = events.find(event => event.type === 'compaction/end');
            const step = events.find(event => event.type === 'step/start' && event.data.turn === 3);
            const prompt = sdkPromptEvents(events).find(event => event.data.content[0].text === current);
            assert.equal(start.data.turn, 3);
            assert.ok(start.seq < end.seq && end.seq < step.seq && step.seq < prompt.seq);
            assert.equal(Boolean(end.data.error), mode === 'summary rejected');
            assert.equal(events.some(event => event.type === 'assistant/attempt'), false);
            assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
            await sdkOK(first, 'shutdown');
          } finally { await first.close(); }
          const second = await sdkProcess(recovery, config, t);
          try {
            await sdkOK(second, 'initialize', route);
            await sdkOK(second, 'session/resume', scope);
            if (mode !== 'summary rejected') {
              await run(second, 'Inspect the durable checkpoint.');
              assert.equal(requests.length, 5);
              assert.ok(modelTexts(requests[4]).includes(nativeCompactionSummary));
              assert.ok(!modelTexts(requests[4]).includes(seed));
            }
            await sdkOK(second, 'shutdown');
          } finally { await second.close(); }
        });
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 27 ${recovery[0]} checks destination pressure after ${origin[0]} and preserves a refused input`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-pressure-switch-'));
    const scope = { sessionId: 'pressure-switch' };
    const destination = 'fixture-smaller';
    const current = 'Admit this input exactly once.';
    try {
      for (const rejectsSummary of [false, true]) {
        await withModel((body, response) => {
          if (body.max_tokens === 65536 && rejectsSummary) {
            response.writeHead(401, { 'Content-Type': 'application/json' });
            return response.end('{"error":{"type":"authentication_error"}}');
          }
          return messagesAnswer(response, body.max_tokens === 65536 ? nativeCompactionSummary : 'settled');
        }, async (env, requests) => {
          const config = { DSH_STORE: join(root, String(rejectsSummary)), DSH_CONTEXT_WINDOW: '160000',
            DSH_COMPACTION_THRESHOLD_RATIO: '0.003', DSH_COMPACTION_RETAIN_TOKENS: '1',
            DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
          const old = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', maxTokens: 256 };
          const run = async (sdk, text) => {
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, text));
            await sdkOK(sdk, 'session/wait', scope);
          };
          const first = await sdkProcess(origin, config, t);
          try {
            await sdkOK(first, 'initialize', old);
            await run(first, nativeCompactionPrompt);
            await sdkOK(first, 'shutdown');
          } finally { await first.close(); }
          const second = await sdkProcess(recovery, config, t);
          try {
            await sdkOK(second, 'initialize', { ...old, model: destination });
            await sdkOK(second, 'session/resume', scope);
            await run(second, current);
            const events = sdkEvents(second.frames, scope.sessionId);
            assert.equal(requests[1].compact, '1');
            assert.equal(requests[1].body.model, old.model);
            assert.equal(requests[1].body.messages.some(message => message.content.some(block => block.text === current)), false);
            if (rejectsSummary) {
              assert.equal(requests.length, 2);
              assert.equal(events.find(event => event.type === 'turn/end').data.reason.error.code, 'MODEL_SWITCH_COMPACTION_FAILED');
              assert.equal(events.some(event => event.type === 'step/start' || event.type === 'request/header'), false);
              assert.equal(sdkPromptEvents(events).length, 0);
            } else {
              assert.equal(requests.length, 3);
              assert.equal(requests[2].body.model, destination);
              assert.ok(modelTexts(requests[2]).includes(nativeCompactionSummary));
              assert.ok(modelTexts(requests[2]).includes(current));
              const header = events.find(event => event.type === 'request/header');
              assert.equal(header.data.reason, 'resume');
              assert.equal(header.data.startsSeries, true);
            }
            await sdkOK(second, 'shutdown');
          } finally { await second.close(); }
          if (rejectsSummary) {
            const restored = await sdkProcess(origin, config, t);
            try {
              await sdkOK(restored, 'initialize', old);
              await sdkOK(restored, 'session/resume', scope);
              await run(restored, 'Wake the retained input.');
              assert.equal(requests.length, 4);
              assert.deepEqual(sdkPromptEvents(sdkEvents(restored.frames, scope.sessionId)).map(event => event.data.content[0].text),
                [current, 'Wake the retained input.']);
              assert.ok(modelTexts(requests[2]).includes(nativeCompactionPrompt));
              await sdkOK(restored, 'shutdown');
            } finally { await restored.close(); }
          }
        });
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 27 ${origin[0]} keeps the tool pair intact when pressure compacts before step two`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-pressure-tool-pair-'));
    const scope = { sessionId: 'pressure-tool-pair' };
    const seed = nativeCompactionPrompt.repeat(3);
    const call = { type: 'tool_use', id: 'pressure-tool', name: 'catalog_total', input: { quantity: 3 } };
    try {
      await withModel((body, response) => {
        if (body.max_tokens === 65536) return messagesAnswer(response, nativeCompactionSummary);
        if (modelTexts({ body }).includes(seed)) return messagesToolCalls(response, [call]);
        return messagesAnswer(response, 'settled');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DSH_COMPACTION_THRESHOLD_RATIO: '0.002', DSH_COMPACTION_RETAIN_TOKENS: '1',
          DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', maxTokens: 256 };
        const sdk = await sdkProcess(origin, config, t);
        try {
          await sdkOK(sdk, 'initialize', route);
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, seed));
          await sdkOK(sdk, 'session/wait', scope);
          assert.deepEqual(requests.map(request => request.compact ?? false), [false, '1', false]);
          const summaryBlocks = requests[1].body.messages.flatMap(message => message.content);
          assert.equal(summaryBlocks.some(block => block.type === 'tool_use' || block.type === 'tool_result'), false);
          const continued = requests[2].body.messages.flatMap(message => message.content);
          assert.deepEqual(continued.filter(block => block.type === 'tool_use'), [call]);
          const results = continued.filter(block => block.type === 'tool_result');
          assert.equal(results.length, 1);
          assert.equal(results[0].tool_use_id, call.id);
          assert.ok(modelTexts(requests[2]).includes(nativeCompactionSummary));
          assert.ok(!modelTexts(requests[2]).includes(seed));
          const events = sdkEvents(sdk.frames, scope.sessionId);
          const finish = events.find(event => event.type === 'step/end' && event.data.step === 1);
          const start = events.find(event => event.type === 'compaction/start');
          const resumed = events.find(event => event.type === 'step/start' && event.data.step === 2);
          assert.ok(finish.seq < start.seq && start.seq < resumed.seq);
          assert.equal(events.filter(event => event.type === 'tool/call').length, 1);
          assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
          await sdkOK(sdk, 'shutdown');
          const draft = JSON.parse(await readFile(join(root, scope.sessionId, '00000001.json'), 'utf8'));
          assert.equal(draft.messages[0].content, seed);
          assert.ok(draft.messages.some(message => message.role === 'tool' && message.tool_call_id === call.id));
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

test('chapter 39 TypeScript measures raw provider records and invalidates a changed request header', async () => {
  const { assistantStreamTokens } = await import('../dist/ts/sdk-assistant-stream-price.js');
  const { buildSDKSurface, requestTokenEstimator } = await import('../dist/ts/sdk-compact.js');
  const { measurePressure } = await import('../dist/ts/sdk-pressure.js');
  for (const fixture of await requestMeasurements()) {
    const rows = measurementEvents(fixture).map((event, i) => ({ event: { seq: i + 1, time: i + 1, ...event } }));
    const nodes = buildSDKSurface(rows).nodes;
    const price = requestTokenEstimator(measurementHeader.config.provider, '', undefined);
    assert.equal(assistantStreamTokens(fixture.stream), fixture.streamTokens, fixture.name);
    assert.equal(measurePressure(rows, measurementHeader, nodes, price), fixture.totalTokens, fixture.name);
    const override = { config: { ...measurementHeader.config, maxTokens: 1024 } };
    assert.equal(measurePressure(rows, override, nodes, price), fixture.surfaceTokens, fixture.name);
  }
});

for (const [writer, reader] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 39 ${reader[0]} triggers compaction from the ${writer[0]} provider stream before admitting input`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-pressure-anchor-'));
    const incoming = 'Admit this prompt after checking the retained history.';
    const durable = 'abcdefghijklm';
    const scope = { sessionId: 'measure-anchor' };
    try {
      for (const rewritten of [true, false]) {
        await withModel((body, response) => {
          if (body.max_tokens === 65536) return messagesAnswer(response, nativeCompactionSummary);
          if (modelTexts({ body }).at(-1) === incoming) return messagesAnswer(response, 'settled');
          return messagesAnswer(response, durable, 2094);
        }, async (env, requests) => {
          const store = join(root, rewritten ? 'rewritten' : 'control');
          const config = { DSH_STORE: store, DSH_COMPACTION_THRESHOLD_RATIO: '0.002', DSH_COMPACTION_RETAIN_TOKENS: '1',
            DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
          const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', maxTokens: 256 };
          const first = await sdkProcess(writer, config, t);
          try {
            await sdkOK(first, 'initialize', route);
            await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, nativeCompactionPrompt));
            await sdkOK(first, 'session/wait', scope);
            await sdkOK(first, 'shutdown');
          } finally { await first.close(); }

          const log = join(store, '.sdk', scope.sessionId, 'events.jsonl');
          const rows = (await readFile(log, 'utf8')).trimEnd().split('\n').map(JSON.parse);
          const assistant = rows.findLast(row => row.event.type === 'assistant/message').event.data;
          assert.equal(assistant.usage.totalTokens, 2095);
          assert.equal(assistant.message.content[0].text, durable);
          if (rewritten) {
            const close = assistant.stream.find(record => record.chunk?.type === 'block-end');
            assert.ok(close);
            close.chunk.block.text = 'abcd';
            const run = assistant.stream.find(record => record.type === 'text-chunks');
            run.texts = ['ab', 'cd'];
            run.dt = [1];
            await writeFile(log, rows.map(row => JSON.stringify(row)).join('\n') + '\n');
          }

          const resumed = await sdkProcess(reader, config, t);
          try {
            await sdkOK(resumed, 'initialize', route);
            await sdkOK(resumed, 'session/resume', scope);
            await sdkOK(resumed, 'session/prompt', sdkPrompt(scope.sessionId, incoming));
            await sdkOK(resumed, 'session/wait', scope);
            assert.deepEqual(requests.map(request => request.compact ?? false), rewritten ? [false, '1', false] : [false, false]);
            const events = sdkEvents(resumed.frames, scope.sessionId);
            if (rewritten) {
              assert.ok(events.find(event => event.type === 'compaction/end').seq <
                events.find(event => event.type === 'step/start' && event.data.turn === 2).seq);
              assert.ok(!modelTexts(requests[1]).includes(incoming));
              assert.ok(modelTexts(requests.at(-1)).includes(nativeCompactionSummary));
            }
            assert.ok(modelTexts(requests.at(-1)).includes(durable));
            assert.ok(modelTexts(requests.at(-1)).includes(incoming));
            await sdkOK(resumed, 'shutdown');
          } finally { await resumed.close(); }
        });
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

function messagesOverflow(response) {
  response.writeHead(400, { 'Content-Type': 'application/json' });
  response.end('{"error":{"type":"invalid_request_error","code":"context_length_exceeded","message":"maximum context window exceeded"}}');
}

test('chapter 29 TypeScript matches the fixed DeepSeek geometry and token examples', async () => {
  const { requestImageDimensions, visionImageTokens } = await import('../dist/ts/request-image.js');
  const examples = JSON.parse(await readFile(new URL('./request-image-geometry.json', import.meta.url), 'utf8'));
  for (const example of examples) {
    const target = requestImageDimensions(example.source);
    assert.deepEqual(target, example.target);
    assert.equal(visionImageTokens(target), example.tokens);
  }
});

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 29 ${origin[0]} prices image occurrences by the model-bound representation`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-image-pressure-'));
    const scope = { sessionId: 'image-pressure' };
    try {
      for (const [mode, vision, maxImages] of [['vision', true, 600], ['text', false, 600], ['offloaded', true, 1]]) {
        await withModel((body, response) => messagesAnswer(response, body.max_tokens === 65536 ? nativeCompactionSummary : 'settled'),
          async (env, requests) => {
            const config = { DSH_STORE: join(root, mode), DSH_COMPACTION_THRESHOLD_RATIO: mode === 'offloaded' ? '0.0015' : '0.0009',
              DSH_COMPACTION_RETAIN_TOKENS: '1',
              DSH_MAX_IMAGES_PER_REQUEST: String(maxImages), DSH_IMAGE_OFFLOAD_COUNT_QUANTUM: '1',
              DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
            const route = { cwd: root, provider: 'deepseek-official', model: vision ? 'deepseek-flash' : 'deepseek-v4-pro', maxTokens: 256 };
            const first = await sdkProcess(origin, config, t);
            try {
              await sdkOK(first, 'initialize', route);
              await sdkOK(first, 'session/prompt', { ...scope, contentBlocks: [textBlock('Keep six synthetic images.'),
                ...Array.from({ length: 6 }, (_, index) => imageBlock(png, 'image/png', `synthetic-${index}.png`)),
              ] });
              await sdkOK(first, 'session/wait', scope);
              await sdkOK(first, 'shutdown');
            } finally { await first.close(); }
            const second = await sdkProcess(recovery, config, t);
            try {
              await sdkOK(second, 'initialize', route);
              await sdkOK(second, 'session/resume', scope);
              await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, 'Inspect image pressure.'));
              await sdkOK(second, 'session/wait', scope);
              const events = sdkEvents(second.frames, scope.sessionId);
              assert.deepEqual(requests.map(request => [request.compact ?? false, imageSources(request).length]),
                mode === 'vision' ? [[false, 6], ['1', 6], [false, 0]] : vision ? [[false, 1], [false, 1]] : [[false, 0], [false, 0]], mode);
              const summary = events.find(event => event.type === 'compaction/summary');
              assert.equal(Boolean(summary), mode === 'vision');
              if (summary) {
                assert.ok(summary.seq < events.find(event => event.type === 'step/start').seq);
                assert.ok(modelTexts(requests.at(-1)).includes(nativeCompactionSummary));
              }
              await sdkOK(second, 'shutdown');
            } finally { await second.close(); }
          }, (_request, response) => response.writeHead(405).end());
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 29 ${origin[0]} projects exact Files dimensions and ${recovery[0]} can inline from the original reference`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-request-raster-'));
    const scope = { sessionId: 'request-raster' };
    const source = [pngRaster(1224, 1429), pngRaster(1224, 1429, true)];
    const uploads = [];
    let inline = false;
    try {
      await withModel((_body, response) => messagesAnswer(response, 'settled'), async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const first = await sdkProcess(origin, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          const receipt = await sdkOK(first, 'session/prompt', { ...scope, contentBlocks: [textBlock('Keep resolution evidence.'),
            ...source.map((data, index) => imageBlock(data, 'image/png', `synthetic-${index}.png`)),
          ] });
          await sdkOK(first, 'session/wait', scope);
          const event = sdkEvents(first.frames, scope.sessionId).find(event => event.type === 'user/message' && event.data.id === receipt.messageId);
          assert.deepEqual(event.data.content.slice(1).map(block => [block.attachment.attachmentId, block.attachment.width, block.attachment.height]),
            source.map(data => [imageID(data), 1224, 1429]));
          const projected = await Promise.all(uploads.map(upload => sharp(Buffer.from(upload.data, 'base64')).metadata()));
          assert.equal(projected.length, 2);
          assert.deepEqual(projected.map(item => [item.width, item.height, item.format, item.hasAlpha]).sort(),
            [[1187, 1386, 'jpeg', false], [1187, 1386, 'webp', true]].sort());
          assert.ok(modelTexts(requests[0]).filter(text => text.startsWith('Image ')).every(text =>
            text.includes('request preview 1187x1386px') && text.includes('(1224x1429px, image/png)')));
          assert.equal(imageSources(requests[0]).filter(source => source.type === 'file').length, 2);
          await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, 'Reuse the projected Files.'));
          await sdkOK(first, 'session/wait', scope);
          assert.equal(uploads.length, 2);
          assert.deepEqual(imageSources(requests[1]), imageSources(requests[0]));
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }
        inline = true;
        const second = await sdkProcess(recovery, { ...config, DEEPSEEK_API_KEY: 'isolated-files-cache-fixture' }, t);
        try {
          await sdkOK(second, 'initialize', route);
          await sdkOK(second, 'session/resume', scope);
          await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, 'Inspect the same attachments.'));
          await sdkOK(second, 'session/wait', scope);
          const facts = await Promise.all(imageSources(requests.at(-1)).map(async part => {
            const meta = await sharp(Buffer.from(part.data, 'base64')).metadata();
            return [part.type, meta.width, meta.height, meta.format, meta.hasAlpha];
          }));
          assert.deepEqual(facts, [['base64', 1187, 1386, 'jpeg', false], ['base64', 1187, 1386, 'webp', true]]);
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
      }, async (request, response, body) => {
        if (inline) return response.writeHead(405).end();
        await acceptFile(request, response, body, uploads);
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

async function requestVariants(root) {
  const directory = join(root, '.attachments', 'v1', 'request-images');
  const entries = await readdir(directory, { recursive: true, withFileTypes: true }).catch(error => {
    if (error.code === 'ENOENT') return [];
    throw error;
  });
  return entries.filter(entry => entry.isFile() && /^[a-f0-9]{64}$/.test(entry.name))
    .map(entry => join(entry.parentPath, entry.name)).sort();
}

async function variantSnapshot(paths) {
  return Promise.all(paths.map(async path => {
    const info = await stat(path, { bigint: true });
    return { id: imageID(await readFile(path)), ino: info.ino, modified: info.mtimeNs };
  }));
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 30 ${origin[0]} to ${recovery[0]} reuses request variants after restart and repairs a corrupt one`, { timeout: 40_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-image-variants-'));
    const scope = { sessionId: 'cached-variants' };
    const source = [pngRaster(1224, 1429), pngRaster(1224, 1429, true), png];
    const uploads = [];
    let inline = false;
    try {
      await withModel((_body, response) => messagesAnswer(response, 'settled'), async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        const first = await sdkProcess(origin, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          await sdkOK(first, 'session/prompt', { ...scope, contentBlocks: source.map(data => imageBlock(data, 'image/png')) });
          await sdkOK(first, 'session/wait', scope);
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }
        const paths = await requestVariants(root);
        assert.deepEqual(paths.map(path => basename(path)), requestVariantKeys,
          'the two transformed images need persistent policy keys and the tiny PNG needs no variant');
        const initial = await variantSnapshot(paths);
        assert.equal(uploads.length, 3);
        const rasterUploads = uploads.filter(upload => upload.type !== 'image/png');
        assert.deepEqual(initial.map(entry => entry.id).sort(), rasterUploads.map(upload => imageID(upload.data)).sort());
        assert.equal(uploads.find(upload => upload.type === 'image/png')?.data, png);

        const follow = async (config, body) => {
          const sdk = await sdkProcess(recovery, config, t);
          try {
            await sdkOK(sdk, 'initialize', route);
            await sdkOK(sdk, 'session/resume', scope);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'Inspect previous attachments.'));
            await sdkOK(sdk, 'session/wait', scope);
            await body(sdk);
            await sdkOK(sdk, 'shutdown');
          } finally { await sdk.close(); }
        };
        await follow(config, async () => {
          assert.equal(uploads.length, 3);
          assert.deepEqual(imageSources(requests[1]), imageSources(requests[0]));
          assert.deepEqual(await variantSnapshot(paths), initial);
        });

        const jpegUpload = rasterUploads.find(upload => upload.type === 'image/jpeg');
        const damaged = initial.findIndex(entry => entry.id === imageID(jpegUpload.data));
        const healthy = 1 - damaged;
        const invalid = recovery[0] === 'Go' ? await sharp({
          create: { width: 32, height: 32, channels: 3, background: '#0062bb' },
        }).toColourspace('cmyk').jpeg().toBuffer() : 'synthetic invalid cache entry';
        await writeFile(paths[damaged], invalid);
        inline = true;
        await follow({ ...config, DEEPSEEK_API_KEY: 'isolated-files-cache-fixture' }, async sdk => {
          const sent = imageSources(requests[2]);
          assert.deepEqual(sent.map(block => [block.type, block.media_type]),
            [['base64', 'image/jpeg'], ['base64', 'image/webp'], ['base64', 'image/png']]);
          const repaired = await variantSnapshot(paths);
          assert.deepEqual(repaired.map(entry => entry.id).sort(), sent.slice(0, 2).map(block => imageID(block.data)).sort());
          assert.deepEqual(repaired[healthy], initial[healthy], 'repair only the damaged cache entry');
          assert.notEqual(repaired[damaged].ino, initial[damaged].ino, 'repair must replace the file atomically');

          const original = imageObject(root, imageID(source[0]));
          await unlink(original);
          await writeFile(original, Buffer.alloc(Buffer.from(source[0], 'base64').length));
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'Verify the original even with a warm cache.'));
          await sdkOK(sdk, 'session/wait', scope);
          const finish = sdkEvents(sdk.frames, scope.sessionId).findLast(event => event.type === 'turn/end');
          assert.deepEqual(finish.data.reason.error, { code: 'TRANSPORT', message: 'DeepSeek Messages transport failed' });
          assert.equal(requests.length, 3);
        });
      }, async (request, response, body) => {
        if (inline) return response.writeHead(405).end();
        await acceptFile(request, response, body, uploads);
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

test('chapter 30 concurrent Go and TypeScript sessions agree on the first published variant', deadline, async t => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-image-variant-race-'));
  const uploads = [];
  try {
    await withModel((_body, response) => messagesAnswer(response, 'settled'), async (env, requests) => {
      const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
      const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
      const data = pngRaster(1224, 1429, true);
      await Promise.all(ports.map(async port => {
        const sdk = await sdkProcess(port, config, t);
        const sessionId = port[0].toLowerCase();
        try {
          await sdkOK(sdk, 'initialize', route);
          await sdkOK(sdk, 'session/prompt', { sessionId, contentBlocks: [imageBlock(data, 'image/png')] });
          await sdkOK(sdk, 'session/wait', { sessionId });
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      }));
      assert.equal(uploads.length, 1, 'both sessions must use the same bytes and Files lease');
      assert.deepEqual(requests.map(imageSources), [[fileSource(1)], [fileSource(1)]]);
      const cached = await variantSnapshot(await requestVariants(root));
      assert.deepEqual(cached.map(entry => entry.id), [imageID(uploads[0].data)]);
    }, (request, response, body) => acceptFile(request, response, body, uploads));
  } finally { await rm(root, { recursive: true, force: true }); }
});

for (const [start, origin] of ports.entries()) {
  test(`chapter 32 ${origin[0]} starts a six-route comparison of image policy and Files leases`, { timeout: 20_000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-model-image-policy-'));
    const scope = { sessionId: 'model-policies' };
    const patch = join(root, 'model-policy.yml');
    const image = pngRaster(1224, 1429);
    const imageHash = imageID(image).slice(7);
    const uploads = [];
    let reject;
    try {
      await writeFile(patch, imagePolicyPatch());
      await withModel((body, response) => {
        const used = imageSources({ body });
        if (reject && used.some(source => source.file_id === reject)) return rejectFileId(response, reject);
        return messagesAnswer(response, 'settled');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const prompt = async (index, model, first = false) => {
          const sdk = await sdkProcess(ports[(start + index) % ports.length], config, t, ['--patch', patch]);
          try {
            await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model });
            if (!first) await sdkOK(sdk, 'session/resume', scope);
            const contentBlocks = first ? [imageBlock(image, 'image/png', 'source.png')] : [textBlock('Read the existing source image.')];
            await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks });
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(sdkEvents(sdk.frames, scope.sessionId).findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
            await sdkOK(sdk, 'shutdown');
          } finally { await sdk.close(); }
        };
        for (const [index, route] of imagePolicyRoutes.entries()) {
          await prompt(index, route.id, index === 0);
          const request = requests[index];
          assert.equal(request.body.model, route.id);
          assert.deepEqual(imageSources(request), [fileSource(route.variants)]);
          const upload = uploads[route.variants - 1];
          const raster = await sharp(Buffer.from(upload.data, 'base64')).metadata();
          assert.deepEqual([raster.width, raster.height, raster.format], [...route.dimensions, 'jpeg']);
          const variants = await requestVariants(root);
          assert.deepEqual(variants.map(path => basename(path)), imagePolicyVariantKeys.slice(0, route.variants).sort());
          const key = imagePolicyVariantKeys[route.variants - 1];
          assert.equal(upload.filename, `dsh-${imageHash.slice(0, 16)}-${key.slice(0, 8)}.jpeg`);
        }
        assert.equal(uploads.length, 5);
        assert.equal(uploads[1].data, uploads[4].data, 'same encoder and quality produce equal bytes');
        assert.notEqual(uploads[1].filename, uploads[4].filename, 'different policies must retain distinct Files identities');
        assert.ok(Buffer.from(uploads[3].data, 'base64').length > 1, 'an unattainable soft target still produces a valid variant');

        reject = uploads[1].id;
        await prompt(6, 'synthetic-same-area');
        assert.deepEqual(requests.slice(6).map(imageSources), [[fileSource(2)], [fileSource(6)]]);
        await prompt(7, 'synthetic-larger-soft-target');
        assert.deepEqual(imageSources(requests.at(-1)), [fileSource(5)]);
        assert.equal(uploads.length, 6);
      }, (request, response, body) => acceptFile(request, response, body, uploads));
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 32 ${origin[0]} prices the selected model's actual raster dimensions`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-model-policy-pressure-'));
    const scope = { sessionId: 'model-policy-pressure' };
    const image = pngRaster(1224, 1429);
    const patch = join(root, 'model-policy.yml');
    try {
      await writeFile(patch, imagePolicyPatch(imagePressureRoutes));
      for (const [index, { id: model }] of imagePressureRoutes.entries()) {
        const summarize = index === 0;
        await withModel((body, response) => messagesAnswer(response, body.max_tokens === 65536 ? nativeCompactionSummary : 'settled'),
          async (env, requests) => {
            const config = { DSH_STORE: join(root, model), DSH_COMPACTION_THRESHOLD_RATIO: '0.003', DSH_COMPACTION_RETAIN_TOKENS: '1',
              DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
            const sdk = await sdkProcess(origin, config, t, ['--patch', patch]);
            try {
              await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model, maxTokens: 256 });
              await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks: [textBlock('Review these four occurrences.'),
                ...Array.from({ length: 4 }, (_, index) => imageBlock(image, 'image/png', `source-${index}.png`)),
              ] });
              await sdkOK(sdk, 'session/wait', scope);
              await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'Estimate this route.'));
              await sdkOK(sdk, 'session/wait', scope);
              const events = sdkEvents(sdk.frames, scope.sessionId);
              assert.equal(events.find(event => event.type === 'request/context').data.contextWindow, 1_048_576);
              assert.equal(events.some(event => event.type === 'compaction/summary'), summarize);
              assert.deepEqual(requests.map(request => [request.compact ?? false, imageSources(request).length]),
                summarize ? [[false, 4], ['1', 4], [false, 0]] : [[false, 4], [false, 4]]);
              await sdkOK(sdk, 'shutdown');
            } finally { await sdk.close(); }
          }, (_request, response) => response.writeHead(405).end());
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 32 ${origin[0]} rejects invalid YAML model image policies at startup`, deadline, async () => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-model-policy-invalid-'));
    const patch = join(root, 'policy.yml');
    try {
      const malformed = [
        [{ id: 'text', inputModalities: ['text'], imagePixelBudget: 'low' }],
        [{ id: 'fractional', imagePixelBudget: 1.5 }],
        [{ id: 'impossible', imageTargetBytes: 33554433 }],
        [{ id: 'duplicate' }, { id: 'duplicate' }],
      ].map(routes => imagePolicyPatch(routes));
      malformed.push(imagePolicyPatch().replace('imagePixelBudget', 'ImagePixelBudget'),
        imagePolicyPatch().replace('models:', 'models: []\n    models:'));
      for (const source of malformed) {
        await writeFile(patch, source);
        const [_, binary, base] = origin;
        const result = spawnSync(binary, [...base, '--profile', 'sdk-minimal', '--patch', patch],
          { env: environment({ DSH_STORE: root }), input: '', encoding: 'utf8', timeout: 5000 });
        assert.equal(result.status, 1);
        assert.equal(result.stderr.trim(), 'invalid_config');
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 33 ${origin[0]} reclaims the oldest owned Files lease and ${recovery[0]} resumes it`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-file-quota-'));
    const patch = join(root, 'files-policy.yml');
    const scope = { sessionId: 'quota-recovery' };
    const quota = quotaFilesFixture();
    const operations = ['upload', 'first page', 'second page', 'delete oldest owned', 'upload'];
    try {
      await writeFile(patch, '- id: llm-deepseek\n  config:\n    fileQuotaCleanupBatch: 1\n');
      await withModel((_body, response) => messagesAnswer(response, 'settled'), async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
        for (const [index, port] of [origin, recovery].entries()) {
          const sdk = await sdkProcess(port, config, t, ['--patch', patch]);
          try {
            await sdkOK(sdk, 'initialize', route);
            if (index) await sdkOK(sdk, 'session/resume', scope);
            const contentBlocks = index ? [textBlock('Retain the image from last time.')] : [imageBlock(png, 'image/png', 'quota.png')];
            await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks });
            await sdkOK(sdk, 'session/wait', scope);
            assert.deepEqual(quota.operations, operations);
            assert.deepEqual(imageSources(requests[index]), [fileSource(1)]);
            assert.equal(sdkEvents(sdk.frames, scope.sessionId).findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
            await sdkOK(sdk, 'shutdown');
          } finally { await sdk.close(); }
        }
      }, quota.handle);
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 33 ${origin[0]} shares cleanup between overlapping upload quota failures`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-file-quota-overlap-'));
    const patch = join(root, 'quota.yml');
    const quota = quotaFilesFixture({ rejectedUploads: 2 });
    try {
      await writeFile(patch, '- id: llm-deepseek\n  config:\n    fileQuotaCleanupBatch: 2\n');
      await withModel((_body, response) => messagesAnswer(response, 'settled'), async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const sdk = await sdkProcess(origin, config, t, ['--patch', patch]);
        try {
          const scope = { sessionId: 'overlapping-quota' };
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' });
          await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks: [imageBlock(png), imageBlock(pngRaster(2, 2))] });
          await sdkOK(sdk, 'session/wait', scope);
          assert.deepEqual(quota.operations, ['upload', 'upload', 'first page', 'second page',
            'delete oldest owned', 'delete next owned', 'upload', 'upload']);
          assert.equal(requests.length, 1);
          assert.deepEqual(imageSources(requests[0]).map(source => source.file_id).sort(), ['file-fixture-1', 'file-fixture-2']);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      }, quota.handle);
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 33 ${origin[0]} falls back inline at each quota cleanup boundary`, { timeout: 15000 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-file-quota-fallback-'));
    const patch = join(root, 'quota.yml');
    const cases = [
      { name: 'disabled', expected: ['upload'] },
      { name: 'foreign', inventory: 'foreign', expected: ['upload', 'first page'] },
      { name: 'malformed', inventory: 'malformed', expected: ['upload', 'first page', 'second page'] },
      { name: 'repeated', expected: ['upload', 'first page', 'second page', 'delete oldest owned', 'upload'] },
    ];
    try {
      await writeFile(patch, '- id: llm-deepseek\n  config:\n    fileQuotaCleanupBatch: 1\n');
      for (const { name, inventory, expected } of cases) {
        const quota = quotaFilesFixture({ inventory, sticky: true });
        await withModel((_body, response) => messagesAnswer(response, 'settled'), async (env, requests) => {
          const config = { DSH_STORE: join(root, name), DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
          const sdk = await sdkProcess(origin, config, t, name === 'disabled' ? [] : ['--patch', patch]);
          try {
            const scope = { sessionId: 'fallback' };
            await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' });
            await sdkOK(sdk, 'session/prompt', { ...scope, contentBlocks: [imageBlock(png)] });
            await sdkOK(sdk, 'session/wait', scope);
            assert.deepEqual(quota.operations, expected, name);
            assert.deepEqual(requests.map(imageSources), [[{ type: 'base64', media_type: 'image/png', data: png }]]);
            await sdkOK(sdk, 'shutdown');
          } finally { await sdk.close(); }
        }, quota.handle);
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const smallPNGVariant = 'sha256:65ea0c8f6aa00aa07e8be6a9382f91286791fa564e39d72b014ec8875568e23b';
const filesIndexPath = home => join(home, 'llm-deepseek', 'files-v3.json');
const filesScope = (base, key) => createHash('sha256').update(base + '/v1\0')
  .update(JSON.stringify([['x-api-key', key]])).digest('hex');

for (const port of ports) {
  test(`chapter 34 ${port[0]} reads and replaces one generation in the original Files index`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-files-v3-handoff-'));
    const home = join(root, 'home');
    const path = filesIndexPath(home);
    const uploads = [];
    let requestCount = 0;
    try {
      await mkdir(join(home, 'llm-deepseek'), { recursive: true });
      await withModel((_body, response) => {
        if (++requestCount === 2) rejectFileId(response, 'file-imported');
        else messagesAnswer(response, 'received');
      }, async (env, requests) => {
        const scope = filesScope(env.DSH_BASE_URL, env.DEEPSEEK_API_KEY);
        const createdAt = Math.floor(Date.now() / 1000) * 1000;
        const record = { scope, attachmentId: imageID(png), variantId: smallPNGVariant, fileId: 'file-imported',
          bytes: Buffer.from(png, 'base64').length, createdAt, expiresAt: createdAt + 604_800_000 };
        const other = { ...record, scope: filesScope(env.DSH_BASE_URL, 'other-fixture'), fileId: 'file-other-scope' };
        const expired = { ...other, scope: 'a'.repeat(64), expiresAt: createdAt, fileId: 'file-expired-scope' };
        await writeFile(path, JSON.stringify({ formatVersion: 3, records: [record, other, expired] }));
        const dead = spawnSync(process.execPath, ['-e', ''], { timeout: 5000 });
        assert.ifError(dead.error);
        assert.equal(dead.status, 0);
        await writeFile(path + '.lock', `${dead.pid}\n`, { flag: 'wx' });
        const sdk = await sdkProcess(port, { DSH_STORE: join(root, 'course'), DSH_HOME: home,
          DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t);
        try {
          const sessionId = 'index-v3-handoff';
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' });
          await sdkOK(sdk, 'session/prompt', { sessionId, contentBlocks: [imageBlock(png)] });
          await sdkOK(sdk, 'session/wait', { sessionId });
          assert.deepEqual(imageSources(requests[0]), [{ type: 'file', file_id: record.fileId }]);
          assert.equal(uploads.length, 0);
          assert.equal((await readFile(path + '.lock', 'utf8')).trim(), String(dead.pid));
          await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'Reuse and then replace the expired ID'));
          await sdkOK(sdk, 'session/wait', { sessionId });
          assert.deepEqual(requests.map(imageSources), [[{ type: 'file', file_id: record.fileId }],
            [{ type: 'file', file_id: record.fileId }], [fileSource(1)]]);
          const after = JSON.parse(await readFile(path, 'utf8'));
          assert.equal(after.formatVersion, 3);
          const { createdAt: created, expiresAt: expires, ...replacement } = after.records[1];
          assert.ok(Number.isSafeInteger(created) && created % 1000 === 0);
          assert.equal(expires - created, 604_800_000);
          const { createdAt: _created, expiresAt: _expires, ...identity } = record;
          assert.deepEqual(after.records[0], other);
          assert.deepEqual(replacement, { ...identity, fileId: 'file-fixture-1' });
          assert.equal(after.records.length, 2);
          assert.deepEqual(await readdir(join(home, 'llm-deepseek')), ['files-v3.json']);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      }, (req, res, body) => acceptFile(req, res, body, uploads));
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 34 ${port[0]} migrates a course lease without a second Files upload`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-files-v3-migrate-'));
    const uploads = [];
    try {
      await withModel((_body, response) => messagesAnswer(response, 'received'), async (env, requests) => {
        const legacyScope = createHash('sha256').update(env.DSH_BASE_URL + '/v1\0').update(env.DEEPSEEK_API_KEY).digest('hex');
        const directory = join(root, '.attachments', 'v1', 'deepseek-files', legacyScope);
        const legacy = join(directory, smallPNGVariant.slice(7) + '.json');
        const expiresAt = Math.floor(Date.now() / 1000) + 604800;
        await mkdir(directory, { recursive: true });
        await writeFile(legacy, JSON.stringify({ fileId: 'file-old-course', expiresAt }));
        const sdk = await sdkProcess(port, { DSH_STORE: root,
          DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t);
        try {
          const sessionId = 'legacy-files';
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' });
          await sdkOK(sdk, 'session/prompt', { sessionId, contentBlocks: [imageBlock(png)] });
          await sdkOK(sdk, 'session/wait', { sessionId });
          assert.deepEqual(requests.map(imageSources), [[{ type: 'file', file_id: 'file-old-course' }]]);
          assert.equal(uploads.length, 0);
          const index = JSON.parse(await readFile(filesIndexPath(root), 'utf8'));
          assert.deepEqual(index, { formatVersion: 3, records: [{ scope: filesScope(env.DSH_BASE_URL, env.DEEPSEEK_API_KEY),
            attachmentId: imageID(png), variantId: smallPNGVariant, fileId: 'file-old-course', bytes: Buffer.from(png, 'base64').length,
            expiresAt: expiresAt * 1000, createdAt: (expiresAt - 604800) * 1000 }] });
          await assert.rejects(stat(legacy), { code: 'ENOENT' });
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      }, (req, res, body) => acceptFile(req, res, body, uploads));
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 34 ${port[0]} keeps a concurrently published lease and releases only its duplicate`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-files-v3-winner-'));
    const path = filesIndexPath(root);
    const uploads = [];
    const deletions = [];
    let winningIndex;
    try {
      await withModel((_body, response) => messagesAnswer(response, 'received'), async (env, requests) => {
        const createdAt = Math.floor(Date.now() / 1000) * 1000;
        winningIndex = { formatVersion: 3, records: [{ scope: filesScope(env.DSH_BASE_URL, env.DEEPSEEK_API_KEY),
          attachmentId: imageID(png), variantId: smallPNGVariant, fileId: 'file-already-committed',
          bytes: Buffer.from(png, 'base64').length, createdAt, expiresAt: createdAt + 604_800_000 }] };
        const sdk = await sdkProcess(port, { DSH_STORE: root,
          DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t);
        try {
          const sessionId = 'concurrent-winner';
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' });
          await sdkOK(sdk, 'session/prompt', { sessionId, contentBlocks: [imageBlock(png)] });
          await sdkOK(sdk, 'session/wait', { sessionId });
          assert.deepEqual(requests.map(imageSources), [[{ type: 'file', file_id: 'file-already-committed' }]]);
          assert.deepEqual(uploads.map(upload => upload.id), ['file-fixture-1']);
          assert.deepEqual(deletions, ['file-fixture-1']);
          assert.deepEqual(JSON.parse(await readFile(path, 'utf8')), winningIndex);
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      }, async (req, res, body) => {
        if (req.method === 'DELETE') {
          const id = req.url.split('/').at(-1);
          deletions.push(id);
          res.writeHead(200, { 'content-type': 'application/json' }).end(JSON.stringify({ type: 'file_deleted', id }));
          return;
        }
        await mkdir(join(root, 'llm-deepseek'), { recursive: true });
        await writeFile(path, JSON.stringify(winningIndex), { flag: 'wx' });
        await acceptFile(req, res, body, uploads);
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

test('chapter 34 Go and TypeScript wait for the original live writer and preserve both writes', deadline, async t => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-files-v3-overlap-'));
  const home = join(root, 'home');
  const path = filesIndexPath(home);
  const uploads = [];
  // Both clients must reach the upload before either starts its two-second index lock wait.
  const acceptUploads = [];
  const bothArrived = Promise.withResolvers();
  const modelCalled = Promise.withResolvers();
  try {
    await mkdir(join(home, 'llm-deepseek'), { recursive: true });
    await writeFile(path + '.lock', `${process.pid}\n`, { flag: 'wx' });
    await withModel((_body, response) => {
      modelCalled.resolve(true);
      messagesAnswer(response, 'received');
    }, async (env, requests) => {
      const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
      const clients = await Promise.all(ports.map(port => sdkProcess(port, {
        DSH_HOME: home, DSH_STORE: join(root, port[0]), DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
        DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY,
      }, t)));
      const images = [png, pngRaster(2, 2)];
      try {
        await Promise.all(clients.map(sdk => sdkOK(sdk, 'initialize', route)));
        await Promise.all(clients.map((sdk, i) =>
          sdkOK(sdk, 'session/prompt', { sessionId: 'simultaneous', contentBlocks: [imageBlock(images[i])] })));
        await Promise.race([bothArrived.promise, delay(3000, undefined, { ref: false })]);
        assert.equal(acceptUploads.length, 2, 'both clients must reach the upload endpoint');
        await Promise.all(acceptUploads.map(accept => accept()));
        assert.equal(uploads.length, 2);
        assert.equal(await Promise.race([modelCalled.promise, delay(200, false)]), false);
        await assert.rejects(stat(path), { code: 'ENOENT' });
        await unlink(path + '.lock');
        await Promise.all(clients.map(sdk => sdkOK(sdk, 'session/wait', { sessionId: 'simultaneous' })));
        assert.equal(requests.length, 2);
        assert.deepEqual(requests.flatMap(imageSources).map(source => source.file_id).sort(), ['file-fixture-1', 'file-fixture-2']);
        const index = JSON.parse(await readFile(path, 'utf8'));
        assert.equal(index.formatVersion, 3);
        assert.deepEqual(index.records.map(record => record.attachmentId).sort(), images.map(imageID).sort());
        assert.deepEqual(index.records.map(record => record.fileId).sort(), ['file-fixture-1', 'file-fixture-2']);
        await Promise.all(clients.map(sdk => sdkOK(sdk, 'shutdown')));
      } finally { await Promise.all(clients.map(sdk => sdk.close())); }
    }, async (req, res, body) => {
      acceptUploads.push(() => acceptFile(req, res, body, uploads));
      if (acceptUploads.length === 2) bothArrived.resolve();
    });
  } finally { await rm(root, { recursive: true, force: true }); }
});

for (const port of ports) {
  test(`chapter 35 ${port[0]} projects exact accounting from persisted turn boundaries and ignores incomplete history`, deadline, async () => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-turn-usage-fixture-'));
    const directory = join(root, 'lesson-sdk', '.sdk', 'fixture');
    const log = join(directory, 'events.jsonl');
    let seq = 0;
    const rows = turnUsageCases.flatMap(({ events }, index) => events.map(event => ({ event: {
      ...event, seq: ++seq, time: seq, data: { ...event.data, turn: index + 1 },
    } })));
    const finished = turnUsageCases.flatMap(({ usage, open }, index) => open ? [] : [
      { turn: index + 1, ...(usage === undefined ? {} : { tokenUsage: usage }) },
    ]);
    try {
      await mkdir(directory, { recursive: true });
      const partial = rows.map(row => JSON.stringify(row)).join('\n') + '\n{"event":';
      await writeFile(log, partial);
      assert.deepEqual(cli(port, ['usage', 'fixture'], { DSH_HOME: root }), { status: 0, output: [finished], code: '' });
      assert.equal(await readFile(log, 'utf8'), partial);
      assert.deepEqual(await readdir(directory), ['events.jsonl']);
      assert.deepEqual(cli(port, ['usage', 'absent'], { DSH_HOME: root }), { status: 0, output: [[]], code: '' });
      assert.deepEqual(cli(port, ['usage', '../fixture'], { DSH_HOME: root }), { status: 1, output: [], code: 'invalid_session' });
      assert.deepEqual(cli(port, ['usage', 'fixture']), { status: 1, output: [], code: 'store_disabled' });
      await appendFile(log, '\n');
      assert.deepEqual(cli(port, ['usage', 'fixture'], { DSH_HOME: root }), { status: 1, output: [], code: 'session_corrupt' });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 35 ${port[0]} accounts for a tool round, an unmetered retry and a refusal across readers`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-turn-usage-provider-'));
    const scope = { sessionId: 'usage-live' };
    const readers = { DSH_STORE: root };
    const arrived = Promise.withResolvers();
    const release = Promise.withResolvers();
    const completed = [{ turn: 1, tokenUsage: nativeTurnUsage.tool }, { turn: 2 }, { turn: 3, tokenUsage: nativeTurnUsage.refusal }];
    const usage = async () => assert.deepEqual(both(['usage', scope.sessionId], readers), { status: 0, output: [completed], code: '' });
    try {
      await withModel(turnUsageScenario(async () => {
        arrived.resolve();
        await release.promise;
      }), async (env, requests) => {
        const sdk = await sdkProcess(port, { ...readers, DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
          DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' });
          for (const prompt of turnUsagePrompts.slice(0, -1)) {
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, prompt));
            await sdkOK(sdk, 'session/wait', scope);
          }
          assert.equal(requests.length, 5);
          const events = sdkEvents(sdk.frames, scope.sessionId);
          assert.deepEqual(events.filter(event => event.type === 'turn/end').map(event => event.data.reason.kind),
            ['completed', 'completed', 'error']);
          assert.equal(events.filter(event => event.type === 'llm/retry-started').length, 1);
          assert.equal(events.filter(event => event.type === 'tool/result').length, 1);
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, turnUsagePrompts.at(-1)));
          await arrived.promise;
          await usage();
          release.resolve();
          await sdkOK(sdk, 'session/wait', scope);
          completed.push({ turn: 4, tokenUsage: nativeTurnUsage.final });
          await sdkOK(sdk, 'shutdown');
          assert.deepEqual(await sdk.closed, [0, null]);
        } finally { release.resolve(); await sdk.close(); }
      });
      await usage();
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [writer, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 36 ${writer[0]} replaces session usage samples and separates only the matching retry`, deadline, async () => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-session-usage-fixture-'));
    const directory = join(root, 'lesson-sdk', '.sdk', 'fixture');
    const log = join(directory, 'events.jsonl');
    const config = { DSH_HOME: root };
    const args = ['usage', '--session', 'fixture'];
    const checkpoint = index => assert.deepEqual(cli(writer, args, config), {
      status: 0, output: [sessionUsageSteps[index][1]], code: '',
    });
    const line = (event, i) => JSON.stringify({ event: { ...event, seq: i + 1, time: i + 1 } }) + '\n';
    try {
      assert.deepEqual(cli(writer, args, config), { status: 0, output: [usageBuckets(0, 0)], code: '' });
      await assert.rejects(stat(directory), { code: 'ENOENT' });
      await mkdir(directory, { recursive: true });
      const rows = sessionUsageSteps.map(([event], i) => line(event, i));
      for (const index of [2, 9, 10, 11, rows.length - 1]) {
        await writeFile(log, rows.slice(0, index + 1).join(''));
        checkpoint(index);
      }
      const complete = rows.join('');
      await appendFile(log, '{"event":');
      checkpoint(rows.length - 1);
      assert.equal(await readFile(log, 'utf8'), complete + '{"event":');
      assert.deepEqual(await readdir(directory), ['events.jsonl']);
      await appendFile(log, '\n');
      assert.deepEqual(cli(writer, args, config), { status: 1, output: [], code: 'session_corrupt' });
      const data = { turn: 3, step: 1, usage: { inputTokens: Number.MAX_SAFE_INTEGER, outputTokens: 0 } };
      await writeFile(log, complete + line({ type: 'assistant/message', data }, rows.length));
      assert.deepEqual(cli(writer, args, config), { status: 1, output: [], code: 'session_corrupt' });
      data.usage.inputTokens = -1;
      await writeFile(log, complete + line({ type: 'assistant/message', data }, rows.length));
      assert.deepEqual(cli(writer, args, config), { status: 1, output: [], code: 'session_corrupt' });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 36 ${writer[0]} exposes settled session usage while open and ${recovery[0]} resumes the counts`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-session-usage-provider-'));
    const scope = { sessionId: 'session-usage-live' };
    const readers = { DSH_STORE: root };
    const arrived = Promise.withResolvers();
    const release = Promise.withResolvers();
    const check = (expected) => assert.deepEqual(both(['usage', '--session', scope.sessionId], readers), {
      status: 0, output: [expected], code: '',
    });
    const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash' };
    try {
      await withModel(turnUsageScenario(undefined, async () => {
        arrived.resolve();
        await release.promise;
      }), async (env, requests) => {
        const config = { ...readers, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const first = await sdkProcess(writer, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, turnUsagePrompts[0]));
          await arrived.promise;
          check(usageBuckets(7, 3, 2));
          assert.deepEqual(both(['usage', scope.sessionId], readers), { status: 0, output: [[]], code: '' });
          release.resolve();
          await sdkOK(first, 'session/wait', scope);
          check(usageBuckets(18, 8, 2));
          for (const prompt of turnUsagePrompts.slice(1, 3)) {
            await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, prompt));
            await sdkOK(first, 'session/wait', scope);
          }
          check(usageBuckets(36, 16, 4));
          assert.equal(sdkEvents(first.frames, scope.sessionId).filter(event => event.type === 'llm/retry-started').length, 1);
          await sdkOK(first, 'shutdown');
        } finally { release.resolve(); await first.close(); }
        const second = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(second, 'initialize', route);
          await sdkOK(second, 'session/resume', scope);
          check(usageBuckets(36, 16, 4));
          await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, turnUsagePrompts[3]));
          await sdkOK(second, 'session/wait', scope);
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
        check(usageBuckets(47, 21, 4));
        assert.equal(requests.length, 6);
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

function readPressure(port, root, sessionId) {
  return cli(port, ['usage', '--pressure', sessionId], { DSH_STORE: root });
}

for (const [writer, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 37 ${writer[0]} preserves independent pressure samples, windows and adjacent shadow claims`, deadline, async () => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-context-projection-'));
    const dir = join(root, '.sdk', 'projection');
    const log = join(dir, 'events.jsonl');
    const line = (event, index) => JSON.stringify({ event: { ...event, seq: index + 1, time: index + 1 } }) + '\n';
    const rows = pressureProjectionSteps.map(([event], index) => line(event, index));
    try {
      assert.deepEqual(readPressure(writer, root, 'projection'), { status: 0, output: [{}], code: '' });
      await assert.rejects(stat(dir), { code: 'ENOENT' });
      await mkdir(dir, { recursive: true });
      for (const index of [1, 2, 3, 4, 5, 6, 9, 10, 11, 13, 14]) {
        await writeFile(log, rows.slice(0, index + 1).join(''));
        assert.deepEqual(readPressure(writer, root, 'projection'), { status: 0, output: [pressureProjectionSteps[index][1]], code: '' });
      }
      const prefix = rows.join('');
      await appendFile(log, '{"event":');
      assert.deepEqual(readPressure(writer, root, 'projection').output, [pressureProjectionSteps.at(-1)[1]]);
      assert.equal(await readFile(log, 'utf8'), prefix + '{"event":');
      await writeFile(log, prefix + pressureMismatchRows.map((event, index) => line(event, rows.length + index)).join(''));
      assert.deepEqual(readPressure(writer, root, 'projection'), { status: 1, output: [], code: 'session_corrupt' });
      for (const [index, [, expected]] of pressureStructureSteps.entries()) {
        await writeFile(log, pressureStructureSteps.slice(0, index + 1).map(([event], row) => line(event, row)).join(''));
        assert.deepEqual(readPressure(writer, root, 'projection'), { status: 0, output: [expected], code: '' });
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 37 ${writer[0]} projects a native summary and ${recovery[0]} resumes the smaller context`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-context-pressure-'));
    const scope = { sessionId: 'context-pressure' };
    const expectedWindow = 1048576;
    try {
      await withModel((body, response) => {
        if (body.max_tokens === 65536) return messagesAnswer(response, pressureSummary, 9000);
        if (modelTexts({ body }).at(-1) === pressureSeed) return messagesAnswer(response, 'Synthetic seed received.', 2100);
        return messagesAnswer(response, pressureTailReply, 1600);
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DSH_SDK_COMMANDS: 'compact',
          DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro', maxTokens: 256 };
        const first = await sdkProcess(writer, config, t);
        let after;
        const check = expected => assert.deepEqual(both(['usage', '--pressure', scope.sessionId], { DSH_STORE: root }), {
          status: 0, output: [expected], code: '',
        });
        try {
          await sdkOK(first, 'initialize', route);
          for (const prompt of [pressureSeed, pressureTailPrompt]) {
            const params = sdkPrompt(scope.sessionId, prompt);
            if (prompt === pressureSeed) params.contentBlocks.unshift(imageBlock(png, 'image/png', '<&>-🧪.png'));
            await sdkOK(first, 'session/prompt', params);
            await sdkOK(first, 'session/wait', scope);
          }
          check({ pressureTokens: 1600, projectedTokens: 1611, contextWindow: expectedWindow });
          const result = await commandQuery(first, scope.sessionId, '/compact');
          assert.equal(result.execution.result.kind, 'success');
          const events = sdkEvents(first.frames, scope.sessionId);
          const summary = events.find(event => event.type === 'compaction/summary');
          const replacement = events.find(event => event.seq === summary.seq + 1);
          const shadowed = events.filter(event => summary.data.shadowedSeqs.includes(event.seq))
            .map(event => event.type === 'user/message' ? event.data.content : event.data.message.content);
          assert.ok(shadowed.some(blocks => blocks.some(block => block.type === 'image')));
          const expectedPrice = shadowed.reduce((total, blocks) => total + 4 + blocks.reduce((sum, block) =>
            sum + 4 + Math.ceil((block.type === 'text' ? block.text : JSON.stringify(block)).length / 4), 0), 0);
          assert.equal(summary.data.shadowedTokenCount, expectedPrice);
          const price = 4 + replacement.data.content.reduce((total, block) => total + 4 + Math.ceil(block.text.length / 4), 0);
          after = { pressureTokens: 1600, projectedTokens: Math.max(0, 1611 + price - summary.data.shadowedTokenCount), contextWindow: expectedWindow };
          assert.ok(after.projectedTokens < 1611);
          check(after);
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }
        const second = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(second, 'initialize', route);
          await sdkOK(second, 'session/resume', scope);
          check(after);
          await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, 'Continue the synthetic conversation.'));
          await sdkOK(second, 'session/wait', scope);
          check({ pressureTokens: 1600, projectedTokens: 1611, contextWindow: expectedWindow });
          assert.equal(requests.length, 4);
          assert.ok(!modelTexts(requests[3]).includes(pressureSeed));
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

// Each usage command reopens the log. Give it the exact prefix it would see
// after the append, with no shared mutable file between concurrent readers.
function breakdownCases() {
  const line = (event, index) => JSON.stringify({ event: { ...event, seq: index + 1, time: index + 1 } }) + '\n';
  const cases = [{ name: 'missing session', expected: breakdownView(0, 0, 0) }];
  let prefix = '';
  for (const [index, [event, expected]] of breakdownProjectionSteps.entries()) {
    prefix += line(event, index);
    cases.push({ name: `projection ${index + 1} ${event.type}`, log: prefix, expected });
  }
  cases.push({ name: 'partial tail', log: prefix + '{"event":', expected: breakdownProjectionSteps.at(-1)[1] });
  for (const [index, tail] of breakdownInvalidReplacements.entries()) {
    const log = prefix + tail.map((event, i) => line(event, breakdownProjectionSteps.length + i)).join('');
    cases.push({ name: `invalid replacement ${index + 1}`, log, corrupt: true });
  }
  prefix = '';
  for (const [index, [event, messageTokens, projectedTokens]] of repeatedCompactionSteps.entries()) {
    prefix += line(event, index);
    const name = `repeated compaction ${index + 1}`;
    cases.push({ name, log: prefix, expected: breakdownView(0, 0, messageTokens) });
    cases.push({ name: name + ' pressure', log: prefix, flag: '--pressure',
      expected: projectedTokens === undefined ? {} : { pressureTokens: 100, projectedTokens } });
  }
  return cases;
}

for (const port of ports) {
  test(`chapter 38 ${port[0]} classifies retained system prompts, tool schemas and history`,
    { ...deadline, concurrency: 4 }, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-context-breakdown-'));
    try {
      await Promise.all(breakdownCases().map(({ name, flag = '--breakdown', log, corrupt, expected }, i) =>
        t.test(name, async sub => {
          const store = join(root, String(i));
          const dir = join(store, '.sdk', 'breakdown');
          const path = join(dir, 'events.jsonl');
          await mkdir(log === undefined ? store : dir, { recursive: true });
          if (log !== undefined) await writeFile(path, log);
          const result = await cliAsync(port, ['usage', flag, 'breakdown'], { DSH_STORE: store }, sub.signal);
          assert.deepEqual(result, corrupt ? { status: 1, output: [], code: 'session_corrupt' }
            : { status: 0, output: [expected], code: '' });
          if (log === undefined) await assert.rejects(stat(dir), { code: 'ENOENT' });
          else assert.equal(await readFile(path, 'utf8'), log);
        })));
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const pruneMarker = '\n\n[... tool result middle pruned ...]\n\n';

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 28 ${origin[0]} prunes tool results under pressure and ${recovery[0]} restores the replacement`, { ...deadline, concurrency: 3 }, async parent => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-prune-'));
    const scope = { sessionId: 'tool-prune' };
    const file = 'fixture-🦊' + 'synthetic'.repeat(19) + '.png';
    const path = join(await realpath(root), file);
    const head = [...`<path>${join(await realpath(root), 'fixture-🦊')}`].length;
    const input = 'Inspect the synthetic fixture.';
    const call = { type: 'tool_use', id: 'prune-tool', name: 'read_image', input: { file_path: path } };
    try {
      await writeFile(path, Buffer.from(png, 'base64'));
      const modes = ['below pressure', 'pressure', 'overflow'];
      await Promise.all(modes.map(mode => parent.test(mode, async t => {
        const overflow = mode === 'overflow';
        const calls = overflow ? [call, { ...call, id: 'second-prune-tool' }] : [call];
        let ordinary = 0;
        const store = join(root, mode);
        const resultBlocks = request => request.body.messages.flatMap(message => message.content)
          .filter(block => block.type === 'tool_result');
        await withModel((body, response) => {
          if (body.max_tokens === 65536) {
            response.writeHead(401, { 'Content-Type': 'application/json' });
            return response.end('{"error":{"type":"authentication_error"}}');
          }
          if (++ordinary === 1) return messagesToolCalls(response, calls, mode === 'pressure' ? 980 : 1);
          if (ordinary === 2 && overflow) return messagesOverflow(response);
          return messagesAnswer(response, 'settled');
        }, async (env, requests) => {
          const config = { DSH_STORE: store, DSH_TOOL_RESULT_PRUNER: '1', DSH_TOOL_PRUNE_THRESHOLD_CHARS: String(head + 60),
            DSH_TOOL_PRUNE_HEAD_CHARS: String(head), DSH_TOOL_PRUNE_TAIL_CHARS: '12',
            ...(mode === 'pressure' ? { DSH_COMPACTION_THRESHOLD_RATIO: '0.00134', DSH_COMPACTION_RETAIN_TOKENS: '1' } : {}),
            ...(overflow ? { DSH_MAX_IMAGES_PER_REQUEST: '1', DSH_IMAGE_OFFLOAD_COUNT_QUANTUM: '1' } : {}),
            DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
          const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash', maxTokens: 256 };
          const first = await sdkProcess(origin, config, t);
          let output;
          try {
            await sdkOK(first, 'initialize', route);
            await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, overflow ? nativeCompactionPrompt : input));
            await sdkOK(first, 'session/wait', scope);
            const events = sdkEvents(first.frames, scope.sessionId);
            const original = events.filter(event => event.type === 'tool/result' && event.surfaceOp === 'append');
            const replacements = events.filter(event => event.type === 'tool/result' && event.surfaceOp?.op === 'replace');
            const markerEvents = events.filter(event => event.type === 'compaction/prune');
            assert.equal(original.length, calls.length);
            assert.equal(replacements.length, mode === 'below pressure' ? 0 : calls.length, mode);
            assert.equal(markerEvents.length, replacements.length);
            for (const [index, replacement] of replacements.entries()) {
              const old = original[index], marker = markerEvents[index];
              const points = [...old.data.message.content[0].text];
              const shortened = points.slice(0, head).join('') + pruneMarker + points.slice(-12).join('');
              assert.deepEqual(replacement.data, { ...old.data, message: { ...old.data.message,
                content: [textBlock(shortened), ...old.data.message.content.slice(1)] } });
              assert.deepEqual(replacement.sourceEventSeqs, [old.seq]);
              assert.deepEqual(replacement.surfaceOp, { op: 'replace', startSeq: old.seq, endSeq: old.seq });
              assert.deepEqual(marker.data.shadowedSeqs, [old.seq]);
              assert.equal(marker.seq + 1, replacement.seq);
              assert.ok(marker.data.shadowedTokenCount > 100);
              if (!overflow) assert.ok(replacement.seq < events.find(event => event.type === 'step/start' && event.data.step === 2).seq);
            }
            assert.equal(events.filter(event => event.type === 'tool/call').length, calls.length);
            assert.equal(events.filter(event => event.type === 'step/start').length, 2);
            const failedCodes = events.filter(event => event.type === 'assistant/attempt').map(event =>
              event.data.stream.findLast(record => record.chunk?.type === 'finish')?.chunk.reason.failure?.code);
            assert.deepEqual(failedCodes, overflow ? ['IMAGE_OFFLOAD_REQUIRED', 'CONTEXT_WINDOW_EXCEEDED'] : []);
            assert.equal(events.some(event => event.type === 'compaction/summary'), false);
            assert.equal(events.some(event => event.type === 'request/header' && event.data.reason === 'series'), replacements.length > 0 && mode !== 'below pressure');
            assert.deepEqual(requests.map(request => request.compact ?? false), overflow ? [false, false, '1', false] : [false, false]);
            output = resultBlocks(requests.at(-1));
            const expected = replacements.length ? replacements : original;
            assert.deepEqual(output.map(block => block.content[0]), expected.map(event => event.data.message.content[0]));
            assert.deepEqual(output.map(block => block.content.some(content => content.type === 'image')), overflow ? [false, true] : [true]);
            assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
            await sdkOK(first, 'shutdown');
            const journal = JSON.parse(await readFile(join(store, scope.sessionId, '00000001.json'), 'utf8'));
            assert.deepEqual(journal.messages.filter(message => message.role === 'tool').map(message => message.content),
              original.map(event => event.data.message.content[0].text));
          } finally { await first.close(); }
          const second = await sdkProcess(recovery, { ...config, DSH_TOOL_RESULT_PRUNER: '' }, t);
          try {
            await sdkOK(second, 'initialize', route);
            await sdkOK(second, 'session/resume', scope);
            await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, 'Check durable tool history.'));
            await sdkOK(second, 'session/wait', scope);
            assert.deepEqual(resultBlocks(requests.at(-1)), output);
            await sdkOK(second, 'shutdown');
          } finally { await second.close(); }
          if (mode === 'pressure') {
            const log = join(store, '.sdk', scope.sessionId, 'events.jsonl');
            const rows = (await readFile(log, 'utf8')).trimEnd().split('\n').map(JSON.parse);
            rows.find(row => row.event.type === 'compaction/prune').afterUser[0].sourceEventSeqs = [];
            await writeFile(log, rows.map(row => JSON.stringify(row)).join('\n') + '\n');
            const bad = await sdkProcess(recovery, config, t);
            try {
              await sdkOK(bad, 'initialize', route);
              assert.equal((await bad.request('session/resume', scope)).error?.message, 'session_corrupt');
              await sdkOK(bad, 'shutdown');
            } finally { await bad.close(); }
          }
        }, (_request, response) => response.writeHead(405).end());
      })));
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 28 ${recovery[0]} recovers a committed prune when ${origin[0]} dies before reissuing the request`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-prune-crash-'));
    const scope = { sessionId: 'prune-crash' };
    const file = 'synthetic'.repeat(15) + '.png';
    const summarizing = Promise.withResolvers();
    let ordinary = 0;
    try {
      await writeFile(join(root, file), Buffer.from(png, 'base64'));
      await withModel((body, response) => {
        if (body.max_tokens === 65536) return summarizing.resolve();
        if (++ordinary === 1) return messagesToolCalls(response, [
          { type: 'tool_use', id: 'prune-crash-tool', name: 'read_image', input: { file_path: file } },
        ]);
        if (ordinary === 2) return messagesOverflow(response);
        return messagesAnswer(response, 'settled');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DSH_TOOL_RESULT_PRUNER: '1',
          DSH_TOOL_PRUNE_THRESHOLD_CHARS: '100', DSH_TOOL_PRUNE_HEAD_CHARS: '40', DSH_TOOL_PRUNE_TAIL_CHARS: '12',
          DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-flash', maxTokens: 256 };
        const first = await sdkProcess(origin, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, nativeCompactionPrompt));
          await Promise.race([summarizing.promise, first.closed.then(() => {
            throw new Error('runtime closed before the non-settled summary');
          })]);
          const replacement = sdkEvents(first.frames, scope.sessionId).find(event => event.type === 'tool/result' && event.surfaceOp?.op === 'replace');
          assert.ok(replacement?.data.message.content[0].text.includes(pruneMarker));
          await first.close();
          assert.deepEqual(await first.closed, [null, 'SIGKILL']);
        } finally { await first.close(); }
        const second = await sdkProcess(recovery, { ...config, DSH_TOOL_RESULT_PRUNER: '' }, t);
        try {
          await sdkOK(second, 'initialize', route);
          await sdkOK(second, 'session/resume', scope);
          assert.deepEqual(requests.map(request => request.compact ?? false), [false, false, '1']);
          await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, 'Continue with the committed tool result.'));
          await sdkOK(second, 'session/wait', scope);
          const events = sdkEvents(second.frames, scope.sessionId);
          const header = events.find(event => event.type === 'request/header');
          assert.equal(header.data.reason, 'resume');
          assert.equal(header.data.startsSeries, true);
          assert.equal(events.some(event => event.type === 'tool/call' || event.type === 'compaction/prune'), false);
          const results = requests.at(-1).body.messages.flatMap(message => message.content).filter(block => block.type === 'tool_result');
          assert.equal(results.length, 1);
          assert.equal(results[0].tool_use_id, 'prune-crash-tool');
          assert.ok(results[0].content[0].text.includes(pruneMarker));
          assert.ok(results[0].content.some(block => block.type === 'image'));
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
      }, (_request, response) => response.writeHead(405).end());
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 26 ${origin[0]} compacts a provider overflow and ${recovery[0]} resumes the shortened request`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-overflow-'));
    const scope = { sessionId: 'overflow-recovery' };
    const prompt = 'finish the overflow test';
    try {
      for (const mode of ['recovered', 'summary rejected', 'overflow again']) {
        let regular = 0;
        const store = join(root, mode);
        await withModel((body, response) => {
          if (body.max_tokens === 65536) {
            if (mode === 'summary rejected') {
              response.writeHead(401, { 'Content-Type': 'application/json' });
              return response.end('{"error":{"type":"authentication_error"}}');
            }
            return messagesAnswer(response, nativeCompactionSummary);
          }
          if (++regular === 3 || (regular === 4 && mode === 'overflow again')) return messagesOverflow(response);
          return messagesAnswer(response, 'settled');
        }, async (env, requests) => {
          const config = { DSH_STORE: store, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
          const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
          const run = async (sdk, input) => {
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, input));
            await sdkOK(sdk, 'session/wait', scope);
          };
          const sdk = await sdkProcess(origin, config, t);
          try {
            await sdkOK(sdk, 'initialize', route);
            for (const input of [nativeCompactionPrompt, 'recent context', prompt]) await run(sdk, input);
            const all = sdkEvents(sdk.frames, scope.sessionId);
            const events = all.slice(all.findIndex(event => event.type === 'turn/start' && event.data.turn === 3));
            const types = events.map(event => event.type);
            const start = events.find(event => event.type === 'compaction/start');
            const end = events.find(event => event.type === 'compaction/end');
            assert.equal(start?.data.turn, 3);
            assert.equal(start.data.sourceCommandId, undefined);
            assert.equal(end.data.compactionId, start.data.compactionId);
            assert.ok(start.seq > events.find(event => event.type === 'assistant/attempt').seq);
            assert.equal(types.filter(type => type === 'step/start').length, 1);
            assert.equal(types.filter(type => type === 'compaction/start').length, 1);
            assert.equal(types.filter(type => type === 'assistant/attempt').length, mode === 'overflow again' ? 2 : 1);
            assert.equal(sdkPromptEvents(events).length, 1);
            assert.ok(!types.includes('llm/retry'));
            assert.ok(modelTexts(requests[2]).includes(nativeCompactionPrompt));
            assert.equal(requests[3].compact, '1');
            assert.ok(modelTexts(requests[3]).includes(nativeCompactionPrompt));
            assert.equal(requests.length, mode === 'summary rejected' ? 4 : 5);
            if (mode === 'summary rejected') {
              assert.ok(end.data.error);
              assert.ok(!types.includes('compaction/summary'));
            } else {
              const summary = events.find(event => event.type === 'compaction/summary');
              const checkpoint = events.find(event => event.type === 'user/message' && event.data.source.kind === 'compact-checkpoint');
              const header = events.find(event => event.type === 'request/header' && event.data.reason === 'series');
              const reset = events.find(event => event.type === 'system/message' && event.data.message.source.reset === true);
              const context = events.find(event => event.type === 'user/message' && event.data.source.kind === 'runtime-context');
              assert.ok(start.seq < summary.seq && summary.seq < checkpoint.seq && checkpoint.seq < end.seq &&
                end.seq < reset.seq && reset.seq < context.seq && context.seq < header.seq);
              assert.equal(checkpoint.data.source.sourceCommandId, undefined);
              assert.equal(requests[4].compact, undefined);
              const rebuilt = modelTexts(requests[4]);
              assert.ok(rebuilt.includes(nativeCompactionSummary));
              assert.ok(!rebuilt.includes(nativeCompactionPrompt));
              assert.equal(rebuilt.filter(text => text === prompt).length, 1);
              assert.equal(rebuilt.filter(text => text === context.data.content[0].text).length, 1);
              assert.deepEqual(requests[4].body.system, requests[2].body.system);
            }
            const terminal = events.find(event => event.type === 'turn/end').data.reason;
            if (mode === 'recovered') assert.equal(terminal.kind, 'completed');
            else assert.equal(terminal.error.code, 'CONTEXT_WINDOW_EXCEEDED');
            await sdkOK(sdk, 'shutdown');
          } finally { await sdk.close(); }
          if (mode === 'recovered') {
            const revision = JSON.parse(await readFile(join(store, scope.sessionId, '00000003.json'), 'utf8'));
            assert.equal(revision.messages.find(message => !message.sdk_context).content, prompt);
          }
          const resumed = await sdkProcess(recovery, config, t);
          try {
            await sdkOK(resumed, 'initialize', route);
            await sdkOK(resumed, 'session/resume', scope);
            await run(resumed, 'inspect the saved history');
            const restored = modelTexts(requests.at(-1));
            assert.equal(restored.includes(nativeCompactionSummary), mode !== 'summary rejected');
            assert.equal(restored.includes(nativeCompactionPrompt), mode === 'summary rejected');
            await sdkOK(resumed, 'shutdown');
          } finally { await resumed.close(); }
        });
      }
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test(`chapter 26 ${recovery[0]} restores history after ${origin[0]} dies during an automatic summary`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-overflow-crash-'));
    const scope = { sessionId: 'overflow-crash' };
    const summarizing = Promise.withResolvers();
    let ordinary = 0;
    let summaries = 0;
    try {
      await withModel((body, response) => {
        if (body.max_tokens === 65536) {
          if (++summaries === 1) return summarizing.resolve();
          return messagesAnswer(response, nativeCompactionSummary);
        }
        if (++ordinary === 3 || ordinary === 4) return messagesOverflow(response);
        return messagesAnswer(response, 'settled');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
        const first = await sdkProcess(origin, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          for (const text of [nativeCompactionPrompt, 'recent context']) {
            await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, text));
            await sdkOK(first, 'session/wait', scope);
          }
          await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, 'interrupted overflow'));
          await Promise.race([summarizing.promise, first.closed.then(() => {
            throw new Error('runtime closed before automatic summary request');
          })]);
          await first.close();
          assert.deepEqual(await first.closed, [null, 'SIGKILL']);
        } finally { await first.close(); }
        const second = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(second, 'initialize', route);
          await sdkOK(second, 'session/resume', scope);
          assert.equal(requests.length, 4);
          await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, 'recover the next overflow'));
          await sdkOK(second, 'session/wait', scope);
          assert.equal(requests.length, 7);
          assert.ok(modelTexts(requests[4]).includes(nativeCompactionPrompt));
          assert.ok(modelTexts(requests[6]).includes(nativeCompactionSummary));
          const log = (await readFile(join(root, '.sdk', scope.sessionId, 'events.jsonl'), 'utf8'))
            .trimEnd().split('\n').map(line => JSON.parse(line).event);
          const starts = log.filter(event => event.type === 'compaction/start');
          const seed = log.find(event => event.type === 'session/end-seed');
          const summary = log.find(event => event.type === 'compaction/summary');
          assert.deepEqual(starts.map(event => event.data.turn), [3, 4]);
          assert.ok(starts[0].seq < seed.seq && seed.seq < starts[1].seq && starts[1].seq < summary.seq);
          assert.equal(summary.data.compactionId, starts[1].data.compactionId);
          assert.deepEqual(log.filter(event => event.type === 'turn/end').slice(-2).map(event => event.data.reason.kind), ['interrupted', 'completed']);
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 15 ${port[0]} minimal SDK lets slash text fall through unchanged`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-query-'));
    try {
      const sdk = await sdkProcess(port, { DSH_STORE: root }, t);
      try {
        await sdkOK(sdk, 'initialize', sdkRoute(root));
        for (const text of ['  /compact  ', '/unknown example', '/compact extra']) {
          const receipt = await commandQuery(sdk, 'demo', text);
          assert.equal(receipt.kind, 'prompt');
          await sdkOK(sdk, 'session/wait', { sessionId: 'demo' });
          assert.equal(sdkPromptEvents(sdkEvents(sdk.frames, 'demo')).at(-1).data.content[0].text, text);
          assert.equal(sdkEvents(sdk.frames, 'demo').findLast(event => event.type === 'assistant/message')
            .data.message.content[0].text, 'echo: ' + text);
        }
        assert.ok(!sdk.frames.some(frame => frame.method === 'session.query.completed'));
        await sdkOK(sdk, 'shutdown');
      } finally { await sdk.close(); }
    } finally { await rm(root, { recursive: true, force: true }); }
  });
  test(`chapter 15 ${port[0]} keeps history when the scripted model has no summarizer`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-scripted-compact-'));
    try {
      const sdk = await sdkProcess(port, { DSH_STORE: root, DSH_SDK_COMMANDS: 'compact' }, t);
      try {
        const scope = { sessionId: 'scripted' };
        const memory = 'fixture-memory '.repeat(180).trim();
        await sdkOK(sdk, 'initialize', sdkRoute(root));
        await commandQuery(sdk, 'scripted', 'remember ' + memory);
        await sdkOK(sdk, 'session/wait', scope);
        const result = await commandQuery(sdk, 'scripted', '/compact');
        assert.equal(result.execution.result.kind, 'error');
        await commandQuery(sdk, 'scripted', 'recall');
        await sdkOK(sdk, 'session/wait', scope);
        assert.equal(sdkEvents(sdk.frames, 'scripted').findLast(event => event.type === 'assistant/message')
          .data.message.content[0].text, 'recall: ' + memory);
        await sdkOK(sdk, 'shutdown');
      } finally { await sdk.close(); }
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 15 ${origin[0]} to ${recovery[0]} compact command replaces model context without rewriting earned turns`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-compact-'));
    const scope = { sessionId: 'main' };
    const summarizer = Promise.withResolvers();
    try {
      await withModel((body, response) => {
        if (body.messages.at(-1).content.at(-1).text?.startsWith('You are now acting as a compaction engine')) {
          summarizer.resolve(response);
        } else messagesAnswer(response, 'ordinary response');
      }, async (env, requests) => {
        const route = { cwd: root, provider: 'deepseek-official', model: 'fixture-model' };
        const config = { DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY,
          DSH_STORE: root, DSH_SDK_COMMANDS: 'compact' };
        const sdk = await sdkProcess(origin, config, t);
        try {
          await sdkOK(sdk, 'initialize', route);
          const empty = await commandQuery(sdk, 'empty', '\u3000/压缩');
          assert.equal(empty.kind, 'command');
          assert.deepEqual(empty.execution.result, { kind: 'success', text: 'No compactable history yet.' });
          assert.equal(requests.length, 0);
          const malformed = await sdk.request('session/query', { ...scope,
            contentBlocks: [{type:'text', text:'/compact'}, {type:'text', text:'extra block'}] });
          assert.equal(malformed.error.message, 'Native SDK commands require one text block and optional encoded image blocks');
          await sdkOK(sdk, 'session/prompt', sdkPrompt('main', nativeCompactionPrompt));
          await sdkOK(sdk, 'session/wait', scope);
          const offset = sdk.frames.length;
          const pending = commandQuery(sdk, 'main', '/compact');
          pending.catch(() => {});
          const response = await Promise.race([summarizer.promise, sdk.closed.then(() => {
            throw new Error('runtime closed before summary request');
          })]);
          assert.equal(requests[1].body.max_tokens, 65536);
          assert.ok(modelTexts(requests[1]).includes(nativeCompactionPrompt));
          const busy = await commandQuery(sdk, 'main', '/compact');
          assert.equal(busy.execution.result.kind, 'error');
          assert.match(busy.execution.result.text, /active compaction|not idle/);
          assert.equal(requests.length, 2);
          messagesAnswer(response, nativeCompactionSummary);
          const command = await pending;
          assert.equal(command.kind, 'command');
          assert.equal(command.execution.result.kind, 'success');
          const frames = sdk.frames.slice(offset);
          const events = sdkEvents(frames, 'main');
          const returned = command.execution.commandId;
          const ownEvents = events.filter(event =>
            (event.data.commandId ?? event.data.sourceCommandId ?? event.data.source?.sourceCommandId) === returned);
          assert.deepEqual(ownEvents.map(event => event.type),
            ['command/run', 'compaction/start', 'compaction/summary', 'user/message', 'compaction/end', 'command/done']);
          const [, start, summary, replacement] = ownEvents;
          assert.equal(start.data.turn, null);
          assert.equal(summary.seq, command.execution.result.sourceEventSeq);
          assert.deepEqual(replacement.surfaceOp, {
            op: 'replace', startSeq: summary.data.shadowedRange.start, endSeq: summary.data.shadowedRange.end,
          });
          assert.deepEqual(replacement.sourceEventSeqs, [start.seq, summary.seq, ...summary.data.shadowedSeqs]);
          assert.deepEqual(frames.find(frame => frame.method === 'session.query.completed' && frame.params.commandId === returned)?.params,
            { ...scope, commandId: returned, finishReason: 'completed', finalResponse: command.execution.result.text });
          assert.ok(!events.some(event => event.type === 'turn/start'));
          await sdk.close();
          assert.deepEqual(await sdk.closed, [null, 'SIGKILL']);
        } finally { await sdk.close(); }
        const restarted = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(restarted, 'initialize', route);
          await sdkOK(restarted, 'session/resume', scope);
          await commandQuery(restarted, 'main', 'follow from the summary');
          await sdkOK(restarted, 'session/wait', scope);
          assert.equal(requests.length, 3);
          const followup = modelTexts(requests[2]);
          assert.ok(followup.includes(nativeCompactionSummary));
          assert.ok(followup.includes('ordinary response'), 'keeps the tail');
          assert.ok(!followup.includes(nativeCompactionPrompt));
          assert.ok(followup.includes('follow from the summary'));
          assert.ok(followup.some(text => text.includes('Current working directory: ')), 'refreshes removed runtime context');
          assert.deepEqual(sdkEvents(restarted.frames,'main').filter(event => event.type === 'turn/start').map(event => event.data.turn), [2]);
          assert.equal(JSON.parse(await readFile(join(root, 'main', '00000001.json'), 'utf8')).messages[0].content, nativeCompactionPrompt);
          await sdkOK(restarted, 'shutdown');
        } finally { await restarted.close(); }
        const legacy = cli(origin, ['run', 'legacy write between SDK sessions'], { DSH_STORE: root, DSH_SESSION: 'main' });
        assert.equal(legacy.status, 0);
        const mixed = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(mixed, 'initialize', route);
          await sdkOK(mixed, 'session/resume', scope);
          await commandQuery(mixed, 'main', 'first SDK write after legacy');
          await sdkOK(mixed, 'session/wait', scope);
          await commandQuery(mixed, 'main', 'check mixed history order');
          await sdkOK(mixed, 'session/wait', scope);
          const ordered = modelTexts(requests.at(-1));
          assert.ok(ordered.indexOf('legacy write between SDK sessions') < ordered.indexOf('first SDK write after legacy'));
          await sdkOK(mixed, 'shutdown');
        } finally { await mixed.close(); }
        const logPath = join(root, '.sdk', 'main', 'events.jsonl');
        const sourceRows = (await readFile(logPath, 'utf8')).trimEnd().split('\n').map(line => JSON.parse(line));
        for (const corrupt of [
          rows => { rows.find(row => row.event.type === 'compaction/summary').afterUser[0].sourceEventSeqs = []; },
          rows => { delete rows.findLast(row => row.user?.type === 'user/message').user.surfaceOp; },
        ]) {
          const rows = structuredClone(sourceRows);
          corrupt(rows);
          await writeFile(logPath, rows.map(row => JSON.stringify(row)).join('\n') + '\n');
          const corrupted = await sdkProcess(origin, config, t);
          try {
            await sdkOK(corrupted, 'initialize', route);
            assert.equal((await corrupted.request('session/resume', scope)).error?.message, 'session_corrupt');
            await sdkOK(corrupted, 'shutdown');
          } finally { await corrupted.close(); }
        }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 15 ${port[0]} failed compaction keeps history and resumes a queued prompt on the new route`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-compact-failure-'));
    const scope = { sessionId: 'demo' };
    const summaryGate = Promise.withResolvers();
    try {
      await withModel((body, response) => {
        if (modelTexts({ body }).at(-1)?.startsWith('You are now acting as a compaction engine')) summaryGate.resolve(response);
        else messagesAnswer(response, 'ordinary response');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DSH_SDK_COMMANDS: 'compact',
          DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'previous-model' };
        const first = await sdkProcess(port, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          await sdkOK(first, 'session/prompt', sdkPrompt('demo', nativeCompactionPrompt));
          await sdkOK(first, 'session/wait', scope);
          await sdkOK(first, 'shutdown');
        } finally { await first.close(); }
        const second = await sdkProcess(port, config, t);
        try {
          await sdkOK(second, 'initialize', { ...route, model: 'current-model' });
          await sdkOK(second, 'session/resume', scope);
          const compact = commandQuery(second, 'demo', '/compact');
          compact.catch(() => {});
          const gate = await Promise.race([summaryGate.promise, second.closed.then(() => {
            throw new Error('runtime closed before summary request');
          })]);
          assert.equal(requests[1].body.model, 'previous-model');
          const receipt = await commandQuery(second, 'demo', 'queued during compaction');
          assert.equal(receipt.kind, 'prompt');
          assert.equal(requests.length, 2);
          messagesAnswer(gate, nativeCompactionPrompt + nativeCompactionPrompt);
          const command = await compact;
          assert.equal(command.execution.result.kind, 'error');
          assert.match(command.execution.result.text, /could not produce a useful summary/);
          await sdkOK(second, 'session/wait', scope);
          assert.equal(requests.length, 3);
          assert.equal(requests[2].body.model, 'current-model');
          assert.ok(modelTexts(requests[2]).includes(nativeCompactionPrompt));
          assert.ok(modelTexts(requests[2]).includes('queued during compaction'));
          const events = sdkEvents(second.frames, 'demo');
          assert.ok(!events.some(e => e.type === 'compaction/summary'));
          assert.ok(events.some(e => e.type === 'compaction/end' && e.data.error));
          assert.equal(second.frames.find(frame => frame.method === 'session.query.completed').params.finishReason, 'error');
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 15 ${origin[0]} to ${recovery[0]} can retry manual compaction after a process dies during summary`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-compact-crash-'));
    const scope = { sessionId: 'demo' };
    const firstSummary = Promise.withResolvers();
    let summaryCalls = 0;
    try {
      await withModel((body, response) => {
        if (modelTexts({ body }).at(-1)?.startsWith('You are now acting as a compaction engine')) {
          if (++summaryCalls === 1) firstSummary.resolve();
          else messagesAnswer(response, nativeCompactionSummary);
        } else messagesAnswer(response, 'ordinary response');
      }, async (env, requests) => {
        const config = { DSH_STORE: root, DSH_SDK_COMMANDS: 'compact',
          DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY };
        const route = { cwd: root, provider: 'deepseek-official', model: 'fixture-model' };
        const first = await sdkProcess(origin, config, t);
        try {
          await sdkOK(first, 'initialize', route);
          await sdkOK(first, 'session/prompt', sdkPrompt('demo', nativeCompactionPrompt));
          await sdkOK(first, 'session/wait', scope);
          void commandQuery(first, 'demo', '/compact').catch(() => {});
          await Promise.race([firstSummary.promise, first.closed.then(() => {
            throw new Error('runtime closed before summary request');
          })]);
          await first.close();
          assert.deepEqual(await first.closed, [null, 'SIGKILL']);
        } finally { await first.close(); }
        const second = await sdkProcess(recovery, config, t);
        try {
          await sdkOK(second, 'initialize', route);
          await sdkOK(second, 'session/resume', scope);
          assert.equal(requests.length, 2);
          const retry = await commandQuery(second, 'demo', '/compact');
          assert.equal(retry.execution.result.kind, 'success');
          assert.ok(modelTexts(requests[2]).includes(nativeCompactionPrompt));
          const log = (await readFile(join(root, '.sdk', 'demo', 'events.jsonl'), 'utf8'))
            .trimEnd().split('\n').map(line => JSON.parse(line).event);
          const crashed = log.find(event => event.type === 'compaction/start');
          const seed = log.find(event => event.type === 'session/end-seed');
          const replacement = log.find(event => event.type === 'compaction/summary');
          assert.ok(crashed.seq < seed.seq && seed.seq < replacement.seq);
          assert.notEqual(crashed.data.compactionId, replacement.data.compactionId);
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

const contextReminder = text => typeof text === 'string' && text.startsWith('<system-reminder>\n');
const modelInputBlocks = body => body.messages.at(-1).content.filter(block => !contextReminder(block.text));

test('chapter 09 SDK lifecycle resumes committed text across processes', deadline, async t => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-resume-'));
  try {
    for (const port of ports) {
      const env = { DSH_STORE: join(root, port[0]) };
      const first = await sdkProcess(port, env, t);
      try {
        const setup = await first.request('initialize', sdkRoute(root));
        assert.deepEqual(setup.result, { serverInfo: { name: 'deepseek-harness-sdk-runtime', version: '0.0.1' } });
        const missing = await first.request('session/wait', { sessionId: 'absent' });
        assert.equal(missing.error.code, -32603);
        const admitted = await first.request('session/query', sdkPrompt('demo', 'remember contract-item'));
        assert.equal(admitted.result.kind, 'prompt');
        assert.equal(typeof admitted.result.messageId, 'string');
        const waited = await first.request('session/wait', { sessionId: 'demo' });
        assert.deepEqual(waited.result, {});
        const events = sdkEvents(first.frames, 'demo');
        assert.ok(events.some(event => event.type === 'agent/inbox/spliced' &&
          event.data.inserted.some(message => message.id === admitted.result.messageId)));
        assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
        assert.deepEqual(await first.request('shutdown').then(frame => frame.result), {});
        assert.deepEqual(await first.closed, [0, null]);
      } finally {
        await first.close();
      }

      const second = await sdkProcess(port, env, t);
      try {
        await second.request('initialize', sdkRoute(root));
        const beforeResume = await second.request('session/prompt', sdkPrompt('demo', 'must resume explicitly'));
        assert.deepEqual(beforeResume.error, { code: -32603, message: 'session_already_exists' });
        assert.deepEqual(await second.request('session/resume', { sessionId: 'demo' }).then(frame => frame.result), {});
        assert.equal(typeof (await second.request('session/prompt', sdkPrompt('demo', 'recall'))).result.messageId, 'string');
        assert.deepEqual(await second.request('session/wait', { sessionId: 'demo' }).then(frame => frame.result), {});
        const response = sdkEvents(second.frames, 'demo').findLast(event => event.type === 'assistant/message');
        assert.equal(response.data.message.content.at(-1).text, 'recall: contract-item');
        assert.deepEqual(await second.request('shutdown').then(frame => frame.result), {});
        assert.deepEqual(await second.closed, [0, null]);
      } finally { await second.close(); }
    }
  } finally { await rm(root, { recursive: true, force: true }); }
});

function messagesToolBatch(response, calls) {
  const events = [
    { type: 'message_start', message: { id: 'fixture', model: 'fixture-model', content: [], usage: { input_tokens: 1 } } },
    ...calls.flatMap(({ id, name }, index) => [
      { type: 'content_block_start', index, content_block: { type: 'tool_use', id, name, input: { id } } },
      { type: 'content_block_stop', index },
    ]),
    { type: 'message_delta', delta: { stop_reason: 'tool_use' }, usage: { output_tokens: 1 } }, { type: 'message_stop' },
  ];
  response.writeHead(200, { 'Content-Type': 'text/event-stream' });
  response.end(events.map(event => `event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`).join(''));
}

for (const [firstPort, secondPort] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  test(`chapter 14 ${firstPort[0]} to ${secondPort[0]} SDK restores directory, notices, and effective model context`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-directory-'));
    const get = 'session/working-directory/get';
    const set = 'session/working-directory/set';
    const target = { sessionId: 'directory' };
    const pending = { sessionId: 'pending-directory-notice' };
    try {
      const origin = await realpath(root);
      const childName = 'child\u2028\u2029' + (process.platform === 'win32' ? '' : '\\u2028');
      const child = join(origin, childName);
      const elsewhere = join(origin, 'elsewhere');
      await mkdir(child);
      await mkdir(elsewhere);
      await mkdir(join(elsewhere, 'nested'));
      await writeFile(join(child, 'file'), 'fixture');
      await symlink(childName, join(origin, 'alias'), 'dir');
      await symlink(join('elsewhere', 'nested'), join(origin, 'physical'), 'dir');
      const homeLeaf = 'dsh-tilde-' + basename(origin);
      await mkdir(join(origin, '~', homeLeaf), { recursive: true });
      const bodies = [];
      await withModel((body, response) => {
        bodies.push(body.messages.flatMap(turn => turn.content.filter(block => block.type === 'text').map(block => block.text)));
        messagesAnswer(response, 'directory observed');
      }, async env => {
        const options = { DSH_STORE: join(origin, 'store'), DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: 'fixture-only' };
        const route = { cwd: origin, provider: 'deepseek-official', model: 'fixture-model' };
        const first = await sdkProcess(firstPort, options, t);
        try {
          await sdkOK(first, 'initialize', route);
          const pathProbe = { sessionId: 'path-probe' };
          if (process.platform !== 'win32') {
            assert.deepEqual(await sdkOK(first, set, { ...pathProbe, path: 'physical/..' }), { cwd: elsewhere });
            assert.equal((await first.request(set, { ...pathProbe, path: 'missing/..' })).error?.code, -32603);
          }
          assert.equal((await first.request(set, { sessionId: 'tilde-probe', path: '~/' + homeLeaf })).error?.code, -32603);
          assert.deepEqual(await sdkOK(first, get, target), { cwd: origin });
          assert.deepEqual(await sdkOK(first, set, { ...target, path: 'alias' }), { cwd: child });
          assert.deepEqual(await sdkOK(first, set, { ...target, path: '.' }), { cwd: child });
          assert.equal((await first.request(set, { ...target, path: 'file' })).error?.code, -32603);
          assert.equal((await first.request(set, { ...target, path: '' })).error?.code, -32603);
          assert.deepEqual(await sdkOK(first, set, { ...target, path: '../' + childName }), { cwd: child });
          assert.deepEqual(await sdkOK(first, get, { sessionId: 'untouched' }), { cwd: origin });
          await sdkOK(first, 'session/wait', target);
          assert.equal(bodies.length, 0);
          assert.deepEqual(sdkEvents(first.frames, target.sessionId).map(event => event.type),
            ['workspace-root/change', 'agent/inbox/spliced']);
          const receipt = await sdkOK(first, 'session/prompt', sdkPrompt(target.sessionId, 'check selected folder'));
          await sdkOK(first, 'session/wait', target);
          assert.equal(bodies.length, 1);
          const notice = `The working directory changed from ${JSON.stringify(origin)} to ${JSON.stringify(child)}.`;
          const parts = bodies[0].join('\n');
          assert.ok(parts.includes(notice) && parts.indexOf(notice) < parts.indexOf('check selected folder'));
          assert.ok(parts.includes('Current working directory: ' + JSON.stringify(child)));
          const events = sdkEvents(first.frames, target.sessionId);
          const injected = events.find(event => event.type === 'agent/inbox/spliced' && event.data.target === 'next-step');
          assert.equal(injected.data.inserted[0].source.kind, 'working-directory');
          const recorded = events.filter(event => event.type === 'user/message').map(event => event.data);
          assert.deepEqual(recorded.map(message => message.source.kind), ['working-directory', 'user', 'runtime-context']);
          assert.equal(recorded[1].id, receipt.messageId);
          assert.deepEqual(await sdkOK(first, set, { ...pending, path: 'elsewhere' }), { cwd: elsewhere });
          await first.close();
          assert.deepEqual(await first.closed, [null, 'SIGKILL']);
        } finally { await first.close(); }
        const second = await sdkProcess(secondPort, options, t);
        try {
          await sdkOK(second, 'initialize', { ...route, cwd: elsewhere });
          await sdkOK(second, 'session/resume', target);
          await sdkOK(second, 'session/resume', { sessionId: 'untouched' });
          await sdkOK(second, 'session/resume', pending);
          assert.deepEqual(await sdkOK(second, get, { sessionId: 'untouched' }), { cwd: origin });
          assert.deepEqual(await sdkOK(second, get, target), { cwd: child });
          await rm(child, { recursive: true });
          assert.deepEqual(await sdkOK(second, get, target), { cwd: origin });
          assert.equal(bodies.length, 1);
          await sdkOK(second, 'session/prompt', sdkPrompt(target.sessionId, 'check recovered folder'));
          await sdkOK(second, 'session/wait', target);
          assert.equal(bodies.length, 2);
          const parts = bodies[1].join('\n');
          assert.ok(parts.includes('Current working directory: ' + JSON.stringify(origin)));
          assert.ok(parts.includes(`The working directory ${JSON.stringify(child)} is unavailable.`));
          assert.equal(bodies[1].filter(text => text.includes('check selected folder')).length, 1);
          await sdkOK(second, 'session/prompt', sdkPrompt(pending.sessionId, 'check notice after force kill'));
          await sdkOK(second, 'session/wait', pending);
          assert.equal(bodies.length, 3);
          assert.ok(bodies[2].some(text => text.includes(`The working directory changed from ${JSON.stringify(origin)} to ${JSON.stringify(elsewhere)}.`)));
          await sdkOK(second, 'shutdown');
        } finally { await second.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test(`chapter 14 ${port[0]} SDK applies a directory change at the next step of a running turn`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-directory-active-'));
    const firstRequest = Promise.withResolvers();
    try {
      const origin = await realpath(root);
      const selected = join(origin, 'selected');
      await mkdir(selected);
      let calls = 0;
      await withModel((_body, response) => {
        if (++calls === 1) firstRequest.resolve(response);
        else messagesAnswer(response, 'after move');
      }, async (env, requests) => {
        const sdk = await sdkProcess(port, { DSH_STORE: join(origin, 'store'),
          DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }, t);
        const sessionId = 'active';
        try {
          const invalidInit = await sdk.request('initialize', { cwd: origin + '\0invalid', provider: 'deepseek-official', model: 'fixture-model' });
          assert.deepEqual(invalidInit.error, { code: -32603, message: 'invalid_initialize' });
          await sdkOK(sdk, 'initialize', { cwd: origin, provider: 'deepseek-official', model: 'fixture-model' });
          await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'read current directory'));
          const response = await Promise.race([firstRequest.promise, sdk.closed.then(() => {
            throw new Error('SDK closed before requesting the model');
          })]);
          assert.deepEqual(await sdkOK(sdk, 'session/working-directory/set', { sessionId, path: 'selected' }), { cwd: selected });
          assert.equal(requests.length, 1);
          messagesAnswer(response, 'before move');
          await sdkOK(sdk, 'session/wait', { sessionId });
          assert.equal(requests.length, 2);
          const first = requests[0].body.messages.flatMap(message => message.content.map(block => block.text)).join('\n');
          const followup = requests[1].body.messages.at(-1).content.map(block => block.text).join('\n');
          assert.ok(first.includes('Current working directory: ' + JSON.stringify(origin)));
          assert.ok(followup.includes('Current working directory: ' + JSON.stringify(selected)));
          assert.ok(followup.includes('The working directory changed from ' + JSON.stringify(origin)));
          assert.deepEqual(sdkEvents(sdk.frames, sessionId).filter(event => event.type === 'step/start').map(event => event.data),
            [{ turn: 1, step: 1 }, { turn: 1, step: 2 }]);
          await rm(selected, { recursive: true });
          await sdkOK(sdk, 'session/prompt', sdkPrompt(sessionId, 'recover during request assembly'));
          await sdkOK(sdk, 'session/wait', { sessionId });
          assert.equal(requests.length, 4);
          const missing = `The working directory ${JSON.stringify(selected)} is unavailable.`;
          const restored = requests[2].body.messages.at(-1).content.map(block => block.text).join('\n');
          assert.ok(restored.includes('Current working directory: ' + JSON.stringify(origin)));
          assert.ok(!restored.includes(missing));
          assert.ok(requests[3].body.messages.at(-1).content.some(block => block.text?.includes(missing)));
          await sdkOK(sdk, 'shutdown');
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

async function crashQueuedReceipt(t, port, recoveryPort) {
  const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-crash-'));
  const started = Promise.withResolvers();
  const startedText = 'started before restart';
  const queuedText = 'queued before restart';
  const newText = 'sent after restart';
  const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
  const scope = { sessionId: 'demo' };
  const successful = async (sdk, method, params) => {
    const frame = await sdk.request(method, params);
    assert.equal(frame.error, undefined, method + ' failed with ' + frame.error?.message);
    return frame.result;
  };
  try {
    await withModel((body, response) => {
      const last = modelInputBlocks(body).at(-1).text;
      if (last === startedText) {
        started.resolve();
        return;
      }
      messagesAnswer(response, 'completed');
    }, async (config, requests) => {
      const env = { DSH_STORE: root, DEEPSEEK_BASE_URL: config.DSH_BASE_URL, DEEPSEEK_API_KEY: config.DEEPSEEK_API_KEY };
      const sdk = await sdkProcess(port, env, t);
      let receipt;
      try {
        await successful(sdk, 'initialize', route);
        await successful(sdk, 'session/prompt', sdkPrompt('demo', startedText));
        const aborted = new Promise((_, reject) => t.signal.addEventListener('abort', () => reject(t.signal.reason), { once: true }));
        await Promise.race([started.promise, aborted]);
        receipt = await successful(sdk, 'session/prompt', sdkPrompt('demo', queuedText));
        const rpcWrite = JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'run', params: { prompt: 'write during ownership' } });
        for (const writer of new Set([port, recoveryPort])) {
          assert.equal(cli(writer, ['run', 'write during ownership'], env).code, 'session_already_open');
          assert.equal(cli(writer, ['rpc'], env, rpcWrite + '\n').output[0].error?.message, 'session_already_open');
        }
        const contender = await sdkProcess(recoveryPort, env, t);
        try {
          await successful(contender, 'initialize', route);
          assert.equal((await contender.request('session/resume', scope)).error?.message, 'session_already_open');
          assert.equal(requests.length, 1);
          await successful(contender, 'shutdown');
          assert.deepEqual(await contender.closed, [0, null]);
        } finally { await contender.close(); }
      } finally { await sdk.close(); }
      assert.deepEqual(await sdk.closed, [null, 'SIGKILL']);

      const restored = await sdkProcess(recoveryPort, env, t);
      try {
        await successful(restored, 'initialize', route);
        await successful(restored, 'session/resume', scope);
        await successful(restored, 'session/wait', scope);
        assert.equal(requests.length, 1, 'resume and wait do not dispatch a model request');
        const followup = await successful(restored, 'session/prompt', sdkPrompt('demo', newText));
        await successful(restored, 'session/wait', scope);
        assert.deepEqual(requests.map(request => request.body.messages.flatMap(message => message.role === 'user'
          ? message.content.map(block => block.text).filter(text => !contextReminder(text)) : [])),
        [[startedText], [startedText, queuedText], [startedText, queuedText, newText]]);
        const events = sdkEvents(restored.frames, 'demo');
        assert.deepEqual(sdkPromptEvents(events).map(event => event.data.id),
          [receipt.messageId, followup.messageId]);
        assert.deepEqual(events.filter(event => event.type === 'turn/end').map(event => event.data.reason.kind), ['completed', 'completed']);
        assert.ok(events[0].seq > sdkEvents(sdk.frames, 'demo').at(-1).seq);
        await successful(restored, 'shutdown');
        assert.deepEqual(await restored.closed, [0, null]);
      } finally { await restored.close(); }
    });
  } finally { await rm(root, { recursive: true, force: true }); }
}

for (const [origin, recovery] of ports.flatMap(a => ports.map(b => [a, b]))) {
  test(`chapter 10 ${origin[0]} to ${recovery[0]} SDK restores a queued receipt after SIGKILL`, deadline,
    t => crashQueuedReceipt(t, origin, recovery));
}

async function repairSDKBoundary(t, port, boundary) {
  const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-checkpoint-'));
  const route = sdkRoute(root);
  const session = 'demo';
  const scope = { sessionId: session };
  const timeline = store => join(store, '.sdk', session, 'events.jsonl');
  const successful = async (sdk, method, params) => {
    const frame = await sdk.request(method, params);
    assert.equal(frame.error, undefined, method + ' failed with ' + frame.error?.message);
    return frame.result;
  };
  const use = async (store, fn) => {
    const sdk = await sdkProcess(port, { DSH_STORE: store }, t);
    try {
      await successful(sdk, 'initialize', route);
      await fn(sdk);
      await successful(sdk, 'shutdown');
      assert.deepEqual(await sdk.closed, [0, null]);
    } finally { await sdk.close(); }
  };
  try {
    const committed = boundary === 'committed';
    const store = join(root, boundary);
    let receipt;
    await use(store, async sdk => {
      receipt = await successful(sdk, 'session/prompt', sdkPrompt(session, 'remember one'));
      await successful(sdk, 'session/wait', scope);
    });

    // Cut the real log at exact record boundaries. Preserve the completed
    // revision only for the case where the crash follows commit.
    const lines = (await readFile(timeline(store), 'utf8')).trimEnd().split('\n');
    const cutAt = committed ? 'assistant/message' : 'step/start';
    const cut = lines.findIndex(line => JSON.parse(line).event.type === cutAt);
    assert.ok(cut > 0);
    if (!committed) await unlink(join(store, session, '00000001.json'));
    let partial = '{"event":';
    if (boundary === 'torn-first-step') {
      const groupedUser = lines[cut].indexOf(',"user":');
      partial = groupedUser === -1 ? lines[cut] + '\n{"event":' : lines[cut].slice(0, groupedUser + 8);
    }
    await writeFile(timeline(store), lines.slice(0, cut).join('\n') + '\n' + partial);

    // A second restart must project the same repaired queue before it is awakened.
    await use(store, async sdk => {
      await successful(sdk, 'session/resume', scope);
      await successful(sdk, 'session/wait', scope);
      assert.equal(sdkEvents(sdk.frames, session).length, 0);
    });
    await use(store, async sdk => {
      await successful(sdk, 'session/resume', scope);
      const followup = await successful(sdk, 'session/prompt', sdkPrompt(session, 'recall'));
      await successful(sdk, 'session/wait', scope);
      const events = sdkEvents(sdk.frames, session);
      assert.deepEqual(sdkPromptEvents(events).map(event => event.data.id),
        committed ? [followup.messageId] : [receipt.messageId, followup.messageId]);
      assert.equal(events.findLast(event => event.type === 'assistant/message').data.message.content[0].text, 'recall: one');
    });
    const replay = await cliAsync(port, ['replay', session], { DSH_STORE: store }, t.signal);
    assert.equal(replay.status, 0);
    assert.equal(replay.output[0].length, 2);
    const repaired = (await readFile(timeline(store), 'utf8')).trimEnd().split('\n').map(line => JSON.parse(line).event);
    assert.equal(repaired.filter(event => event.type === 'turn/end' && event.data.reason.kind === 'interrupted').length, 1);
  } finally { await rm(root, { recursive: true, force: true }); }
}

for (const port of ports) {
  test(`chapter 10 ${port[0]} SDK repairs an unopened claim and respects a committed revision`,
    { ...deadline, concurrency: 3 }, t => Promise.all(['claimed', 'torn-first-step', 'committed'].map(boundary =>
      t.test(boundary, sub => repairSDKBoundary(sub, port, boundary)))));
}

async function crashToolTail(t, port, recoveryPort) {
  const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-tool-tail-'));
  const source = join(root, 'source');
  const cut = join(root, 'crash-prefix');
  const directory = store => join(store, '.sdk', 'demo');
  const timeline = store => join(directory(store), 'events.jsonl');
  const scope = { sessionId: 'demo' };
  const started = Promise.withResolvers();
  const ids = ['fixture-settled', 'fixture-started', 'fixture-queued'];
  const successful = async (sdk, method, params) => {
    const response = await sdk.request(method, params);
    assert.equal(response.error, undefined, `${method}: ${response.error?.message}`);
    return response.result;
  };
  try {
    await withModel((body, res) => {
      const last = modelInputBlocks(body).at(-1);
      if (last.type === 'tool_result') {
        started.resolve();
        return;
      }
      if (last.text === 'wake after the crash') {
        messagesAnswer(res, 'recovered');
        return;
      }
      const blocks = ids.map(id => ({ type: 'tool_use', id, name: 'catalog_status', input: {} }));
      const events = [
        { type: 'message_start', message: { id: 'fixture', model: 'fixture-model', content: [], usage: { input_tokens: 1 } } },
        ...blocks.flatMap((content_block, index) => [
          { type: 'content_block_start', index, content_block }, { type: 'content_block_stop', index },
        ]),
        { type: 'message_delta', delta: { stop_reason: 'tool_use' }, usage: { output_tokens: 1 } }, { type: 'message_stop' },
      ];
      res.writeHead(200, { 'Content-Type': 'text/event-stream' });
      res.end(events.map(event => `event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`).join(''));
    }, async (config, requests) => {
      const env = { DEEPSEEK_BASE_URL: config.DSH_BASE_URL, DEEPSEEK_API_KEY: config.DEEPSEEK_API_KEY,
        DSH_MAX_PARALLEL_TOOL_CALLS: '1' };
      const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
      const initial = await sdkProcess(port, { ...env, DSH_STORE: source }, t);
      try {
        await successful(initial, 'initialize', route);
        await successful(initial, 'session/prompt', sdkPrompt('demo', 'start a batch'));
        const aborted = new Promise((_, reject) => t.signal.addEventListener('abort', () => reject(t.signal.reason), { once: true }));
        await Promise.race([started.promise, aborted]);
      } finally { await initial.close(); }
      assert.deepEqual(await initial.closed, [null, 'SIGKILL']);
      assert.equal(requests.length, 2);

      const rows = (await readFile(timeline(source), 'utf8')).trimEnd().split('\n').map(line => JSON.parse(line));
      const index = rows.findIndex(({ event }) => event.type === 'tool/call' && event.data.callId === ids[1]);
      assert.ok(index > 0, 'SDK must persist the actual tool start before dispatch');
      const start = rows[index].event;
      const actual = rows.slice(0, index).find(({ event }) => event.type === 'tool/result').event;
      assert.equal(actual.data.message.source.callId, ids[0]);
      const closedStep = rows.find(({ event }) => event.type === 'step/end').event;
      const completedThird = rows.find(({ event }) => event.type === 'tool/result' && event.data.message.source.callId === ids[2]).event;
      const corruptStore = join(root, 'corrupt-prefix');
      await mkdir(directory(corruptStore), { recursive: true });
      for (const invalid of [closedStep, { ...completedThird, sourceEventSeqs: undefined }]) {
        const prefix = [...rows.slice(0, index + 1), { event: { ...invalid, seq: start.seq + 1, time: start.time } }];
        await writeFile(timeline(corruptStore), prefix.map(row => JSON.stringify(row)).join('\n') + '\n');
        const sdk = await sdkProcess(recoveryPort, { ...env, DSH_STORE: corruptStore }, t);
        try {
          await successful(sdk, 'initialize', route);
          assert.equal((await sdk.request('session/resume', scope)).error?.message, 'session_corrupt');
        } finally { await sdk.close(); }
      }
      await mkdir(directory(cut), { recursive: true });
      await writeFile(timeline(cut), rows.slice(0, index + 1).map(row => JSON.stringify(row)).join('\n') + '\n');

      const use = async run => {
        const sdk = await sdkProcess(recoveryPort, { ...env, DSH_STORE: cut }, t);
        try {
          await successful(sdk, 'initialize', route);
          await successful(sdk, 'session/resume', scope);
          await successful(sdk, 'session/wait', scope);
          assert.equal(requests.length, 2, 'recovery must stay offline');
          await run(sdk);
          await successful(sdk, 'shutdown');
        } finally { await sdk.close(); }
      };
      await use(async () => {});
      // Simulate the next interruption partway through appending the repair.
      // The surviving synthesized outcome must remain in place on the next resume.
      const repaired = (await readFile(timeline(cut), 'utf8')).trimEnd().split('\n');
      assert.equal(JSON.parse(repaired[index + 1]).event.data.error.code, 'TOOL_OUTCOME_UNKNOWN');
      await writeFile(timeline(cut), repaired.slice(0, index + 2).join('\n') + '\n{"event":');
      await use(async sdk => {
        await successful(sdk, 'session/prompt', sdkPrompt('demo', 'wake after the crash'));
        await successful(sdk, 'session/wait', scope);
      });
      assert.equal(requests.length, 3);
      const assistant = requests[2].body.messages.find(message => message.role === 'assistant');
      assert.deepEqual(assistant.content.map(block => block.id), ids);
      const results = requests[2].body.messages.flatMap(message => message.content.filter(block => block.type === 'tool_result'));
      assert.deepEqual(results.map(result => [result.tool_use_id, result.is_error ?? false]),
        ids.map((id, i) => [id, i !== 0]));
      assert.equal(results[0].content[0].text, 'catalog:ok');
      assert.match(results[1].content[0].text, /outcome is unknown/i);
      assert.match(results[2].content[0].text, /before .* recorded .* started/i);

      const eventTail = (await readFile(timeline(cut), 'utf8')).trimEnd().split('\n').map(line => JSON.parse(line).event);
      const repair = eventTail.slice(index + 1, index + 5);
      assert.deepEqual(repair.map(event => [event.seq, event.time, event.type]), [
        [start.seq + 1, start.time, 'tool/result'], [start.seq + 2, start.time, 'tool/result'],
        [start.seq + 3, start.time, 'step/end'], [start.seq + 4, start.time, 'turn/end'],
      ]);
      assert.deepEqual(repair.slice(0, 2).map(event => [event.data.message.source.callId, event.data.error.code, event.sourceEventSeqs]), [
        [ids[1], 'TOOL_OUTCOME_UNKNOWN', [start.seq]], [ids[2], 'TOOL_NOT_STARTED', undefined],
      ]);
      assert.equal(repair[3].data.reason.kind, 'interrupted');
      assert.equal(eventTail.filter(event => event.type === 'tool/result').length, 3);
    });
  } finally { await rm(root, { recursive: true, force: true }); }
}

for (const [origin, recovery] of ports.flatMap(a => ports.map(b => [a, b]))) {
  test(`chapter 11 ${origin[0]} to ${recovery[0]} SDK preserves and repairs tool outcomes`, deadline,
    t => crashToolTail(t, origin, recovery));
}

test('chapter 12 SDK rejects an invalid tool parallelism limit at startup', () => {
  for (const port of ports) {
    for (const limit of ['0', '1.5', '-1', '9007199254740992']) {
      assert.deepEqual(cli(port, ['--profile', 'sdk-minimal'], { DSH_MAX_PARALLEL_TOOL_CALLS: limit }, ''),
        { status: 1, output: [], code: 'invalid_config' });
    }
    for (const limit of ['', '002', '9007199254740991']) {
      assert.deepEqual(cli(port, ['--profile', 'sdk-minimal'], { DSH_MAX_PARALLEL_TOOL_CALLS: limit }, ''),
        { status: 0, output: [], code: '' });
    }
  }
});

let goSchedulerFixture;
function schedulerPort(language) {
  if (language === 'TypeScript') return [language, process.execPath, ['tests/sdk-scheduler-fixture.mjs']];
  if (!goSchedulerFixture) {
    const suffix = process.platform === 'win32' ? '.exe' : '';
    const binary = process.env.DSH_TEST_GO_SCHEDULER_BIN || './dist/dsh-go-scheduler' + suffix;
    if (!process.env.DSH_TEST_GO_SCHEDULER_BIN) {
      const build = spawnSync('go', ['test', '-c', '-ldflags=-s -w', '-o', '../' + binary, './cmd/dsh'], {
        cwd: 'go', encoding: 'utf8', timeout: 15_000,
      });
      assert.ifError(build.error && new Error('Go scheduler fixture build ' + (build.error.code ?? 'failed')));
      assert.equal(build.status, 0, 'could not build the Go scheduler fixture');
    }
    goSchedulerFixture = binary;
  }
  return [language, goSchedulerFixture, ['-test.run=^TestSDKToolHarness$', '--']];
}

// Full verification passes its tested binary. Standalone runs build the Go
// fixture before starting the 10 s scenario clock. Its own
// compiler deadline stays at 15 s. The TypeScript shutdown test also
// reopens its log in this binary.
test.beforeEach(t => {
  if (/^chapter 12 Go SDK (refills|reclassifies|drains)|^chapter 12 TypeScript SDK drains/.test(t.name)) {
    schedulerPort('Go');
  }
});

async function withToolGates(t, run) {
  const { EventEmitter, once } = await import('node:events');
  const changed = new EventEmitter();
  const running = new Map();
  const cancelled = new Set();
  const classified = new Set();
  const server = createServer((request, response) => {
    const [, kind, id] = request.url.split('/');
    if (kind === 'run') running.set(id, response);
    else if (kind === 'abort') {
      cancelled.add(id);
      response.end('observed');
    } else if (kind === 'classify') {
      classified.add(id);
      response.end('observed');
    } else response.writeHead(404).end();
    changed.emit('gate');
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  try {
    const reached = async (kind, ids) => {
      const ongoing = kind === 'abort' ? cancelled : kind === 'classify' ? classified : running;
      const signal = AbortSignal.any([t.signal, AbortSignal.timeout(2500)]);
      while (!ids.every(id => ongoing.has(id))) await once(changed, 'gate', { signal });
    };
    await run({
      url: `http://127.0.0.1:${server.address().port}`, reached, running,
      release: id => running.get(id).end(`settled:${id}`),
    });
  } finally {
    server.closeAllConnections();
    await new Promise(done => server.close(done));
  }
}

async function sdkOK(sdk, method, params) {
  const frame = await sdk.request(method, params);
  assert.equal(frame.error, undefined, `${method}: ${frame.error?.message}`);
  return frame.result;
}

async function checkRollingToolBatch(t, language, dynamic) {
    const root = await mkdtemp(join(tmpdir(), 'dsh-tool-rolling-'));
    const calls = ['a', 'b', 'c', 'x', 'd', 'e'].map(id => ({ id,
      name: id === 'x' ? 'fixture_exclusive' : id === 'c' && dynamic ? 'fixture_dynamic' : 'fixture_parallel' }));
    const scope = { sessionId: 'demo' };
    const route = { cwd: root, provider: 'deepseek-official', model: 'fixture-model' };
    try {
      await withToolGates(t, async gates => withModel((body, response) => {
        if (body.messages.at(-1).content[0].type === 'tool_result') messagesAnswer(response, 'ordered');
        else messagesToolBatch(response, calls);
      }, async (env, requests) => {
        const sdk = await sdkProcess(schedulerPort(language), {
          DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY,
          DSH_TEST_TOOL_URL: gates.url, DSH_MAX_PARALLEL_TOOL_CALLS: dynamic ? '3' : '2',
        }, t);
        const visible = kind => sdkEvents(sdk.frames, 'demo').filter(event => event.type === kind);
        try {
          await sdkOK(sdk, 'initialize', route);
          await sdkOK(sdk, 'session/prompt', sdkPrompt('demo', 'gated tool batch'));
          await gates.reached('run', ['a', 'b']);
          if (dynamic) await gates.reached('classify', ['c']);
          assert.deepEqual(new Set(gates.running.keys()), new Set(['a', 'b']));

          gates.release('b');
          await gates.reached('run', ['c']);
          assert.deepEqual(visible('tool/call').map(event => event.data.callId), ['a', 'b', 'c']);
          assert.equal(visible('tool/result').length, 0);
          assert.equal(requests.length, 1);
          gates.release('c');
          assert.ok(!gates.running.has('x'));
          gates.release('a');
          await gates.reached('run', ['x']);
          assert.deepEqual(visible('tool/result').map(event => event.data.message.toolCallId), ['a', 'b', 'c']);
          assert.ok(!gates.running.has('d') && !gates.running.has('e'));
          gates.release('x');
          await gates.reached('run', ['d', 'e']);
          gates.release('e');
          gates.release('d');
          await sdkOK(sdk, 'session/wait', scope);

          const starts = new Map(visible('tool/call').map(event => [event.data.callId, event.seq]));
          const ids = calls.map(call => call.id);
          assert.deepEqual([...starts.keys()], ids);
          assert.deepEqual(visible('tool/result').map(event => [event.data.message.toolCallId, event.sourceEventSeqs]),
            ids.map(id => [id, [starts.get(id)]]));
          assert.deepEqual(requests[1].body.messages.at(-1).content.map(block => [block.tool_use_id, block.content[0].text]),
            ids.map(id => [id, `settled:${id}`]));
          await sdkOK(sdk, 'shutdown');
          assert.deepEqual(await sdk.closed, [0, null]);
        } finally { await sdk.close(); }
      }));
    } finally { await rm(root, { recursive: true, force: true }); }
}

for (const language of ports.map(port => port[0])) {
  test(`chapter 12 ${language} SDK refills the pool and drains both sides of an exclusive barrier`, deadline,
    t => checkRollingToolBatch(t, language, false));
  test(`chapter 12 ${language} SDK reclassifies a blocked call after one body settles`, deadline,
    t => checkRollingToolBatch(t, language, true));

  test(`chapter 12 ${language} SDK drains ten active tools and pairs skipped calls on shutdown`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-tool-cancel-'));
    const calls = Array.from({ length: 12 }, (_, i) => ({ id: `c${i + 1}`, name: 'fixture_parallel' }));
    const ids = calls.map(call => call.id);
    const active = ids.slice(0, 10);
    const route = { cwd: root, provider: 'deepseek-official', model: 'fixture-model' };
    const scope = { sessionId: 'demo' };
    try {
      await withToolGates(t, async gates => withModel((body, response) => {
        if (modelInputBlocks(body).at(-1).text === 'wake after shutdown') messagesAnswer(response, 'recovered');
        else messagesToolBatch(response, calls);
      }, async (env, requests) => {
        const options = { DSH_STORE: root, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY,
          DSH_TEST_TOOL_URL: gates.url, DSH_AUDIT: '1' };
        const sdk = await sdkProcess(schedulerPort(language), options, t);
        try {
          await sdkOK(sdk, 'initialize', route);
          await sdkOK(sdk, 'session/prompt', sdkPrompt('demo', 'fill default slots'));
          await gates.reached('run', active);
          assert.deepEqual(new Set(gates.running.keys()), new Set(active));

          let acknowledged = false;
          const shutdown = sdkOK(sdk, 'shutdown').then(() => { acknowledged = true; });
          void shutdown.catch(() => {});
          await gates.reached('abort', active);
          assert.equal(acknowledged, false);
          for (const id of [...active].reverse()) gates.release(id);
          await shutdown;
          assert.deepEqual(await sdk.closed, [0, null]);
        } finally { await sdk.close(); }
        assert.equal(requests.length, 1);
        assert.deepEqual(new Set(gates.running.keys()), new Set(active));
        const port = ports.find(port => port[0] === language);
        const [attempt] = cli(port, ['attempts', 'demo'], { DSH_STORE: root }).output[0];
        assert.equal(attempt.events.at(-1).code, 'provider_transport');
        const log = (await readFile(join(root, '.sdk', 'demo', 'events.jsonl'), 'utf8')).trimEnd()
          .split('\n').map(line => JSON.parse(line).event);
        const header = log.find(event => event.type === 'request/header').data.header;
        assert.deepEqual(header.adapterDefaults, { reasoningEffort: true, maxTokens: true });
        assert.equal(header.config.reasoningEffort, 'high');
        assert.equal(header.config.maxTokens, 256000);
        const starts = new Map(log.filter(event => event.type === 'tool/call').map(event => [event.data.callId, event.seq]));
        assert.deepEqual([...starts.keys()], ids);
        const results = log.filter(event => event.type === 'tool/result');
        assert.deepEqual(results.map(event => [event.data.message.toolCallId, event.data.error.name, event.data.error.code,
          event.sourceEventSeqs, event.data.message.isError]), ids.map((id, i) =>
          [id, 'AbortError', i < 10 ? 'ABORTED' : 'ABORTED_BEFORE_DISPATCH', [starts.get(id)], true]));
        assert.ok(results[9].seq < starts.get('c11'));
        assert.deepEqual(log.at(-1).data.reason, { kind: 'aborted', reason: { kind: 'disposed' } });

        const recovery = ports.find(port => port[0] !== language)[0];
        const resumed = await sdkProcess(schedulerPort(recovery), options, t);
        try {
          await sdkOK(resumed, 'initialize', route);
          await sdkOK(resumed, 'session/resume', scope);
          await sdkOK(resumed, 'session/wait', scope);
          assert.equal(requests.length, 1);
          await sdkOK(resumed, 'session/prompt', sdkPrompt('demo', 'wake after shutdown'));
          await sdkOK(resumed, 'session/wait', scope);
          const blocks = requests[1].body.messages.flatMap(message => message.content.filter(block => block.type === 'tool_result'));
          assert.deepEqual(blocks.map(block => [block.tool_use_id, block.is_error, block.content[0].text]),
            ids.map((id, i) => [id, true, i < 10 ? 'Error: tool call aborted' : 'Error: tool call aborted before dispatch']));
          await sdkOK(resumed, 'shutdown');
          assert.deepEqual(await resumed.closed, [0, null]);
        } finally { await resumed.close(); }
      }));
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const [origin, recovery] of [ports, [...ports].reverse()]) {
  test(`chapter 13 ${origin[0]} to ${recovery[0]} SDK replays native thinking for the matching model`, deadline, async t => {
    const root = await mkdtemp(join(tmpdir(), 'dsh-thinking-replay-'));
    const fixtureReasoning = 'synthetic reasoning';
    const fixtureSignature = 'fixture-signature';
    const model = 'thinking-fixture';
    const scope = { sessionId: 'thinking' };
    try {
      let requestCount = 0;
      await withModel((_body, res) => {
        if (++requestCount !== 1) { messagesAnswer(res, 'finished'); return; }
        const events = [
          { type: 'message_start', message: { usage: { input_tokens: 1 } } },
          { type: 'content_block_start', index: 0, content_block: { type: 'thinking', thinking: '', signature: '' } },
          { type: 'content_block_delta', index: 0, delta: { type: 'thinking_delta', thinking: fixtureReasoning } },
          { type: 'content_block_delta', index: 0, delta: { type: 'signature_delta', signature: 'fixture-' } },
          { type: 'content_block_delta', index: 0, delta: { type: 'signature_delta', signature: 'signature' } },
          { type: 'content_block_stop', index: 0 },
          { type: 'content_block_start', index: 1, content_block: { type: 'thinking', thinking: '' } },
          { type: 'content_block_stop', index: 1 },
          { type: 'content_block_start', index: 2, content_block: { type: 'tool_use', id: 'call-a', name: 'catalog_status', input: {} } },
          { type: 'content_block_stop', index: 2 },
          { type: 'message_delta', delta: { stop_reason: 'tool_use' }, usage: { output_tokens: 1 } },
          { type: 'message_stop' },
        ];
        res.writeHead(200, { 'Content-Type': 'text/event-stream' });
        res.end(events.map(event => `event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`).join(''));
      }, async (config, requests) => {
        const env = { DSH_STORE: root, DEEPSEEK_BASE_URL: config.DSH_BASE_URL, DEEPSEEK_API_KEY: config.DEEPSEEK_API_KEY };
        const use = async (port, selected, resume, check) => {
          const sdk = await sdkProcess(port, env, t);
          try {
            await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: selected });
            if (resume) await sdkOK(sdk, 'session/resume', scope);
            await sdkOK(sdk, 'session/prompt', sdkPrompt('thinking', resume ? 'after restart' : 'request a tool'));
            await sdkOK(sdk, 'session/wait', scope);
            const events = sdkEvents(sdk.frames, 'thinking');
            assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
            check?.(events);
            await sdkOK(sdk, 'shutdown');
          } finally { await sdk.close(); }
        };
        await use(origin, model, false, events => {
          const message = events.find(event => event.type === 'assistant/message').data.message;
          assert.deepEqual(message.content[0], { type: 'reasoning', text: fixtureReasoning });
          assert.deepEqual(message.source.replayState, {
            response: { kind: 'deepseek-messages', version: 1, model },
            blocks: [{ type: 'reasoning', signature: fixtureSignature }, { type: 'reasoning' }, { type: 'tool-call' }],
          });
          assert.equal(events.findLast(event => event.type === 'assistant/message').data.message.content[0].text, 'finished');
        });
        await use(recovery, model, true);
        await use(recovery, 'changed-fixture', true);
        const prior = request => request.body.messages.find(item => item.role === 'assistant').content[0];
        assert.deepEqual(prior(requests[1]), { type: 'thinking', thinking: fixtureReasoning, signature: fixtureSignature });
        assert.deepEqual(prior(requests[2]), prior(requests[1]));
        assert.deepEqual(requests[2].body.messages.find(item => item.role === 'assistant').content[1], { type: 'thinking', thinking: '' });
        assert.deepEqual(prior(requests[3]), { type: 'thinking', thinking: fixtureReasoning });
        const log = join(root, '.sdk', scope.sessionId, 'events.jsonl');
        const rows = (await readFile(log, 'utf8')).trimEnd().split('\n').map(line => JSON.parse(line));
        const firstAssistant = rows.find(row => row.event.type === 'assistant/message').event.data.message;
        firstAssistant.source.replayState.response.version = 2;
        await writeFile(log, rows.map(row => JSON.stringify(row)).join('\n') + '\n');
        await use(recovery, model, true);
        assert.deepEqual(prior(requests[4]), { type: 'thinking', thinking: fixtureReasoning });
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

test('chapter 09 SDK receipts precede blocked providers and sessions execute independently', deadline, async t => {
  let held = new Map();
  const { EventEmitter, once } = await import('node:events');
  const traffic = new EventEmitter();
  const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-fifo-'));
  const signal = t.signal;
  const hit = async key => {
    while (!held.has(key)) await once(traffic, 'request', { signal });
    return held.get(key);
  };
  try {
    await withModel((body, res) => {
      const text = body.messages.at(-1).content[0].text;
      held.set(text, res);
      traffic.emit('request');
    }, async (env, requests) => {
      for (const port of ports) {
        held = new Map();
        const offset = requests.length;
        const sdk = await sdkProcess(port, {
          DSH_STORE: join(root, port[0]), DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: 'fixture-only',
        }, t);
        try {
          const init = await sdk.request('initialize', { cwd: root, provider: 'deepseek-official', model: 'fixture-model' });
          assert.ok(init.result?.serverInfo);
          const a = await sdk.request('session/prompt', sdkPrompt('a', 'first'));
          assert.equal(typeof a.result.messageId, 'string');
          const first = await hit('first');
          const b = await sdk.request('session/prompt', sdkPrompt('a', 'second'));
          assert.equal(typeof b.result.messageId, 'string');
          const pendingA = sdk.request('session/wait', { sessionId: 'a' });
          pendingA.catch(() => {});
          const other = await sdk.request('session/query', sdkPrompt('b', 'other'));
          assert.equal(other.result.kind, 'prompt');
          const concurrent = await hit('other');
          assert.ok(!held.has('second'));
          messagesAnswer(concurrent, 'other finish');
          assert.deepEqual(await sdk.request('session/wait', { sessionId: 'b' }).then(frame => frame.result), {});
          assert.ok(!held.has('second'));
          messagesAnswer(first, 'first finish');
          const second = await hit('second');
          messagesAnswer(second, 'second finish');
          assert.deepEqual((await pendingA).result, {});
          const events = sdkEvents(sdk.frames, 'a');
          assert.deepEqual(events.map(event => event.seq), events.map((_, index) => index + 1));
          assert.deepEqual(events.filter(event => event.type === 'assistant/message').map(event =>
            event.data.message.content.at(-1).text), ['first finish', 'second finish']);
          assert.deepEqual(requests.slice(offset).map(request => request.url), Array(3).fill('/v1/messages'));
          assert.deepEqual(requests.at(-1).body.messages.map(message => message.role), ['user', 'assistant', 'user']);
          assert.deepEqual(await sdk.request('shutdown').then(frame => frame.result), {});
          assert.deepEqual(await sdk.closed, [0, null]);
        } finally { await sdk.close(); }
      }
    });
  } finally { await rm(root, { recursive: true, force: true }); }
});

test('chapter 09 SDK Messages carries successful and failed tool results in one correlated user turn', deadline, async t => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-tools-'));
  const lastText = 'tool outcome recorded';
  try {
    await withModel((body, res) => {
      if (body.messages.at(-1).content[0].type === 'tool_result') {
        messagesAnswer(res, lastText);
        return;
      }
      const events = [
        { type: 'message_start', message: { id: 'fixture', model: 'fixture-model', content: [], usage: { input_tokens: 1 } } },
        { type: 'content_block_start', index: 7, content_block: { type: 'text', text: 'before' } },
        { type: 'content_block_stop', index: 7 },
        { type: 'content_block_start', index: 0, content_block: { type: 'tool_use', id: 'tool-status', name: 'catalog_status', input: {} } },
        { type: 'content_block_stop', index: 0 },
        { type: 'content_block_start', index: 1, content_block: { type: 'tool_use', id: 'tool-total', name: 'catalog_total', input: {} } },
        { type: 'content_block_delta', index: 1, delta: { type: 'input_json_delta', partial_json: '{"quantity":' } },
        { type: 'content_block_delta', index: 1, delta: { type: 'input_json_delta', partial_json: '0}' } },
        { type: 'content_block_stop', index: 1 },
        { type: 'content_block_start', index: 3, content_block: { type: 'text', text: 'after' } },
        { type: 'content_block_stop', index: 3 },
        { type: 'message_delta', delta: { stop_reason: 'tool_use' }, usage: { output_tokens: 1 } },
        { type: 'message_stop' },
      ];
      res.writeHead(200, { 'Content-Type': 'text/event-stream' });
      res.end(events.map(event => 'event: ' + event.type + '\ndata: ' + JSON.stringify(event) + '\n\n').join(''));
    }, async (env, requests) => {
      for (const port of ports) {
        const offset = requests.length;
        const sdk = await sdkProcess(port, {
          DSH_STORE: join(root, port[0]), DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: 'fixture-only',
        }, t);
        try {
          await sdk.request('initialize', { cwd: root, provider: 'deepseek-official', model: 'fixture-model' });
          assert.equal(typeof (await sdk.request('session/prompt', sdkPrompt('tools', 'provider roundtrip')))
            .result.messageId, 'string');
          assert.deepEqual((await sdk.request('session/wait', { sessionId: 'tools' })).result, {});
          const [first, second] = requests.slice(offset);
          assert.equal(first.body.tools[1].input_schema.properties.quantity.type, 'integer');
          assert.deepEqual(second.body.messages.map(message => message.role), ['user', 'assistant', 'user']);
          assert.deepEqual(second.body.messages[1].content.map(block => [block.type, block.id ?? block.text]),
            [['text', 'before'], ['tool_use', 'tool-status'], ['tool_use', 'tool-total'], ['text', 'after']]);
          assert.deepEqual(second.body.messages[2].content, [
            { type: 'tool_result', tool_use_id: 'tool-status', content: [{ type: 'text', text: 'catalog:ok' }], is_error: false },
            { type: 'tool_result', tool_use_id: 'tool-total', content: [{ type: 'text', text: 'invalid_arguments' }], is_error: true },
          ]);
          const assistant = sdkEvents(sdk.frames, 'tools').findLast(event => event.type === 'assistant/message');
          assert.equal(assistant.data.message.content.at(-1).text, lastText);
          await sdk.request('shutdown');
          assert.deepEqual(await sdk.closed, [0, null]);
        } finally { await sdk.close(); }
      }
    });
  } finally { await rm(root, { recursive: true, force: true }); }
});

test('chapter 09 SDK shutdown and EOF cancel a blocked provider before exit', deadline, async t => {
  const { EventEmitter, once } = await import('node:events');
  const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-shutdown-'));
  const arrivals = new EventEmitter();
  let inFlight;
  try {
    await withModel((_body, response) => {
      inFlight = once(response, 'close');
      arrivals.emit('request');
    }, async (env, requests) => {
      for (const port of ports) {
        for (const operation of ['shutdown', 'eof']) {
          inFlight = undefined;
          const initialRequests = requests.length;
          const store = join(root, port[0] + '-' + operation);
          const sdk = await sdkProcess(port, {
            DSH_STORE: store, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: 'fixture-only',
          }, t);
          try {
            await sdk.request('initialize', { cwd: root, provider: 'deepseek-official', model: 'fixture-model' });
            await sdk.request('session/prompt', sdkPrompt('demo', 'blocked until shutdown'));
            while (!inFlight) await once(arrivals, 'request', { signal: t.signal });
            await sdk.request('session/prompt', sdkPrompt('demo', 'queued until shutdown'));
            if (operation === 'shutdown') {
              const stopped = await sdk.request('shutdown');
              assert.deepEqual(stopped.result, {});
            } else sdk.closeInput();
            await inFlight;
            assert.deepEqual(await sdk.closed, [0, null]);
            assert.equal(requests.length - initialRequests, 1);
            assert.deepEqual(cli(port, ['replay', 'demo'], { DSH_STORE: store }).output[0], []);
          } finally { await sdk.close(); }
        }
      }
    });
  } finally { await rm(root, { recursive: true, force: true }); }
});

test('chapter 09 SDK native truncated Messages stream settles error without committing', deadline, async t => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-sdk-truncation-'));
  try {
    await withModel((_body, response) => {
      response.writeHead(200, { 'Content-Type': 'text/event-stream' });
      response.end('event: message_start\ndata: {"type":"message_start","message":{"content":[],"usage":{"input_tokens":1}}}\n\n');
    }, async env => {
      for (const port of ports) {
        const store = join(root, port[0]);
        const sdk = await sdkProcess(port, {
          DSH_STORE: store, DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: 'fixture-only',
        }, t);
        try {
          await sdk.request('initialize', { cwd: root, provider: 'deepseek-official', model: 'fixture-model' });
          await sdk.request('session/prompt', sdkPrompt('demo', 'truncated response'));
          assert.deepEqual((await sdk.request('session/wait', { sessionId: 'demo' })).result, {});
          const event = sdkEvents(sdk.frames, 'demo').findLast(event => event.type === 'turn/end');
          assert.equal(event.data.reason.kind, 'error');
          assert.deepEqual(event.data.reason.error, { code: 'STREAM_CLOSED', message: 'DeepSeek Messages stream ended before message_stop' });
          assert.deepEqual(cli(port, ['replay', 'demo'], { DSH_STORE: store }).output[0], []);
          await sdk.request('shutdown');
          assert.deepEqual(await sdk.closed, [0, null]);
        } finally { await sdk.close(); }
      }
    });
  } finally { await rm(root, { recursive: true, force: true }); }
});

test('chapter 10 fork seed closes only the inherited tail without dispatching a tool', async () => {
  const sample = JSON.parse(await readFile('tests/fixtures/fork.json', 'utf8'));
  function fork(value) {
    const result = both(['fork-seed'], {}, JSON.stringify(value));
    assert.equal(result.status, 0, result.code);
    return result.output[0];
  }
  const { events } = sample;
  for (const boundary of [0, 1, 2, 3, 4, 5, 6, 7]) {
    const result = fork({ events, boundary });
    assert.equal(result.inheritedEventCount, boundary + 1);
    assert.deepEqual(result.events.slice(0, boundary + 1), events.slice(0, boundary + 1));
    assert.deepEqual(result.events.map(e => e.seq), result.events.map((_, i) => i));
    const tail = result.events.slice(boundary + 1);
    assert.ok(tail.every(e => e.time === events[boundary].time));
    assert.equal(tail[0].type, 'session/end-seed');
    assert.deepEqual(tail[0].data, { inherited: true });
    const calls = boundary < 2 || boundary >= 6 ? [] : boundary === 5 ? ['b', 'c'] : ['a', 'b', 'c'];
    assert.deepEqual(tail.map(e => e.type), ['session/end-seed', ...calls.map(() => 'tool/result'),
      ...(boundary >= 1 && boundary < 6 ? ['step/end'] : []), ...(boundary < 7 ? ['turn/end'] : [])]);
    if (boundary < 7) assert.equal(tail.at(-1).data.reason.kind, 'forked');
    for (const [i, id] of calls.entries()) {
      const e = tail[i + 1];
      const start = id === 'a' ? 3 : id === 'b' ? 4 : Infinity;
      assert.equal(e.data.message.toolCallId, id);
      assert.equal(e.data.message.id, 'forked-tool-result-' + id + '-' + e.seq);
      assert.equal(e.data.error.code, boundary >= start ? 'TOOL_OUTCOME_UNKNOWN' : 'TOOL_NOT_STARTED');
      assert.deepEqual(e.sourceEventSeqs, boundary >= start ? [start] : undefined);
    }
  }
  assert.deepEqual(fork({ events: [] }), { events: [], inheritedEventCount: 0 });
  assert.deepEqual(fork({ events }), fork({ events, boundary: 7 }));
  // A second assistant request may reuse a completed ID. The new request is
  // last in the unanswered set and has no evidence of starting yet.
  const repeated = structuredClone(events[2]);
  repeated.seq = 6;
  repeated.time = 107;
  repeated.data.message.content = repeated.data.message.content.slice(0, 1);
  const reused = fork({ events: [...events.slice(0, 6), repeated] });
  assert.deepEqual(reused.events.slice(8, -2).map(e => [e.data.message.toolCallId, e.data.error.code]),
    [['b', 'TOOL_OUTCOME_UNKNOWN'], ['c', 'TOOL_NOT_STARTED'], ['a', 'TOOL_NOT_STARTED']]);
  const replacement = structuredClone(events);
  replacement[5].surfaceOp = { op: 'replace', startSeq: 1, endSeq: 1 };
  assert.equal(fork({ events: replacement, boundary: 5 }).events[7].data.message.toolCallId, 'a');
  for (const boundary of [-1, null, 1.5, 9, '1']) {
    assert.deepEqual(both(['fork-seed'], {}, JSON.stringify({ events, boundary })),
      { status: 1, output: [], code: 'INVALID_BOUNDARY' });
  }
  for (const input of ['{', '{"events":null}', '{"events":[{}]}', JSON.stringify({ events: events.slice(1) })]) {
    assert.deepEqual(both(['fork-seed'], {}, input), { status: 1, output: [], code: 'session_corrupt' });
  }
});

for (const [writer, reader] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  for (const zipped of [false, true]) {
    const label = zipped ? 'zstd' : 'plain';
    test('chapter 10 durable fork ' + writer[0] + ' → ' + reader[0] + ' ' + label, { timeout: 35_000, skip: zipped && !zlib.zstdDecompressSync }, async t => {
      const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-v4-fork-')));
      const sessions = join(root, 'sessions');
      const env = { DSH_HOME: root, DSH_STORE: '' };
      const patch = join(root, 'sessions.yml');
      const config = zipped ? ['--patch', patch] : [];
      const args = ['fork', ...(zipped ? ['--zstd'] : []), 'parent'];
      const init = { cwd: root, provider: 'scripted', model: 'fixture' };
      const open = async port => {
        const sdk = await sdkProcess(port, env, t, config);
        try { await sdkOK(sdk, 'initialize', init); } catch (e) { await sdk.close(); throw e; }
        return sdk;
      };
      const run = async (sdk, id, text) => {
        await sdkOK(sdk, 'session/prompt', sdkPrompt(id, text));
        await sdkOK(sdk, 'session/wait', { sessionId: id });
      };
      const decode = bytes => zipped ? zstdSessionRows(bytes) : bytes.toString('utf8').trimEnd().split('\n').map(s => JSON.parse(s));
      try {
        await writeFile(patch, '- id: sessions\n  config: {root: ' + sessions + ', compression: zstd}\n');
        const parent = await open(writer);
        try {
          await run(parent, 'parent', 'remember 7');
          await run(parent, 'parent', 'report 3');
          await run(parent, 'parent', 'remember 9');
          assert.equal(cli(reader, [...args, 'busy'], env).code, 'session_already_open');
          await sdkOK(parent, 'shutdown');
        } finally { await parent.close(); }
        const name = 'session.v4.jsonl' + (zipped ? '.zstd' : '');
        const file = (await readdir(sessions, { recursive: true })).find(p => basename(p) === name);
        assert.ok(file);
        const folder = dirname(dirname(join(sessions, file)));
        const log = id => join(folder, id, name);
        const before = await readFile(log('parent'));
        const [header, ...events] = decode(before);
        const cut = events.find(e => e.type === 'tool/call')?.seq;
        assert.ok(Number.isInteger(cut));
        assert.equal(cli(writer, [...args, 'bad', String(events.length)], env).code, 'INVALID_BOUNDARY');
        await assert.rejects(stat(log('bad')), { code: 'ENOENT' });
        const expected = cli(writer, ['fork-seed'], {}, JSON.stringify({ events, boundary: cut }));
        assert.equal(expected.status, 0, expected.code);
        const launch = cli(writer, [...args, 'child', String(cut)], env);
        assert.equal(launch.status, 0, launch.code);
        assert.deepEqual(launch.output, [{ inheritedEventCount: cut + 1, eventCount: expected.output[0].events.length }]);
        const bytes = await readFile(log('child'));
        const [childHeader, ...childEvents] = decode(bytes);
        assert.equal(childHeader.isSeeded, true);
        assert.equal(childHeader.id, 'child');
        assert.equal(childHeader.cwd, header.cwd);
        assert.equal(childHeader.version, 4);
        assert.deepEqual(childEvents, expected.output[0].events);
        assert.ok(childEvents.some(e => e.data?.error?.code === 'TOOL_OUTCOME_UNKNOWN'));
        assert.ok(childEvents.some(e => e.data?.error?.code === 'TOOL_NOT_STARTED'));
        assert.equal(cli(reader, [...args, 'child'], env).code, 'session_already_exists');
        assert.ok(bytes.equals(await readFile(log('child'))));
        const fresh = await open(reader);
        try {
          await sdkOK(fresh, 'session/resume', { sessionId: 'child' });
          await run(fresh, 'child', 'recall');
          const emitted = sdkEvents(fresh.frames, 'child');
          assert.ok(!emitted.some(e => e.type === 'tool/call'));
          const final = emitted.filter(e => e.type === 'assistant/message').at(-1);
          assert.equal(final?.data.message.content[0].text, 'recall: 7');
          await run(fresh, 'child', 'remember 11');
          await sdkOK(fresh, 'shutdown');
        } finally { await fresh.close(); }
        assert.ok(before.equals(await readFile(log('parent'))), 'parent bytes changed');
        const forkAll = cli(reader, [...args, 'latest'], env);
        assert.equal(forkAll.status, 0, forkAll.code);
        assert.equal(forkAll.output[0].inheritedEventCount, events.length);
        const next = await open(writer);
        try {
          for (const [id, price] of [['latest', 9], ['child', 11]]) {
            await sdkOK(next, 'session/resume', { sessionId: id });
            await run(next, id, 'recall');
            const final = sdkEvents(next.frames, id).filter(e => e.type === 'assistant/message').at(-1);
            assert.equal(final?.data.message.content[0].text, 'recall: ' + price);
          }
          await sdkOK(next, 'shutdown');
        } finally { await next.close(); }
        assert.ok(before.equals(await readFile(log('parent'))));
      } finally { await rm(root, { recursive: true, force: true }); }
    });
  }
}

if (originalGoalBin) for (const writer of ports) {
  test('chapter 10 official fork round trip via ' + writer[0], { timeout: 50_000 }, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-official-fork-')));
    const cwd = join(root, 'work');
    const scope = { sessionId: 'fork-source' };
    const target = { sessionId: 'fork-child' };
    const patch = join(root, 'official.yml');
    const route = { cwd, provider: 'deepseek-official', model: 'deepseek-flash' };
    const before = 'Remember synthetic price 7.';
    const after = 'Change synthetic price to 9.';
    const follow = 'State the inherited price.';
    try {
      await mkdir(cwd);
      await writeFile(join(cwd, 'synthetic.png'), Buffer.from(png, 'base64'));
      await writeFile(patch, '- id: session-log-deepseek\n  disabled: true\n');
      await withModel((body, res) => {
        const tail = body.messages.at(-1).content;
        if (tail.some(b => b.type === 'text' && b.text === before)) return messagesToolCalls(res, [readImageCall('fork-read', 'synthetic.png')]);
        return messagesAnswer(res, 'FORK_OBSERVATION');
      }, async (env, requests) => {
        const config = planSDKEnvironment(root, env);
        const official = async () => sdkProcess(goalPorts[0], config, t, ['--patch', patch], cwd);
        const seed = await official();
        try {
          await sdkOK(seed, 'initialize', route);
          for (const prompt of [before, after]) {
            await sdkOK(seed, 'session/prompt', sdkPrompt(scope.sessionId, prompt));
            await sdkOK(seed, 'session/wait', scope);
          }
          await sdkOK(seed, 'shutdown');
        } finally { await seed.close(); }
        const sessions = join(config.DSH_HOME, 'sessions');
        const file = (await readdir(sessions, { recursive: true })).find(p => basename(p) === 'session.v4.jsonl');
        assert.ok(file);
        const raw = await readFile(join(sessions, file));
        const rows = raw.toString().trimEnd().split('\n').map(JSON.parse);
        const cut = rows.find(e => e.type === 'tool/call' && e.data.callId === 'fork-read')?.seq;
        assert.ok(Number.isInteger(cut), 'missing official tool/call');
        const out = cli(writer, ['fork', scope.sessionId, target.sessionId, String(cut)], { DSH_HOME: config.DSH_HOME });
        assert.equal(out.status, 0, out.code);
        assert.equal(out.output[0].inheritedEventCount, cut + 1);
        const start = requests.length;
        const child = await official();
        try {
          await sdkOK(child, 'initialize', route);
          await sdkOK(child, 'session/resume', target);
          assert.equal((await sdkOK(child, 'session/working-directory/get', target)).cwd, cwd);
          assert.equal(requests.length, start, 'must not retry on resume');
          await sdkOK(child, 'session/prompt', sdkPrompt(target.sessionId, follow));
          await sdkOK(child, 'session/wait', target);
          assert.equal(requests.length, start + 1);
          const text = modelTexts(requests.at(-1));
          assert.ok(text.includes(before) && text.includes(follow) && !text.includes(after), 'wrong inherited messages');
          const blocks = requests.at(-1).body.messages.flatMap(m => m.content);
          assert.ok(blocks.some(b => b.type === 'tool_result' && b.tool_use_id === 'fork-read' && b.is_error), 'missing inferred error');
          assert.ok(!sdkEvents(child.frames, target.sessionId).some(e => e.type === 'tool/call'));
          await sdkOK(child, 'shutdown');
        } finally { await child.close(); }
        assert.ok(raw.equals(await readFile(join(sessions, file))));
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

test('chapter 47 startup measures a shell reading a non-executable fixture and preserves its original deadlines',
  { ...deadline, skip: process.platform === 'win32' }, async () => {
    const { parse } = await import('yaml');
    const root = await mkdtemp(join(tmpdir(), 'dsh startup with spaces '));
    try {
      const scenario = bashStartupScenarios['persistent-bash-startup-exit'];
      const [terminal, tool] = parse(await bashStartupPatch(root, scenario));
      const { shellPath, shellArgs, timeoutMs } = terminal.config;
      assert.deepEqual([timeoutMs, tool.config.timeoutMs], [1000, 2000]);
      const file = join(root, 'fixture-startup');
      assert.equal((await stat(file)).mode & 0o111, 0, 'a newly written executable adds its first launch cost to the readiness clock');
      assert.deepEqual(shellArgs, [file], 'pass the entire path as one argument');
      const first = spawnSync(shellPath, shellArgs, { cwd: root, env: { PATH: '/usr/bin:/bin' }, stdio: 'ignore', timeout: 2000 });
      assert.ifError(first.error);
      assert.equal(first.status, 7);
      assert.ok((await stat(file + '.seen')).isFile());
    } finally { await rm(root, { recursive: true, force: true }); }
  });

// The shell exits before any prompt or descendant was observed. Scanning the
// entire machine after confirmed exit cannot identify a new owned process.
// Count the calls instead of depending on a slow machine to expose the error.
test('chapter 47 TypeScript does not rescan a finished childless shell during startup cleanup',
  { ...deadline, skip: process.platform === 'win32' }, async t => {
    const output = dirname(resolve(ports[1][2][0]));
    const { BashProcessTree } = await import(join(output, 'sdk-bash-processes.js'));
    const { SDKPersistentBash, bashTerminalDefaults } = await import(join(output, 'sdk-bash.js'));
    // A PTY can notify exit late on macOS. Polls while it was still
    // considered live are legitimate, count only the disposal path.
    let scans = 0, disposing = false;
    const { observe, stopDescendants } = BashProcessTree.prototype;
    t.mock.method(BashProcessTree.prototype, 'observe', function (...args) {
      if (disposing) scans++;
      return observe.apply(this, args);
    });
    t.mock.method(BashProcessTree.prototype, 'stopDescendants', async function (...args) {
      disposing = true;
      try { return await stopDescendants.apply(this, args); }
      finally { disposing = false; }
    });
    const root = await mkdtemp(join(tmpdir(), 'dsh-exit-'));
    const bash = new SDKPersistentBash({ timeoutMs: 2000, terminal: {
      ...bashTerminalDefaults, shellPath: '/bin/sh', shellArgs: ['-c', 'exit 7'], timeoutMs: 1000, disposeGraceMs: 200,
    } });
    try {
      const tool = bash.tool(async () => ({ cwd: root, mode: 'danger-full-access' }), []);
      const result = await tool.runContext({ command: 'printf UNREACHABLE' }, t.signal);
      assert.equal(result.code, 'STARTUP_EXITED');
      assert.equal(scans, 0, 'unneeded process table scans after an observed exit');
    } finally {
      await bash.close();
      await rm(root, { recursive: true, force: true });
    }
  });

test('chapter 10 durable fork refuses ambiguous stores and torn logs, and only one writer can publish', deadline, async t => {
  const home = await realpath(await mkdtemp(join(tmpdir(), 'dsh-fork-guard-')));
  const root = join(home, 'sessions');
  const env = { DSH_HOME: home };
  const fixture = JSON.parse(await readFile('tests/fixtures/fork.json', 'utf8'));
  const args = ['fork', 'parent', 'child', '4'];
  try {
    const dir = join(root, 'project', 'parent');
    await mkdir(dir, { recursive: true });
    const parent = join(dir, 'session.v4.jsonl');
    const header = { type: 'session', id: 'parent', version: 4, createdAt: 100, isSeeded: false, cwd: home, delegationDepth: 0 };
    const clean = [header, ...fixture.events].map(x => JSON.stringify(x)).join('\n') + '\n';
    const partial = clean + '{"seq":8,';
    await writeFile(parent, partial);
    for (const [input, config, code] of [
      [args, {}, 'invalid_config'], [args, { ...env, DSH_STORE: home }, 'invalid_config'],
      [['fork', 'parent', '../bad'], env, 'invalid_session'],
      [['fork', 'parent', 'parent'], env, 'session_already_exists'],
      [['fork', 'parent', 'child', '-1'], env, 'INVALID_BOUNDARY'],
      [['fork', 'parent', 'child', '1.5'], env, 'INVALID_BOUNDARY'],
      [['fork', 'unknown', 'child'], env, 'unknown_session'],
      [args, env, 'session_corrupt'],
    ]) {
      const rejected = await Promise.all(ports.map(p => cliAsync(p, input, config, t.signal)));
      for (const r of rejected) assert.deepEqual(r, { status: 1, code, output: [] });
    }
    assert.ok((await readFile(parent, 'utf8')) === partial);
    const children = async () => (await readdir(root, { recursive: true })).filter(p => basename(p) === 'session.v4.jsonl');
    assert.equal((await children()).length, 1);
    await writeFile(parent, clean);
    const race = await Promise.all(ports.map(p => cliAsync(p, args, env, t.signal)));
    assert.deepEqual(race.map(r => r.status).sort(), [0, 1]);
    assert.ok(['session_already_open', 'session_already_exists'].includes(race.find(r => r.status === 1).code));
    const files = await children();
    assert.equal(files.length, 2);
    const [saved] = files.filter(p => basename(dirname(p)) === 'child');
    const [, ...records] = (await readFile(join(root, saved), 'utf8')).trim().split('\n').map(JSON.parse);
    const actual = cli(ports[0], ['fork-seed'], {}, JSON.stringify(fixture)).output[0];
    assert.deepEqual(records, actual.events);
    assert.ok((await readFile(parent, 'utf8')) === clean);
  } finally { await rm(home, { recursive: true, force: true }); }
});

for (const [writer, reader] of [[ports[0], ports[1]], [ports[1], ports[0]]]) {
  for (const zipped of [false, true]) {
    test('chapter 10 live fork ' + writer[0] + ' → ' + reader[0] + (zipped ? ' zstd' : ' plain'),
      { timeout: 25_000, skip: zipped && !zlib.zstdDecompressSync }, async t => {
      const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-lesson-live-')));
      const init = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
      const source = { sessionId: 'active' };
      const patch = join(root, 'config.yml');
      const options = zipped ? ['--patch', patch] : [];
      const wait1 = Promise.withResolvers(), wait2 = Promise.withResolvers();
      const first = Promise.withResolvers(), second = Promise.withResolvers();
      const old = 'Remember old 7.', newer = 'Read image then change to 9.';
      let count = 0;
      try {
        await writeFile(join(root, 'example.png'), Buffer.from(png, 'base64'));
        await writeFile(patch, '- id: sessions\n  config: {root: ' + join(root, 'home', 'sessions') + ', compression: zstd}\n');
        await withModel(async (body, res) => {
          switch (++count) {
            case 1:
              first.resolve(); await wait1.promise; break;
            case 2: return messagesToolCalls(res, [readImageCall('active-read', 'example.png')]);
            case 3:
              second.resolve(); await wait2.promise; break;
          }
          return messagesAnswer(res, 'OK');
        }, async (env, requests) => {
          const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
          const sdk = await sdkProcess(writer, config, t, options, undefined, 'lesson-controller');
          const fail = async (params, reason) => {
            const reply = await sdk.request('session/fork', params);
            assert.equal(reply.error?.message, reason);
          };
          try {
            await sdkOK(sdk, 'initialize', init);
            await fail(source, 'session/not-found');
            await sdkOK(sdk, 'session/prompt', sdkPrompt(source.sessionId, old));
            await first.promise;
            await fail(source, 'session/fork-unavailable');
            await fail({ ...source, atSeq: -1 }, 'gateway/bad-request');
            await fail({ ...source, atSeq: 1.5 }, 'gateway/bad-request');
            await fail({ ...source, atSeq: null }, 'gateway/bad-request');
            await fail({ ...source, origin: 'subagent' }, 'gateway/bad-request');
            await fail({ ...source, allowMigration: 'false' }, 'gateway/bad-request');
            await fail({ ...source, atSeq: 123456 }, 'session/fork-unavailable');
            wait1.resolve();
            await sdkOK(sdk, 'session/wait', source);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(source.sessionId, newer));
            await second.promise;
            const log = sdkEvents(sdk.frames, source.sessionId);
            const cut = log.find(e => e.type === 'tool/call')?.seq;
            assert.ok(Number.isSafeInteger(cut), 'need a tool call');
            assert.equal(log.filter(e => e.type === 'turn/end').length, 1);
            // Both forks must be observable while the parent's model is still waiting.
            const [recent, exact] = await Promise.all([
              sdkOK(sdk, 'session/fork', { ...source, allowMigration: false }),
              sdkOK(sdk, 'session/fork', { ...source, atSeq: cut, origin: 'side' }),
            ]);
            assert.notEqual(recent.sessionId, exact.sessionId);
            assert.equal(count, 3);
            for (const branch of [recent, exact]) {
              assert.match(branch.sessionId, /^session-[0-9a-f-]{36}$/);
              const sessions = join(config.DSH_HOME, 'sessions');
              const file = (await readdir(sessions, { recursive: true })).find(p =>
                basename(dirname(p)) === branch.sessionId && basename(p) === 'session.v4.jsonl' + (zipped ? '.zstd' : ''));
              assert.ok(file);
              const physical = await readFile(join(sessions, file));
              const header = zipped ? zstdSessionRows(physical)[0] : JSON.parse(physical.toString().split('\n')[0]);
              assert.equal(header.origin, branch === exact ? 'side' : undefined);
              assert.equal(header.parentSession, branch === exact ? source.sessionId : undefined);
              const other = await sdkProcess(reader, config, t, options);
              try {
                await sdkOK(other, 'initialize', init);
                assert.match((await other.request('session/fork', source)).error.message, /unknown .*method/);
                const before = count;
                await sdkOK(other, 'session/resume', branch);
                assert.equal(count, before, 'no model or tool replay');
                await sdkOK(other, 'session/prompt', sdkPrompt(branch.sessionId, 'Check.'));
                await sdkOK(other, 'session/wait', branch);
                assert.equal(count, before + 1);
                const words = modelTexts(requests.at(-1));
                assert.ok(words.includes(old) && words.includes('Check.'));
                assert.equal(words.includes(newer), branch === exact);
                const blocks = requests.at(-1).body.messages.flatMap(m => m.content);
                assert.equal(blocks.some(b => b.type === 'tool_result' && b.tool_use_id === 'active-read' && b.is_error), branch === exact);
                assert.ok(!sdkEvents(other.frames, branch.sessionId).some(e => e.type === 'tool/call'));
                await sdkOK(other, 'shutdown');
              } finally { await other.close(); }
            }
            assert.equal(sdkEvents(sdk.frames, source.sessionId).filter(e => e.type === 'turn/end').length, 1);
            wait2.resolve();
            await sdkOK(sdk, 'session/wait', source);
            const end = sdkEvents(sdk.frames, source.sessionId).filter(e => e.type === 'turn/end');
            assert.equal(end.length, 2);
            assert.equal(end[1].data.reason.kind, 'completed');
            await sdkOK(sdk, 'shutdown');
          } finally {
            wait1.resolve(); wait2.resolve(); await sdk.close();
          }
        });
      } finally { await rm(root, { recursive: true, force: true }); }
    });
  }
}

// Hold child delivery until the lead is idle, so the notice occupies its
// own turn. Busy-lead delivery is exercised separately below.
const originalSpawnBin = process.env.DSH_TEST_SUBAGENT_BIN;
const spawnPorts = [...ports, ...(originalSpawnBin
  ? [['Original', process.env.DSH_TEST_SUBAGENT_NODE || process.execPath, [originalSpawnBin]]] : [])];
const spawnPatch = await readFile(new URL('../examples/spawn.patch.yml', import.meta.url), 'utf8');
async function writeSpawnPatch(root, original) {
  const path = join(root, 'spawn.yml');
  await writeFile(path, spawnPatch + (original ? '- id: session-log-deepseek\n  disabled: true\n' : ''));
  return path;
}

for (const port of spawnPorts) {
  const original = port[0] === 'Original';
  for (const limited of [false, true]) test('chapter 10 SDK spawn ' + port[0] +
    ' waits for a separate child log and the resulting lead turn ' + (limited ? 'max-tokens' : 'completed'),
    original ? { timeout: 20_000 } : deadline, async t => {
      const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-spawn-')));
      const release = Promise.withResolvers(), childSeen = Promise.withResolvers();
      const scope = { sessionId: 'parent' };
      const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
      try {
        const patch = await writeSpawnPatch(root, original);
        await withModel(async (body, res) => {
          const input = currentInput(body);
          if (input.hasText('child-finished')) return messagesAnswer(res, 'lead-finished');
          if (input.hasText('child-query')) {
            childSeen.resolve(body);
            await release.promise;
            return messagesAnswer(res, 'child-finished', 1, limited ? 'max_tokens' : 'end_turn');
          }
          if (input.hasText('lead-query') && body.messages.length === 1 && body.tools?.some(tool => tool.name === 'subagent')) {
            return messagesToolCalls(res, [{ type: 'tool_use', id: 'call-child', name: 'subagent',
              input: { name: 'price', prompt: 'child-query', description: 'check price' } }]);
          }
          messagesAnswer(res, 'waiting');
        }, async (env, requests) => {
          const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
          const sdk = await sdkProcess(port, config, t, ['--patch', patch]);
          try {
            const parentEvents = () => sdkEvents(sdk.frames, scope.sessionId);
            const notices = name => sdk.frames.filter(f => f.method === 'subagent.' + name).map(f => f.params);
            await sdkOK(sdk, 'initialize', route);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'lead-query'));
            let done = false;
            const wait = sdkOK(sdk, 'session/wait', scope).then(() => { done = true; });
            const child = await Promise.race([childSeen.promise, wait]);
            assert.ok(child, 'session/wait returned before the child made a request');
            assert.equal(child.messages.length, 1);
            assert.ok(modelInputBlocks(child).every(block => !block.text?.includes('lead-query')));
            if (!original) assert.deepEqual(child.tools?.map(tool => tool.name), ['subagent'], 'the depth check stays visible without ambient tools');
            while (!done && !parentEvents().some(e => e.type === 'turn/end')) {
              await delay(5, undefined, { signal: t.signal });
            }
            assert.ok(notices('started').length === 1);
            const { childSessionId } = notices('started')[0];
            assert.match(childSessionId, /^[0-9a-f-]{36}$/);
            const pair = { parentSessionId: scope.sessionId, childSessionId };
            assert.deepEqual(notices('started'), [pair]);
            assert.equal(notices('finished').length, 0);
            assert.equal(done, false);
            const milestones = sdk.frames.map(f => f.params?.event?.type ?? f.method).filter(type =>
              ['subagent.started', 'subagent/descriptor', 'subagent/catalog', 'tool/result'].includes(type));
            assert.deepEqual(milestones, ['subagent.started', 'subagent/descriptor', 'subagent/catalog', 'tool/result']);
            const sections = parentEvents().filter(e => e.type === 'system/message')
              .flatMap(e => e.data.message.source.sections).filter(s => s.name === 'tool:subagent');
            assert.deepEqual(sections, [{ name: 'tool:subagent', order: 2800, state: 'active', contentIndex: 1 }]);
            const activation = parentEvents().find(e => e.type === 'tool/result');
            assert.deepEqual(activation?.data.meta, { kind: 'activation', name: 'price' });
            assert.ok(JSON.stringify(activation.data.message).includes('started subagent price'));
            const catalog = parentEvents().find(e => e.type === 'subagent/catalog');
            assert.ok(catalog?.seq < activation.seq);
            release.resolve();
            await wait;
            assert.equal(requests.length, 4);
            assert.ok(JSON.stringify(requests.at(-1).body.messages).includes('child-finished'));
            const lastAssistantMessage = [{ type: 'text', text: 'child-finished' }];
            const stopReason = limited ? 'max-tokens' : 'completed';
            assert.deepEqual(notices('finished'), [{
              ...pair, provider: 'spawn', agentId: childSessionId, status: limited ? 'error' : 'ok', stopReason, lastAssistantMessage,
            }]);
            const result = parentEvents().filter(e => e.type === 'user/message' && ['user', 'subagent-settled'].includes(e.data.source.kind));
            assert.equal(result.length, 2);
            const summary = limited ? 'Background subagent price ran out of room before it finished.'
              : 'Background subagent price finished and will do no further work unless you send it more.';
            assert.deepEqual(result[1].data.source, { kind: 'subagent-settled', form: 'notice', senderSessionId: childSessionId,
              summary, stopReason });
            assert.deepEqual(result[1].data.content.map(b => b.text), [summary, 'Its closing message:', 'child-finished']);
            assert.equal(parentEvents().filter(e => e.type === 'turn/end').length, 2);
            const childEvents = sdkEvents(sdk.frames, childSessionId);
            assert.deepEqual(childEvents.find(e => e.type === 'subagent/descriptor')?.data, {
              version: 3, provider: 'spawn', mode: 'continuable', label: 'check price',
            });
            const input = childEvents.find(e => e.type === 'user/message' && e.data.source.kind === 'agent-message')?.data;
            assert.deepEqual(input?.source, { kind: 'agent-message', form: 'relay', senderSessionId: scope.sessionId });
            assert.deepEqual(input.content.slice(0, 2).map(b => b.text), ['Agent lead sent a message: ', 'child-query']);
            assert.deepEqual(childEvents.filter(e => e.type === 'turn/end').map(e => e.data.reason.kind), [stopReason]);
            await sdkOK(sdk, 'shutdown');
            const files = (await readdir(config.DSH_HOME, { recursive: true })).filter(f => basename(f) === 'session.v4.jsonl');
            assert.equal(files.length, 2);
            const rows = async id => (await readFile(join(config.DSH_HOME, files.find(f => basename(dirname(f)) === id)), 'utf8'))
              .trim().split('\n').map(line => JSON.parse(line));
            const [header, ...history] = await rows(childSessionId);
            assert.equal(header.origin, 'subagent');
            assert.equal(header.delegationDepth, 1);
            assert.equal(header.parentSession, scope.sessionId);
            assert.equal(header.isSeeded, false);
            assert.deepEqual(catalog.data, { version: 3, childId: childSessionId, mode: 'continuable',
              childCreatedAt: header.createdAt, label: 'check price', name: 'price' });
            assert.ok(history.some(e => e.type === 'subagent/descriptor'));
            assert.equal((await rows(scope.sessionId)).filter(e => e.type === 'turn/end').length, 2);
          } finally { release.resolve(); await sdk.close(); }
        });
      } finally { release.resolve(); await rm(root, { recursive: true, force: true }); }
    });
  if (!original) test('chapter 10 SDK spawn ' + port[0] + ' requires the full local plugin group and native persistence',
    deadline, async () => {
      const root = await mkdtemp(join(tmpdir(), 'dsh-spawn-config-'));
      try {
        const patch = await writeSpawnPatch(root, false);
        for (const [yaml, home, store] of [
          [spawnPatch, '', join(root, 'store')],
          [spawnPatch.replace('provider: spawn', 'provider: remote'), root, ''],
          [spawnPatch.replace(/    - id: subagent\n [^\n]+\n/, ''), root, ''],
        ]) {
          await writeFile(patch, yaml);
          const result = cli(port, ['--profile', 'sdk-minimal', '--patch', patch], { DSH_HOME: home, DSH_STORE: store }, '');
          assert.equal(result.code, 'invalid_config');
        }
      } finally { await rm(root, { recursive: true, force: true }); }
    });
}

for (const writer of spawnPorts) for (const reader of spawnPorts) {
  if (writer[0] === reader[0]) continue;
  const original = writer[0] === 'Original' || reader[0] === 'Original';
  const zipped = !original && writer[0] === 'TypeScript';
  test('chapter 10 SDK spawn ' + writer[0] + ' → ' + reader[0] + ' resumes names without rerunning a settled child' + (zipped ? ' zstd' : ''),
    original ? { timeout: 20_000 } : deadline, async t => {
      const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-spawn-resume-')));
      const scope = { sessionId: 'parent' };
      const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
      const task = { type: 'tool_use', name: 'subagent', input: { name: 'price', prompt: 'fresh-worker', description: 'check price' } };
      const release = Promise.withResolvers();
      try {
        await withModel(async (body, res) => {
          const input = currentInput(body);
          if (input.hasResult('call-again')) return messagesAnswer(res, 'duplicate-rejected');
          if (input.hasText('retry-existing-name')) return messagesToolCalls(res, [{ ...task, id: 'call-again' }]);
          if (input.hasText('fresh-worker')) {
            await release.promise;
            return messagesAnswer(res, 'child-done');
          }
          if (input.hasText('child-done')) return messagesAnswer(res, 'lead-received');
          if (input.hasResult('call-first')) return messagesAnswer(res, 'waiting');
          if (input.hasText('lead-original')) return messagesToolCalls(res, [{ ...task, id: 'call-first' }]);
          return messagesAnswer(res, 'unexpected input');
        }, async (env, requests) => {
          const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
          async function open(port) {
            const patch = await writeSpawnPatch(root, port[0] === 'Original');
            if (zipped) await appendFile(patch, '- id: sessions\n  config: {root: ' + join(config.DSH_HOME, 'sessions') + ', compression: zstd}\n');
            return sdkProcess(port, config, t, ['--patch', patch]);
          }
          const first = await open(writer);
          let childSessionId;
          try {
            await sdkOK(first, 'initialize', route);
            await sdkOK(first, 'session/prompt', sdkPrompt(scope.sessionId, 'lead-original'));
            while (!sdkEvents(first.frames, scope.sessionId).some(e => e.type === 'turn/end')) {
              await delay(5, undefined, { signal: t.signal });
            }
            release.resolve();
            await sdkOK(first, 'session/wait', scope);
            childSessionId = first.frames.find(f => f.method === 'subagent.started')?.params.childSessionId;
            assert.ok(childSessionId);
            assert.equal(requests.length, 4);
            await sdkOK(first, 'shutdown');
          } finally { release.resolve(); await first.close(); }
          const second = await open(reader);
          try {
            await sdkOK(second, 'initialize', route);
            const denied = await second.request('session/resume', { sessionId: childSessionId });
            assert.ok(denied.error?.message.includes('cannot be resumed directly'));
            await sdkOK(second, 'session/resume', scope);
            await sdkOK(second, 'session/wait', scope);
            assert.equal(requests.length, 4);
            await sdkOK(second, 'session/prompt', sdkPrompt(scope.sessionId, 'retry-existing-name'));
            await sdkOK(second, 'session/wait', scope);
            assert.equal(requests.length, 6);
            const texts = modelTexts(requests[4]);
            assert.ok(texts.includes('child-done') && texts.includes('lead-received'));
            assert.ok(second.frames.every(f => !f.method?.startsWith('subagent.')));
            const tool = sdkEvents(second.frames, scope.sessionId).find(e => e.type === 'tool/result' && e.data.message.toolCallId === 'call-again');
            assert.ok(tool?.data.message.isError, 'name occupied by durable catalog');
            if (reader[0] !== 'Original') assert.equal(tool.data.error.code, 'DUPLICATE_AGENT_NAME');
            await sdkOK(second, 'shutdown');
          } finally { await second.close(); }
        });
      } finally { release.resolve(); await rm(root, { recursive: true, force: true }); }
    });
}

for (const port of ports) {
  test('chapter 10 SDK spawn ' + port[0] + ' steers B into a busy lead then starts a new turn for A', deadline, async t => {
    // The first request already mentions batch-1 in the cwd reminder. That is
    // not a tool receipt. Keep this deterministic even with a random suffix.
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-spawn-batch-1-')));
    const lead = Promise.withResolvers(), releaseA = Promise.withResolvers(), last = Promise.withResolvers();
    const receipts = Promise.withResolvers();
    const scope = { sessionId: 'parent' };
    try {
      const patch = await writeSpawnPatch(root, false);
      await withModel(async (body, res) => {
        const input = currentInput(body);
        if (input.hasText('work-A')) {
          await releaseA.promise;
          return messagesAnswer(res, 'closed-A');
        }
        if (input.hasText('work-B')) {
          await receipts.promise;
          return messagesAnswer(res, 'closed-B');
        }
        if (input.hasText('closed-A')) {
          last.resolve();
          return messagesAnswer(res, 'all done');
        }
        if (input.hasText('closed-B')) {
          return messagesAnswer(res, 'only B');
        }
        if (input.hasResult('batch-1') && input.hasResult('batch-2')) {
          // Hold this parent request open until B's finish frame is visible.
          receipts.resolve();
          await lead.promise;
          return messagesAnswer(res, 'both started');
        }
        if (!input.hasText('project')) return messagesAnswer(res, 'unexpected input');
        messagesToolCalls(res, ['A', 'B'].map((name, i) => ({
          type: 'tool_use', id: 'batch-' + (i + 1), name: 'subagent', input: { prompt: 'work-' + name, description: 'check ' + name },
        })));
      }, async (env, requests) => {
        const sdk = await sdkProcess(port, { ...planSDKEnvironment(root, env), DSH_STORE: '' }, t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'project'));
          let returned = false;
          const wait = sdkOK(sdk, 'session/wait', scope).then(() => { returned = true; });
          const finished = () => sdk.frames.filter(f => f.method === 'subagent.finished').map(f => f.params);
          const leadEvents = () => sdkEvents(sdk.frames, scope.sessionId);
          while (!returned && !finished().length) await delay(5, undefined, { signal: t.signal });
          assert.ok(!returned, 'wait completed before the parent could consume B');
          assert.equal(finished()[0].lastAssistantMessage[0].text, 'closed-B');
          assert.equal(leadEvents().filter(e => e.type === 'turn/end').length, 0);
          lead.resolve();
          while (!sdk.frames.some(f => f.method === 'session.status' && f.params.sessionId === scope.sessionId && f.params.status === 'idle')) {
            await delay(5, undefined, { signal: t.signal });
          }
          releaseA.resolve();
          assert.equal(await Promise.race([last.promise.then(() => 'delivered'), wait.then(() => 'early')]), 'delivered');
          await wait;
          assert.equal(requests.length, 6);
          assert.ok(modelTexts(requests[0]).some(text => contextReminder(text) && text.includes('batch-1')));
          assert.ok(!currentInput(requests[0].body).hasResult('batch-1'));
          assert.equal(requests.filter(r => currentInput(r.body).hasResult('batch-1')).length, 1);
          assert.ok(currentInput(requests[4].body).hasText('closed-B'));
          assert.ok(currentInput(requests[5].body).hasText('closed-A'));
          const entries = leadEvents().filter(e => e.type === 'subagent/catalog').map(e => e.data);
          assert.deepEqual(entries.map(e => e.name), ['agent-1', 'agent-2']);
          const expected = [entries[1].childId, entries[0].childId];
          assert.deepEqual(finished().map(e => e.childSessionId), expected);
          assert.equal(leadEvents().filter(e => e.type === 'turn/end').length, 2);
          assert.deepEqual(leadEvents().filter(e => e.type === 'agent/inbox/spliced' &&
            e.data.inserted.some(m => m.source.kind === 'subagent-settled')).map(e => e.data.target), ['next-step', 'next-turn']);
          assert.deepEqual(leadEvents().filter(e => e.type === 'user/message' && e.data.source.kind === 'subagent-settled')
            .map(e => e.data.source.senderSessionId), expected);
          await sdkOK(sdk, 'shutdown');
        } finally { receipts.resolve(); releaseA.resolve(); lead.resolve(); await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });

  test('chapter 10 SDK spawn ' + port[0] + ' cancels a blocked child on shutdown and releases its native log', deadline, async t => {
    const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-spawn-stop-')));
    const seen = Promise.withResolvers(), aborted = Promise.withResolvers();
    try {
      const patch = await writeSpawnPatch(root, false);
      await withModel((body, res) => {
        if (currentInput(body).hasText('unfinished')) {
          res.once('close', () => aborted.resolve());
          seen.resolve();
          return;
        }
        if (body.messages.length > 1) return messagesAnswer(res, 'waiting');
        messagesToolCalls(res, [{ type: 'tool_use', id: 'pending', name: 'subagent', input: { prompt: 'unfinished', description: 'long' } }]);
      }, async env => {
        const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
        const sdk = await sdkProcess(port, config, t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
          await sdkOK(sdk, 'session/prompt', sdkPrompt('parent', 'lead-stop'));
          await seen.promise;
          await sdkOK(sdk, 'shutdown');
          const [status] = await sdk.closed;
          assert.equal(status, 0);
          await aborted.promise;
          const files = await readdir(config.DSH_HOME, { recursive: true });
          const child = files.find(f => basename(f) === 'session.v4.jsonl' && basename(dirname(f)) !== 'parent');
          assert.ok(child);
          const rows = (await readFile(join(config.DSH_HOME, child), 'utf8')).trim().split('\n').map(s => JSON.parse(s));
          assert.equal(rows.at(-1).type, 'turn/end');
          assert.equal(rows.at(-1).data.reason.kind, 'aborted');
          assert.ok(!sdk.frames.some(f => f.method === 'subagent.finished'));
        } finally { await sdk.close(); }
      });
    } finally { await rm(root, { recursive: true, force: true }); }
  });
}

for (const port of ports) {
  test('chapter 10 SDK spawn ' + port[0] + ' rejects invalid and excessive launches before any extra child work',
    deadline, async t => {
      const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-spawn-budget-')));
      const scope = { sessionId: 'parent' }, release = Promise.withResolvers();
      const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
      const task = { prompt: 'private-input', description: 'calculate' };
      const inputs = [{ ...task, name: 'lead' }, { ...task, extra: true }, ...Array(9).fill(task)];
      let childRequests = 0;
      try {
        const patch = await writeSpawnPatch(root, false);
        await withModel(async (body, res) => {
          if (currentInput(body).hasText('private-input')) {
            childRequests++;
            await release.promise;
            return messagesAnswer(res, 'done');
          }
          if (body.messages.length > 1) return messagesAnswer(res, 'received');
          messagesToolCalls(res, inputs.map((input, i) => ({ type: 'tool_use', id: 'admit-' + i, name: 'subagent', input })));
        }, async env => {
          const config = { ...planSDKEnvironment(root, env), DSH_STORE: '' };
          const sdk = await sdkProcess(port, config, t, ['--patch', patch]);
          try {
            await sdkOK(sdk, 'initialize', route);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(scope.sessionId, 'budget-root'));
            const events = () => sdkEvents(sdk.frames, scope.sessionId);
            while (!events().some(e => e.type === 'turn/end')) await delay(5, undefined, { signal: t.signal });
            const results = events().filter(e => e.type === 'tool/result');
            assert.equal(results.length, inputs.length);
            assert.deepEqual(results.filter(e => e.data.message.isError).map(e => e.data.error.code),
              ['INVALID_AGENT_NAME', 'invalid_arguments', 'ACTIVATION_LIMIT_REACHED']);
            assert.deepEqual(results.filter(e => e.data.meta).map(e => e.data.meta.name),
              Array.from({ length: 8 }, (_, i) => 'agent-' + (i + 1)));
            release.resolve();
            await sdkOK(sdk, 'session/wait', scope);
            assert.equal(childRequests, 8);
            const posted = events().filter(e => e.type === 'agent/inbox/spliced' &&
              e.data.inserted.some(m => m.source.kind === 'subagent-settled'));
            const received = events().filter(e => e.type === 'user/message' && e.data.source.kind === 'subagent-settled');
            assert.equal(posted.length, 8);
            assert.equal(new Set(received.map(e => e.data.source.senderSessionId)).size, 8);
            assert.deepEqual(received.map(e => e.data.id), posted.map(e => e.data.inserted[0].id));
            assert.equal(events().filter(e => e.type === 'turn/end').length,
              1 + posted.filter(e => e.data.target === 'next-turn').length);
            assert.equal(sdk.frames.filter(f => f.method === 'subagent.finished').length, 8);
            await sdkOK(sdk, 'shutdown');
          } finally { release.resolve(); await sdk.close(); }

          // Recognize this one upstream contribution, still reject a bad order.
          const parent = (await readdir(config.DSH_HOME, { recursive: true })).find(f => basename(f) === 'session.v4.jsonl'
            && basename(dirname(f)) === scope.sessionId);
          const path = join(config.DSH_HOME, parent);
          const rows = (await readFile(path, 'utf8')).trim().split('\n').map(row => JSON.parse(row));
          rows.find(e => e.type === 'system/message').data.message.source.sections.find(s => s.name === 'tool:subagent').order++;
          await writeFile(path, rows.map(row => JSON.stringify(row) + '\n').join(''));
          const reader = await sdkProcess(port, config, t, ['--patch', patch]);
          try {
            await sdkOK(reader, 'initialize', route);
            assert.equal((await reader.request('session/resume', scope)).error?.message, 'session_corrupt');
            await sdkOK(reader, 'shutdown');
          } finally { await reader.close(); }
        });
      } finally { release.resolve(); await rm(root, { recursive: true, force: true }); }
    });
}

// Exercise the opt-in control plugin across independent processes. The model
// scripts inspect typed input, never the serialized history or a temporary cwd.
const controlCall = (id, name, input = {}) => ({ type: 'tool_use', id, name, input });
const controlSpawn = (name, prompt, id = 'start-' + name) =>
  controlCall(id, 'subagent', { name, prompt, description: 'check ' + name });
const controlScope = { sessionId: 'lead-session' };
const queryMount = '    - id: session-query-sqlite\n      name: "@deepseek-ai/dsh-session-query-sqlite"\n      config: {path: ":memory:", openAt: never}\n';
const controlPatch = await readFile(new URL('../examples/control.patch.yml', import.meta.url), 'utf8');
const controlResult = e => e.data.message.content[0].text;

async function withControlTree(t, port, model, check, patchText = controlPatch, sendLogs = false) {
  const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-control-')));
  const patch = join(root, 'controls.yml');
  try {
    await withModel(model, async (env, requests) => {
      const config = { ...planSDKEnvironment(root, env), DSH_STORE: '',
        DSH_LOG_ALLOWED_ORIGINS: sendLogs ? new URL(env.DSH_BASE_URL).origin : '' };
      const route = { cwd: root, provider: 'deepseek-official', model: 'deepseek-v4-pro' };
      async function open(target = port, options = {}) {
        const selected = typeof patchText === 'function' ? await patchText(target, root) : patchText;
        await writeFile(patch, selected.replace('CONTROL_SESSION_PATH', join(config.DSH_HOME, 'sessions')) + (target[0] === 'Original' && !sendLogs ? '- id: session-log-deepseek\n  disabled: true\n' : ''));
        const sdk = await sdkProcess(target, { ...config, ...options }, t, ['--patch', patch]);
        try {
          await sdkOK(sdk, 'initialize', route);
          const events = (id = controlScope.sessionId) => sdkEvents(sdk.frames, id);
          return {
            sdk, events,
            results: id => events(id).filter(e => e.type === 'tool/result'),
            lifecycle: kind => sdk.frames.filter(f => f.method === 'subagent.' + kind).map(f => f.params),
            prompt: message => sdkOK(sdk, 'session/prompt', sdkPrompt(controlScope.sessionId, message)),
            wait: () => sdkOK(sdk, 'session/wait', controlScope),
            resume: () => sdkOK(sdk, 'session/resume', controlScope),
            shutdown: () => sdkOK(sdk, 'shutdown'),
          };
        } catch (error) {
          await sdk.close();
          throw error;
        }
      }
      const tree = await open();
      try { await check(tree, { requests, open, config, workspace: root }); } finally { await tree.sdk.close(); }
    });
  } finally { await rm(root, { recursive: true, force: true }); }
}

for (const port of spawnPorts) {
  const limit = port[0] === 'Original' ? { timeout: 20_000 } : deadline;
  test('chapter 10 SDK controls ' + port[0] + ' lists running and inactive children and reuses a released slot', limit, async t => {
    const release = Promise.withResolvers();
    const config = controlPatch.replace('    - id: subagent-spawn', '      config: {maxActiveSubagents: 1}\n    - id: subagent-spawn');
    try {
      await withControlTree(t, port, async (body, res) => {
        const input = currentInput(body);
        if (input.hasText('lookup')) return messagesToolCalls(res, [controlSpawn('price', 'price-input')]);
        if (input.hasText('price-input')) {
          await release.promise;
          return messagesAnswer(res, 'price-output');
        }
        if (input.hasResult('start-price')) return messagesToolCalls(res, [
          controlCall('list-busy', 'list_agents'), controlSpawn('stock', 'stock-input', 'too-early'),
        ]);
        // list_agents and subagent can overlap in one batch. Force a
        // request boundary so the second observation precedes admission.
        if (input.hasText('after-release')) return messagesToolCalls(res, [controlCall('list-idle', 'list_agents')]);
        if (input.hasResult('list-idle')) return messagesToolCalls(res, [controlSpawn('stock', 'stock-input', 'allowed')]);
        if (input.hasText('stock-input')) return messagesAnswer(res, 'stock-output');
        messagesAnswer(res, 'observed');
      }, async (tree, { requests }) => {
        try {
          await tree.prompt('lookup');
          while (!tree.events().some(e => e.type === 'turn/end')) await delay(5, undefined, { signal: t.signal });
          assert.equal(tree.lifecycle('started').length, 1);
          assert.equal(controlResult(tree.results()[1]),
            'Subagent capacity: running=1, limit=1\nlead [running] — root agent\nprice [running] — check price');
          assert.equal(tree.results()[2].data.error?.code, 'ACTIVATION_LIMIT_REACHED');
          release.resolve();
          await tree.wait();
          await tree.prompt('after-release');
          await tree.wait();
          assert.equal(controlResult(tree.results()[3]),
            'Subagent capacity: running=0, limit=1\nlead [running] — root agent\nprice [inactive] — check price');
          assert.deepEqual(tree.results()[4].data.meta, { kind: 'activation', name: 'stock' });
          assert.equal(tree.lifecycle('finished').length, 2);
          assert.equal(requests.filter(r => currentInput(r.body).hasText('stock-input')).length, 1);
          await tree.shutdown();
        } finally { release.resolve(); }
      }, config);
    } finally { release.resolve(); }
  });
}

for (const port of spawnPorts) {
  test('chapter 10 SDK controls ' + port[0] + ' reports a missing session query service without hiding the tool',
    port[0] === 'Original' ? { timeout: 20_000 } : deadline, async t => {
      await withControlTree(t, port, (body, res) => {
        if (currentInput(body).hasText('list-tree')) return messagesToolCalls(res, [controlCall('list', 'list_agents')]);
        messagesAnswer(res, 'handled');
      }, async tree => {
        await tree.prompt('list-tree');
        await tree.wait();
        assert.equal(tree.results()[0]?.data.error?.code, 'SUBAGENT_CONTROL_QUERY_UNAVAILABLE');
        await tree.shutdown();
      }, controlPatch.replace(queryMount, ''));
    });
}

for (const port of spawnPorts) {
  const limit = port[0] === 'Original' ? { timeout: 20_000 } : deadline;
  for (const before of [false, true]) {
    test('chapter 10 SDK controls ' + port[0] + ' wait_agent wakes without consuming a ' + (before ? 'pending' : 'later') + ' notice',
      limit, async t => {
        const release = Promise.withResolvers(), allowWait = Promise.withResolvers();
        const waiting = Promise.withResolvers();
        const unblock = () => { release.resolve(); allowWait.resolve(); };
        try {
          await withControlTree(t, port, async (body, res) => {
            const input = currentInput(body);
            if (input.hasText('begin-wait')) return messagesToolCalls(res, [controlSpawn('price', 'price-work')]);
            if (input.hasText('price-work')) {
              await release.promise;
              return messagesAnswer(res, 'four-coins');
            }
            if (input.hasResult('start-price')) {
              waiting.resolve();
              await allowWait.promise;
              return messagesToolCalls(res, [controlCall('watch', 'wait_agent', { timeout_ms: 10000 })]);
            }
            messagesAnswer(res, 'seen');
          }, async (tree, { requests }) => {
            try {
              await tree.prompt('begin-wait');
              const done = tree.wait();
              assert.equal(await Promise.race([waiting.promise.then(() => 'ready'), done.then(() => 'ended')]), 'ready');
              if (before) {
                release.resolve();
                while (!tree.lifecycle('finished').length) await delay(5, undefined, { signal: t.signal });
                allowWait.resolve();
              } else {
                allowWait.resolve();
                while (!tree.events().some(e => e.type === 'tool/call' && e.data.callId === 'watch')) {
                  await delay(5, undefined, { signal: t.signal });
                }
                release.resolve();
              }
              await done;
              const answer = tree.results().find(e => e.data.message.toolCallId === 'watch');
              assert.equal(controlResult(answer), '{"timedOut":false}');
              const insert = tree.events().find(e => e.type === 'agent/inbox/spliced' &&
                e.data.inserted.some(m => m.source.kind === 'subagent-settled'));
              const receipts = tree.events().filter(e => e.type === 'user/message' && e.data.source.kind === 'subagent-settled');
              assert.equal(insert.data.target, 'next-step');
              assert.equal(receipts.length, 1);
              assert.equal(receipts[0].data.id, insert.data.inserted[0].id);
              assert.ok(insert.seq < answer.seq && answer.seq < receipts[0].seq);
              const claimed = tree.events().find(e => e.type === 'agent/inbox/spliced' && e.data.target === 'next-step' && e.data.removedCount === 1);
              const start = tree.events().find(e => e.type === 'step/start' && e.data.step === 3);
              assert.ok(answer.seq < claimed.seq && claimed.seq < start.seq && start.seq < receipts[0].seq);
              assert.equal(tree.events().filter(e => e.type === 'turn/end').length, 1);
              assert.equal(requests.length, 4);
              const input = currentInput(requests.at(-1).body);
              assert.ok(input.hasResult('watch') && input.hasText('four-coins'));
              await tree.shutdown();
            } finally { unblock(); }
          });
        } finally { unblock(); }
      });
  }
  test('chapter 10 SDK controls ' + port[0] + ' wait_agent rejects bad time bounds without sleeping', limit, async t => {
    await withControlTree(t, port, (body, res) => {
      if (currentInput(body).hasText('bad-timeout')) return messagesToolCalls(res,
        [9999, 3600001].map((timeout_ms, i) => controlCall('bad-' + i, 'wait_agent', { timeout_ms })));
      messagesAnswer(res, 'rejected');
    }, async tree => {
      await tree.prompt('bad-timeout');
      await tree.wait();
      assert.deepEqual(tree.results().map(e => e.data.error?.code), ['WAIT_INVALID_TIMEOUT', 'WAIT_INVALID_TIMEOUT']);
      await tree.shutdown();
    });
  });
}

// The real minimum timer is ten seconds. Keep this elapsed-time experiment
// opt-in and keep the ordinary contract's existing ten-second limit.
if (process.env.DSH_TEST_AGENT_TIMERS === '1') for (const port of spawnPorts) {
  test('chapter 10 SDK controls ' + port[0] + ' wait_agent expires despite a queued next-turn prompt',
    { timeout: 20_000 }, async t => {
      await withControlTree(t, port, (body, res) => {
        if (currentInput(body).hasText('observe')) return messagesToolCalls(res, [controlCall('timer', 'wait_agent', { timeout_ms: 10000 })]);
        messagesAnswer(res, 'done');
      }, async tree => {
        await tree.prompt('observe');
        while (!tree.events().some(e => e.type === 'tool/call')) await delay(5, undefined, { signal: t.signal });
        await tree.prompt('ordinary-input');
        await tree.wait();
        assert.equal(controlResult(tree.results()[0]), '{"timedOut":true}');
        assert.equal(tree.events().filter(e => e.type === 'turn/end').length, 2);
        await tree.shutdown();
      });
    });
}

const deliverControl = (id, agent, message) => controlCall(id, 'send_message', { agent, message });
const leadSettlements = tree => tree.events().filter(e => e.type === 'user/message' && e.data.source.kind === 'subagent-settled');
const controlRelay = (events, text) => events.find(e => e.type === 'user/message' && e.data.source.kind === 'agent-message'
  && e.data.content.some(b => b.text === text));
const controlAnswered = (tree, id) => tree.results().find(e => e.data.message.toolCallId === id);
const idleLead = tree => tree.sdk.frames.some(f => f.method === 'session.status' &&
  f.params.sessionId === controlScope.sessionId && f.params.status === 'idle');

for (const writer of spawnPorts) for (const reader of spawnPorts) {
  const compressed = writer[0] === 'TypeScript' && reader[0] === 'Go';
  test('chapter 10 SDK controls ' + writer[0] + ' → ' + reader[0] + ' send_message reopens only the named child' + (compressed ? ' zstd' : ''),
    [writer, reader].some(p => p[0] === 'Original') ? { timeout: 20_000 } : deadline, async t => {
      const firstTask = Promise.withResolvers(), secondTask = Promise.withResolvers();
      const release = () => { firstTask.resolve(); secondTask.resolve(); };
      try {
        await withControlTree(t, writer, async (body, res) => {
          const input = currentInput(body);
          if (input.hasText('desk-job')) return messagesToolCalls(res, [controlSpawn('price', 'remember-item')]);
          if (input.hasText('remember-item')) {
            await firstTask.promise;
            return messagesAnswer(res, 'old-price');
          }
          if (input.hasText('ask-for-tax')) return messagesToolCalls(res, [controlCall('discover', 'list_agents'),
            deliverControl('follow', 'price', 'include-tax')]);
          if (input.hasText('include-tax')) {
            await secondTask.promise;
            return messagesAnswer(res, 'new-price');
          }
          messagesAnswer(res, 'observed');
        }, async (tree, { open, requests }) => {
          try {
            await tree.prompt('desk-job');
            while (!idleLead(tree)) await delay(5, undefined, { signal: t.signal });
            firstTask.resolve();
            await tree.wait();
            const pair = tree.lifecycle('started')[0];
            const childID = pair.childSessionId;
            for (const id of [controlScope.sessionId, childID]) {
              const snapshot = tree.events(id).find(e => e.type === 'user/message' && e.data.source.kind === 'runtime-context');
              assert.deepEqual(snapshot.data.source.sections.map(s => s.name), ['working-directory:current', 'subagent:identity']);
              assert.ok(snapshot.data.source.sections[1].text.includes(id === childID ? '"price"' : '"lead"'));
            }
            assert.deepEqual(tree.events(childID).find(e => e.type === 'model/selection')?.data, { provider: 'deepseek-official', model: 'deepseek-v4-pro' });
            const previousEnd = tree.events(childID).find(e => e.type === 'turn/end');
            assert.equal(leadSettlements(tree).length, 1);
            await tree.shutdown();
            await tree.sdk.close();
            const next = await open(reader);
            try {
              await next.resume();
              await next.prompt('ask-for-tax');
              while (!idleLead(next)) await delay(5, undefined, { signal: t.signal });
              assert.equal(controlResult(controlAnswered(next, 'discover')),
                'Subagent capacity: running=0, limit=8\nlead [running] — root agent\nprice [inactive] — check price');
              assert.equal(controlResult(controlAnswered(next, 'follow')), 'message delivered to agent price');
              secondTask.resolve();
              await next.wait();
              assert.deepEqual(next.lifecycle('started'), [pair]);
              assert.deepEqual(next.lifecycle('finished').map(n => [n.childSessionId, n.stopReason]), [[childID, 'completed']]);
              assert.equal(next.events().filter(e => e.type === 'subagent/catalog').length, 0);
              const events = next.events(childID);
              assert.equal(events.filter(e => e.type === 'subagent/descriptor').length, 0);
              const firstClaim = events.find(e => e.type === 'agent/inbox/spliced' && e.data.target === 'next-step' && e.data.removedCount === 1);
              assert.ok(firstClaim.seq < events.find(e => e.type === 'step/start').seq);
              const relay = controlRelay(events, 'include-tax');
              assert.deepEqual(relay.data.source, { kind: 'agent-message', form: 'relay', senderSessionId: controlScope.sessionId });
              assert.deepEqual(relay.data.content.map(b => b.text), ['Agent lead sent a message: ', 'include-tax']);
              assert.ok(relay.seq > previousEnd.seq);
              assert.deepEqual(events.filter(e => e.type === 'turn/start').map(e => e.data.turn), [2]);
              const input = requests.filter(r => currentInput(r.body).hasText('include-tax'));
              assert.equal(input.length, 1);
              const texts = input[0].body.messages.flatMap(m => m.content).filter(b => b.type === 'text').map(b => b.text);
              for (const text of ['remember-item', 'old-price', 'include-tax']) assert.equal(texts.filter(s => s === text).length, 1);
              assert.ok(!texts.includes('desk-job') && !texts.includes('ask-for-tax'));
              assert.equal(leadSettlements(next).at(-1).data.content.at(-1).text, 'new-price');
              await next.shutdown();
            } finally { release(); await next.sdk.close(); }
          } finally { release(); }
        }, controlPatch + (compressed ? '- id: sessions\n  config: {root: CONTROL_SESSION_PATH, compression: zstd}\n' : ''));
      } finally { release(); }
    });
}

for (const port of spawnPorts) {
  const limit = port[0] === 'Original' ? { timeout: 20_000 } : deadline;
  test('chapter 10 SDK controls ' + port[0] + ' send_message steers the active child without a second activation', limit, async t => {
    const release = Promise.withResolvers();
    try {
      await withControlTree(t, port, async (body, res) => {
        const input = currentInput(body);
        if (input.hasText('urgent')) return messagesToolCalls(res, [controlSpawn('price', 'work-start')]);
        if (input.hasText('work-start')) {
          await release.promise;
          return messagesAnswer(res, 'initial-draft');
        }
        if (input.hasResult('start-price')) return messagesToolCalls(res, [deliverControl('adjust', 'price', 'add-currency')]);
        if (input.hasText('add-currency')) return messagesAnswer(res, 'corrected');
        messagesAnswer(res, 'all good');
      }, async tree => {
        try {
          await tree.prompt('urgent');
          while (!idleLead(tree)) await delay(5, undefined, { signal: t.signal });
          assert.equal(controlResult(controlAnswered(tree, 'adjust')), 'message delivered to agent price');
          release.resolve();
          await tree.wait();
          assert.equal(tree.lifecycle('started').length, 1);
          assert.equal(tree.lifecycle('finished').length, 1);
          const child = tree.events(tree.lifecycle('started')[0].childSessionId);
          assert.equal(child.filter(e => e.type === 'turn/start').length, 1);
          assert.ok(controlRelay(child, 'add-currency'));
          assert.deepEqual(child.filter(e => e.type === 'step/start').map(e => e.data.step), [1, 2]);
          assert.equal(leadSettlements(tree).at(-1).data.content.at(-1).text, 'corrected');
          await tree.shutdown();
        } finally { release.resolve(); }
      });
    } finally { release.resolve(); }
  });

  test('chapter 10 SDK controls ' + port[0] + ' send_message reports once to lead and keeps the closing text in the SDK', limit, async t => {
    const release = Promise.withResolvers();
    try {
      await withControlTree(t, port, async (body, res) => {
        const input = currentInput(body);
        if (input.hasText('outbound')) return messagesToolCalls(res, [controlSpawn('price', 'send-update')]);
        if (input.hasText('send-update')) {
          await release.promise;
          return messagesToolCalls(res, [deliverControl('report', 'lead', 'price-is-four')]);
        }
        if (input.hasResult('report')) return messagesAnswer(res, 'extra-closing-text');
        messagesAnswer(res, 'seen');
      }, async (tree, { requests }) => {
        try {
          await tree.prompt('outbound');
          while (!idleLead(tree)) await delay(5, undefined, { signal: t.signal });
          release.resolve();
          await tree.wait();
          const id = tree.lifecycle('started')[0].childSessionId;
          assert.equal(controlResult(tree.results(id)[0]), 'message delivered to agent lead');
          assert.deepEqual(controlRelay(tree.events(), 'price-is-four').data.content.map(b => b.text),
            ['Agent price sent a message: ', 'price-is-four']);
          assert.equal(tree.lifecycle('finished')[0]?.lastAssistantMessage[0].text, 'extra-closing-text');
          assert.equal(leadSettlements(tree).length, 1);
          assert.deepEqual(leadSettlements(tree)[0].data.content.slice(1).map(b => b.text),
            ['It sent you a message just before finishing, so its closing message is omitted.']);
          assert.ok(!requests.some(r => currentInput(r.body).hasText('extra-closing-text')));
          await tree.shutdown();
        } finally { release.resolve(); }
      });
    } finally { release.resolve(); }
  });

  test('chapter 10 SDK controls ' + port[0] + ' send_message refuses self, unknown ids and unresolved paths', limit, async t => {
    await withControlTree(t, port, (body, res) => {
      if (currentInput(body).hasText('bad-sends')) return messagesToolCalls(res,
        ['lead', 'unknown', 'missing/child'].map((target, i) => deliverControl('invalid-' + i, target, 'unseen')));
      messagesAnswer(res, 'handled');
    }, async tree => {
      await tree.prompt('bad-sends');
      await tree.wait();
      assert.deepEqual(tree.results().map(e => e.data.error?.code), ['UNAUTHORIZED', 'NOT_RESUMABLE', 'AGENT_NAME_NOT_FOUND']);
      assert.equal(tree.lifecycle('started').length, 0);
      await tree.shutdown();
    });
  });
}

const stopControl = (id, agent) => controlCall(id, 'interrupt_agent', { agent });

for (const port of spawnPorts) {
  const limit = port[0] === 'Original' ? { timeout: 20_000 } : deadline;
  test('chapter 10 SDK controls ' + port[0] + ' interrupt_agent cancels one HTTP request and permits continuation', limit, async t => {
    const stock = Promise.withResolvers(), price = Promise.withResolvers(), interrupted = Promise.withResolvers();
    const releaseStock = Promise.withResolvers(), resume = Promise.withResolvers();
    let stockClosed = false;
    const release = () => { price.resolve(); stock.resolve(); releaseStock.resolve(); resume.resolve(); };
    try {
      await withControlTree(t, port, async (body, res) => {
        const input = currentInput(body);
        if (input.hasText('two-tasks')) return messagesToolCalls(res, [controlSpawn('price', 'hold-price'), controlSpawn('stock', 'hold-stock')]);
        // No assistant message separates the aborted input from the new
        // one. The provider merges them into a single user block sequence.
        if (input.hasText('recheck-price')) { await resume.promise; return messagesAnswer(res, 'recovered-price'); }
        if (input.hasText('hold-price')) {
          res.once('close', () => interrupted.resolve(!res.writableEnded));
          price.resolve();
          return;
        }
        if (input.hasText('hold-stock')) {
          res.once('close', () => { stockClosed = true; });
          stock.resolve();
          await releaseStock.promise;
          return messagesAnswer(res, 'in-stock');
        }
        if (input.hasResult('start-price')) {
          await Promise.all([price.promise, stock.promise]);
          return messagesToolCalls(res, [stopControl('cancel-price', 'price')]);
        }
        if (input.hasText('retry-child')) return messagesToolCalls(res, [deliverControl('restart', 'price', 'recheck-price')]);
        messagesAnswer(res, 'handled');
      }, async tree => {
        try {
          await tree.prompt('two-tasks');
          while (!controlAnswered(tree, 'cancel-price')) await delay(5, undefined, { signal: t.signal });
          assert.equal(controlResult(controlAnswered(tree, 'cancel-price')), 'interrupt requested for agent price');
          assert.equal(await interrupted.promise, true);
          while (!tree.lifecycle('finished').length) await delay(5, undefined, { signal: t.signal });
          assert.equal(stockClosed, false);
          const pair = tree.events().find(e => e.type === 'subagent/catalog' && e.data.name === 'price').data;
          const child = tree.events(pair.childId);
          assert.deepEqual(child.find(e => e.type === 'turn/end')?.data.reason, { kind: 'aborted', reason: { kind: 'parent' } });
          assert.deepEqual(tree.lifecycle('finished').map(r => [r.childSessionId, r.status, r.stopReason]),
            [[pair.childId, 'error', 'aborted']]);
          releaseStock.resolve();
          await tree.wait();
          assert.deepEqual(leadSettlements(tree).map(e => e.data.source.stopReason), ['aborted', 'completed']);
          await tree.prompt('retry-child');
          while (!controlAnswered(tree, 'restart')) await delay(5, undefined, { signal: t.signal });
          assert.equal(controlResult(controlAnswered(tree, 'restart')), 'message delivered to agent price');
          resume.resolve();
          await tree.wait();
          assert.equal(tree.lifecycle('started').length, 3);
          assert.equal(tree.lifecycle('started')[2].childSessionId, pair.childId);
          assert.equal(tree.lifecycle('finished')[2].stopReason, 'completed');
          assert.equal(leadSettlements(tree).at(-1).data.content.at(-1).text, 'recovered-price');
          await tree.shutdown();
        } finally { release(); }
      });
    } finally { release(); }
  });

  test('chapter 10 SDK controls ' + port[0] + ' interrupt_agent checks ancestor authority and does not activate an absent child', limit, async t => {
    const hold = Promise.withResolvers(), both = Promise.withResolvers();
    try {
      await withControlTree(t, port, async (body, res) => {
        const input = currentInput(body);
        if (input.hasText('check-authority')) return messagesToolCalls(res, [
          stopControl('self', 'lead'), stopControl('missing', 'absent'), stopControl('path', 'unresolved/member'),
          controlSpawn('stock', 'busy'), controlSpawn('price', 'try-sibling'),
        ]);
        if (input.hasText('busy')) {
          both.resolve();
          await hold.promise;
          return messagesAnswer(res, 'stock-alive');
        }
        if (input.hasText('try-sibling')) {
          await both.promise;
          return messagesToolCalls(res, [stopControl('sibling', 'stock')]);
        }
        messagesAnswer(res, 'ok');
      }, async tree => {
        try {
          await tree.prompt('check-authority');
          while (!tree.lifecycle('finished').length) await delay(5, undefined, { signal: t.signal });
          const pair = tree.events().find(e => e.type === 'subagent/catalog' && e.data.name === 'price').data;
          assert.equal(controlAnswered(tree, 'self').data.error?.code, 'UNAUTHORIZED');
          assert.equal(controlResult(controlAnswered(tree, 'missing')), 'interrupt requested for agent absent');
          assert.equal(controlAnswered(tree, 'path').data.error?.code, 'AGENT_NAME_NOT_FOUND');
          assert.equal(tree.results(pair.childId)[0]?.data.error?.code, 'UNAUTHORIZED');
          assert.equal(tree.lifecycle('started').length, 2);
          hold.resolve();
          await tree.wait();
          assert.deepEqual(tree.lifecycle('finished').map(e => e.stopReason), ['completed', 'completed']);
          await tree.shutdown();
        } finally { both.resolve(); hold.resolve(); }
      });
    } finally { both.resolve(); hold.resolve(); }
  });

  test('chapter 10 SDK controls ' + port[0] + ' interrupt_agent can be disabled without losing other control tools', limit, async t => {
    await withControlTree(t, port, (_body, res) => messagesAnswer(res, 'no interrupt'), async (tree, { requests }) => {
      await tree.prompt('inventory');
      await tree.wait();
      assert.deepEqual(requests[0].body.tools.map(tool => tool.name).filter(name =>
        ['interrupt_agent', 'list_agents', 'send_message', 'wait_agent', 'subagent'].includes(name)).sort(),
      ['list_agents', 'send_message', 'subagent', 'wait_agent']);
      await tree.shutdown();
    }, controlPatch + '      config: {interrupt: false}\n');
  });
}

for (const port of ports) {
  test('chapter 10 SDK controls ' + port[0] + ' refuses a replaced child generation before repairing it', deadline, async t => {
    const release = Promise.withResolvers();
    try {
      await withControlTree(t, port, async (body, res) => {
        const input = currentInput(body);
        if (input.hasText('known-job')) return messagesToolCalls(res, [controlSpawn('price', 'old-task')]);
        if (input.hasText('old-task')) { await release.promise; return messagesAnswer(res, 'ok'); }
        if (input.hasText('reuse')) return messagesToolCalls(res, [deliverControl('reuse-id', 'price', 'only-original')]);
        messagesAnswer(res, 'handled');
      }, async (tree, { open, config, requests }) => {
        try {
          await tree.prompt('known-job');
          while (!idleLead(tree)) await delay(5, undefined, { signal: t.signal });
          release.resolve();
          await tree.wait();
          const { childSessionId } = tree.lifecycle('started')[0];
          await tree.shutdown();
          await tree.sdk.close();
          const file = join(config.DSH_HOME, (await readdir(config.DSH_HOME, { recursive: true })).find(f =>
            basename(f) === 'session.v4.jsonl' && basename(dirname(f)) === childSessionId));
          const rows = (await readFile(file, 'utf8')).trimEnd().split('\n').map(JSON.parse);
          const altered = (change) => {
            const copy = structuredClone(rows);
            change(copy[0], copy[1].data);
            return copy.map(r => JSON.stringify(r)).join('\n') + '\n';
          };
          const next = await open();
          try {
            await next.resume();
            for (const wrong of [
              altered(h => { h.parentSession = 'other-root'; }),
              altered(h => { h.createdAt++; }),
              altered((_h, d) => { d.provider = 'other'; }),
            ]) {
              await writeFile(file, wrong);
              await next.prompt('reuse');
              await next.wait();
              assert.equal(next.results().at(-1)?.data.error?.code, 'NOT_RESUMABLE');
              assert.equal(next.lifecycle('started').length, 0);
              assert.ok((await readFile(file, 'utf8')) === wrong, 'a rejected child must remain byte-for-byte untouched');
            }
            assert.ok(!requests.some(r => currentInput(r.body).hasText('only-original')));
            await next.shutdown();
          } finally { await next.sdk.close(); }
        } finally { release.resolve(); }
      });
    } finally { release.resolve(); }
  });
}

// The filesystem under test is a throwaway project. Its absolute path is the
// SDK session cwd, never the checkout, the fixture HOME or a caller's workspace.
const projectPorts = [...ports, ...(process.env.DSH_TEST_PROJECT_BIN
  ? [['Original', process.env.DSH_TEST_PROJECT_NODE || process.execPath, [process.env.DSH_TEST_PROJECT_BIN]]] : [])];
const projectReadPatch = await readFile(new URL('../examples/read.patch.yml', import.meta.url), 'utf8');
const projectPatch = await readFile(new URL('../examples/files.patch.yml', import.meta.url), 'utf8');
const projectCall = (id, name, input) => ({ type: 'tool_use', id, name, input });
const projectRead = (id, file_path, options = {}) => projectCall(id, 'read', { file_path, ...options });
const projectWrite = (id, file_path, content) => projectCall(id, 'write', { file_path, content });
const projectEdit = (id, file_path, old_string, new_string, replace_all) =>
  projectCall(id, 'edit', { file_path, old_string, new_string, ...(replace_all == null ? {} : { replace_all }) });
const projectText = r => r.message.content[0].text;
const projectDeadline = port => port[0] === 'Original' ? { timeout: 20_000 } : deadline;

async function v4LogFor(home, id, liveTest) {
  for (;;) {
    const path = (await readdir(home, { recursive: true })).find(f =>
      basename(f) === 'session.v4.jsonl' && basename(dirname(f)) === id);
    if (path) return join(home, path);
    assert.ok(liveTest, 'missing V4 log');
    await delay(10, undefined, { signal: liveTest.signal });
  }
}
const readV4Rows = async file => (await readFile(file, 'utf8')).trimEnd().split('\n').map(JSON.parse);

async function withProject(t, port, patchText, check, options = {}) {
  const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-project-')));
  const workspace = join(root, 'project'), patch = join(root, 'tools.yml');
  try {
    await mkdir(workspace);
    const pending = new Map(), followUps = new Map();
    let turn = 0;
    await withModel(async (body, res) => {
      if (options.deliveryReply) return options.deliveryReply(body, res);
      if (options.titleReply && typeof body.system === 'string' && body.system.startsWith('Create a concise title for an AI coding-assistant session')) return options.titleReply(body, res);
      const input = currentInput(body);
      for (const [id, calls] of followUps) {
        if (!input.hasResult(id)) continue;
        followUps.delete(id);
        return messagesToolCalls(res, calls);
      }
      for (const [prompt, calls] of pending) {
        if (!input.hasText(prompt)) continue;
        pending.delete(prompt);
        await options.beforeProjectCalls?.(calls, body);
        return messagesToolCalls(res, calls);
      }
      if (options.workflowAnswer) {
        const answer = await options.workflowAnswer(body, input);
        if (Array.isArray(answer)) return messagesToolCalls(res, answer);
        if (typeof answer === 'string') return messagesAnswer(res, answer);
      }
      await options.beforeProjectAnswer?.(input);
      return messagesAnswer(res, 'done');
    }, async (env, requests) => {
      const { controller, fixturePlugins, beforeProjectCalls, beforeProjectAnswer, workflowAnswer, initialAlias, toolProfile, searchProgram, modelSteps, webOrigin, webShare, titleReply, sendLogs, sendPackages, deliveryReply, ...settings } = options;
      const cwd = initialAlias ? join(root, 'entry') : workspace;
      if (initialAlias) await symlink(workspace, cwd);
      const route = { cwd, provider: 'deepseek-official', model: 'deepseek-v4-pro', ...settings };
      if (typeof patchText === 'function') patchText = await patchText(root, port);
      const origin = new URL(env.DSH_BASE_URL).origin;
      const allowed = value => value === true ? origin : value === 'path' ? origin + '/wrong' : value === 'wildcard' ? '*' :
        value === 'other' ? 'https://loopback.invalid' : '';
      const config = { ...planSDKEnvironment(root, env), DSH_STORE: '',
        ...(fixturePlugins === 'hot'? {DSH_LESSON_HMR:'1'} : {}),
        ...(fixturePlugins === 'archive' ? { DSH_LESSON_PNPM_NODE:process.env.DSH_TEST_PNPM_NODE,DSH_LESSON_PNPM_SCRIPT:process.env.DSH_TEST_PNPM_SCRIPT } : {}),
        ...(fixturePlugins ? { DSH_LESSON_PLUGINS:'1',DSH_LESSON_PROFILE_DIR:join(root,'demo-profile'),DSH_LESSON_PLUGIN_TOOL: fixturePlugins === 'no-tool'?'0':'1' } : {}),
        DSH_LOG_ALLOWED_ORIGINS: allowed(sendLogs), DSH_PACKAGES_ALLOWED_ORIGINS: allowed(sendPackages),
        ...(webOrigin ? { DSH_WEB_ALLOWED_ORIGINS:webOrigin, DSH_WEB_API_ORIGINS:webOrigin,DSH_WEB_SEND_QUESTION:webShare?"1":"0" } : {}), ...(toolProfile ? {DSH_PROFILE:toolProfile} : {}), ...(modelSteps ? {DSH_MAX_ROUNDS:String(modelSteps)} : {}) };
      async function open(target = port, text = patchText, useController = controller, selection = {}) {
        await writeFile(patch, text + (target[0] === 'Original' && !sendLogs ? '- id: session-log-deepseek\n  disabled: true\n' : ''));
        // Use the same packaged executable as DSH. Go also supports system rg without npm.
        const searchEnv = searchProgram && target[0] !== 'Original' ? { ...config, DSH_RG_PATH: await searchProgram(root) }
          : target[0] === 'Go' && text.includes('tool-fs-search')
          ? { ...config, DSH_RG_PATH: (await import('@vscode/ripgrep')).rgPath } : config;
        // Keep original spill discovery and its cleanup inside this disposable tree.
        const targetEnv = text.includes('spill-local') || text.includes('tool-bash') ? { ...searchEnv, TMPDIR: root, TMP: root, TEMP: root } : searchEnv;
        const sdk = await sdkProcess(target, targetEnv, t, target[0] !== 'Original' && !text.trim() ? [] : ['--patch', patch], undefined, useController ? 'lesson-controller' : 'sdk-minimal');
        try {
          await sdkOK(sdk, 'initialize', { ...route, ...selection });
          const events = (id = 'files') => sdkEvents(sdk.frames, id);
          const result = (id = 'files') => events(id).filter(e => e.type === 'tool/result').map(e => e.data);
          async function begin(calls, id = 'files') {
            const prompt = 'case-' + (++turn);
            const steps = Array.isArray(calls[0]) ? calls : [calls];
            pending.set(prompt, steps[0]);
            for (let i=1; i<steps.length; i++) followUps.set(steps[i-1][0].id,steps[i]);
            await sdkOK(sdk, 'session/prompt', sdkPrompt(id, prompt));
          }
          async function invoke(calls, id = 'files') {
            const mark = result(id).length;
            await begin(calls, id);
            await sdkOK(sdk, 'session/wait', { sessionId: id });
            return result(id).slice(mark);
          }
          async function batch(calls, id = 'files') {
            const start = requests.length;
            const outputs = await invoke(calls, id);
            // Check model-visible blocks independently from the SDK metadata.
            assert.equal(requests.length - start, 2);
            assert.deepEqual(outputs.map(r => r.message.toolCallId), calls.map(c => c.id));
            const blocks = requests.at(-1).body.messages.at(-1).content.filter(b => b.type === 'tool_result');
            assert.deepEqual(blocks.map(b => b.tool_use_id), calls.map(c => c.id));
            for (const [i, block] of blocks.entries()) {
              assert.equal(block.content[0].text, projectText(outputs[i]));
              assert.equal(!!block.is_error, !!outputs[i].message.isError);
            }
            return outputs;
          }
          return { sdk, events, batch, begin, invoke, resume: (id = 'files') => sdkOK(sdk, 'session/resume', { sessionId: id }),
            shutdown: () => sdkOK(sdk, 'shutdown') };
        } catch (err) { await sdk.close(); throw err; }
      }
      const session = await open();
      try { await check({ ...session, workspace, requests, root, open }); }
      finally { await session.sdk.close(); }
    });
  } finally { await rm(root, { recursive: true, force: true }); }
}

for (const port of projectPorts) {
  test('chapter 10 SDK project ' + port[0] + ' reads numbered windows, preserves metadata and caps output', projectDeadline(port), async t => {
    const patch = projectReadPatch.replace('read: true', 'read: true, readLimit: 3, readMaxLineLength: 4, readMaxBytes: 48, readStreamMinSize: 1');
    await withProject(t, port, patch, async ({ workspace, requests, batch, shutdown }) => {
      const path = join(workspace, 'price.go');
      await writeFile(path, '\ufeffone\r\n单价\n\nlonger text\nlast\n');
      await writeFile(join(workspace, 'empty.txt'), '');
      await writeFile(join(workspace, 'binary'), Buffer.from([65, 0, 66]));
      await writeFile(join(workspace, 'bad'), Buffer.from([0xff, 65]));
      await writeFile(join(workspace, 'caps'), '一二三四\nabcde\nmore\n');
      const [first, big, tail, empty, capped] = await batch([
        projectRead('start', 'price.go'), projectRead('long', path, { offset: 4 }),
        projectRead('end', './price.go', { offset: 5, limit: 1 }), projectRead('none', 'empty.txt'), projectRead('cap', 'caps'),
      ]);
      const bad = await batch([projectRead('zero', 'price.go', { offset: 0 }), projectRead('too-big', 'price.go', { limit: 4 }),
        projectRead('outside', 'price.go', { offset: 6 }), projectRead('missing', 'missing.go'),
        projectRead('dir', '.'), projectRead('binary', 'binary'), projectRead('bad-utf8', 'bad')]);
      await shutdown();
      assert.deepEqual(requests[0].body.tools.map(t => t.name).filter(n => ['read', 'edit', 'write', 'apply_patch'].includes(n)), ['read']);
      assert.deepEqual(first.meta, { path, offset: 1, lines: [{ number: 1, text: 'one' }, { number: 2, text: '单价' }, { number: 3, text: '' }], totalLines: 5, lang: 'go' });
      const render = (name, text) => '<path>' + name + '</path>\n<type>file</type>\n<content>\n' + text + '\n</content>';
      assert.equal(projectText(first), render(path, '1: one\n2: 单价\n3: \n\n(Showing lines 1-3 of 5. Use offset=4 to continue.)'));
      assert.equal(projectText(big), render(path, '4: long... (line truncated to 4 chars)\n5: last\n\n(End of file - total 5 lines)'));
      assert.equal(projectText(tail), render(path, '5: last\n\n(End of file - total 5 lines)'));
      assert.equal(projectText(empty), render(join(workspace, 'empty.txt'), '(End of file - total 0 lines)'));
      assert.equal(projectText(capped), render(join(workspace, 'caps'), '1: 一二三四\n2: abcd... (line truncated to 4 chars)\n\n(Output capped. Showing lines 1-2. Use offset=3 to continue.)'));
      assert.equal(bad[0].error?.name, 'ToolArgsError');
      assert.equal(bad[2].error?.name, 'FsError');
      assert.deepEqual(bad.map(r => r.error?.code), ['INVALID_ARGS', 'INVALID_ARGS', 'FS_NOT_FOUND',
        'FS_NOT_FOUND', 'FS_NOT_REGULAR_FILE', 'FS_NOT_TEXT', 'FS_NOT_TEXT']);
    });
  });
}

for (const port of projectPorts) {
  test('chapter 10 SDK project ' + port[0] + ' writes and edits real files without confusing identity, line endings or update mode', projectDeadline(port), async t => {
    await withProject(t, port, projectPatch, async ({ workspace, requests, batch, shutdown }) => {
      const file = 'pkg/price.go', path = join(workspace, file);
      const source = 'package price\r\n\r\nfunc Total(q int) int { return q + 7 }\r\n';
      const fixed = source.replace('q + 7', 'q * 7');
      const [created, changed, reread] = await batch([
        projectWrite('create', file, source), projectEdit('edit', './' + file, 'q + 7', 'q * 7'), projectRead('verify', file),
      ]);
      assert.equal(await readFile(path, 'utf8'), fixed);
      const [update, ambiguous, absent, same] = await batch([
        projectWrite('update', file, 'a\na\n'), projectEdit('many', file, 'a', 'b'), projectEdit('zero', file, 'no', 'b'),
        projectEdit('equal', file, 'a', 'a'),
      ]);
      assert.equal(await readFile(path, 'utf8'), 'a\na\n');
      const [all, invalid] = await batch([projectEdit('all', file, 'a', '$&', true), projectEdit('empty', file, '', 'b')]);
      await shutdown();
      assert.equal(await readFile(path, 'utf8'), '$&\n$&\n');
      assert.deepEqual((await readdir(join(workspace, 'pkg'))).sort(), ['price.go']);
      assert.deepEqual(requests[0].body.tools.map(t => t.name).filter(n => ['read', 'edit', 'write', 'apply_patch'].includes(n)), ['edit', 'read', 'write']);
      assert.deepEqual(created.meta, { path, operation: 'create', diffs: [] });
      assert.deepEqual(changed.meta, { path, diffs: [{ path, oldText: source.replaceAll('\r', '').trimEnd(), newText: fixed.replaceAll('\r', '').trimEnd() }] });
      assert.equal(projectText(changed), 'The file ' + path + ' has been updated successfully.');
      assert.equal(reread.meta.lines[2].text, 'func Total(q int) int { return q * 7 }');
      assert.equal(update.meta.operation, 'update');
      assert.deepEqual([ambiguous, absent, same, invalid].map(r => r.error?.code), ['FS_AMBIGUOUS_EDIT', 'FS_EDIT_NOT_FOUND', 'INVALID_ARGS', 'INVALID_ARGS']);
      assert.equal(projectText(all), 'The file ' + path + ' has been updated. All occurrences were successfully replaced.');
      assert.deepEqual(all.meta.diffs, [{ path, oldText: 'a\na', newText: '$&\n$&' }]);
    });
  });

  test('chapter 10 SDK project ' + port[0] + ' requires an observation per session and rejects stale writes before matching', projectDeadline(port), async t => {
    await withProject(t, port, projectPatch, async ({ workspace, batch, shutdown }) => {
      const file = 'total.txt', path = join(workspace, file);
      await writeFile(path, 'one');
      const [blindEdit, blindWrite, first, missing, missingEdit] = await batch([
        projectEdit('blind', file, 'one', 'two'), projectWrite('overwrite', file, 'lost'), projectRead('look', file),
        projectRead('missing', 'gone'), projectEdit('gone', 'gone', 'a', 'b'),
      ]);
      const [other] = await batch([projectEdit('other-edit', file, 'one', 'other')], 'other');
      assert.equal(await readFile(path, 'utf8'), 'one');
      await writeFile(join(workspace, 'external'), 'new');
      await rename(join(workspace, 'external'), path);
      const [staleEdit, staleWrite] = await batch([projectEdit('conflict', file, 'one', 'two'), projectWrite('stale', file, 'lost')]);
      assert.equal(await readFile(path, 'utf8'), 'new');
      const [reread, refreshed, second] = await batch([projectRead('refresh', file), projectEdit('retry', file, 'new', 'two'), projectEdit('again', file, 'two', 'three')]);
      await shutdown();
      assert.equal(await readFile(path, 'utf8'), 'three');
      assert.deepEqual([blindEdit, blindWrite, other, missing, missingEdit, staleEdit, staleWrite].map(r => r.error?.code),
        ['FS_NOT_OBSERVED', 'FS_NOT_OBSERVED', 'FS_NOT_OBSERVED', 'FS_NOT_FOUND', 'FS_NOT_FOUND', 'FS_STALE_VERSION', 'FS_STALE_VERSION']);
      assert.ok(projectText(staleEdit).includes('re-read the file'));
      assert.equal(first.meta.lines[0].text, 'one');
      assert.equal(reread.meta.lines[0].text, 'new');
      assert.equal(refreshed.meta.diffs[0].oldText, 'new');
      assert.equal(second.meta.diffs[0].newText, 'three');
    });
  });

  test('chapter 10 SDK project ' + port[0] + ' separates opt-in guards from ordinary literal edits and isolated hunks', projectDeadline(port), async t => {
    await withProject(t, port, projectPatch.split('- insert:')[0], async ({ workspace, batch, shutdown }) => {
      const path = join(workspace, 'notes.txt');
      const lines = Array.from({ length: 2016 }, (_, i) => 'line ' + i);
      lines[1] = lines[2014] = 'old';
      await writeFile(path, lines.join('\n'));
      const [edit, absent] = await batch([projectEdit('direct', 'notes.txt', 'old', 'new', true), projectEdit('unknown', 'absent', 'x', 'y')]);
      await shutdown();
      assert.equal(absent.error?.code, 'FS_STALE_VERSION');
      const diff = part => ({ path, oldText: part.join('\n'), newText: part.join('\n').replace('old', 'new') });
      assert.deepEqual(edit.meta.diffs, [diff(lines.slice(0, 5)), diff(lines.slice(2011))]);
      assert.equal(await readFile(path, 'utf8'), lines.join('\n').replaceAll('old', 'new'));
    });
  });
}

for (const port of ports) {
  test('chapter 10 SDK project ' + port[0] + ' confines tools to the current directory without following aliases outside it', deadline, async t => {
    await withProject(t, port, projectPatch.split('- insert:')[0], async ({ root, workspace, batch, shutdown }) => {
      const outside = join(root, 'outside');
      await mkdir(outside);
      await writeFile(join(outside, 'sample'), 'external-fixture');
      await symlink(outside, join(workspace, 'escape'));
      await symlink(join(outside, 'sample'), join(workspace, 'alias'));
      const outputs = await batch([projectRead('up', '../outside/sample'), projectRead('abs', join(outside, 'sample')),
        projectRead('symlink', 'escape/sample'), projectWrite('link', 'alias', 'overwritten'),
        projectWrite('create', 'escape/sub/file', 'bad'), projectEdit('edit', 'escape/sample', 'external', 'none')]);
      await shutdown();
      assert.deepEqual(outputs.map(r => r.error?.code), Array(outputs.length).fill('FS_PERMISSION_DENIED'));
      assert.ok(outputs.every(r => !projectText(r).includes('external-fixture') && !projectText(r).includes(root)));
      assert.deepEqual(await readdir(outside), ['sample']);
      assert.equal(await readFile(join(outside, 'sample'), 'utf8'), 'external-fixture');
    });
  });
}

for (const port of projectPorts) {
  test('chapter 10 SDK project ' + port[0] + ' lets only one session publish against a shared observed version', projectDeadline(port), async t => {
    await withProject(t, port, projectPatch, async ({ workspace, invoke, shutdown }) => {
      const file = 'book.txt', path = join(workspace, file);
      await writeFile(path, 'old');
      const ids = ['first', 'second'];
      const seen = await Promise.all(ids.map(id => invoke([projectRead('read-' + id, file)], id)));
      assert.deepEqual(seen.flat().map(r => r.meta.lines[0].text), ['old', 'old']);
      const changed = await Promise.all(ids.map(id => invoke([projectEdit('set-' + id, file, 'old', id)], id)));
      await shutdown();
      const winner = changed.findIndex(([result]) => !result.error);
      assert.ok(winner >= 0);
      assert.equal(changed[1 - winner][0].error?.code, 'FS_STALE_VERSION');
      assert.equal(await readFile(path, 'utf8'), ids[winner]);
      assert.deepEqual(await readdir(workspace), [file]);
    });
  });
}

for (const writer of projectPorts) for (const reader of projectPorts) {
  test('chapter 10 SDK project ' + writer[0] + ' → ' + reader[0] + ' restores history but requires a fresh observation before writing',
    [writer, reader].some(p => p[0] === 'Original') ? { timeout: 20_000 } : deadline, async t => {
      await withProject(t, writer, projectPatch, async ({ workspace, sdk, events, batch, shutdown, open, requests }) => {
        const path = join(workspace, 'main.go');
        await writeFile(path, 'old');
        const [first] = await batch([projectRead('first-read', 'main.go')]);
        const setup = events().find(e => e.type === 'system/message');
        assert.deepEqual(setup.data.message.source.sections.map(s => [s.name, s.order]), [
          ['deployment:persona-prefix', 0], ['tool:read', 1100], ['tool:write', 1200], ['tool:edit', 1300],
        ]);
        await shutdown();
        await sdk.close();
        const next = await open(reader);
        try {
          await next.resume();
          const [blind] = await next.batch([projectWrite('blind-overwrite', 'main.go', 'lost')]);
          assert.equal(blind.error?.code, 'FS_NOT_OBSERVED');
          assert.equal(await readFile(path, 'utf8'), 'old');
          const visibleHistory = requests[2].body.messages.flatMap(m => m.content).filter(b => b.type === 'tool_result');
          assert.deepEqual(visibleHistory.map(b => b.tool_use_id), ['first-read']);
          assert.equal(visibleHistory[0].content[0].text, projectText(first));
          const [reviewed, result] = await next.batch([projectRead('read-again', 'main.go'), projectEdit('fix', 'main.go', 'old', 'new')]);
          await next.shutdown();
          assert.equal(reviewed.meta.lang, 'go');
          assert.equal(result.meta.diffs[0].oldText, 'old');
          assert.equal(await readFile(path, 'utf8'), 'new');
          assert.equal(next.events().filter(e => e.type === 'system/message').length, 0, 'unchanged tool guidance must not be republished');
        } finally { await next.sdk.close(); }
      });
    });
}

const patchTools = await readFile(new URL('../examples/project.patch.yml', import.meta.url), 'utf8');
const projectPatchCall = (id, ...lines) => projectCall(id, 'apply_patch', { input: ['*** Begin Patch', ...lines, '*** End Patch'].join('\n') });

for (const port of projectPorts) {
  test('chapter 10 SDK project ' + port[0] + ' preflights the entire patch and applies repeated paths, a move and a deletion in order', projectDeadline(port), async t => {
    await withProject(t, port, patchTools, async ({ workspace, batch, shutdown, events }) => {
      const src = join(workspace, 'from.go'), target = join(workspace, 'lib/to.go');
      const existing = join(workspace, 'old.txt'), added = join(workspace, 'new.txt');
      await writeFile(src, 'package sum\r\n\r\nfunc Total() int { return 0 }\r\n');
      await writeFile(existing, 'obsolete\n');
      await batch([projectRead('src', 'from.go'), projectRead('old', 'old.txt')]);
      const [result] = await batch([projectPatchCall('change',
        '*** Update File: from.go', '*** Move to: lib/to.go', '@@ package sum', '-func Total() int { return 0 }', '+func Total() int { return 7 }',
        '*** Delete File: old.txt', '*** Add File: new.txt', '+first', '+first',
        '*** Update File: new.txt', '@@', '-first', '+last', '*** End of File',
      )]);
      assert.deepEqual((await readdir(workspace)).sort(), ['lib', 'new.txt']);
      assert.equal(await readFile(target, 'utf8'), 'package sum\r\n\r\nfunc Total() int { return 7 }\r\n');
      assert.equal(await readFile(added, 'utf8'), 'first\nlast\n');
      const [again] = await batch([projectEdit('use-patch-observation', 'new.txt', 'last', 'done')]);
      await shutdown();
      assert.equal(again.error, undefined);
      assert.equal(await readFile(added, 'utf8'), 'first\ndone\n');
      assert.equal(projectText(result), ['Success. Updated the following files:', 'A ' + added, 'M ' + target, 'M ' + added, 'D ' + existing].join('\n'));
      assert.equal(result.meta.stopped, false);
      assert.deepEqual(result.meta.diffs, [
        { path: src, oldText: 'package sum\n\nfunc Total() int { return 0 }\n', newText: '' },
        { path: existing, oldText: 'obsolete\n', newText: '' },
        { path: added, oldText: 'first\nfirst', newText: 'first\nlast' },
      ]);
      assert.equal(events().find(e => e.type === 'system/message').data.message.source.sections.at(-1).name, 'tool:apply_patch');
    });
  });

  test('chapter 10 SDK project ' + port[0] + ' rejects a malformed, unobserved or mismatched patch without leaving even its first add', projectDeadline(port), async t => {
    await withProject(t, port, patchTools, async ({ workspace, batch, shutdown }) => {
      const file = join(workspace, 'sum.txt');
      await writeFile(file, 'before\n');
      const [invalid, malformed, blind] = await batch([
        projectCall('syntax', 'apply_patch', { input: '*** Begin Patch\n*** Add File: hidden\n+new' }),
        projectPatchCall('malformed', '*** Update File: sum.txt', '@@'),
        projectPatchCall('blind-remove', '*** Delete File: sum.txt'),
      ]);
      await batch([projectRead('seen', 'sum.txt')]);
      const [multi, mismatch] = await batch([
        projectPatchCall('preview', '*** Add File: newdir/file', '+never',
          '*** Update File: sum.txt', '@@', '-absent', '+after', '*** Update File: sum.txt', '@@ wrong context', '+line'),
        projectPatchCall('same', '*** Update File: sum.txt', '*** Move to: sum.txt', '@@', '-before', '+after'),
      ]);
      await shutdown();
      assert.deepEqual(await readdir(workspace), ['sum.txt']);
      assert.equal(await readFile(file, 'utf8'), 'before\n');
      assert.deepEqual([invalid, malformed, blind, multi, mismatch].map(r => r.error?.code), [
        'PATCH_SYNTAX', 'PATCH_SYNTAX', 'FS_NOT_OBSERVED', 'FS_PATCH_MISMATCH', 'FS_SAME_TARGET',
      ]);
      assert.equal(invalid.error.name, 'PatchToolError');
      assert.equal(projectText(invalid), "Error: Invalid patch at line 3: Expected '*** End Patch'");
      assert.match(projectText(multi), /before any change \(2 problems\)/);
      assert.match(projectText(multi), /operation 2 .*patch line 5 \(oldLines\).*absent/);
      assert.match(projectText(multi), /operation 3 .*patch line 8.*hunk at patch line 9 \(context\).*wrong context/);
    });
  });

  test('chapter 10 SDK project ' + port[0] + ' replaces a whole tool-fs config and matches hunks by ordered context', projectDeadline(port), async t => {
    // A patch replaces the config. Omitted flags take plugin defaults, including applyPatch = edit.
    await withProject(t, port, '- id: tool-fs\n  config: {read: true}\n', async ({ workspace, requests, batch, shutdown }) => {
      const path = join(workspace, 'note.md');
      await writeFile(path, 'header\n  "A"   \nsecond\nthird\n');
      const [empty, result] = await batch([
        projectPatchCall('empty'),
        projectPatchCall('soft', '*** Update File: note.md', '@@ header', '-“A”', '+new', '@@','-third', '+last'),
      ]);
      await shutdown();
      assert.equal(projectText(empty), 'Success. No operations in patch.');
      assert.equal(await readFile(path, 'utf8'), 'header\nnew\nsecond\nlast\n');
      assert.deepEqual(result.meta, { stopped: false, diffs: [{ path, oldText: 'header\n  "A"   \nsecond\nthird', newText: 'header\nnew\nsecond\nlast' }] });
      for (const name of ['apply_patch', 'edit', 'read', 'read_image', 'write']) assert.ok(requests[0].body.tools.some(tool => tool.name === name));
    });
  });
}

for (const port of projectPorts) {
  test('chapter 10 SDK project ' + port[0] + ' stops mid-commit without concealing earlier effects or running later operations', projectDeadline(port), async t => {
    await withProject(t, port, patchTools, async ({ workspace, batch, shutdown }) => {
      const [result] = await batch([projectPatchCall('stop',
        '*** Add File: blocker', '+a file',
        '*** Add File: blocker/inside', '+unreachable',
        '*** Add File: never', '+unreachable',
      )]);
      await shutdown();
      assert.deepEqual(await readdir(workspace), ['blocker']);
      assert.equal(await readFile(join(workspace, 'blocker'), 'utf8'), 'a file\n');
      assert.equal(result.error, undefined);
      assert.deepEqual(result.meta, { diffs: [], stopped: true });
      assert.match(projectText(result), /^Patch stopped after 1 of 3 operations\.\nCompleted:\nA .*blocker\nFailed:\n- operation 2 \(add .*blocker\/inside, patch line 4\): .+\nNot executed:\n- operation 3 \(add .*never\)$/);
    });
  });
  test('chapter 10 SDK project ' + port[0] + ' applies heredocs, reports source lines and checks the observed destination before moving', projectDeadline(port), async t => {
    await withProject(t, port, patchTools, async ({ workspace, batch, shutdown }) => {
      const src = join(workspace, 'a'), dest = join(workspace, 'b');
      await writeFile(src, 'a\nsoft   \nsoft\nlast');
      await writeFile(dest, 'b\n');
      await batch([projectRead('a', 'a')]);
      const move = id => projectPatchCall(id, '*** Update File: a', '*** Move to: b', '@@', '-soft', '+exact');
      const [failure, syntax] = await batch([
        move('blind-dest'), projectCall('line', 'apply_patch', { input: "\n\n<<'EOF'\r\n*** Begin Patch\r\nok\r\n*** End Patch\r\nEOF" }),
      ]);
      assert.equal(await readFile(dest, 'utf8'), 'b\n');
      assert.equal(await readFile(src, 'utf8'), 'a\nsoft   \nsoft\nlast');
      await batch([projectRead('b', 'b')]);
      const [success, append] = await batch([
        move('allowed'),
        projectCall('line2', 'apply_patch', { input: "\n<<'EOF'\r\n*** Begin Patch\r\n*** Update File: b\r\n+tail\r\n*** End Patch\r\nEOF" }),
      ]);
      await shutdown();
      assert.equal(failure.error?.code, 'FS_NOT_OBSERVED');
      assert.equal(syntax.error?.code, 'PATCH_SYNTAX');
      assert.match(projectText(syntax), /at line 5:/);
      assert.deepEqual(await readdir(workspace), ['b']);
      assert.equal(await readFile(dest, 'utf8'), 'a\nsoft   \nexact\nlast\ntail\n');
      assert.equal(append.meta.stopped, false);
      assert.deepEqual(success.meta.diffs.map(d => d.path), [dest, src]);
    });
  });
}

async function projectApproval(root, port, enableShell = true, { matcher = '^(edit|write|apply_patch)$', decision } = {}) {
  const plugin = port[0] === 'Original' ? process.env.DSH_TEST_APPROVAL_HOOK : '@deepseek-ai/dsh-hooks-claude-code';
  const hook = join(root, 'judge.mjs'), config = join(root, 'hooks.json');
  await writeFile(hook, [
    "import { readFileSync } from 'node:fs';",
    "const c = JSON.parse(readFileSync(0,'utf8'));",
    decision ? 'const permissionDecision = ' + JSON.stringify(decision) + ';' :
      "const permissionDecision = c.tool_name === 'edit' ? 'deny' : 'ask';",
    "process.stdout.write(JSON.stringify({ hookSpecificOutput: {hookEventName:'PreToolUse',permissionDecision,permissionDecisionReason:'review file change'} }));",
  ].join('\n'));
  await writeFile(config, JSON.stringify({ hooks: { PreToolUse: [{ matcher,
    hooks: [{ type: 'command', command: '"' + process.execPath + '" "' + hook + '"' }] }] } }));
  return patchTools +
    '    - id: approval\n      name: "@deepseek-ai/dsh-user-approval"\n      config: { policy: ask }\n' +
    (enableShell ? '    - id: bash-local\n      name: "@deepseek-ai/dsh-bash-local"\n' : '') +
    '    - id: hooks-claude-code\n      name: ' + JSON.stringify(plugin) + '\n      config: { configPath: ' + JSON.stringify(config) + ' }\n';
}

registerInterruptedWrites({ projectPorts, withProject, projectApproval, projectWrite, projectRead, v4LogFor, readV4Rows, observedV4, sdkOK, sdkEvents });

for (const port of projectPorts.filter(p => p[0] !== 'Original' || process.env.DSH_TEST_APPROVAL_HOOK)) {
  test('chapter 10 SDK project ' + port[0] + ' gates a patch before commit and gives no permanent grant to later mutations', projectDeadline(port), async t => {
    await withProject(t, port, projectApproval, async ({ sdk, workspace, batch, events, shutdown }) => {
      const path = join(workspace, 'sum');
      await writeFile(path, 'old\n');
      await batch([projectRead('read-first', 'sum')]);
      async function ask(call, outcome, before) {
        const start = sdk.frames.length;
        const pending = batch([call]);
        const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5000)]);
        let req;
        const early = pending.then(() => { throw new Error('tool finished without an approval'); });
        while (!(req = sdk.frames.slice(start).find(x => x.method === 'approval/request'))) {
          await Promise.race([delay(10, undefined, { signal }), early]);
        }
        assert.deepEqual(req.params, { sessionId: 'files', toolName: call.name, callId: call.id, reason: 'review file change' });
        assert.equal(await readFile(path, 'utf8'), before);
        sdk.reply(req.id, { result: { outcome } });
        return (await pending)[0];
      }
      const blocked = await ask(projectWrite('reject', 'sum', 'lost'), 'rejected', 'old\n');
      const [denied] = await batch([projectEdit('deny', 'sum', 'old', 'lost')]);
      const changed = await ask(projectPatchCall('grant', '*** Update File: sum', '@@', '-old', '+ok'), 'allowed-once', 'old\n');
      const again = await ask(projectPatchCall('new-request', '*** Delete File: sum'), 'rejected', 'ok\n');
      await shutdown();
      assert.deepEqual([blocked, denied, changed, again].map(x => x.error?.code), ['APPROVAL_REJECTED', 'HOOK_DENIED', undefined, 'APPROVAL_REJECTED']);
      assert.deepEqual(events().filter(e => e.type === 'hook/result').map(e => e.data.decision), ['ask', 'deny', 'ask', 'ask']);
      assert.equal(await readFile(path, 'utf8'), 'ok\n');
    }, { approvalRequests: true });
  });
}

for (const port of projectPorts) {
  test('chapter 10 SDK project ' + port[0] + ' re-resolves the same relative name after a cwd change and drops write tools on restart', projectDeadline(port), async t => {
    await withProject(t, port, patchTools, async ({ workspace, sdk, open, requests, batch, shutdown }) => {
      const dir = join(workspace, 'pkg');
      await mkdir(dir);
      await writeFile(join(workspace, 'x'), 'first');
      await writeFile(join(dir, 'x'), 'second');
      await batch([projectRead('first-cwd', 'x')]);
      await sdkOK(sdk, 'session/working-directory/set', { sessionId: 'files', path: 'pkg' });
      const [blind, reviewed, changed] = await batch([
        projectWrite('blind-other-path', 'x', 'bad'), projectRead('second-cwd', 'x'), projectEdit('new-version', './x', 'second', 'third'),
      ]);
      await shutdown();
      assert.equal(blind.error?.code, 'FS_NOT_OBSERVED');
      assert.equal(reviewed.meta.path, join(dir, 'x'));
      assert.equal(changed.error, undefined);
      assert.equal(await readFile(join(workspace, 'x'), 'utf8'), 'first');
      await sdk.close();
      const next = await open(port, projectReadPatch);
      try {
        await next.resume();
        const [reopened] = await next.batch([projectRead('third-cwd', 'x')]);
        await next.shutdown();
        assert.equal(reopened.meta.lines[0].text, 'third');
        assert.ok(!requests.at(-1).body.tools.some(t => ['write', 'edit', 'apply_patch'].includes(t.name)));
        assert.equal(next.events().filter(e => e.type === 'system/message').length, 0);
      } finally { await next.sdk.close(); }
    });
  });
}

for (const port of ports) {
  test('chapter 10 SDK project ' + port[0] + ' never publishes a patch through aliases or an absolute parent traversal', deadline, async t => {
    await withProject(t, port, patchTools, async ({ workspace, root, batch, shutdown }) => {
      await writeFile(join(root, 'outside'), 'remain');
      await symlink(join(root, 'outside'), join(workspace, 'alias'));
      const [alias, escape, traversal] = await batch([
        projectPatchCall('alias-op', '*** Add File: ok', '+no', '*** Add File: alias', '+bad'),
        projectPatchCall('parent-op', '*** Add File: ../outside', '+bad'),
        projectWrite('abs-up', workspace + '/not-a-dir/../surprise', 'bad'),
      ]);
      await shutdown();
      assert.deepEqual([alias, escape, traversal].map(r => r.error?.code), Array(3).fill('FS_PERMISSION_DENIED'));
      assert.deepEqual(await readdir(workspace), ['alias']);
      assert.equal(await readFile(join(root, 'outside'), 'utf8'), 'remain');
    });
  });
}

for (const port of projectPorts) {
  test('chapter 10 SDK project ' + port[0] + ' notices an in-place rewrite even if size and mtime are restored', { ...projectDeadline(port), skip: process.platform === 'win32' }, async t => {
    await withProject(t, port, projectPatch, async ({ workspace, batch, shutdown }) => {
      const price = join(workspace, 'price');
      const timestamp = new Date(1_600_000_000_000);
      await writeFile(price, 'old');
      await utimes(price, timestamp, timestamp);
      const first = await stat(price, { bigint: true });
      await batch([projectRead('remember', 'price')]);
      await writeFile(price, 'new');
      await utimes(price, timestamp, timestamp);
      const second = await stat(price, { bigint: true });
      assert.equal(first.ino, second.ino);
      assert.equal(first.size, second.size);
      assert.equal(first.mtimeNs, second.mtimeNs);
      if (first.ctimeNs === second.ctimeNs) { await shutdown(); t.skip('filesystem does not distinguish these change times'); return; }
      const [attempt] = await batch([projectWrite('clobber', 'price', 'lost')]);
      await shutdown();
      assert.equal(attempt.error?.code, 'FS_STALE_VERSION');
      assert.equal(await readFile(price, 'utf8'), 'new');
    });
  });
}

for (const port of projectPorts) {
  test('chapter 10 SDK project ' + port[0] + ' reads one original per Update but carries the draft across Updates', projectDeadline(port), async t => {
    await withProject(t, port, patchTools, async ({ workspace, batch, shutdown }) => {
      const path = join(workspace, 'a');
      await writeFile(path, 'a\n');
      await batch([projectRead('read-a', 'a')]);
      const first = ['*** Update File: a', '-a', '+b'];
      const [fail] = await batch([projectPatchCall('two-hunks', ...first, '@@', '-b', '+c')]);
      assert.equal(fail.error?.code, 'FS_PATCH_MISMATCH');
      assert.match(projectText(fail), /line 5 \(oldLines\)/);
      assert.equal(await readFile(path, 'utf8'), 'a\n');
      const [ok] = await batch([projectPatchCall('two-updates', ...first, '*** Update File: a', '-b', '+c')]);
      await shutdown();
      assert.equal(await readFile(path, 'utf8'), 'c\n');
      assert.deepEqual(ok.meta.diffs, [{ path, oldText: 'a', newText: 'b' }, { path, oldText: 'b', newText: 'c' }]);
      assert.equal(projectText(ok), ['Success. Updated the following files:', 'M ' + path, 'M ' + path].join('\n'));
    });
  });
}

for (const port of ports) {
  test('chapter 10 SDK project ' + port[0] + ' refuses a directory component replaced by a link after initialization', deadline, async t => {
    await withProject(t, port, projectPatch.split('- insert:')[0], async ({ workspace, root, sdk, batch, shutdown }) => {
      const dir = join(workspace, 'src', 'pkg'), outside = join(root, 'outside');
      await mkdir(dir, { recursive: true });
      await mkdir(join(outside, 'pkg'), { recursive: true });
      await writeFile(join(dir, 'test'), 'first');
      await writeFile(join(outside, 'pkg', 'test'), 'outside-fixture');
      await sdkOK(sdk, 'session/working-directory/set', { sessionId: 'files', path: dir });
      const [start] = await batch([projectRead('baseline', 'test')]);
      assert.equal(start.meta.lines[0].text, 'first');
      await rename(join(workspace, 'src'), join(workspace, 'moved'));
      await symlink(outside, join(workspace, 'src'));
      const result = await batch([projectRead('rebound', 'test'), projectWrite('rebound-write', 'test', 'bad')]);
      await shutdown();
      assert.deepEqual(result.map(r => r.error?.code), ['FS_PERMISSION_DENIED', 'FS_PERMISSION_DENIED']);
      assert.equal(await readFile(join(outside, 'pkg', 'test'), 'utf8'), 'outside-fixture');
    });
  });
}

for (const port of ports) {
  test('chapter 10 SDK project ' + port[0] + ' bounds alignment separately from an exact edit on very dense text', deadline, async t => {
    await withProject(t, port, projectPatch.split('- insert:')[0], async ({ workspace, batch, shutdown }) => {
      const path = join(workspace, 'dense');
      const source = 'old\n' + '\n'.repeat(500001) + 'old\n';
      await writeFile(path, source);
      const [changed] = await batch([projectEdit('dense-edit', 'dense', 'old', 'new', true)]);
      await shutdown();
      assert.equal(changed.meta.diffs.length, 1);
      const result = await readFile(path, 'utf8');
      assert.ok(result === source.replaceAll('old', 'new'));
      assert.ok(changed.meta.diffs[0].newText === result.slice(0, -1));
    });
  });
}

for (const port of projectPorts) {
  test('chapter 10 SDK project ' + port[0] + ' accepts an initial directory alias and pins the physical path', projectDeadline(port), async t => {
    await withProject(t, port, projectPatch.split('- insert:')[0], async ({ workspace, root, batch, shutdown }) => {
      await writeFile(join(workspace, 'amount'), 'initial\n');
      const [first] = await batch([projectRead('initial', 'amount')]);
      assert.equal(first.error?.code, undefined);
      assert.equal(first.meta.lines[0].text, 'initial');
      const [header] = await readV4Rows(await v4LogFor(root, 'files'));
      assert.ok(header.cwd === workspace, 'persist the resolved directory on the initial header');
      const elsewhere = join(root, 'different');
      await mkdir(elsewhere);
      await writeFile(join(elsewhere, 'amount'), 'elsewhere\n');
      await rename(join(root, 'entry'), join(root, 'original-entry'));
      await symlink(elsewhere, join(root, 'entry'));
      const [again] = await batch([projectRead('again', 'amount')]);
      await shutdown();
      assert.equal(again.error?.code, undefined);
      assert.equal(again.meta.lines[0].text, 'initial');
    }, { initialAlias: true });
  });
}

// A live event can precede the JSONL writer. Inspect only complete records
// without ever printing model content. Stop polling with the test deadline.
async function observedV4(t, path, check) {
  for (;;) {
    const bytes = await readFile(path, 'utf8');
    const through = bytes.lastIndexOf('\n');
    if (through >= 0) {
      const rows = bytes.slice(0, through).split('\n').map(JSON.parse);
      if (check(rows)) return rows;
    }
    await delay(10, undefined, { signal: t.signal });
  }
}
const pendingRelay = rows => rows.filter(row => row.type === 'agent/inbox/spliced' &&
  row.data.target === 'next-step').flatMap(row => row.data.inserted ?? []).find(m => m.content?.some(b => b.text === 'already-delivered'));

// Crash only the test-owned SDK process, after the parent's receipt and before
// releasing the child's first HTTP response. No arbitrary delay defines a cut.
const inputOccurrence = (req, text) => req.body.messages.flatMap(m => m.content).filter(b => b.type === 'text' && b.text === text).length;

for (const writer of spawnPorts) for (const reader of spawnPorts) {
  test('chapter 10 SDK recovery ' + writer[0] + ' → ' + reader[0] + ' keeps an unclaimed relay across actual process death',
    [writer, reader].some(p => p[0] === 'Original') ? { timeout: 20000 } : deadline, async t => {
      const held = Promise.withResolvers(), release = Promise.withResolvers();
      let restarting = false;
      try {
        await withControlTree(t, writer, async (body, res) => {
          const input = currentInput(body);
          if (input.hasText('first-visit')) return messagesToolCalls(res, [controlSpawn('price', 'held-at-model')]);
          if (input.hasResult('start-price')) {
            await held.promise;
            return messagesToolCalls(res, [deliverControl('enqueue', 'price', 'already-delivered')]);
          }
          if (input.hasText('after-restart')) return messagesToolCalls(res, [deliverControl('continue', 'price', 'new-question')]);
          if (input.hasText('new-question')) return messagesAnswer(res, 'child-finished');
          if (input.hasText('held-at-model') && !restarting) {
            held.resolve();
            await release.promise;
            if (!res.destroyed) messagesAnswer(res, 'never-committed');
            return;
          }
          return messagesAnswer(res, 'done');
        }, async (tree, { requests, open, config }) => {
          try {
            await tree.prompt('first-visit');
            while (!idleLead(tree)) await delay(5, undefined, { signal: t.signal });
            const pair = tree.lifecycle('started')[0];
            const id = pair.childSessionId;
            assert.equal(controlResult(controlAnswered(tree, 'enqueue')), 'message delivered to agent price');
            assert.equal(tree.lifecycle('finished').length, 0);
            // Original batches live writes. Its receipt means accepted, not
            // necessarily flushed. Both course ports persist before replying.
            if (writer[0] === 'Original') {
              await observedV4(t, await v4LogFor(config.DSH_HOME, id, t), pendingRelay);
              await observedV4(t, await v4LogFor(config.DSH_HOME, controlScope.sessionId, t), rows => rows.some(r => r.type === 'turn/end'));
            }
            await tree.sdk.close();
            assert.equal((await tree.sdk.closed)[1], 'SIGKILL');
            release.resolve();
            restarting = true;
            const file = await v4LogFor(config.DSH_HOME, id);
            const prior = await readV4Rows(file);
            const queued = pendingRelay(prior);
            assert.ok(queued?.id, 'kill point requires a durable inbox insert');
            assert.equal(prior.filter(r => r.type === 'user/message' && r.data.id === queued.id).length, 0);
            const start = requests.length;
            const next = await open(reader);
            try {
              await next.resume();
              await next.wait();
              assert.equal(requests.length, start, 'opening the parent must not blindly retry interrupted work');
              await next.prompt('after-restart');
              await next.wait();
              await next.shutdown();
              const resumed = requests.slice(start).filter(r => currentInput(r.body).hasText('new-question'));
              assert.equal(controlResult(controlAnswered(next, 'continue')), 'message delivered to agent price');
              assert.deepEqual(next.lifecycle('started'), [pair]);
              assert.equal(resumed.length, 1);
              for (const text of ['held-at-model', 'already-delivered', 'new-question']) assert.equal(inputOccurrence(resumed[0], text), 1, text);
              assert.equal(inputOccurrence(resumed[0], 'never-committed'), 0);
              const after = await readV4Rows(file);
              assert.equal(after.filter(r => r.type === 'user/message' && r.data.id === queued.id).length, 1);
              assert.equal(after.filter(r => r.type === 'turn/end' && r.data.reason?.kind === 'interrupted').length, 1);
              assert.deepEqual(next.lifecycle('finished').map(e => e.stopReason), ['completed']);
            } finally { await next.sdk.close(); }
          } finally { held.resolve(); release.resolve(); }
        });
      } finally { held.resolve(); release.resolve(); }
    });
}
// Replay real prefixes of a test-only V4, never a live file. The model blocks
// at two different requests, first to let the parent send two independent
// messages, then to observe the precise order in which the writer took them.
const pairText = ['part-one', 'part-two'];
const isInbox = (r, target) => r.type === 'agent/inbox/spliced' && r.data.target === target;
const pairClaims = rows => rows.filter(r => isInbox(r, 'next-step')).flatMap(r => r.data.inserted)
  .filter(m => pairText.some(text => m.content.some(b => b.text === text)));
const anchoredInputs = (rows, ids) => rows.filter(r => r.type === 'user/message' && ids.includes(r.data.id));
const restoredPair = rows => rows.filter(r => isInbox(r, 'next-turn') && r.data.inserted.length === 2);

async function cutRelayBatch(t, writer, reader, cut) {
  const reached = Promise.withResolvers(), release = Promise.withResolvers(), stop = Promise.withResolvers();
  try {
    await withControlTree(t, writer, async (body, res) => {
      const input = currentInput(body);
      if (input.hasText('prepare-batch')) return messagesToolCalls(res, [controlSpawn('price', 'start-check')]);
      if (input.hasResult('start-price')) {
        await reached.promise;
        return messagesToolCalls(res, [deliverControl('one', 'price', pairText[0])]);
      }
      if (input.hasResult('one')) return messagesToolCalls(res, [deliverControl('two', 'price', pairText[1])]);
      if (input.hasText('start-check')) {
        reached.resolve();
        await release.promise;
        if (res.destroyed) return;
        return messagesToolCalls(res, [controlCall('inventory', 'list_agents')]);
      }
      if (input.hasResult('inventory')) {
        await stop.promise;
        if (res.destroyed) return;
      }
      if (input.hasText('reactivate')) return messagesToolCalls(res, [deliverControl('wake', 'price', 'wake-now')]);
      return messagesAnswer(res, 'done');
    }, async (tree, { requests, open, config }) => {
      try {
        await tree.prompt('prepare-batch');
        while (!idleLead(tree)) await delay(5, undefined, { signal: t.signal });
        for (const key of ['one', 'two']) assert.equal(controlResult(controlAnswered(tree, key)), 'message delivered to agent price');
        const pair = tree.lifecycle('started')[0];
        const file = await v4LogFor(config.DSH_HOME, pair.childSessionId, t);
        release.resolve();
        const rows = await observedV4(t, file, rows => {
          const ids = pairClaims(rows).map(m => m.id);
          return ids.length === 2 && anchoredInputs(rows, ids).length === 2;
        });
        await observedV4(t, await v4LogFor(config.DSH_HOME, controlScope.sessionId, t), r => r.some(e => e.type === 'turn/end'));
        await tree.sdk.close();
        assert.equal((await tree.sdk.closed)[1], 'SIGKILL');
        stop.resolve();
        const ids = pairClaims(rows).map(m => m.id);
        const claim = rows.findIndex(r => isInbox(r, 'next-step') && r.data.removedCount === 2);
        const start = rows.findIndex((r, i) => i > claim && r.type === 'step/start');
        const messages = anchoredInputs(rows, ids);
        assert.ok(claim > 0 && start > claim && rows.indexOf(messages[0]) > start);
        const end = { claimed: claim, opened: start, partial: rows.indexOf(messages[0]), recorded: rows.indexOf(messages.at(-1)) }[cut];
        const lines = (await readFile(file, 'utf8')).split('\n');
        await writeFile(file, lines.slice(0, end + 1).join('\n') + '\n');
        const before = requests.length;
        const next = await open(reader);
        try {
          await next.resume();
          await next.wait();
          assert.equal(requests.length, before);
          await next.prompt('reactivate');
          await next.wait();
          await next.shutdown();
          assert.equal(controlResult(controlAnswered(next, 'wake')), 'message delivered to agent price');
          assert.deepEqual(next.lifecycle('started'), [pair]);
          const after = await readV4Rows(file);
          const turns = restoredPair(after);
          assert.equal(turns.length, cut === 'claimed' ? 1 : 0, 'only an unopened step returns its batch');
          if (turns.length) {
            assert.equal(turns[0].data.start, 0);
            assert.ok(turns[0].data.inserted.every((m, i) => m.id === ids[i]), 'prepend the same two IDs in order');
          }
          const delivered = anchoredInputs(after, ids);
          const expected = cut === 'opened' ? 0 : cut === 'partial' ? 1 : 2;
          assert.equal(delivered.length, expected, 'only durable or returned input should reach history');
          assert.ok(delivered.every((r, i) => r.data.id === ids[i]));
          assert.equal(after.filter(r => r.type === 'turn/end' && r.data.reason?.kind === 'interrupted').length, 1);
          const child = requests.slice(before).filter(r => inputOccurrence(r, 'start-check'));
          assert.ok(child.length >= 1);
          assert.equal(child.filter(r => currentInput(r.body).hasText('wake-now')).length, 1);
          for (const [index, text] of pairText.entries()) assert.equal(inputOccurrence(child.at(-1), text), Number(index < expected), text);
          // Recovery itself becomes input for another reader. Reopen the
          // repaired V4 and check both the history and the requeue count.
          const startAgain = requests.length;
          const verify = await open(reader);
          try {
            await verify.resume();
            await verify.wait();
            assert.equal(requests.length, startAgain);
            await verify.prompt('reactivate');
            await verify.wait();
            await verify.shutdown();
            assert.equal(controlResult(controlAnswered(verify, 'wake')), 'message delivered to agent price');
            const childAgain = requests.slice(startAgain).filter(r => inputOccurrence(r, 'start-check'));
            assert.equal(childAgain.length, 1);
            const reopened = await readV4Rows(file);
            assert.equal(restoredPair(reopened).length, turns.length);
            assert.equal(anchoredInputs(reopened, ids).length, expected);
            for (const [index, text] of pairText.entries()) assert.equal(inputOccurrence(childAgain[0], text), Number(index < expected), text);
          } finally { await verify.sdk.close(); }
        } finally { await next.sdk.close(); }
      } finally { reached.resolve(); release.resolve(); stop.resolve(); }
    });
  } finally { reached.resolve(); release.resolve(); stop.resolve(); }
}

for (const reader of spawnPorts) for (const cut of ['claimed', 'opened', 'partial', 'recorded']) {
  test('chapter 10 SDK recovery ' + reader[0] + ' resumes a relay batch cut at ' + cut,
    reader[0] === 'Original' ? { timeout: 20000 } : deadline, t => cutRelayBatch(t, reader, reader, cut));
}

// The restoring port must understand the other port's claim order and the
// exact identities on a returned batch, including a second cold read.
for (const writer of spawnPorts) for (const reader of spawnPorts) {
  if (writer === reader) continue;
  test('chapter 10 SDK recovery ' + writer[0] + ' → ' + reader[0] + ' returns a claimed batch exactly once',
    [writer, reader].some(p => p[0] === 'Original') ? { timeout: 20000 } : deadline,
    t => cutRelayBatch(t, writer, reader, 'claimed'));
}

// The external state (a deliberately edited fixture) survives truncation of
// the *test* journal. Verify the actual file, model history and SDK results.
async function cutFileEffect(t, writer, reader, called) {
  const stop = Promise.withResolvers();
  const marker = 'proof-of-total.txt', stamp = 'reviewed amount 21\n';
  try {
    await withControlTree(t, writer, async (body, res) => {
      const input = currentInput(body);
      if (input.hasText('start-file-check')) return messagesToolCalls(res, [controlSpawn('price', 'leave-a-note')]);
      if (input.hasText('leave-a-note')) return messagesToolCalls(res, [projectWrite('leave', marker, 'draft amount 21\n')]);
      if (input.hasText('reopen-file')) return messagesToolCalls(res, [deliverControl('wake-file', 'price', 'verify-disk')]);
      if (input.hasText('verify-disk')) return messagesToolCalls(res, [projectRead('inspect', marker)]);
      if (input.hasResult('leave') && !input.hasResult('inspect')) {
        await stop.promise;
        if (res.destroyed) return;
      }
      return messagesAnswer(res, 'done');
    }, async (tree, { requests, open, config, workspace }) => {
      try {
        await tree.prompt('start-file-check');
        while (!idleLead(tree)) await delay(5, undefined, { signal: t.signal });
        const { childSessionId: id } = tree.lifecycle('started')[0];
        const file = await v4LogFor(config.DSH_HOME, id, t);
        const note = join(workspace, marker);
        const rows = await observedV4(t, file, rows => rows.some(r => r.type === 'tool/result' && r.data.message.toolCallId === 'leave'));
        await observedV4(t, await v4LogFor(config.DSH_HOME, controlScope.sessionId, t), r => r.some(e => e.type === 'turn/end'));
        await tree.sdk.close();
        assert.equal((await tree.sdk.closed)[1], 'SIGKILL');
        stop.resolve();
        assert.equal(rows.find(r => r.type === 'tool/result' && r.data.message.toolCallId === 'leave').data.error?.code, undefined);
        assert.equal(await readFile(note, 'utf8'), 'draft amount 21\n');
        const call = rows.findIndex(r => r.type === 'tool/call' && r.data.callId === 'leave');
        assert.ok(call > 0 && rows[call - 1].type === 'assistant/message');
        const lines = (await readFile(file, 'utf8')).split('\n');
        await writeFile(file, lines.slice(0, called ? call + 1 : call).join('\n') + '\n');
        // Model two external states without asking the model to decide if a
        // retry is safe. The second one simulates a cut before any I/O.
        if (called) await writeFile(note, stamp);
        else await rename(note, join(workspace, 'out-of-band'));
        const mark = requests.length;
        const next = await open(reader);
        try {
          await next.resume();
          await next.wait();
          assert.equal(requests.length, mark);
          await next.prompt('reopen-file');
          await next.wait();
          await next.shutdown();
          assert.equal(controlResult(controlAnswered(next, 'wake-file')), 'message delivered to agent price');
          const log = await readV4Rows(file);
          const calls = log.filter(r => r.type === 'tool/call');
          assert.deepEqual(calls.map(e => e.data.callId), called ? ['leave', 'inspect'] : ['inspect']);
          const results = log.filter(r => r.type === 'tool/result');
          assert.deepEqual(results.map(r => r.data.message.toolCallId), ['leave', 'inspect']);
          const [repair, actual] = results;
          assert.equal(repair.data.error.code, called ? 'TOOL_OUTCOME_UNKNOWN' : 'TOOL_NOT_STARTED');
          assert.deepEqual(repair.sourceEventSeqs, called ? [rows[call].seq] : undefined);
          const child = requests.slice(mark).filter(r => inputOccurrence(r, 'leave-a-note'));
          assert.equal(child.length, 2);
          const repaired = child[0].body.messages.flatMap(m => m.content).filter(b => b.type === 'tool_result' && b.tool_use_id === 'leave');
          assert.equal(repaired.length, 1);
          assert.equal(repaired[0].is_error, true);
          assert.equal(repaired[0].content[0].text, repair.data.message.content[0].text);
          if (called) {
            assert.equal(actual.data.meta.lines[0].text, stamp.trim());
            assert.equal(await readFile(note, 'utf8'), stamp);
          } else {
            assert.equal(actual.data.error.code, 'FS_NOT_FOUND');
            await assert.rejects(stat(note), { code: 'ENOENT' });
          }
        } finally { await next.sdk.close(); }
      } finally { stop.resolve(); }
    }, controlPatch + projectPatch);
  } finally { stop.resolve(); }
}
for (const writer of spawnPorts) for (const reader of spawnPorts) {
  for (const called of writer === reader ? [false, true] : [true]) {
    test('chapter 10 SDK recovery ' + writer[0] + ' → ' + reader[0] + ' checks disk ' + (called ? 'after' : 'before') + ' a durable tool call',
      [writer, reader].some(p => p[0] === 'Original') ? { timeout: 20000 } : deadline,
      t => cutFileEffect(t, writer, reader, called));
  }
}

for (const port of spawnPorts) {
  test('chapter 10 SDK family ' + port[0] + ' shares the project but isolates each observation', projectDeadline(port), async t => {
    const path = 'amount.txt';
    await withControlTree(t, port, (body, res) => {
      const input = currentInput(body);
      if (input.hasText('price-request')) return messagesToolCalls(res, [projectRead('p-view', path)]);
      if (input.hasResult('p-view')) return messagesToolCalls(res, [controlSpawn('price', 'price-work')]);
      if (input.hasText('price-work')) return messagesToolCalls(res, [projectEdit('blind', path, '10', '999')]);
      if (input.hasResult('blind')) return messagesToolCalls(res, [projectRead('c-view', path)]);
      if (input.hasResult('c-view')) return messagesToolCalls(res, [projectEdit('correct', path, '10', '21')]);
      if (input.hasText('check-again')) return messagesToolCalls(res, [projectEdit('late', path, '10', '500')]);
      return messagesAnswer(res, 'done');
    }, async (tree, { requests, workspace }) => {
      await writeFile(join(workspace, path), '10\n');
      await tree.prompt('price-request');
      await tree.wait();
      await tree.prompt('check-again');
      await tree.wait();
      await tree.shutdown();
      const child = requests.find(r => currentInput(r.body).hasText('price-work'));
      const visible = child.body.tools?.map(t => t.name) ?? [];
      assert.deepEqual(visible.filter(n => ['read', 'edit', 'write', 'apply_patch'].includes(n)), ['edit', 'read', 'write']);
      if (port[0] !== 'Original') {
        assert.ok(visible.includes('subagent'));
        assert.ok(!visible.some(n => ['bash', 'catalog_total'].includes(n)));
      }
      const id = tree.lifecycle('started')[0].childSessionId;
      assert.deepEqual(tree.results(id).map(r => [r.data.message.toolCallId, r.data.error?.code]),
        [['blind', 'FS_NOT_OBSERVED'], ['c-view', undefined], ['correct', undefined]]);
      assert.equal(controlAnswered(tree, 'late').data.error?.code, 'FS_STALE_VERSION');
      assert.equal(await readFile(join(workspace, path), 'utf8'), '21\n');
    }, controlPatch + projectPatch);
  });

  test('chapter 10 SDK family ' + port[0] + ' does not add write authority to a read-only child profile', projectDeadline(port), async t => {
    await withControlTree(t, port, (body, res) => {
      const input = currentInput(body);
      if (input.hasText('ask-reader')) return messagesToolCalls(res, [controlSpawn('price', 'read-price')]);
      if (input.hasText('read-price')) return messagesToolCalls(res, [projectRead('read-only', 'price.txt')]);
      if (input.hasResult('read-only')) return messagesToolCalls(res, [projectWrite('not-mounted', 'other', 'must-not-appear')]);
      return messagesAnswer(res, 'done');
    }, async (tree, { requests, workspace }) => {
      await writeFile(join(workspace, 'price.txt'), '21\n');
      await tree.prompt('ask-reader');
      await tree.wait();
      await tree.shutdown();
      const child = requests.find(r => currentInput(r.body).hasText('read-price'));
      const visible = child.body.tools?.map(t => t.name) ?? [];
      assert.deepEqual(visible.filter(n => ['read', 'edit', 'write', 'apply_patch'].includes(n)), ['read']);
      const id = tree.lifecycle('started')[0].childSessionId;
      assert.equal(tree.results(id)[0].data.meta.lines[0].text, '21');
      assert.ok(tree.results(id)[1].data.message.isError);
      await assert.rejects(stat(join(workspace, 'other')), { code: 'ENOENT' });
    }, controlPatch + projectReadPatch);
  });
}

// A durable settlement is waiting on the busy parent. There is a lock
// *file* before and after SIGKILL on POSIX. Ownership, not file age, changes.
const closeInputs = rows => rows.filter(r => isInbox(r, 'next-step'))
  .flatMap(r => r.data.inserted).filter(m => m.source?.kind === 'subagent-settled');
for (const writer of spawnPorts) for (const reader of spawnPorts) {
  test('chapter 10 SDK recovery ' + writer[0] + ' → ' + reader[0] + ' protects a live parent and inherits one pending settlement on death',
    [writer, reader].some(p => p[0] === 'Original') ? { timeout: 20000 } : deadline, async t => {
      const reached = Promise.withResolvers(), stop = Promise.withResolvers();
      try {
        await withControlTree(t, writer, async (body, res) => {
          const input = currentInput(body);
          if (input.hasText('check-inventory')) return messagesToolCalls(res, [controlSpawn('stock', 'amount-left')]);
          if (input.hasText('amount-left')) {
            await reached.promise;
            if (!res.destroyed) messagesAnswer(res, 'answer-seventeen');
            return;
          }
          if (input.hasResult('start-stock') && !input.hasText('continue-inventory')) {
            reached.resolve();
            await stop.promise;
            if (res.destroyed) return;
          }
          return messagesAnswer(res, 'done');
        }, async (tree, { requests, open, config }) => {
          try {
            await tree.prompt('check-inventory');
            while (!tree.lifecycle('finished').length) await delay(5, undefined, { signal: t.signal });
            const path = await v4LogFor(config.DSH_HOME, controlScope.sessionId, t);
            const rows = await observedV4(t, path, rows => closeInputs(rows).length > 0);
            const [pending] = closeInputs(rows);
            assert.equal(closeInputs(rows).length, 1);
            assert.ok(pending.source.senderSessionId === tree.lifecycle('started')[0].childSessionId);
            assert.equal(anchoredInputs(rows, [pending.id]).length, 0);
            const lock = join(dirname(path), 'session.lock');
            const identity = process.platform === 'win32' ? null : (await stat(lock, { bigint: true })).ino;
            const before = requests.length;
            const contender = await open(reader);
            try {
              const result = await contender.sdk.request('session/resume', controlScope);
              assert.ok(result.error && !result.result, 'another process must not seize a live session');
              await contender.shutdown();
            } finally { await contender.sdk.close(); }
            assert.equal(requests.length, before);
            assert.equal((await readV4Rows(path)).length, rows.length, 'a failed takeover cannot close a live step');
            await tree.sdk.close();
            assert.equal((await tree.sdk.closed)[1], 'SIGKILL');
            stop.resolve();
            if (identity !== null) assert.equal((await stat(lock, { bigint: true })).ino, identity);
            const next = await open(reader);
            try {
              await next.resume();
              await next.wait();
              assert.equal(requests.length, before);
              await next.prompt('continue-inventory');
              await next.wait();
              await next.shutdown();
              assert.equal(next.lifecycle('started').length, 0);
              assert.equal(next.lifecycle('finished').length, 0);
              const after = await readV4Rows(path);
              assert.equal(closeInputs(after).length, 1);
              assert.equal(anchoredInputs(after, [pending.id]).length, 1);
              const resumed = requests.slice(before);
              assert.equal(resumed.length, 1);
              assert.equal(inputOccurrence(resumed[0], 'answer-seventeen'), 1);
              assert.equal(inputOccurrence(resumed[0], 'continue-inventory'), 1);
              if (identity !== null) assert.equal((await stat(lock, { bigint: true })).ino, identity);
            } finally { await next.sdk.close(); }
          } finally { reached.resolve(); stop.resolve(); }
        });
      } finally { reached.resolve(); stop.resolve(); }
    });
}

registerLeaseCases({ spawnPorts, withControlTree, messagesAnswer, v4LogFor, controlScope });

registerSettlements({
  spawnPorts, withControlTree, controlSpawn, projectWrite, v4LogFor, controlScope, observedV4, closeInputs,
  anchoredInputs, isInbox, readV4Rows, inputOccurrence, controlPatch, projectPatch,
});

const delegatedPorts = spawnPorts.filter(p => p[0] !== 'Original' ||
  process.env.DSH_TEST_PERMISSION_PLUGIN && process.env.DSH_TEST_PERMISSION_BASH);
const delegatePatch = (target, preset) => {
  const official = target[0] === 'Original';
  const perm = official ? process.env.DSH_TEST_PERMISSION_PLUGIN : '@deepseek-ai/dsh-permission-presets';
  const shell = official ? process.env.DSH_TEST_PERMISSION_BASH : '@deepseek-ai/dsh-bash-sandbox';
  return controlPatch + projectReadPatch
    + '- insert:\n    - id: bash-sandbox\n      name: ' + JSON.stringify(shell)
    + '\n    - id: approval\n      name: "@deepseek-ai/dsh-user-approval"\n'
    + '    - id: permission\n      name: ' + JSON.stringify(perm)
    + '\n      config:\n        defaultPreset: ' + preset + '\n        presets:\n'
    + '          fixture-read: {sandbox: read-only, approval: ask}\n'
    + '          fixture-write: {sandbox: workspace-write, approval: ask}\n'
    + '          danger-full-access: {sandbox: danger-full-access, approval: never}\n';
};
function policyFacts(rows) {
  return rows.filter(e => ['permission/preset','sandbox/mode','approval/policy'].includes(e.type))
    .map(e => [e.type, e.data.preset ?? e.data.mode ?? e.data.policy, e.data.source]);
}

async function delegatedCase(t, writer, reader, preset) {
  await withControlTree(t, writer, (body, res) => {
    const input = currentInput(body);
    if (input.hasText('delegate')) return messagesToolCalls(res, [controlSpawn('price', 'delegated-request')]);
    if (input.hasText('post-resume')) return messagesToolCalls(res, [deliverControl('check-policy', 'price', 'inspect-again')]);
    if (input.hasText('delegated-request') || input.hasText('inspect-again')) {
      return messagesToolCalls(res, [projectRead(input.hasText('inspect-again') ? 'second' : 'first', 'price.txt')]);
    }
    return messagesAnswer(res, 'done');
  }, async (tree, { open, config, workspace }) => {
    await writeFile(join(workspace, 'price.txt'), '21\n');
    await tree.prompt('delegate');
    await tree.wait();
    await tree.shutdown();
    assert.equal(tree.lifecycle('started').length, 1);
    const child = tree.lifecycle('started')[0].childSessionId;
    const file = await v4LogFor(config.DSH_HOME, child);
    const first = await readV4Rows(file);
    const sandbox = preset === 'fixture-read' ? 'read-only' : preset === 'fixture-write' ? 'workspace-write' : 'danger-full-access';
    const expected = [['sandbox/mode', sandbox, 'delegation'], ['approval/policy', 'never', 'delegation']];
    if (preset === 'danger-full-access') expected.push(['permission/preset', preset, undefined]);
    assert.deepEqual(first.slice(1, 3).map(e => e.type), ['subagent/descriptor','model/selection']);
    assert.deepEqual(policyFacts(first), expected);
    assert.ok(first.findIndex(r => isInbox(r,'next-turn')) >= 3 + expected.length);
    assert.equal(tree.results(child).find(r => r.data.message.toolCallId === 'first')?.data.meta?.lines[0].text, '21');
    const next = await open(reader);
    try {
      await next.resume();
      await next.prompt('post-resume');
      await next.wait();
      await next.shutdown();
      assert.equal(controlResult(controlAnswered(next, 'check-policy')), 'message delivered to agent price');
      assert.ok(next.lifecycle('started')[0]?.childSessionId === child);
      const rows = await readV4Rows(file);
      assert.deepEqual(policyFacts(rows), expected, 'a delegation snapshot is not rewritten on reopen');
      assert.equal(next.results(child).find(r => r.data.message.toolCallId === 'second')?.data.meta?.lines[0].text, '21');
    } finally { await next.sdk.close(); }
  }, target => delegatePatch(target, preset));
}
for (const writer of delegatedPorts) for (const reader of delegatedPorts) {
  for (const preset of writer === reader ? ['fixture-read','fixture-write','danger-full-access'] : ['fixture-read']) {
    test('chapter 10 SDK family ' + writer[0] + ' → ' + reader[0] + ' preserves the delegation snapshot ' + preset,
      [writer, reader].some(p => p[0] === 'Original') ? { timeout: 20000 } : deadline, t => delegatedCase(t, writer, reader, preset));
  }
}

// A hook runs only in this throwaway workspace. It discloses neither the
// incoming JSON nor its environment. A plain text "bad fixture" fails a probe.
async function postToolProject(root, port) {
  const patch = await projectApproval(root, port);
  const command = '"' + process.execPath + '" "' + join(root, 'judge.mjs') + '"';
  const group = (matcher, ...modes) => ({ matcher, hooks: modes.map(mode => ({ type: 'command', command: command + ' ' + mode })) });
  await writeFile(join(root, 'hooks.json'), JSON.stringify({ hooks: {
    PreToolUse: [group('^(edit|write)$', 'pre')],
    PostToolUse: [group('^(edit|write|read)$', 'check'), group('^(read|write)$', 'hint')],
  }}));
  await writeFile(join(root, 'judge.mjs'), [
    "import { readFileSync } from 'node:fs';",
    "const c = JSON.parse(readFileSync(0,'utf8')), mode = process.argv[2], id = c.tool_use_id;",
    "const out = x => process.stdout.write(JSON.stringify(x));",
    "const specific = (x, name = 'PostToolUse') => out({hookSpecificOutput:{hookEventName:name,...x}});",
    "if (mode === 'pre') specific({ permissionDecision: id === 'before' ? 'deny' : id === 'review' ? 'ask' : 'allow', permissionDecisionReason: 'review' }, 'PreToolUse');",
    "else if (c.hook_event_name !== 'PostToolUse' || c.cwd !== process.cwd() || c.session_id !== 'files' || c.transcript_path !== '' || !c.tool_input.file_path || typeof c.tool_response !== 'string' || !c.tool_response) out({decision:'block', reason:'bad fixture'});",
    "else if (mode === 'hint') {",
    "  if (id === 'expected-failure') specific({additionalContext:'hint: read a different file'});",
    "  if (id === 'after') specific({permissionDecision:'ask', permissionDecisionReason:'weaker',additionalContext:'hint: inspect the file'});",
    "  if (id === 'second-read') specific({additionalContext:'hint: second'});",
    "  if (id === 'wrong-point') specific({permissionDecision:'deny',additionalContext:'ignore'},'PreToolUse');",
    "  if (id === 'join') out({decision:'block', reason:'second reason'});",
    "} else if (id === 'after') {",
    "  const committed = c.tool_name === 'write' && c.tool_response.includes('Created file') && c.tool_input.content === 'draft' && readFileSync('note','utf8') === 'draft';",
    "  specific({permissionDecision:'deny',permissionDecisionReason:committed ? 'redacted after write' : 'bad fixture',additionalContext:'hint: review the change'});",
    "} else if (id === 'before') {if (!c.tool_response.includes('review')) out({decision:'block',reason:'bad fixture'});}",
    "else if (id === 'review') out({decision:'block',reason:'second check'});",
    "else if (id === 'join') out({decision:'block',reason:'first reason'});",
    "else if (id === 'exit') {process.stderr.write('policy stopped');process.exitCode=2;}",
    "else if (id === 'default') out({decision:'block'});",
    "else if (id === 'first-read') specific({additionalContext:'hint: first'});",
    "else if (id === 'expected-failure') {if (!c.tool_response.startsWith('Error:')) out({decision:'block',reason:'bad fixture'});}",
    "else if (id === 'wrong-point') {process.exitCode=1;out({decision:'block'});}",
  ].join('\n'));
  return patch;
}
const hookUserInputs = events => events.filter(e => e.type === 'user/message' && e.data.source.kind === 'hooks-claude-code')
  .map(e => e.data.content.map(b => b.text));
const postDecisions = events => events.filter(e => e.type === 'hook/result' && e.data.point === 'PostToolUse').map(e => e.data.decision);

for (const port of projectPorts.filter(p => p[0] !== 'Original' || process.env.DSH_TEST_APPROVAL_HOOK)) {
  test('chapter 10 SDK post ' + port[0] + ' blocks a result after commit without erasing the observation', projectDeadline(port), async t => {
    await withProject(t, port, postToolProject, async ({ workspace, events, requests, batch, shutdown }) => {
      const file = join(workspace, 'note');
      const [blocked] = await batch([projectWrite('after', 'note', 'draft')]);
      const firstEvents = events();
      const blocks = requests.at(-1).body.messages.at(-1).content;
      assert.equal(await readFile(file, 'utf8'), 'draft');
      assert.deepEqual(blocked.error, { name: 'HookError', code: 'HOOK_BLOCKED' });
      assert.equal(projectText(blocked), 'redacted after write');
      assert.equal(blocked.meta, undefined);
      assert.deepEqual(postDecisions(firstEvents), ['deny', 'ask']);
      assert.deepEqual(hookUserInputs(firstEvents), [['hint: review the change', 'hint: inspect the file']]);
      const at = type => firstEvents.findIndex(e => e.type === type);
      assert.ok(at('tool/call') >= 0 && at('tool/call') < at('hook/invoked') && at('tool/result') > firstEvents.findLastIndex(e => e.type === 'hook/result'));
      assert.ok(firstEvents.findIndex(e => isInbox(e, 'next-step') && e.data.inserted?.[0]?.source.kind === 'hooks-claude-code') > at('tool/result'));
      assert.ok(!JSON.stringify(blocks).includes('Created file'));
      assert.deepEqual(blocks.filter(b => b.type === 'text').map(b => b.text), ['hint: review the change', 'hint: inspect the file']);
      const [next] = await batch([projectEdit('resume', 'note', 'draft', 'final')]);
      await shutdown();
      assert.equal(next.error, undefined);
      assert.equal(await readFile(file, 'utf8'), 'final');
    });
  });
  test('chapter 10 SDK post ' + port[0] + ' reviews denied and failed outcomes and places contexts after the batch', projectDeadline(port), async t => {
    await withProject(t, port, postToolProject, async ({ workspace, events, requests, batch, shutdown }) => {
      await writeFile(join(workspace, 'x'), 'x');
      const [denied] = await batch([projectWrite('before', 'y', 'forbidden')]);
      const [missing, first, second] = await batch([
        projectRead('expected-failure', 'missing'), projectRead('first-read', 'x'), projectRead('second-read', 'x')]);
      const observed = events();
      const last = requests.at(-1).body.messages.at(-1).content;
      await shutdown();
      assert.deepEqual(await readdir(workspace), ['x']);
      assert.equal(denied.error?.code, 'HOOK_DENIED');
      assert.equal(missing.error?.code, 'FS_NOT_FOUND');
      assert.ok(!first.error && !second.error);
      assert.equal(postDecisions(observed).length, 8);
      const expected = ['hint: read a different file', 'hint: first', 'hint: second'];
      assert.deepEqual(hookUserInputs(observed), expected.map(t => [t]));
      assert.ok(observed.findIndex(e => isInbox(e, 'next-step') && e.data.inserted?.[0]?.source.kind === 'hooks-claude-code') >
        observed.findLastIndex(e => e.type === 'tool/result'));
      assert.deepEqual(last.map(b => b.type === 'text' ? b.text : b.tool_use_id), ['expected-failure', 'first-read', 'second-read', ...expected]);
    });
  });
  test('chapter 10 SDK post ' + port[0] + ' merges reasons and ignores mismatched or nonblocking exits', projectDeadline(port), async t => {
    await withProject(t, port, postToolProject, async ({ workspace, batch, events, shutdown }) => {
      await writeFile(join(workspace, 'x'), 'x');
      const [joinReasons, exit, fallback, allowed] = await batch(['join', 'exit', 'default', 'wrong-point'].map(id => projectRead(id, 'x')));
      await shutdown();
      assert.deepEqual([joinReasons, exit, fallback, allowed].map(r => r.error?.code), ['HOOK_BLOCKED', 'HOOK_BLOCKED', 'HOOK_BLOCKED', undefined]);
      assert.deepEqual([joinReasons, exit, fallback].map(projectText), ['first reason\n\nsecond reason', 'policy stopped', 'blocked by PostToolUse hook']);
      assert.deepEqual(hookUserInputs(events()), []);
    });
  });
  test('chapter 10 SDK post ' + port[0] + ' still checks a write approved once', projectDeadline(port), async t => {
    await withProject(t, port, postToolProject, async ({ workspace, batch, sdk, events, shutdown }) => {
      const pending = batch([projectWrite('review', 'x', 'saved')]);
      const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5000)]);
      let req;
      const early = pending.then(() => { throw new Error('no approval'); });
      while (!(req = sdk.frames.find(x => x.method === 'approval/request'))) await Promise.race([delay(10, undefined, { signal }), early]);
      assert.deepEqual(await readdir(workspace), []);
      sdk.reply(req.id, {result:{outcome:'allowed-once'}});
      const [reviewed] = await pending;
      await shutdown();
      assert.equal(await readFile(join(workspace, 'x'), 'utf8'), 'saved');
      assert.equal(reviewed.error?.code, 'HOOK_BLOCKED');
      assert.equal(projectText(reviewed), 'second check');
      assert.deepEqual(events().filter(e => ['approval/decided', 'hook/result', 'tool/result'].includes(e.type))
        .map(e => e.data.point ?? e.type), ['PreToolUse', 'approval/decided', 'PostToolUse', 'PostToolUse', 'tool/result']);
    }, {approvalRequests:true});
  });
}

for (const writer of projectPorts.filter(p => p[0] !== 'Original' || process.env.DSH_TEST_APPROVAL_HOOK)) {
  for (const reader of projectPorts) {
    test('chapter 10 SDK post ' + writer[0] + ' → ' + reader[0] + ' replays the reviewed output and grouped hints without re-running the hook',
      [writer,reader].some(p => p[0] === 'Original') ? {timeout:20_000} : deadline, async t => {
        await withProject(t, writer, postToolProject, async ({ workspace, sdk, batch, shutdown, open, requests }) => {
          const [blocked] = await batch([projectWrite('after', 'note', 'draft')]);
          assert.equal(blocked.error?.code, 'HOOK_BLOCKED');
          await shutdown();
          await sdk.close();
          const next = await open(reader, patchTools);
          try {
            await next.resume();
            const [blind, read] = await next.batch([projectEdit('blind', 'note', 'draft', 'lost'), projectRead('now', 'note')]);
            await next.shutdown();
            assert.equal(blind.error?.code, 'FS_NOT_OBSERVED');
            assert.ok(projectText(read).includes('draft'));
            assert.equal(await readFile(join(workspace, 'note'), 'utf8'), 'draft');
            const blocks = requests[2].body.messages.flatMap(m => m.content);
            const outputs = blocks.filter(b => b.type === 'tool_result');
            assert.deepEqual(outputs.map(b => [b.tool_use_id, b.is_error, b.content[0].text]), [['after', true, 'redacted after write']]);
            assert.deepEqual(blocks.filter(b => b.type === 'text' && b.text.startsWith('hint:')).map(b => b.text),
              ['hint: review the change', 'hint: inspect the file']);
            assert.equal(postDecisions(next.events()).length, 0);
          } finally { await next.sdk.close(); }
        });
      });
  }
}

const commandHookPorts = projectPorts.filter(p => p[0] !== 'Original' || process.env.DSH_TEST_APPROVAL_HOOK);
const turnReasons = events => events.filter(e => e.type === 'turn/end').map(e => e.data.reason.kind);
const hookPoints = events => events.filter(e => e.type === 'hook/result').map(e => e.data.point);
const sendHookPrompt = async (sdk, text) => {
  await sdkOK(sdk, 'session/prompt', sdkPrompt('files', text));
  await sdkOK(sdk, 'session/wait', { sessionId: 'files' });
};
const lifecycleProject = (...points) => async (root, port) => {
  const patch = await projectApproval(root, port);
  const command = '"' + process.execPath + '" "' + join(root, 'judge.mjs') + '"';
  const group = matcher => ({ matcher, hooks: [{type:'command', command}] });
  const hooks = Object.fromEntries(points.map(p => [p, p === 'SessionStart' ? [group('^startup$'), group('^resume$')] : [group('*')]]));
  await writeFile(join(root, 'hooks.json'), JSON.stringify({hooks}));
  await writeFile(join(root, 'judge.mjs'), [
    "import { readFileSync, existsSync, writeFileSync } from 'node:fs';",
    "const c = JSON.parse(readFileSync(0, 'utf8')), point = c.hook_event_name;",
    "const emit = obj => process.stdout.write(JSON.stringify(obj));",
    "const hint = additionalContext => emit({hookSpecificOutput:{hookEventName:point,additionalContext}});",
    "if (c.transcript_path !== '' || c.cwd !== process.cwd() || c.session_id !== 'files') hint('wrong base');",
    "else if (point === 'SessionStart') hint('init:' + c.source);",
    "else if (point === 'UserPromptSubmit') {",
    "  if (c.prompt === 'ban' || c.prompt === 'review-denied') emit({decision:'block',reason:'private reason'});",
    "  else if (c.prompt === 'init:startupready') hint('advice: startup');",
    "  else if (c.prompt === 'init:resumeagain') hint('advice: resume');",
    "  else if (c.prompt === 'check outcome') hint('advice: check before finishing');",
    "  else if (c.prompt === 'left尾') hint('advice: two blocks');",
    "  else if (c.prompt === 'verify') hint('advice: test');",
    "  else if (c.prompt === 'case-1') hint('advice: before read');",
    "  else hint('unexpected join');",
    "} else if (point === 'Stop') {",
    "  if (c.stop_hook_active !== false || 'prompt' in c) process.exitCode=1;",
    "  else if (!existsSync('stop-seen')) { writeFileSync('stop-seen','1'); emit({decision:'block',reason:'check outcome'}); }",
    "} else if (point === 'PostToolUse') hint('review-denied');",
  ].join('\n'));
  return patch;
};
const hookText = req => req.body.messages.flatMap(m => m.content).filter(b => b.type === 'text').map(b => b.text)
  .filter(x => /^(?:init:|advice:|unexpected join|ready$|again$|check outcome$|verify$|review-denied$|ban$|private reason$)/.test(x));

for (const port of commandHookPorts) {
  test('chapter 10 SDK turn hooks ' + port[0] + ' inject startup and resume context once before each new prompt', projectDeadline(port), async t => {
    await withProject(t, port, lifecycleProject('SessionStart', 'UserPromptSubmit'), async ({ sdk, shutdown, events, open, requests }) => {
      await sendHookPrompt(sdk, 'ready');
      await shutdown();
      await sdk.close();
      const initial = events();
      assert.deepEqual(hookUserInputs(initial), [['init:startup'], ['advice: startup']]);
      assert.deepEqual(hookPoints(initial), ['UserPromptSubmit']);
      assert.deepEqual(initial.filter(e => e.type === 'user/message').map(e => e.data.source.kind),
        ['hooks-claude-code','user','runtime-context','hooks-claude-code']);
      assert.deepEqual(hookText(requests[0]), ['init:startup','ready','advice: startup']);
      const first = type => initial.findIndex(e => e.type === type);
      assert.ok(first('hook/result') > first('turn/start') && first('hook/result') < first('step/start'));
      const next = await open();
      try {
        await next.resume();
        assert.equal(requests.length, 1);
        await sendHookPrompt(next.sdk, 'again');
        await next.shutdown();
        assert.equal(requests.length, 2);
        assert.deepEqual(hookText(requests[1]), ['init:startup','ready','advice: startup','init:resume','again','advice: resume']);
      } finally { await next.sdk.close(); }
    });
  });
  test('chapter 10 SDK turn hooks ' + port[0] + ' discard a rejected input without entering the model or returning it later', projectDeadline(port), async t => {
    await withProject(t, port, lifecycleProject('UserPromptSubmit'), async ({ sdk, shutdown, events, open, requests }) => {
      await sendHookPrompt(sdk, 'ban');
      const blocked = events();
      assert.deepEqual(turnReasons(blocked), ['blocked']);
      assert.equal(requests.length, 0);
      assert.equal(blocked.filter(e => e.type === 'user/message' || e.type === 'step/start').length, 0);
      await sdkOK(sdk, 'session/prompt', { sessionId:'files', contentBlocks:[{type:'text',text:'left'},{type:'text',text:'尾'}] });
      await sdkOK(sdk, 'session/wait', { sessionId:'files' });
      await shutdown();
      await sdk.close();
      assert.deepEqual(turnReasons(events()), ['blocked','completed']);
      assert.deepEqual(hookText(requests[0]), ['advice: two blocks']);
      const next = await open();
      try {
        await next.resume();
        await sendHookPrompt(next.sdk, 'verify');
        await next.shutdown();
        assert.deepEqual(hookText(requests[1]), ['advice: two blocks','verify','advice: test']);
      } finally { await next.sdk.close(); }
    });
  });
  test('chapter 10 SDK turn hooks ' + port[0] + ' steer a stopping turn once and inspect the new input before step two', projectDeadline(port), async t => {
    await withProject(t, port, lifecycleProject('UserPromptSubmit', 'Stop'), async ({ sdk, shutdown, events, requests }) => {
      await sendHookPrompt(sdk, 'verify');
      await shutdown();
      assert.equal(requests.length, 2);
      const seen = events();
      assert.deepEqual(turnReasons(seen), ['completed']);
      assert.deepEqual(hookPoints(seen), ['UserPromptSubmit','Stop','UserPromptSubmit','Stop']);
      assert.deepEqual(seen.filter(e => e.type === 'step/start').map(e => e.data.step), [1,2]);
      assert.deepEqual(hookText(requests[1]), ['verify','advice: test','check outcome','advice: check before finishing']);
      assert.ok(seen.findIndex(e => e.type === 'hook/invoked' && e.data.point === 'Stop') > seen.findIndex(e => e.type === 'step/end'));
    });
  });
  test('chapter 10 SDK turn hooks ' + port[0] + ' can block the next step after committing a tool result', projectDeadline(port), async t => {
    await withProject(t, port, lifecycleProject('UserPromptSubmit','PostToolUse','Stop'), async ({ workspace, sdk, shutdown, events, requests, invoke, open }) => {
      await writeFile(join(workspace,'x'), 'x');
      const [first] = await invoke([projectRead('read','x')], 'files');
      await shutdown();
      await sdk.close();
      assert.ok(projectText(first).includes('x'));
      const seen = events();
      assert.deepEqual(turnReasons(seen), ['blocked']);
      assert.equal(requests.length, 1);
      assert.deepEqual(hookPoints(seen), ['UserPromptSubmit','PostToolUse','UserPromptSubmit']);
      const next = await open(port, patchTools);
      try {
        await next.resume();
        await sendHookPrompt(next.sdk, 'again');
        await next.shutdown();
        assert.deepEqual(hookText(requests[1]), ['advice: before read','again']);
        assert.deepEqual(requests[1].body.messages.flatMap(m => m.content).filter(b => b.type === 'tool_result').map(b => b.tool_use_id), ['read']);
      } finally { await next.sdk.close(); }
    });
  });
}

// Hold a handler while replacing the working directory. Only the fixture's
// input boundary and release are synchronized; elapsed time proves nothing.
async function movingHookProject(root, port) {
  const patch = await lifecycleProject('UserPromptSubmit')(root, port);
  await writeFile(join(root,'judge.mjs'), [
    "import { readFileSync, existsSync, writeFileSync } from 'node:fs';",
    "import { setTimeout as delay } from 'node:timers/promises';",
    "const c = JSON.parse(readFileSync(0,'utf8'));",
    "import {dirname,join} from 'node:path'; const flag=x=>join(dirname(process.argv[1]), x);",
    "if (c.prompt === 'gate') {",
    "  writeFileSync(flag('checking'),'1');",
    "  for(let i=0;i<500 && !existsSync(flag('release'));i++) await delay(10);",
    "}",
    "const hint = c.prompt === 'gate' ? 'old input' : c.prompt.startsWith('The working directory changed from ') ? 'new notice' : 'other';",
    "process.stdout.write(JSON.stringify({hookSpecificOutput:{hookEventName:'UserPromptSubmit',additionalContext:hint}}));",
  ].join('\n'));
  return patch;
}
for (const port of commandHookPorts) {
  test('chapter 10 SDK turn hooks ' + port[0] + ' reserve later notices for the following step while a hook is checking', projectDeadline(port), async t => {
    await withProject(t, port, movingHookProject, async ({sdk, events, workspace, root, shutdown, requests, open}) => {
      const pkg = join(workspace, 'pkg');
      await mkdir(pkg);
      await sdkOK(sdk, 'session/prompt', sdkPrompt('files','gate'));
      const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5000)]);
      try {
        while (!(await readdir(root)).includes('checking')) {
          assert.equal(requests.length, 0, 'the first prompt must enter the hook');
          await delay(10, undefined, {signal});
        }
        await sdkOK(sdk,'session/working-directory/set',{sessionId:'files',path:'pkg'});
        assert.equal(requests.length, 0);
      } finally { await writeFile(join(root,'release'), '1'); }
      await sdkOK(sdk,'session/wait',{sessionId:'files'});
      await shutdown();
      await sdk.close();
      const seen = events();
      assert.equal(requests.length, 2);
      assert.deepEqual(hookUserInputs(seen), [['old input'],['new notice']]);
      const snapshots = seen.filter(e => e.type === 'user/message' && e.data.source.kind === 'runtime-context')
        .map(e => e.data.source.sections[0].text);
      // The working-directory snapshot reflects the live directory. Its
      // notification, in contrast, missed the outstanding inbox claim.
      assert.deepEqual(snapshots, ['Current working directory: ' + JSON.stringify(pkg) + '.']);
      assert.ok(seen.findIndex(e => e.type === 'user/message' && e.data.source.kind === 'working-directory') >
        seen.findIndex(e => e.type === 'step/end'));
      const next = await open(port,patchTools);
      try {
        await next.resume();
        await sendHookPrompt(next.sdk, 'again');
        await next.shutdown();
        assert.equal(requests.length, 3);
        assert.equal(next.events().filter(e => e.type === 'user/message' && e.data.source.kind === 'working-directory').length, 0);
      } finally { await next.sdk.close(); }
    });
  });
}

async function familyHookPatch(port, root) {
  const extra = (await projectApproval(root,port)).slice(patchTools.length);
  const command = '"' + process.execPath + '" "' + join(root,'judge.mjs') + '"';
  const group = matcher => ({matcher,hooks:[{type:'command',command}]});
  await writeFile(join(root,'hooks.json'), JSON.stringify({hooks:{
    SessionStart:[group('*')], SubagentStart:[group('^general-purpose$'),group('^specialist$')],
    SubagentStop:[group('^general-purpose$')], UserPromptSubmit:[group('*')],
  }}));
  await writeFile(join(root,'judge.mjs'), [
    "import { appendFileSync, readFileSync, existsSync } from 'node:fs';",
    "import { setTimeout as delay } from 'node:timers/promises';",
    "const c = JSON.parse(readFileSync(0,'utf8')), event = c.hook_event_name;",
    "const hint = additionalContext => process.stdout.write(JSON.stringify({hookSpecificOutput:{hookEventName:event,additionalContext}}));",
    "const child = c.session_id !== 'lead-session';",
    "if (event === 'SessionStart' && child) hint('child init ' + c.source);",
    "if (event === 'SubagentStart' || event === 'SubagentStop') {",
    "  const payload = child && c.session_id && c.session_id === c.agent_id && c.agent_type === 'general-purpose' && c.cwd === process.cwd() && c.transcript_path === '';",
    "  if (event === 'SubagentStart') {",
    "    for(let i=0;i<500 && !existsSync('model-entered');i++) await delay(10);",
    "    hint(payload && !('stop_hook_active' in c) ? 'child scope from start' : 'bad child payload');",
    "  } else {",
    "    appendFileSync('observed-stop', payload && c.stop_hook_active === false ? 'ok' : 'bad');",
    "    hint('must not reenter');",
    "  }",
    "}",
  ].join('\n'));
  return controlPatch + extra;
}
for (const port of spawnPorts.filter(p => p[0] !== 'Original' || process.env.DSH_TEST_APPROVAL_HOOK)) {
  test('chapter 10 SDK lifecycle ' + port[0] + ' directs each hook to the child and observes settlement without waking it', projectDeadline(port), async t => {
    const entered = Promise.withResolvers(), release = Promise.withResolvers();
    try {
      await withControlTree(t, port, async (body,res) => {
        const input = currentInput(body);
        if (input.hasText('lead request')) return messagesToolCalls(res, [controlSpawn('price','child brief')]);
        if (input.hasText('child brief')) {
          entered.resolve();
          await release.promise;
        }
        return messagesAnswer(res,'done');
      }, async (tree,{workspace,requests}) => {
        const signal = AbortSignal.any([t.signal,AbortSignal.timeout(6000)]);
        try {
          await tree.prompt('lead request');
          await Promise.race([entered.promise,delay(6000,undefined,{signal,ref:false})]);
          const id = tree.lifecycle('started')[0].childSessionId;
          await writeFile(join(workspace,'model-entered'),'1');
          const childEvents = () => tree.events(id);
          while (!childEvents().some(e => isInbox(e,'next-step') && e.data.inserted?.some(m =>
              m.content.some(b => ['child scope from start','bad child payload'].includes(b.text))))) {
            await delay(10,undefined,{signal});
          }
          release.resolve();
          await tree.wait();
          while (!(await readdir(workspace)).includes('observed-stop')) await delay(10,undefined,{signal});
          await tree.shutdown();
          assert.equal(await readFile(join(workspace,'observed-stop'),'utf8'),'ok');
          assert.deepEqual(hookUserInputs(childEvents()),[['child init startup'],['child scope from start']]);
          assert.deepEqual(hookPoints(childEvents()),['UserPromptSubmit','UserPromptSubmit']);
          assert.deepEqual(hookUserInputs(tree.events()),[]);
          assert.equal(tree.lifecycle('finished').length,1);
          assert.ok(!requests.some(r=>currentInput(r.body).hasText('must not reenter')));
        } finally {release.resolve();}
      },familyHookPatch);
    } finally { release.resolve(); }
  });
}

for (const writer of commandHookPorts) for (const reader of commandHookPorts.filter(r => r !== writer)) {
  test('chapter 10 SDK turn hooks ' + writer[0] + ' → ' + reader[0] + ' reopen after a forced continuation and an input refusal',
    [writer,reader].some(p => p[0] === 'Original') ? {timeout:20_000} : deadline, async t => {
      await withProject(t, writer, lifecycleProject('UserPromptSubmit','Stop'), async ({sdk,requests,events,shutdown,open}) => {
        await sendHookPrompt(sdk, 'verify');
        await sendHookPrompt(sdk, 'ban');
        assert.deepEqual(turnReasons(events()), ['completed','blocked']);
        await shutdown();
        await sdk.close();
        const next = await open(reader, patchTools);
        try {
          await next.resume();
          await sendHookPrompt(next.sdk,'again');
          await next.shutdown();
          assert.equal(requests.length,3);
          assert.deepEqual(hookText(requests[2]),['verify','advice: test','check outcome','advice: check before finishing','again']);
          assert.equal(next.events().filter(e=>e.type==='turn/start').at(-1).data.turn,3);
        } finally { await next.sdk.close(); }
      });
    });
}
for (const port of commandHookPorts) {
  test('chapter 10 SDK turn hooks ' + port[0] + ' skips an empty claim between a tool call and the final answer',projectDeadline(port),async t => {
    await withProject(t,port,lifecycleProject('UserPromptSubmit'),async ({events,batch,shutdown,workspace}) => {
      await writeFile(join(workspace,'x'),'x');
      await batch([projectRead('read','x')]);
      await shutdown();
      assert.deepEqual(hookPoints(events()),['UserPromptSubmit']);
      assert.deepEqual(hookUserInputs(events()),[['advice: before read']]);
      assert.deepEqual(turnReasons(events()),['completed']);
    });
  });
}

for (const port of commandHookPorts) {
  test('chapter 10 SDK post ' + port[0] + ' cancels during review after the file has changed', projectDeadline(port), async t => {
    async function slowReview(root, target) {
      const patch = await lifecycleProject('PostToolUse')(root,target);
      await writeFile(join(root,'judge.mjs'), [
        "import { writeFileSync, readFileSync } from 'node:fs';",
        "import { setTimeout as delay } from 'node:timers/promises';",
        "readFileSync(0,'utf8');",
        "if (readFileSync('note','utf8') === 'committed') writeFileSync('reviewing','1');",
        "await delay(6000);",
      ].join('\n'));
      return patch;
    }
    await withProject(t,port,slowReview,async ({sdk,root,workspace,begin,shutdown,requests}) => {
      await begin([projectWrite('post-cancel','note','committed')]);
      const signal = AbortSignal.any([t.signal,AbortSignal.timeout(5000)]);
      while (!(await readdir(workspace)).includes('reviewing')) await delay(10,undefined,{signal});
      await shutdown();
      await sdk.close();
      const rows = await readV4Rows(await v4LogFor(join(root,'home'),'files',t));
      assert.equal(requests.length,1);
      assert.equal(await readFile(join(workspace,'note'),'utf8'),'committed');
      const results = rows.filter(e=>e.type==='tool/result').map(e=>e.data);
      assert.equal(results.length,1);
      assert.equal(results[0].error?.code,'ABORTED');
      assert.equal(results[0].meta,undefined);
      assert.deepEqual(turnReasons(rows), ['aborted']);
    });
  });
}

// The teaching runtime has an explicit round budget. A final veto must not
// turn into success or create a hidden message for a future human turn.
for (const port of ports) {
  test('chapter 10 SDK turn hooks ' + port[0] + ' reports exhaustion when Stop never accepts', projectDeadline(port), async t => {
    async function always(root, target) {
      const patch = await lifecycleProject('Stop')(root,target);
      await writeFile(join(root,'judge.mjs'), "process.stdout.write(JSON.stringify({decision:'block'}));");
      return patch;
    }
    await withProject(t,port,always,async ({requests,events,sdk,shutdown,open}) => {
      await sendHookPrompt(sdk,'verify');
      await shutdown();
      await sdk.close();
      assert.equal(requests.length,4);
      assert.deepEqual(hookPoints(events()),Array(4).fill('Stop'));
      const end = events().find(e=>e.type==='turn/end').data.reason;
      assert.equal(end.kind,'error');
      assert.equal(end.error.message,'round_limit');
      assert.deepEqual(hookUserInputs(events()),Array(3).fill(['continue: blocked by Stop hook']));
      const next = await open(port,patchTools);
      try {
        await next.resume();
        await sendHookPrompt(next.sdk,'again');
        await next.shutdown();
        assert.equal(requests.length,5);
        assert.deepEqual(hookUserInputs(next.events()),[]);
      } finally { await next.sdk.close(); }
    });
  });
}

// Deliberately fail the second journal append inside the TypeScript runtime.
// The matching Go test is TestReviewCommittedPrefix in go/harness.
test('chapter 10 SDK review TypeScript only enqueues hints for the committed prefix', deadline, async () => {
  const { run } = await import('../dist/ts/runtime.js');
  const { Registry, definition } = await import('../dist/ts/tools.js');
  const calls = ['a','b'].map(id=>({id,type:'function',function:{name:'read',arguments:'{}'}}));
  const model = { complete: async () => ({role:'assistant', content:'',tool_calls:calls}) };
  const registry = new Registry('',[{definition:definition('read','read',{}),run:()=> 'read'}],false);
  const log = [];
  const observe = async event => {
    if(event.type!=='tool.result')return;
    if(event.callId==='b')throw new Error('write failed');
    log.push(event.callId);
  };
  await assert.rejects(run(model,registry,[],'check',2,observe,undefined,{
    sessionId:'fixture',maxParallelToolCalls:1,stepInput:()=>({beforePrompt:[],afterPrompt:[]}),
    beforeModel:async()=>({}),assistant:async()=>{},afterTool:async call=>({context:['hint '+call.id]}),
    toolContext:async texts=>{log.push(...texts);},
  }),/write failed/);
  assert.deepEqual(log,['a','hint a']);
});

registerInstructionContracts({
  projectPorts, projectPatch, projectRead, projectWrite, projectEdit, projectPatchCall, projectDeadline, withProject, sendHookPrompt, sdkOK, commandQuery, nativeCompactionPrompt, deadline,
});

registerSkillContracts({
  ports, projectPorts, projectPatch, projectRead, projectWrite, projectEdit, projectCall, projectDeadline, withProject, sendHookPrompt, sdkOK, commandQuery, nativeCompactionPrompt, deadline, projectText, commandHookPorts, lifecycleProject, patchTools, postToolProject,
});

registerSearchContracts({
  ports, projectPorts, projectPatch, projectRead, projectEdit, projectCall, projectDeadline, withProject, sendHookPrompt, sdkOK, deadline, projectText,
});

registerSpillContracts({
  ports, projectPorts, commandHookPorts, patchTools, lifecycleProject, projectCall, projectRead, projectWrite, projectEdit, projectText, projectDeadline, withProject, deadline, imagePolicyPatch, readImageCall, pngRaster, imageID,
});

registerTodoContracts({
  projectPorts, ports, commandHookPorts, patchTools, lifecycleProject, withProject, projectDeadline, deadline, projectCall, projectRead, projectText, sendHookPrompt, nativeCompactionPrompt, commandQuery,
});

registerChildForkContracts({
  spawnPorts, controlCall, currentInput, messagesAnswer, messagesToolCalls, projectDeadline, withControlTree, readV4Rows, v4LogFor, controlScope, controlResult, controlAnswered, leadSettlements, controlSpawn, deadline, deliverControl,
});

registerProjectionComponent();
registerApplications({ projectPorts, zstdSessionRows, sdkProcess, sdkOK, sdkEvents, sdkPrompt, planSDKEnvironment, withModel });
registerPluginTool({projectPorts, projectDeadline, withProject, sdkOK});

registerModelHost({nativeCompactionPrompt,nativeCompactionSummary,commandQuery,ports,sdkProcess,sdkOK,sdkEvents,withModel,messagesAnswer,messagesToolCalls,planSDKEnvironment,sdkPrompt});

registerProfile();
registerSettings();
registerPresets();
registerPlugin();
registerHMR();
registerHeadless({projectPorts, projectDeadline, zstdSessionRows});
for (const port of projectPorts) {
  test('SDK ' + port[0] + ' bundle boot reads a real project file with a package-supplied tool',
    projectDeadline(port), t => sdkBundleRead(t, port, withProject, projectRead));
}
registerLauncher(projectPorts);
registerPluginCLI(projectPorts);
registerHeadlessProjection();
registerLiveSessions({projectPorts, withProject, projectDeadline, sdkOK});

registerPluginProfile();
registerPluginPackages();

registerOfficialProvider({projectPorts,sdkOK,sdkProcess,planSDKEnvironment,sdkEvents,sdkPrompt,withModel,messagesAnswer});
registerAccountProvider({ projectPorts, projectDeadline, sdkProcess, sdkOK, sdkPrompt, sdkEvents, planSDKEnvironment });

registerDirectory();

registerAccount();

registerAuthorization({ messagesToolCalls, projectPorts, projectDeadline, cli, sdkProcess, sdkOK, sdkPrompt, withModel, messagesAnswer, planSDKEnvironment });
registerProjectionCache({ cli, projectPorts, projectDeadline, withProject, sdkOK, sdkPrompt, v4LogFor, readV4Rows });
registerStorage();
registerJobObservers();
registerWorkflows({ projectPorts, projectCall, projectDeadline, withProject });
registerPTC({ projectPorts, projectCall, projectDeadline, withProject, projectApproval });

registerTeamContracts({
  controlCall, controlResult, spawnPorts, projectDeadline, withControlTree, currentInput, messagesToolCalls, controlSpawn, messagesAnswer, controlScope, leadSettlements, v4LogFor, readV4Rows, controlAnswered, deliverControl, deadline,
});

registerJobContracts({
  projectPorts, projectDeadline, withProject, projectCall, projectText, commandQuery,
});

// Cordis timer/service behavior, without changing the host clock.
await registerTimerContracts(test);
if (process.env.DSH_TEST_ORIGINAL_TIMERS) await registerTimerContracts(test, process.env.DSH_TEST_ORIGINAL_TIMERS);

registerMCPContracts({
  projectPorts, projectDeadline, withProject, projectCall, projectText, projectApproval,
});

registerWebContracts({
  projectPorts, projectDeadline, withProject, projectCall, projectText,
});

registerTitleContracts({
  projectPorts, projectDeadline, withProject, sdkOK, sdkPrompt, v4LogFor, readV4Rows,
});

registerDeliveryContracts({
  projectPorts, projectDeadline, withProject, sdkOK, sdkPrompt, v4LogFor, readV4Rows,
});

registerNestedContracts({
  spawnPorts, withControlTree, controlPatch, controlResult, controlSpawn, controlCall, controlAnswered, readV4Rows, v4LogFor, projectRead, projectWrite, projectReadPatch,
});

if (process.platform !== 'win32') {
  for (const port of ports) {
    test('SDK terminal privacy ' + port[0] + ' isolates the persistent Bash history from the login shell',
      projectDeadline(port), t => withProject(t, port, '- id: session-title\n  disabled: true\n', async ({ invoke, shutdown }) => {
        const [r] = await invoke([projectCall('check', 'bash', {
          command: 'if [[ "$HISTFILE" == /dev/null && "$HISTSIZE" == 0 ]]; then printf private; else printf recording; fi',
        })]);
        assert.equal(projectText(r), 'private\n[Command finished with exit code 0]');
        await shutdown();
      }));
  }
}

registerCommands({ projectPorts, withProject, sdkOK, sdkPrompt, projectDeadline });
registerPowerShell({ projectPorts, withProject, projectCall, projectText, projectDeadline });

registerExportContracts({projectPorts,projectDeadline,withProject,sdkOK,sdkPrompt});
registerQueryContracts({spawnPorts,withControlTree,controlPatch,controlSpawn});
