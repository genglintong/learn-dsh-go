import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { once } from 'node:events';
import { mkdir, mkdtemp, readdir, readFile, realpath, rm, stat, symlink, writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { basename, dirname, join, resolve } from 'node:path';
import { createInterface } from 'node:readline';
import { setTimeout as delay } from 'node:timers/promises';
import { pathToFileURL } from 'node:url';
import { expectedImageBudgetFailure, imageBlock, imageID, imagePolicyPatch, imagePolicyRoutes, imagePolicyVariantKeys, imagePressureRoutes,
  png, pngRaster, requestVariantKeys } from './image-fixtures.mjs';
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

const entry = process.argv[2];
const node = process.argv[3] ?? process.execPath;
const version = '0.2.3-alpha.3';
const mode = process.argv[4] ?? 'complete';
const modes = ['complete', 'shutdown', 'eof', 'crash', 'tool-tail', 'directory', 'query', 'compact', 'images', 'images-text', 'images-files', 'images-files-handoff', 'images-files-quota', 'images-files-quota-parallel', 'images-offload', 'images-offload-double', 'images-offload-summary', 'read-image', 'headers', 'system-prompt', 'tool-updates', 'usage', 'usage-turns', 'usage-session', 'context-pressure', 'provider-errors', 'auto-compaction', 'pressure-compaction', 'tool-prune', 'images-pressure-vision', 'images-pressure-text', 'images-pressure-offloaded', 'images-resize', 'images-model-policy', 'images-model-policy-files', 'images-model-policy-pressure'];
const bashFixtures = { 'persistent-bash': bashCases, 'persistent-bash-limits': bashLimitCases,
  'persistent-bash-output': bashOutputCases, 'persistent-bash-scrollback': bashScrollbackCases, 'persistent-bash-protocol': bashProtocolCases,
  'persistent-bash-interrupt': bashInterruptCases, 'persistent-bash-backpressure': bashBackpressureCases,
  'persistent-bash-shutdown': [bashShutdownCase], 'persistent-bash-eof': [bashShutdownCase],
  ...Object.fromEntries(Object.entries(bashStartupScenarios).map(([name, scenario]) => [name, scenario.cases])),
  ...Object.fromEntries(Object.entries(bashDisposalScenarios).map(([name, scenario]) => [name, scenario.cases])),
  ...Object.fromEntries(Object.entries(bashReadinessScenarios).map(([name, scenario]) => [name, scenario.cases])),
  ...Object.fromEntries(Object.entries(bashPartialScenarios).map(([name, scenario]) => [name, scenario.cases])),
  ...Object.fromEntries(Object.entries(bashSendBufferScenarios).map(([name, scenario]) => [name, scenario.cases])),
  ...Object.fromEntries(Object.entries(bashTerminalScenarios).map(([name, scenario]) => [name, scenario.cases])) };
const bashTerminalScenario = bashTerminalScenarios[mode];
const bashStartupScenario = bashStartupScenarios[mode];
const bashDisposalScenario = bashDisposalScenarios[mode];
const bashReadinessScenario = bashReadinessScenarios[mode];
const bashOutputPatch = (bashPartialScenarios[mode] ?? bashSendBufferScenarios[mode])?.patch;
let bashDisposalAtResult;
let bashReadinessAtResult;
const bashTerminalPatches = [];
modes.push(...Object.keys(bashFixtures));
const bashMode = Object.hasOwn(bashFixtures, mode);
const bashClosing = mode === 'persistent-bash-shutdown' || mode === 'persistent-bash-eof';
if (!entry || !modes.includes(mode)) {
  console.error(`Usage: npm run compare:official -- <official-dsh-lib/bin.js> [Node 24.22.3+ executable] [${modes.join('|')}]`);
  process.exit(2);
}
const bin = resolve(entry);
const env = { PATH: process.env.PATH, DSH_TELEMETRY_DISABLED: '1' };
const check = spawnSync(node, [bin, '--version'], { env, encoding: 'utf8', timeout: 5000 });
assert.ifError(check.error);
assert.equal(check.status, 0, 'Install the fixed official package and use a supported Node version');
assert.equal(check.stdout.trim(), version);

const root = await mkdtemp(join(tmpdir(), 'dsh-official-loopback-'));
const workspace = join(root, 'workspace');
const runtime = join(root, 'runtime');
const requests = [];
const prompt = 'report 3';
const queuedPrompt = 'queued before restart';
const newPrompt = 'sent after restart';
const messageLabels = new Map([[prompt, 'started'], [queuedPrompt, 'queued'], [newPrompt, 'new']]);
const timelines = [];
let restarted = false;
const text = 'Hello 世界';
const imageMode = mode.startsWith('images') || mode === 'read-image';
const imagePressureMode = mode.startsWith('images-pressure-');
const imageOffloadMode = mode.startsWith('images-offload');
const imagePolicyMode = mode.startsWith('images-model-policy');
const imagePolicyFiles = mode === 'images-model-policy-files';
const imagePolicyPressure = mode === 'images-model-policy-pressure';
const quotaParallel = mode === 'images-files-quota-parallel';
const filesQuota = mode.startsWith('images-files-quota') ? quotaFilesFixture({ rejectedUploads: quotaParallel ? 2 : 1 }) : undefined;
const model = imageMode && !['images-text', 'images-pressure-text'].includes(mode) ||
  ['system-prompt', 'tool-updates', 'usage-turns', 'usage-session'].includes(mode) ? 'deepseek-flash' : 'deepseek-v4-pro';
const toolIDs = ['fixture-settled', 'fixture-started', 'fixture-pending'];
const toolRequests = [];
const fixtureFile = 'tool-tail.txt';
const fixtureText = 'synthetic read result';
const pruneSource = 'SYNTHETIC HEAD\n' + 'Synthetic line in the omitted middle.\n'.repeat(700) + 'SYNTHETIC TAIL\n';
const pruneRequests = [];
const toolPatch = join(root, 'tool-tail.patch.yml');
const directoryRequests = [];
const directoryHold = Promise.withResolvers();
const commandPatch = join(root, 'command.patch.yml');
const imagesOffloadPatch = join(root, 'images-offload.patch.yml');
const queryRequests = [];
const controls = [];
const systemRequests = [];
const toolUpdateRequests = [];
const usageRequests = [];
const bashResults = new Map();
const sessionUsageArrived = Promise.withResolvers();
const sessionUsageRelease = Promise.withResolvers();
const handleTurnUsage = turnUsageScenario(undefined, mode === 'usage-session' ? async () => {
  sessionUsageArrived.resolve();
  await sessionUsageRelease.promise;
} : undefined);
let summaryUsageAttempts = 0;
const interruptedPrefixSent = Promise.withResolvers();
const providerErrorRequests = new Map();
const overflowRequests = [];
const overflowTrigger = 'synthetic context overflow recovery';
let personaForLaunch = '  synthetic instruction A  ';
const historicPrompt = 'Keep the original file format and verify the synthetic sample. '.repeat(80);
const summaryText = 'Keep the original file format and verify the sample.';
const pressureHistory = historicPrompt.repeat(3);
const pressureTail = 'Preserved assistant tail.';
const pressureRequests = [];
const imagePressureRequests = [];
const imageRequests = [];
const uploads = [];
let fileAttempts = 0;
let handoffReject;

function messagesSSE(blocks, stopReason, inputTokens = 3) {
  return [
    { type: 'message_start', message: { id: 'fixture-msg', model, usage: { input_tokens: inputTokens, output_tokens: 0 } } },
    ...blocks.flatMap((content_block, index) => [
      { type: 'content_block_start', index, content_block },
      { type: 'content_block_stop', index },
    ]),
    { type: 'message_delta', delta: { stop_reason: stopReason }, usage: { output_tokens: 1 } },
    { type: 'message_stop' },
  ].map(event => `event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`).join('');
}

const sse = messagesSSE([{ type: 'text', text }], 'end_turn');
const toolSSE = messagesSSE(toolIDs.map(id => ({
  type: 'tool_use', id, name: 'read', input: { file_path: fixtureFile },
})), 'tool_use');

const providerArrived = Promise.withResolvers();
const providerClosed = Promise.withResolvers();
const server = createServer(async (request, response) => {
  try {
    const fragments = [];
    for await (const fragment of request) fragments.push(fragment);
    if (imageMode && request.url.startsWith('/v1/files')) {
      fileAttempts++;
      if (filesQuota) {
        await filesQuota.handle(request, response, Buffer.concat(fragments));
        return;
      }
      if (mode === 'images-files' || mode === 'images-files-handoff' || imagePolicyFiles) {
        await acceptFile(request, response, Buffer.concat(fragments), uploads);
        return;
      }
      response.writeHead(404, { 'Content-Type': 'application/json' });
      response.end(JSON.stringify({ error: { type: 'not_found_error', message: 'fixture has no Files API' } }));
      return;
    }
    const body = JSON.parse(Buffer.concat(fragments).toString());
    requests.push({ method: request.method, path: request.url, model: body.model, stream: body.stream,
      promptReceived: body.messages.some(message => message.content.some(block => block.text === prompt)) });
    if (bashMode) {
      const { item, result } = bashRequest(body.messages);
      assert.ok(item);
      assert.deepEqual(body.tools.map(tool => tool.name), nativeToolNames);
      assert.ok(body.tools.every(tool => !Object.hasOwn(tool.input_schema, 'additionalProperties')));
      if (result) bashResults.set(item.prompt, result);
      if (result && bashDisposalScenario?.startup && item === bashDisposalScenario.cases[0]) {
        bashDisposalAtResult = await observeBashDisposal(workspace);
      }
      if (result && bashReadinessScenario && item === bashReadinessScenario.cases[0]) {
        bashReadinessAtResult = await observeBashReadiness(root, workspace);
      }
      const blocks = result ? [{ type: 'text', text }] : [{ type: 'tool_use', id: `shell-${requests.length}`,
        name: 'bash', input: { command: item.command } }];
      response.writeHead(200, { 'Content-Type': 'text/event-stream' });
      response.end(messagesSSE(blocks, result ? 'end_turn' : 'tool_use'));
      return;
    }
    if (mode === 'crash') {
      timelines.push(body.messages.flatMap(message => message.content.flatMap(block =>
        messageLabels.has(block.text) ? [messageLabels.get(block.text)] : [])));
    }
    if (mode === 'tool-tail') {
      const blocks = body.messages.flatMap(message => message.content);
      toolRequests.push({
        tools: body.tools.map(tool => tool.name),
        calls: blocks.filter(block => block.type === 'tool_use').map(block => block.id),
        results: blocks.filter(block => block.type === 'tool_result').map(block => ({
          id: block.tool_use_id,
          isError: block.is_error === true,
          wording: toolResultWording(block.content),
        })),
        followupReceived: blocks.some(block => block.text === newPrompt),
      });
    } else if (mode === 'tool-prune') {
      const blocks = body.messages.flatMap(message => message.content);
      const result = blocks.find(block => block.type === 'tool_result');
      const toolText = result?.content.flatMap(block => block.type === 'text' ? [block.text] : []).join('\n') ?? '';
      pruneRequests.push({ summary: request.headers['x-deepseek-harness-compact'] === '1',
        toolCallId: result?.tool_use_id, head: toolText.includes('SYNTHETIC HEAD'),
        tail: toolText.includes('SYNTHETIC TAIL'), marker: toolText.includes('[... tool result middle pruned ...]') });
      response.writeHead(200, { 'Content-Type': 'text/event-stream' });
      response.end(pruneRequests.length === 1 ? messagesSSE([
        { type: 'tool_use', id: toolIDs[0], name: 'read', input: { file_path: fixtureFile } },
      ], 'tool_use') : sse);
      return;
    } else if (mode === 'directory') {
      directoryRequests.push(body.messages.flatMap(message => message.content.flatMap(block =>
        block.type === 'text' ? [block.text] : [])));
      if (directoryRequests.length === 3) {
        directoryHold.resolve(response);
        return;
      }
    } else if (mode === 'context-pressure') {
      const texts = body.messages.flatMap(message => message.content).map(block => block.text);
      const summary = request.headers['x-deepseek-harness-compact'] === '1';
      const seed = texts.at(-1) === pressureSeed;
      const reply = summary ? pressureSummary : seed ? 'Synthetic seed received.' : pressureTailReply;
      response.writeHead(200, { 'Content-Type': 'text/event-stream' });
      response.end(messagesSSE([{ type: 'text', text: reply }], 'end_turn', summary ? 9000 : seed ? 2100 : 1600));
      return;
    } else if (mode === 'usage-turns' || mode === 'usage-session') {
      await handleTurnUsage(body, response);
      return;
    } else if (mode === 'usage') {
      const texts = body.messages.flatMap(message => message.content).map(block => block.text);
      if (texts.includes('shutdown with delivered assistant fragments')) {
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        const tool = { type: 'content_block_start', index: 9, content_block: {
          type: 'tool_use', id: 'interrupted-fixture', name: 'read_image', input: { file_path: 'synthetic.png' },
        } };
        response.write(usageSSE('stream-closed', { text: 'keep this prefix', reasoning: true }) +
          `event: ${tool.type}\ndata: ${JSON.stringify(tool)}\n\n`, interruptedPrefixSent.resolve);
        return;
      }
      if (texts.at(-1)?.startsWith('You are now acting as a compaction engine')) {
        const reason = ++summaryUsageAttempts === 1 ? 'max_tokens' : 'end_turn';
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        response.end(usageSSE(reason, { text: summaryText, tools: false }));
        return;
      }
      const name = texts.find(text => ['end_turn', 'max_tokens', 'refusal', 'stream-closed', 'invalid-usage', historicPrompt].includes(text));
      assert.ok(name);
      usageRequests.push(name);
      response.writeHead(200, { 'Content-Type': 'text/event-stream' });
      const reason = ['max_tokens', 'refusal', 'stream-closed'].includes(name) ? name : 'end_turn';
      response.end(usageSSE(reason, { invalid: name === 'invalid-usage', reasoning: name === 'max_tokens' }));
      return;
    } else if (imagePressureMode) {
      const blocks = body.messages.flatMap(message => message.content);
      const summary = request.headers['x-deepseek-harness-compact'] === '1';
      imagePressureRequests.push({ summary, images: blocks.filter(block => block.type === 'image').length,
        checkpoint: blocks.some(block => block.text === summaryText) });
      response.writeHead(200, { 'Content-Type': 'text/event-stream' });
      response.end(messagesSSE([{ type: 'text', text: summary ? summaryText : 'settled' }], 'end_turn'));
      return;
    } else if (mode === 'pressure-compaction') {
      const texts = body.messages.flatMap(message => message.content).map(block => block.text);
      const summary = request.headers['x-deepseek-harness-compact'] === '1';
      pressureRequests.push({ summary, history: texts.includes(pressureHistory), checkpoint: texts.includes(summaryText),
        tail: texts.includes(pressureTail), thirdInput: texts.includes('continue below the threshold') });
      response.writeHead(200, { 'Content-Type': 'text/event-stream' });
      const text = summary ? summaryText : texts.includes(pressureHistory) ? pressureTail : 'settled';
      response.end(messagesSSE([{ type: 'text', text }], 'end_turn'));
      return;
    } else if (mode === 'auto-compaction') {
      const texts = body.messages.flatMap(message => message.content).map(block => block.text);
      const input = texts.findLast(text => [historicPrompt, 'keep recent context', overflowTrigger].includes(text));
      const checkpoint = texts.some(text => text?.includes('<compacted-summary>'));
      if (request.headers['x-deepseek-harness-compact'] === '1') {
        assert.equal(body.max_tokens, 65536);
        overflowRequests.push('summary');
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        response.end(messagesSSE([{ type: 'text', text: summaryText }], 'end_turn'));
        return;
      }
      if (input === overflowTrigger && !checkpoint && !overflowRequests.includes('overflow')) {
        overflowRequests.push('overflow');
        response.writeHead(400, { 'Content-Type': 'application/json' });
        response.end(JSON.stringify({ error: { type: 'invalid_request_error', code: 'context_length_exceeded', message: 'maximum context window exceeded' } }));
        return;
      }
      overflowRequests.push(input === overflowTrigger ? (checkpoint && !texts.includes(historicPrompt) ? 'recovered' : 'uncut-retry') :
        input === historicPrompt ? 'history' : 'tail');
    } else if (mode === 'provider-errors') {
      const input = body.messages.flatMap(message => message.content).find(block =>
        ['retry-once', 'auth-error', 'retry-after-too-long', 'cancel-backoff'].includes(block.text))?.text;
      assert.ok(input);
      const attempts = providerErrorRequests.get(input) ?? [];
      const inputDigest = createHash('sha256').update(JSON.stringify([
        body.model, body.system, body.messages, body.tools, body.max_tokens, body.thinking, body.output_config,
      ])).digest('hex');
      attempts.push({ inputDigest, logThrough: body.dsh_session_log?.throughSeq });
      providerErrorRequests.set(input, attempts);
      if (input !== 'retry-once' || attempts.length === 1) {
        const auth = input === 'auth-error';
        response.writeHead(auth ? 401 : 429, {
          'Content-Type': 'application/json',
          ...(auth ? {} : { 'Retry-After': input === 'retry-once' ? '0.035' : input === 'cancel-backoff' ? '5' : '30' }),
        });
        response.end(JSON.stringify({ type: 'error', error: {
          type: auth ? 'authentication_error' : 'rate_limit_error', message: auth ? 'synthetic authentication failure' : 'synthetic rate limit',
        } }));
        return;
      }
    } else if (mode === 'tool-updates') {
      toolUpdateRequests.push({ tools: body.tools ?? [], messages: body.messages, beta: request.headers['anthropic-beta'] });
    } else if (mode === 'query' || mode === 'compact' || mode === 'headers' || mode === 'system-prompt') {
      const blocks = body.messages.flatMap(message => message.content);
      const texts = blocks.filter(block => block.type === 'text').map(block => block.text);
      const summaryCall = texts.at(-1)?.startsWith('You are now acting as a compaction engine');
      if (mode === 'system-prompt') systemRequests.push({
        system: body.system, updates: body.messages.filter(message => message.role === 'system'), lastRole: body.messages.at(-1)?.role,
      });
      if (mode === 'headers' && !summaryCall) controls.push({
        maxTokens: body.max_tokens, effort: body.output_config?.effort, thinking: body.thinking?.type,
      });
      queryRequests.push({ historic: texts.includes(historicPrompt), summaryCall, maxTokens: body.max_tokens,
        slash: texts.includes('  /compact  '), unsupported: texts.includes('/unknown example'),
        followup: texts.includes('after compaction'), checkpoint: texts.some(value => value.includes(summaryText)) });
      if (summaryCall) {
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        response.end(messagesSSE([{ type: 'text', text: summaryText }], 'end_turn'));
        return;
      }
    } else if (imageMode) {
      imageRequests.push(body.messages.flatMap(message => message.content));
      if ((mode === 'images-offload-summary' || imagePolicyPressure) && imageRequests.at(-1).some(block =>
        block.text?.startsWith('You are now acting as a compaction engine'))) {
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        response.end(messagesSSE([{ type: 'text', text: summaryText }], 'end_turn'));
        return;
      }
      if (mode === 'read-image' && imageRequests.length === 1) {
        assert.deepEqual(body.tools.find(tool => tool.name === 'read_image').input_schema.required, ['file_path']);
        response.writeHead(200, { 'Content-Type': 'text/event-stream' });
        response.end(messagesSSE(['fixture-image', 'absent.png'].map((path, i) => ({
          type: 'tool_use', id: 'read-image-' + i, name: 'read_image', input: { file_path: path },
        })), 'tool_use'));
        return;
      }
      if (mode === 'images-files') {
        assert.equal(request.headers['anthropic-beta'], filesBeta);
        if (imageRequests.length === 2) {
          rejectFileId(response, uploads[0].id);
          return;
        }
      }
      if (mode === 'images-files-handoff' && handoffReject) {
        assert.ok(imageRequests.at(-1).some(block => block.source?.file_id === handoffReject));
        rejectFileId(response, handoffReject);
        handoffReject = undefined;
        return;
      }
    } else if (mode !== 'complete' && !restarted) {
      response.once('close', providerClosed.resolve);
      providerArrived.resolve();
      return;
    }
    response.writeHead(200, { 'Content-Type': 'text/event-stream' });
    response.end(mode === 'tool-tail' && toolRequests.length === 1 ? toolSSE : sse);
  } catch {
    response.writeHead(400).end();
  }
});

let child;
let closed;
let lines;
let input;
let timer;

function launch(fixtureKey = 'fixture-only', port = 'official') {
  const command = port === 'go' ? resolve('dist/dsh-go') : port === 'ts' ? process.execPath : node;
  const args = [...(port === 'go' ? [] : [port === 'ts' ? resolve('dist/ts/cli.js') : bin]), '--profile', 'sdk-minimal'];
  if (['tool-tail', 'tool-updates', 'tool-prune'].includes(mode)) args.push('--patch', toolPatch);
  if (imagePressureMode || ['compact', 'headers', 'system-prompt', 'usage', 'context-pressure', 'auto-compaction', 'pressure-compaction', 'tool-prune'].includes(mode)) args.push('--patch', commandPatch);
  if (bashMode) args.push('--patch', commandPatch);
  for (const path of bashTerminalPatches) args.push('--patch', path);
  if (imageOffloadMode || imagePolicyMode || filesQuota) args.push('--patch', imagesOffloadPatch);
  child = spawn(command, args, {
    cwd: workspace,
    env: { ...env, DSH_HOME: runtime, DSH_AGENTS_HOME: join(root, 'agent-home'),
      ...(port === 'official' ? {} : { DSH_STORE: join(root, 'course-' + port), DSH_PROFILE: 'default' }),
      ...(mode === 'system-prompt' ? { DSH_SYSTEM_PROMPT: personaForLaunch } : {}),
      DEEPSEEK_BASE_URL: 'http://127.0.0.1:' + server.address().port, DEEPSEEK_API_KEY: fixtureKey },
  });
  closed = once(child, 'close');
  child.stderr.resume();
  child.stdin.on('error', () => {});
  lines = createInterface({ input: child.stdout });
  input = lines[Symbol.asyncIterator]();
}

async function runFilesHandoff(rpc) {
  const steps = ['official', 'go', 'official', 'ts', 'official'];
  const reusedIds = [];
  const path = join(runtime, 'llm-deepseek', 'files-v3.json');
  let identity;
  let calls = 1;
  for (const [step, port] of steps.entries()) {
    if (step) {
      launch('fixture-only', port);
      await rpc(++calls, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
    }
    const sessionId = 'handoff-' + step;
    const follow = async (contentBlocks) => {
      await rpc(++calls, 'session/prompt', { sessionId, contentBlocks });
      await rpc(++calls, 'session/wait', { sessionId });
      const source = imageRequests.at(-1).find(block => block.type === 'image')?.source;
      assert.equal(source?.type, 'file');
      return source.file_id;
    };
    const expected = 'file-fixture-' + (1 + Math.floor(step / 2));
    assert.equal(await follow([imageBlock(png)]), expected);
    assert.equal(fileAttempts, 1 + Math.floor(step / 2));
    if (step) reusedIds.push(expected);
    if (port !== 'official') {
      handoffReject = expected;
      assert.equal(await follow([{ type: 'text', text: 'Replace the expired reference' }]), 'file-fixture-' + (2 + Math.floor(step / 2)));
      assert.equal(fileAttempts, 2 + Math.floor(step / 2));
    }
    const after = JSON.parse(await readFile(path, 'utf8'));
    assert.equal(after.formatVersion, 3);
    assert.equal(after.records.length, 1);
    const [{ fileId, bytes, createdAt, expiresAt, ...sameIdentity }] = after.records;
    assert.equal(fileId, uploads.at(-1).id);
    assert.equal(bytes, Buffer.from(png, 'base64').length);
    assert.equal(expiresAt - createdAt, 604_800_000);
    if (step) assert.deepEqual(sameIdentity, identity);
    else identity = sameIdentity;
    await rpc(++calls, 'shutdown');
    assert.deepEqual(await closed, [0, null]);
  }
  assert.equal(fileAttempts, 3);
  assert.equal(imageRequests.length, 9);
  console.log(JSON.stringify({ version, mode, steps, reusedIds, fileAttempts, messages: imageRequests.length }));
}

async function runImages(rpc, received) {
  const sessionId = 'image-fixture';
  const named = imageBlock(png, 'image/png', 'C:\\synthetic\\marker.png');
  const pngRef = { attachmentId: imageID(png), mediaType: 'image/png', bytes: Buffer.from(png, 'base64').length, width: 1, height: 1 };
  const textBlock = text => ({ type: 'text', text });
  await rpc(2, 'session/query', { sessionId: 'invalid-image', contentBlocks: [imageBlock('AAAA!')] }, true);
  await rpc(3, 'session/prompt', { sessionId, contentBlocks: [textBlock('before image'), named, textBlock('after image')] });
  await rpc(4, 'session/wait', { sessionId });
  const user = received.find(frame => frame.params?.event?.type === 'user/message' &&
    frame.params.event.data.source.kind === 'user').params.event.data;
  assert.deepEqual(user.content, [textBlock('before image'), { type: 'image', attachment: { ...pngRef, name: 'marker.png' } }, textBlock('after image')]);
  const object = join(runtime, 'attachments', 'v1', 'objects', pngRef.attachmentId.slice(7, 9), pngRef.attachmentId.slice(7));
  assert.equal((await readFile(object)).toString('base64'), png);
  assert.equal(imageRequests.length, 1);
  const blocks = imageRequests[0];
  let verifiedIndex;
  const before = blocks.findIndex(block => block.text === 'before image');
  const after = blocks.findIndex(block => block.text === 'after image');
  assert.ok(before >= 0 && after > before);
  if (mode === 'images') {
    assert.ok(fileAttempts > 0);
    const middle = blocks.slice(before + 1, after);
    assert.equal(middle.length, 2);
    assert.match(middle[0].text, /^Image "marker\.png" \(sha256:/);
    assert.deepEqual(middle[1], { type: 'image', source: { type: 'base64', media_type: 'image/png', data: png } });
  } else if (mode === 'images-files') {
    const sources = blocks => blocks.filter(block => block.type === 'image').map(block => block.source);
    assert.deepEqual(sources(blocks), [{ type: 'file', file_id: 'file-fixture-1' }]);
    const indexPath = join(runtime, 'llm-deepseek', 'files-v3.json');
    const readIndex = async () => JSON.parse(await readFile(indexPath, 'utf8'));
    const first = await readIndex();
    assert.deepEqual(Object.keys(first).sort(), ['formatVersion', 'records']);
    assert.equal(first.formatVersion, 3);
    assert.equal(first.records.length, 1);
    const [entry] = first.records;
    const scopeFor = key => createHash('sha256').update('http://127.0.0.1:' + server.address().port + '/v1')
      .update('\0').update(JSON.stringify([['x-api-key', key]])).digest('hex');
    assert.deepEqual(Object.keys(entry).sort(), ['attachmentId', 'bytes', 'createdAt', 'expiresAt', 'fileId', 'scope', 'variantId']);
    assert.equal(entry.scope, scopeFor('fixture-only'));
    assert.equal(entry.attachmentId, pngRef.attachmentId);
    assert.match(entry.variantId, /^sha256:[0-9a-f]{64}$/);
    assert.equal(entry.variantId.slice(7, 15), uploads[0].filename.split('-')[2].split('.')[0]);
    assert.equal(entry.fileId, uploads[0].id);
    assert.equal(entry.bytes, pngRef.bytes);
    assert.ok(Number.isSafeInteger(entry.createdAt) && entry.createdAt % 1000 === 0);
    assert.equal(entry.expiresAt - entry.createdAt, 604_800_000);
    await rpc(5, 'shutdown');
    assert.deepEqual(await closed, [0, null]);
    const exited = spawnSync(node, ['-e', ''], { env, timeout: 5000 });
    assert.ifError(exited.error);
    assert.equal(exited.status, 0);
    const lockPath = indexPath + '.lock';
    await writeFile(lockPath, `${exited.pid}\n`, { mode: 0o600, flag: 'wx' });
    launch();
    await rpc(6, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
    await rpc(7, 'session/resume', { sessionId });
    const followup = await rpc(8, 'session/prompt', { sessionId, contentBlocks: [textBlock('keep the previous image')] });
    assert.equal(typeof followup.messageId, 'string');
    await rpc(9, 'session/wait', { sessionId });
    assert.deepEqual(imageRequests.map(sources), [1, 1, 2].map(number => [{ type: 'file', file_id: 'file-fixture-' + number }]));
    assert.deepEqual(uploads.map(upload => [upload.type, upload.data]), [['image/png', png], ['image/png', png]]);
    assert.equal(fileAttempts, 2);
    const replaced = await readIndex();
    assert.equal(replaced.formatVersion, 3);
    assert.equal(replaced.records.length, 1);
    const [latest] = replaced.records;
    const stableFields = ({ scope, attachmentId, variantId, bytes }) => [scope, attachmentId, variantId, bytes];
    assert.deepEqual(stableFields(latest), stableFields(entry));
    assert.equal(latest.fileId, uploads[1].id);
    assert.equal(latest.expiresAt - latest.createdAt, 604_800_000);
    await assert.rejects(stat(lockPath), { code: 'ENOENT' });
    await rpc(10, 'shutdown');
    assert.deepEqual(await closed, [0, null]);
    launch('fixture-only-other');
    await rpc(11, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
    const alternateSession = 'image-alternate-scope';
    await rpc(12, 'session/prompt', { sessionId: alternateSession, contentBlocks: [named] });
    await rpc(13, 'session/wait', { sessionId: alternateSession });
    assert.equal(fileAttempts, 3);
    assert.deepEqual(sources(imageRequests.at(-1)), [{ type: 'file', file_id: uploads[2].id }]);
    const isolated = await readIndex();
    assert.equal(isolated.formatVersion, 3);
    assert.equal(isolated.records.length, 2);
    assert.deepEqual(isolated.records.find(record => record.scope === latest.scope), latest);
    const other = isolated.records.find(record => record.scope === scopeFor('fixture-only-other'));
    assert.equal(other?.attachmentId, latest.attachmentId);
    assert.equal(other.variantId, latest.variantId);
    assert.equal(other.fileId, uploads[2].id);
    verifiedIndex = { formatVersion: 3, sameVariantAfterReplacement: true, deadWriterLockRecovered: true, isolatedScopes: 2 };
  } else {
    assert.equal(fileAttempts, 0);
    assert.equal(blocks[before + 1].text, `[image omitted because this model accepts text only; attachment ${pngRef.attachmentId.slice(0, 15)}]`);
    assert.equal(after, before + 2);
  }
  await rpc(14, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, fileAttempts, durableImageReference: true, orderedProviderBlocks: true, verifiedIndex }));
}

async function runImagesOffload(rpc, received) {
  const sessionId = 'offloaded-images';
  const blocks = ['old.png', 'middle.png', 'latest.png'].map(name => imageBlock(png, 'image/png', name));
  const receipt = await rpc(2, 'session/prompt', { sessionId, contentBlocks: blocks });
  await rpc(3, 'session/wait', { sessionId });
  const events = () => received.flatMap(frame => frame.params?.event ? [frame.params.event] : []);
  const input = events().find(event => event.type === 'user/message' && event.data.id === receipt.messageId);
  const offload = events().find(event => event.type === 'image/offload');
  const attempt = events().find(event => event.type === 'assistant/attempt');
  assert.deepEqual(offload.data, { targets: [{ seq: input.seq, imageIndexes: [0] }] });
  assert.deepEqual(events().filter(event => event.type === 'request/header').map(event => event.data.reason), ['initial', 'series']);
  const attemptTrace = events().filter(event => [
    'step/start', 'request/header', 'assistant/attempt', 'image/offload', 'assistant/message', 'step/end',
    'llm/retry', 'llm/retry-started',
  ].includes(event.type)).map(event => event.type);
  assert.deepEqual(attemptTrace, [
    'step/start', 'request/header', 'assistant/attempt', 'image/offload', 'request/header', 'assistant/message', 'step/end',
  ]);
  assert.deepEqual(attempt.data.stream.findLast(record => record.chunk?.type === 'finish').chunk.reason.failure,
    expectedImageBudgetFailure('raw', 1));
  assert.equal(JSON.stringify(input).includes('offloaded'), false);
  const selected = block => block.text?.startsWith('[image omitted to fit request image limits; "old.png"');
  assert.ok(imageRequests[0].some(selected));
  assert.equal(imageRequests[0].filter(block => block.type === 'image').length, 2);
  await rpc(4, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  launch();
  await rpc(5, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
  await rpc(6, 'session/resume', { sessionId });
  await rpc(7, 'session/prompt', { sessionId, contentBlocks: [{ type: 'text', text: 'keep prior images' }] });
  await rpc(8, 'session/wait', { sessionId });
  assert.ok(imageRequests[1].some(selected));
  assert.equal(imageRequests[1].filter(block => block.type === 'image').length, 2);
  assert.equal(events().filter(event => event.type === 'image/offload').length, 1);
  await rpc(9, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  launch();
  await rpc(10, 'initialize', { cwd: workspace, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
  await rpc(11, 'session/resume', { sessionId });
  await rpc(12, 'session/prompt', { sessionId, contentBlocks: [{ type: 'text', text: 'describe the image history' }] });
  await rpc(13, 'session/wait', { sessionId });
  assert.equal(requests[2].model, 'deepseek-v4-pro');
  assert.equal(imageRequests[2].filter(block => block.type === 'image').length, 0);
  assert.equal(imageRequests[2].filter(block => block.text?.startsWith('[image omitted because this model accepts text only')).length, 3);
  assert.equal(imageRequests[2].some(selected), false);
  await rpc(14, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  launch();
  await rpc(15, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
  await rpc(16, 'session/resume', { sessionId });
  await rpc(17, 'session/prompt', { sessionId, contentBlocks: [{ type: 'text', text: 'return to the image route' }] });
  await rpc(18, 'session/wait', { sessionId });
  assert.equal(requests[3].model, model);
  assert.ok(imageRequests[3].some(selected));
  assert.equal(imageRequests[3].filter(block => block.type === 'image').length, 2);
  assert.equal(events().filter(event => event.type === 'image/offload').length, 1);
  await rpc(19, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, selectedByOccurrence: true, persistedAcrossRestart: true,
    textRoutePlaceholders: 3, retainedImagesOnReturn: 2, attemptTrace, failureCode: 'IMAGE_OFFLOAD_REQUIRED' }));
}

async function runFilesQuota(rpc) {
  const scope = { sessionId: 'synthetic-file-quota' };
  const contentBlocks = [imageBlock(png, 'image/png', 'synthetic.png')];
  if (quotaParallel) contentBlocks.push(imageBlock(pngRaster(2, 2)));
  await rpc(2, 'session/prompt', { ...scope, contentBlocks });
  await rpc(3, 'session/wait', scope);
  const expected = quotaParallel ? ['upload', 'upload', 'first page', 'second page', 'delete oldest owned', 'delete next owned', 'upload', 'upload']
    : ['upload', 'first page', 'second page', 'delete oldest owned', 'upload'];
  assert.deepEqual(filesQuota.operations, expected);
  const sources = blocks => blocks.filter(block => block.type === 'image').map(block => {
    assert.equal(block.source.type, 'file');
    return block.source.file_id;
  });
  assert.deepEqual(sources(imageRequests[0]).sort(), filesQuota.uploads.map(upload => upload.id).sort());
  await rpc(4, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  launch();
  await rpc(5, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
  await rpc(6, 'session/resume', scope);
  await rpc(7, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'Keep the previous image.' }] });
  await rpc(8, 'session/wait', scope);
  assert.deepEqual(sources(imageRequests[1]), sources(imageRequests[0]));
  assert.deepEqual(filesQuota.operations, expected);
  await rpc(9, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, operations: filesQuota.operations, reuseAfterRestart: true }));
}

async function runDoubleImageOffload(rpc, received) {
  const scope = { sessionId: 'offload-both-budgets' };
  const contentBlocks = Array.from({ length: 5 }, (_, index) => imageBlock(png, 'image/png', `fixture-${index}.png`));
  const receipt = await rpc(2, 'session/prompt', { ...scope, contentBlocks });
  await rpc(3, 'session/wait', scope);
  const events = received.flatMap(frame => frame.params?.event ?? []);
  const user = events.find(event => event.type === 'user/message' && event.data.id === receipt.messageId);
  const trace = events.filter(event => ['step/start', 'request/header', 'assistant/attempt', 'image/offload', 'assistant/message', 'step/end',
    'llm/retry', 'llm/retry-started'].includes(event.type));
  assert.deepEqual(trace.map(event => event.type), ['step/start', 'request/header', 'assistant/attempt', 'image/offload',
    'request/header', 'assistant/attempt', 'image/offload', 'request/header', 'assistant/message', 'step/end']);
  assert.deepEqual(trace.filter(event => event.type === 'request/header').map(event => event.data.reason), ['initial', 'series', 'series']);
  const attempts = trace.filter(event => event.type === 'assistant/attempt');
  for (const [index, expected] of [expectedImageBudgetFailure('raw', 2), expectedImageBudgetFailure('base64', 1)].entries()) {
    const attempt = attempts[index];
    const [record] = attempt.data.stream;
    assert.equal(attempt.surfaceOp, undefined);
    assert.ok(Number.isSafeInteger(record.time) && record.time > 0);
    assert.deepEqual(attempt.data, { turn: 1, step: 1, stream: [{ type: 'chunk', time: record.time,
      chunk: { type: 'finish', reason: { kind: 'error', failure: expected } } }] });
  }
  assert.deepEqual(events.filter(event => event.type === 'image/offload').map(event => event.data), [
    { targets: [{ seq: user.seq, imageIndexes: [0, 1] }] }, { targets: [{ seq: user.seq, imageIndexes: [2] }] },
  ]);
  assert.equal(fileAttempts, 2);
  assert.equal(imageRequests.length, 1);
  assert.equal(imageRequests[0].filter(block => block.type === 'image' && block.source.type === 'base64').length, 2);
  await rpc(4, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, failures: attempts.map(event => event.data.stream[0].chunk.reason.failure.offloadImages),
    attemptsInSameStep: true, fileAttempts, messages: imageRequests.length }));
}

const manualCompactionPatch = `- insert:
    - id: commands
      name: '@deepseek-ai/dsh-commands'
    - id: command-compact
      name: '@deepseek-ai/dsh-command-compact'
- id: compaction-basic
  config:
    auto: false
- id: session-log-deepseek
  disabled: true
`;

async function runImageOffloadSummary(rpc, received) {
  const scope = { sessionId: 'offload-summary' };
  await rpc(2, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: historicPrompt },
    imageBlock(png, 'image/png', 'old.png'), imageBlock(png, 'image/png', 'new.png'),
  ] });
  await rpc(3, 'session/wait', scope);
  const user = received.find(frame => frame.params?.event?.type === 'user/message').params.event;
  await rpc(4, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'retain this tail' }] });
  await rpc(5, 'session/wait', scope);
  assert.equal(imageRequests.length, 2);
  await rpc(6, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  await writeFile(imagesOffloadPatch, manualCompactionPatch + `- id: llm-deepseek
  config:
    maxInlineRequestImageBytes: ${png.length}
    inlineImageOffloadByteQuantum: 1
`);
  launch();
  await rpc(7, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
  await rpc(8, 'session/resume', scope);
  const start = received.length;
  const command = await rpc(9, 'session/query', { ...scope, contentBlocks: [{ type: 'text', text: '/compact' }] });
  assert.equal(command.execution.result.kind, 'success');
  const relevant = received.slice(start).flatMap(frame => frame.params?.event ?? []).filter(event =>
    event.type.startsWith('compaction/') || event.type === 'image/offload' || event.type === 'assistant/attempt');
  assert.deepEqual(relevant.map(event => event.type), ['compaction/start', 'image/offload', 'compaction/summary', 'compaction/end']);
  assert.deepEqual(relevant[1].data, { targets: [{ seq: user.seq, imageIndexes: [0] }] });
  assert.equal(imageRequests.length, 3);
  assert.equal(imageRequests[2].filter(block => block.type === 'image' && block.source.type === 'base64').length, 1);
  await rpc(10, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, compactionTrace: relevant.map(event => event.type), imagesSent: 1 }));
}

async function runReadImage(rpc, received) {
  const sessionId = 'image-reader';
  const selected = join(await realpath(workspace), 'selected');
  await rpc(2, 'session/working-directory/set', { sessionId, path: 'selected' });
  await rpc(3, 'session/prompt', { sessionId, contentBlocks: [{ type: 'text', text: 'read fixture images' }] });
  await rpc(4, 'session/wait', { sessionId });
  const results = received.flatMap(frame => frame.params?.event?.type === 'tool/result' ? [frame.params.event] : []);
  assert.deepEqual(results.map(result => result.data.message.toolCallId), ['read-image-0', 'read-image-1']);
  const [{ data: success }, { data: missing }] = results;
  assert.deepEqual(success.meta, { path: join(selected, 'fixture-image') });
  const [text, image] = success.message.content;
  assert.match(text.text, /<type>image<\/type>/);
  assert.equal(image.attachment.attachmentId, imageID(png));
  assert.equal(image.attachment.name, 'fixture-image');
  assert.equal(missing.message.isError, true);
  assert.equal(missing.error.code, 'FS_NOT_FOUND');
  const wire = imageRequests[1].filter(block => block.type === 'tool_result');
  assert.deepEqual(wire.map(block => block.tool_use_id), ['read-image-0', 'read-image-1']);
  assert.deepEqual(wire[0].content.filter(block => block.type === 'image').map(block => block.source.data), [png]);
  assert.equal(wire[0].is_error, false);
  assert.equal(wire[1].is_error, true);
  const normalizedPath = wire[0].content.some(block => block.text?.includes('Normalized copy (read-only;'));
  await rpc(5, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, toolResults: results.length, imageNestedInToolResult: true, normalizedPath,
    resultMetaPath: true, errorCode: missing.error.code }));
}

async function runHeaders(rpc, received) {
  const sessionId = 'header-fixture';
  const scope = { sessionId };
  const events = (type) => received.flatMap(frame => frame.params?.event?.type === type ? [frame.params.event] : []);
  await rpc(2, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: historicPrompt }] });
  await rpc(3, 'session/wait', scope);
  await rpc(4, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'preserve this tail' }] });
  await rpc(5, 'session/wait', scope);
  assert.deepEqual(events('request/header').map(event => event.data.reason), ['initial']);
  const command = await rpc(6, 'session/query', { ...scope, contentBlocks: [{ type: 'text', text: '/compact' }] });
  assert.equal(command.execution.result.kind, 'success');
  assert.deepEqual(events('request/header').map(event => event.data.reason), ['initial']);
  await rpc(7, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'after compaction' }] });
  await rpc(8, 'session/wait', scope);
  assert.deepEqual(events('request/header').map(event => event.data.reason), ['initial', 'series']);
  await rpc(9, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  launch();
  await rpc(10, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
  await rpc(11, 'session/resume', scope);
  await rpc(12, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'after resume' }] });
  await rpc(13, 'session/wait', scope);
  const headers = events('request/header').map(event => event.data);
  assert.deepEqual(headers.map(data => data.reason), ['initial', 'series', 'resume']);
  assert.equal(headers[0].header.config.reasoningEffort, 'low');
  assert.equal(headers[0].header.config.maxTokens, 1536);
  assert.ok(headers[0].header.tools.some(tool => tool.name === 'read_image'));
  assert.deepEqual(headers[2].header.config, {
    provider: 'deepseek-official', model, reasoningEffort: 'low', maxTokens: 256000,
  });
  assert.deepEqual(headers[2].header.adapterDefaults, { maxTokens: true });
  assert.deepEqual(events('request/context').map(event => event.data),
    [{ provider: 'deepseek-official', model, contextWindow: 1048576 }]);
  assert.deepEqual(controls, [1536, 1536, 1536, 256000].map(maxTokens => ({maxTokens, effort:'low', thinking:'enabled'})));
  const fresh = { sessionId: 'new-after-restart' };
  await rpc(15, 'session/prompt', { ...fresh, contentBlocks: [{ type: 'text', text: 'fresh route defaults' }] });
  await rpc(16, 'session/wait', fresh);
  const defaults = events('request/header').at(-1).data;
  assert.equal(defaults.reason, 'initial');
  assert.deepEqual(defaults.header.adapterDefaults, { reasoningEffort: true, maxTokens: true });
  assert.deepEqual(controls.at(-1), { maxTokens: 256000, effort: 'high', thinking: 'enabled' });
  await rpc(14, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, reasons: headers.map(data => data.reason), inheritedReasoning: 'low',
    resolvedMaxTokens: headers[2].header.config.maxTokens, contextRecords: 1 }));
}

async function runSystemPrompt(rpc, received) {
  const scope = { sessionId: 'system-fixture' };
  const events = type => received.flatMap(frame => frame.params?.sessionId === scope.sessionId &&
      frame.params.event?.type === type ? [frame.params.event] : []);
  const text = text => ({ type: 'text', text });
  const prompt = (id, value) => rpc(id, 'session/prompt', { ...scope, contentBlocks: [text(value)] });
  const a = 'synthetic instruction A', b = 'synthetic instruction B';
  const notice = 'The following replaces the earlier instructions from deployment:persona-prefix.';
  await prompt(2, historicPrompt);
  await rpc(3, 'session/wait', scope);
  await prompt(4, 'retain this tail');
  await rpc(5, 'session/wait', scope);
  const [head] = events('system/message');
  assert.equal(events('system/message').length, 1);
  assert.equal(head.surfaceOp, 'append');
  assert.deepEqual(head.data.message.content, [text(a)]);
  assert.deepEqual(head.data.message.source, { kind: 'system-prompt', sections: [{
    name: 'deployment:persona-prefix', order: 0, state: 'active', contentIndex: 0,
  }] });
  assert.equal(systemRequests[0].system, a);
  await rpc(6, 'shutdown');
  assert.deepEqual(await closed, [0, null]);

  personaForLaunch = b;
  launch();
  await rpc(7, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
  await rpc(8, 'session/resume', scope);
  await prompt(9, 'new persona');
  await rpc(10, 'session/wait', scope);
  const delta = events('system/message').at(-1);
  assert.equal(events('system/message').length, 2);
  assert.deepEqual(delta.data.message.content, [text(notice), text(b)]);
  assert.deepEqual(delta.data.message.source.sections[0].noticeIndex, [0]);
  assert.deepEqual(systemRequests[2], { system: a, updates: [{ role: 'system', content: [text(notice + '\n\n' + b)] }], lastRole: 'system' });
  await rpc(11, 'shutdown');
  assert.deepEqual(await closed, [0, null]);

  launch();
  await rpc(12, 'initialize', { cwd: workspace, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
  await rpc(13, 'session/resume', scope);
  await prompt(14, 'same persona on Pro');
  await rpc(15, 'session/wait', scope);
  assert.equal(events('system/message').length, 2);
  assert.deepEqual(systemRequests[3], { system: [a, notice, b].join('\n\n'), updates: [], lastRole: 'user' });
  const compaction = await rpc(16, 'session/query', { ...scope, contentBlocks: [text('/compact')] });
  assert.equal(compaction.execution.result.kind, 'success');
  assert.ok(!events('compaction/summary').at(-1).data.shadowedSeqs.includes(head.seq));
  await prompt(17, 'after compaction');
  await rpc(18, 'session/wait', scope);
  const rebuilt = events('system/message').at(-1);
  assert.equal(rebuilt.data.message.source.reset, true);
  assert.deepEqual(rebuilt.surfaceOp, { op: 'replace', startSeq: head.seq, endSeq: head.seq });
  assert.equal(systemRequests.at(-1).system, b);
  await rpc(19, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, initial: true, flashInHistory: true, proTopLevel: true, protectedHeadAndRebuilt: true }));
}

const writeToolUpdatePatch = enabled => writeFile(toolPatch, `- id: tool-fs
  config:
    readImage: ${enabled}
- id: session-log-deepseek
  disabled: true
`);

async function runToolUpdates(rpc, received) {
  const scope = { sessionId: 'tool-update-fixture' };
  const events = type => received.flatMap(frame => frame.params?.sessionId === scope.sessionId &&
    frame.params.event?.type === type ? [frame.params.event] : []);
  let id = 1;
  const step = async (text, resumeModel) => {
    if (resumeModel) {
      launch();
      await rpc(++id, 'initialize', { cwd: workspace, provider: 'deepseek-official', model: resumeModel });
      await rpc(++id, 'session/resume', scope);
    }
    await rpc(++id, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text }] });
    await rpc(++id, 'session/wait', scope);
    await rpc(++id, 'shutdown');
    assert.deepEqual(await closed, [0, null]);
    return toolUpdateRequests.at(-1);
  };
  const imageTool = request => request.tools.find(tool => tool.name === 'read_image');
  const updates = request => request.messages.filter(message => message.role === 'system');
  const baseline = await step('before registering image reader');
  assert.ok(baseline.tools.length > 0);
  assert.equal(imageTool(baseline), undefined);
  assert.deepEqual(events('developer/message'), []);

  await writeToolUpdatePatch(true);
  const flash = await step('after registering image reader', model);
  const [added] = events('developer/message');
  const header = events('request/header').at(-1);
  assert.equal(header.data.reason, 'resume');
  assert.equal(added.data.headerSeq, header.seq);
  assert.equal(added.data.message.source.kind, 'tool-registry');
  assert.deepEqual(added.data.message.content, [{ type: 'tool-addition', toolName: 'read_image' }]);
  assert.equal(imageTool(flash)?.defer_loading, true);
  assert.equal(flash.beta, 'mid-conversation-tool-changes-2026-07-01');
  assert.deepEqual(flash.messages.slice(-2).map(message => message.role), ['user', 'system']);
  assert.deepEqual(updates(flash), [{ role: 'system', content: [
    { type: 'tool_addition', tool: { type: 'tool_reference', name: 'read_image' } },
  ] }]);

  const pro = await step('same registry on Pro', 'deepseek-v4-pro');
  assert.equal(events('developer/message').length, 1);
  assert.ok(imageTool(pro));
  assert.equal(imageTool(pro).defer_loading, undefined);
  assert.equal(pro.beta, undefined);
  assert.deepEqual(updates(pro), []);

  await writeToolUpdatePatch(false);
  const removed = await step('after removing image reader', model);
  assert.deepEqual(events('developer/message').at(-1).data.message.content, [{ type: 'tool-removal', toolName: 'read_image' }]);
  assert.equal(events('developer/message').at(-1).data.headerSeq, undefined);
  assert.equal(imageTool(removed), undefined);
  assert.equal(removed.beta, undefined);
  assert.deepEqual(updates(removed), []);
  assert.equal(toolUpdateRequests.length, 4);
  console.log(JSON.stringify({ version, mode, additionWithHeader: true, flashDeferred: true, proImmediate: true, removalRebased: true }));
}

async function runTurnUsage(rpc, received) {
  const fromDSH = createRequire(await realpath(bin));
  const clientModule = fromDSH.resolve('@deepseek-ai/dsh-token-meter/client');
  const { deriveTurnTokenUsage } = await import(pathToFileURL(clientModule));
  for (const { name, events, usage } of turnUsageCases) {
    const numbered = events.map((event, i) => ({ ...event, seq: i + 1, time: i + 1 }));
    assert.deepEqual(deriveTurnTokenUsage(numbered), usage, name);
  }
  const scope = { sessionId: 'usage-turns' };
  let rpcId = 1;
  for (const text of turnUsagePrompts) {
    await rpc(++rpcId, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text }] });
    await rpc(++rpcId, 'session/wait', scope);
  }
  const events = received.filter(frame => frame.params?.sessionId === scope.sessionId).flatMap(frame => frame.params.event ?? []);
  const starts = events.filter(event => event.type === 'turn/start');
  const ends = events.filter(event => event.type === 'turn/end');
  assert.equal(starts.length, 4);
  assert.deepEqual(ends.map(event => event.data.reason.kind), ['completed', 'completed', 'error', 'completed']);
  assert.equal(requests.length, 6);
  assert.equal(events.filter(event => event.type === 'tool/result').length, 1);
  assert.equal(events.filter(event => event.type === 'llm/retry-started').length, 1);
  const totals = starts.map((event, index) => deriveTurnTokenUsage(events.filter(record =>
    record.seq >= event.seq && record.seq <= ends[index].seq)));
  assert.deepEqual(totals, [nativeTurnUsage.tool, undefined, nativeTurnUsage.refusal, nativeTurnUsage.final]);
  await rpc(++rpcId, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, boundaryCases: turnUsageCases.length,
    totals: totals.map(usage => usage?.totalTokens ?? null), requests: requests.length }));
}

async function runSessionUsage(rpc, received) {
  const fromDSH = createRequire(await realpath(bin));
  const tokenMeterDir = dirname(fromDSH.resolve('@deepseek-ai/dsh-token-meter/client'));
  const { tokenUsageProjectionDefinition: projection } = await import(pathToFileURL(join(tokenMeterDir, 'usage-projection.js')));
  assert.equal(projection.stateVersion, 2);
  let seed = projection.init();
  for (const [i, [event, expected]] of sessionUsageSteps.entries()) {
    seed = projection.apply(seed, { ...event, seq: i + 1, time: i + 1 });
    assert.ok(projection.stateSchema.safeParse(seed).success);
    assert.deepEqual(projection.wire.view(seed), expected, event.type);
  }
  const invalid = inputTokens => projection.apply(seed, { type: 'assistant/message', seq: 999, time: 999,
    data: { turn: 3, step: 1, usage: { inputTokens, outputTokens: 0 } } });
  assert.equal(projection.stateSchema.safeParse(invalid(-1)).success, false);
  assert.equal(projection.stateSchema.safeParse(invalid(Number.MAX_SAFE_INTEGER)).success, false);
  const scope = { sessionId: 'usage-session' };
  const events = () => received.filter(frame => frame.params?.sessionId === scope.sessionId).flatMap(frame => frame.params.event ?? []);
  const totals = () => projection.wire.view(events().reduce(projection.apply, projection.init()));
  let id = 1;
  const prompt = text => rpc(++id, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text }] });
  try {
    await prompt(turnUsagePrompts[0]);
    await Promise.race([sessionUsageArrived.promise, delay(5000).then(() => assert.fail('tool followup missing'))]);
    await rpc(++id, 'session/working-directory/get', scope);
    assert.ok(!events().some(event => event.type === 'turn/end'));
    assert.deepEqual(totals(), usageBuckets(7, 3, 2));
  } finally { sessionUsageRelease.resolve(); }
  await rpc(++id, 'session/wait', scope);
  assert.deepEqual(totals(), usageBuckets(18, 8, 2));
  for (const text of turnUsagePrompts.slice(1)) {
    await prompt(text);
    await rpc(++id, 'session/wait', scope);
  }
  assert.equal(requests.length, 6);
  assert.deepEqual(totals(), usageBuckets(47, 21, 4));
  await rpc(++id, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, stateVersion: projection.stateVersion, boundaryCases: sessionUsageSteps.length,
    active: usageBuckets(7, 3, 2), final: totals(), requests: requests.length }));
}

async function runPersistentBash(rpc, received) {
  const fixtures = bashFixtures[mode];
  const patched = bashStartupScenario || bashDisposalScenario?.startup || bashOutputPatch
    || (bashReadinessScenario && !bashReadinessScenario.active)
    || ['persistent-bash-limits', 'persistent-bash-interrupt', 'persistent-bash-backpressure'].includes(mode);
  const toolTokens = bashTerminalScenario?.toolTokens ?? (patched ? patchedToolTokens : nativeToolTokens);
  let id = 1;
  for (const item of fixtures) {
    const sessionId = item.sessionId ?? 'bash-fixture';
    await rpc(++id, 'session/prompt', { sessionId, contentBlocks: [{ type: 'text', text: item.prompt }] });
    try {
      await rpc(++id, 'session/wait', { sessionId });
    } catch (error) {
      throw new Error(`Original Bash case ${item.prompt} stopped after ${requests.length} HTTP requests`, { cause: error });
    }
    const result = bashResults.get(item.prompt);
    assert.ok(result, item.prompt);
    const output = bashFixtureOutput(item, typeof result.content === 'string' ? result.content : result.content.map(block => block.text).join(''));
    const expected = bashResult(item);
    const digest = value => createHash('sha256').update(value).digest('hex');
    assert.equal(expected.length > 4096 ? digest(output) : output, expected.length > 4096 ? digest(expected) : expected, item.prompt);
    assert.equal(result.is_error ?? false, item.isError ?? false, item.prompt);
    if (bashStartupScenario || bashDisposalScenario || bashReadinessScenario) assertBashStartup(received.findLast(frame => frame.params?.event?.type === 'tool/result').params.event, item);
    if (bashDisposalScenario?.startup && item === fixtures[0]) assertBashDisposal(bashDisposalAtResult, bashDisposalScenario);
    if (bashReadinessScenario && item === fixtures[0]) assertBashReadiness(bashReadinessAtResult, bashReadinessScenario);
  }
  const header = received.find(frame => frame.params?.event?.type === 'request/header').params.event.data.header;
  assert.equal(4 + Math.ceil(JSON.stringify(header.tools).length / 4), toolTokens);
  assert.equal(requests.length, fixtures.length * 2);
  if (bashDisposalScenario && !bashDisposalScenario.startup) await waitForBashDisposalPrograms(workspace);
  await rpc(++id, 'shutdown');
  if (bashDisposalScenario && !bashDisposalScenario.startup) assertBashDisposal(await observeBashDisposal(workspace), bashDisposalScenario);
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, cases: fixtures.length, toolTokens, requests: requests.length }));
}

async function runPersistentBashClose(rpc) {
  await rpc(2, 'session/prompt', { sessionId: 'bash-fixture', contentBlocks: [{ type: 'text', text: bashShutdownCase.prompt }] });
  await waitForBashForeground(workspace);
  const sessions = join(runtime, 'sessions');
  const check = async () => {
    const logs = (await readdir(sessions, { recursive: true })).filter(path => path.endsWith('.jsonl'));
    assert.equal(logs.length, 1);
    await assertBashShutdown(workspace, join(sessions, logs[0]), requests);
  };
  if (mode === 'persistent-bash-shutdown') {
    await rpc(3, 'shutdown');
    await check();
  } else child.stdin.end();
  assert.deepEqual(await closed, [0, null]);
  if (mode === 'persistent-bash-eof') await check();
  console.log(JSON.stringify({ version, mode, signal: 'SIGINT', toolError: 'ABORTED', turn: 'aborted', requests: requests.length }));
}

async function runRequestMeasurements(fromDSH) {
  const load = name => import(pathToFileURL(fromDSH.resolve(name)));
  const [{ Context }, { Session }, { assembleAssistantStream }, { default: Registry }, { default: TokenMeter }] = await Promise.all([
    '@deepseek-ai/cordis', '@deepseek-ai/dsh-session', '@deepseek-ai/dsh-llm', '@deepseek-ai/dsh-session-projection', '@deepseek-ai/dsh-token-meter',
  ].map(load));
  const context = new Context();
  new Registry(context);
  const meter = new TokenMeter(context);
  const fixtures = await requestMeasurements();
  for (const [i, fixture] of fixtures.entries()) {
    const session = Session.create('request-measure-' + i);
    for (const { type, data, surfaceOp } of measurementEvents(fixture)) session.append(type, data, surfaceOp ? { surfaceOp } : undefined);
    const assembled = assembleAssistantStream(fixture.stream).blocks();
    assert.equal(assembled.length ? meter.estimateMessage({ role: 'assistant', content: assembled }) : 0, fixture.streamTokens, fixture.name);
    const measurement = meter.measure(session);
    assert.equal(measurement.surfaceTokens, fixture.surfaceTokens, fixture.name);
    assert.equal(measurement.totalTokens, fixture.totalTokens, fixture.name);
    const override = meter.measure(session, { config: { ...measurementHeader.config, maxTokens: 1024 } });
    assert.equal(override.baseline.kind, 'estimated', fixture.name);
    assert.equal(override.surfaceDeltaTokens, 0, fixture.name);
    assert.equal(override.totalTokens, fixture.surfaceTokens, fixture.name);
  }
  return { fixtures: fixtures.length, totals: fixtures.map(fixture => fixture.totalTokens) };
}

async function runContextPressure(rpc, received) {
  const fromDSH = createRequire(await realpath(bin));
  const requestMeasurement = await runRequestMeasurements(fromDSH);
  const moduleDir = dirname(fromDSH.resolve('@deepseek-ai/dsh-token-meter/client'));
  const { contextPressureProjectionDefinition: projection } = await import(pathToFileURL(join(moduleDir, 'usage-projection.js')));
  const { contextBreakdownProjectionDefinition: breakdown } = await import(pathToFileURL(join(moduleDir, 'breakdown-projection.js')));
  const { estimateMessage, estimateToolsTokens } = await import(pathToFileURL(join(moduleDir, 'estimate.js')));
  assert.equal(projection.stateVersion, 6);
  const numberEvent = (event, index) => ({ ...event, seq: index + 1, time: index + 1 });
  for (const steps of [pressureProjectionSteps, pressureStructureSteps]) {
    let state = projection.init();
    for (const [index, [event, expected]] of steps.entries()) {
      state = projection.apply(state, numberEvent(event, index));
      assert.ok(projection.stateSchema.safeParse(state).success);
      assert.deepEqual(projection.wire.view(state), expected, event.type);
    }
  }
  const mismatch = [...pressureProjectionSteps.map(([event]) => event), ...pressureMismatchRows].map(numberEvent);
  assert.throws(() => mismatch.reduce(projection.apply, projection.init()), /no adjacent shadow price/);
  assert.equal(breakdown.stateVersion, 7);
  let breakdownState = breakdown.init();
  assert.deepEqual(breakdown.wire.view(breakdownState), breakdownView(0, 0, 0));
  for (const [index, [event, expected]] of breakdownProjectionSteps.entries()) {
    breakdownState = breakdown.apply(breakdownState, numberEvent(event, index));
    assert.ok(breakdown.stateSchema.safeParse(breakdownState).success);
    assert.deepEqual(breakdown.wire.view(breakdownState), expected, event.type);
  }
  for (const tail of breakdownInvalidReplacements) {
    const numbered = tail.map((event, index) => numberEvent(event, breakdownProjectionSteps.length + index));
    assert.throws(() => numbered.reduce(breakdown.apply, breakdownState), /no adjacent shadow price|system message in place of a metered range/);
  }
  let repeatedBreakdown = breakdown.init();
  let repeatedPressure = projection.init();
  for (const [index, [event, messageTokens, projectedTokens]] of repeatedCompactionSteps.entries()) {
    const numbered = numberEvent(event, index);
    repeatedBreakdown = breakdown.apply(repeatedBreakdown, numbered);
    repeatedPressure = projection.apply(repeatedPressure, numbered);
    assert.deepEqual(breakdown.wire.view(repeatedBreakdown), breakdownView(0, 0, messageTokens));
    const pressure = projectedTokens === undefined ? {} : { pressureTokens: 100, projectedTokens };
    assert.deepEqual(projection.wire.view(repeatedPressure), pressure);
  }
  const scope = { sessionId: 'context-pressure' };
  let id = 1;
  const send = async contentBlocks => {
    await rpc(++id, 'session/prompt', { ...scope, contentBlocks });
    await rpc(++id, 'session/wait', scope);
  };
  const text = value => ({ type: 'text', text: value });
  const events = () => received.filter(frame => frame.params?.sessionId === scope.sessionId).flatMap(frame => frame.params.event ?? []);
  const view = () => projection.wire.view(events().reduce(projection.apply, projection.init()));
  const composition = () => breakdown.wire.view(events().reduce(breakdown.apply, breakdown.init()));
  await send([imageBlock(png, 'image/png', '<&>-🧪.png'), text(pressureSeed)]);
  await send([text(pressureTailPrompt)]);
  const before = view();
  assert.deepEqual(before, { pressureTokens: 1600, projectedTokens: 1611, contextWindow: 1048576 });
  const beforeBreakdown = composition();
  assert.equal(beforeBreakdown.toolsTokens, estimateToolsTokens(events().findLast(event => event.type === 'request/header').data.header));
  assert.ok(beforeBreakdown.toolsTokens > 0);
  const compact = await rpc(++id, 'session/query', { ...scope, contentBlocks: [text('/compact')] });
  assert.equal(compact.execution.result.kind, 'success');
  const trace = events();
  const summary = trace.find(event => event.type === 'compaction/summary');
  const replacement = trace.find(event => event.seq === summary.seq + 1);
  const expected = trace.filter(event => summary.data.shadowedSeqs.includes(event.seq))
    .reduce((total, event) => total + estimateMessage(event.type === 'user/message' ? event.data : event.data.message), 0);
  assert.equal(summary.data.shadowedTokenCount, expected);
  const after = view();
  assert.deepEqual(after, { ...before, projectedTokens: Math.max(0, 1611 + estimateMessage(replacement.data) - expected) });
  assert.ok(after.projectedTokens < before.projectedTokens);
  const afterBreakdown = composition();
  assert.deepEqual(afterBreakdown, { ...beforeBreakdown, messageTokens: beforeBreakdown.messageTokens + estimateMessage(replacement.data) - expected });
  await rpc(++id, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, stateVersion: projection.stateVersion, fixtures: pressureProjectionSteps.length + pressureStructureSteps.length,
    before, after, shadowedTokenCount: expected, requestMeasurement, breakdown: { stateVersion: breakdown.stateVersion,
      fixtures: breakdownProjectionSteps.length, repeatedCompaction: repeatedCompactionSteps.length,
      rejected: breakdownInvalidReplacements.length, before: beforeBreakdown, after: afterBreakdown } }));
}

async function runUsage(rpc, received) {
  let id = 1;
  for (const [reason, expected] of [['end_turn', 'completed'], ['max_tokens', 'max-tokens']]) {
    const scope = { sessionId: `usage-${reason.replace('_', '-')}` };
    await rpc(++id, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: reason }] });
    await rpc(++id, 'session/wait', scope);
    const events = received.filter(frame => frame.params?.sessionId === scope.sessionId)
      .flatMap(frame => frame.params.event ? [frame.params.event] : []);
    const assistant = events.find(event => event.type === 'assistant/message')?.data;
    assert.deepEqual(assistant.usage, expectedUsage);
    const content = [{ type: 'text', text: 'synthetic text' }];
    if (reason === 'max_tokens') content.unshift({ type: 'reasoning', text: 'first thought' });
    assert.deepEqual(assistant.message.content, content);
    assert.equal(assistant.message.source.replayState.blocks.length, content.length);
    const textRun = assistant.stream.find(record => record.type === 'text-chunks');
    assert.deepEqual(textRun.texts, ['synthetic ', 'text']);
    assert.equal(textRun.dt.length, 1);
    assert.ok(Number.isSafeInteger(textRun.time0) && Number.isSafeInteger(textRun.dt[0]));
    assert.deepEqual(assistant.stream.find(record => record.chunk?.type === 'usage')?.chunk.usage, expectedUsage);
    if (reason === 'max_tokens') {
      assert.deepEqual(assistant.stream.find(record => record.type === 'reasoning-chunks').texts, ['first ', 'thought']);
      assert.deepEqual(assistant.stream.filter(record => record.type === 'tool-call-chunks').map(record => [record.index, record.name, record.args]), [
        [2, 'catalog_total', ['']], [3, 'catalog_total', ['']], [3, undefined, ['{"quantity":']],
      ]);
      assert.equal(assistant.stream.at(-1).chunk.replayState.blocks.length, 4);
    }
    assert.ok(!events.some(event => event.type === 'tool/call'));
    assert.equal(events.find(event => event.type === 'turn/end')?.data.reason.kind, expected);
  }
  const invalid = { sessionId: 'usage-invalid' };
  await rpc(++id, 'session/prompt', { ...invalid, contentBlocks: [{ type: 'text', text: 'invalid-usage' }] });
  await rpc(++id, 'session/wait', invalid);
  const failed = received.filter(frame => frame.params?.sessionId === invalid.sessionId).flatMap(frame => frame.params.event ?? []);
  assert.equal(failed.some(event => event.type === 'assistant/message'), false);
  const attempt = failed.find(event => event.type === 'assistant/attempt');
  assert.ok(attempt);
  assert.equal(attempt.surfaceOp, undefined);
  assert.deepEqual(attempt.data.stream.find(record => record.type === 'text-chunks')?.texts, ['synthetic ', 'text']);
  const reason = failed.find(event => event.type === 'turn/end')?.data.reason;
  assert.equal(reason?.kind, 'error');
  assert.equal(reason.error.code, 'MALFORMED_RESPONSE');
  assert.equal(reason.error.message, 'DeepSeek Messages stream: invalid output_tokens');
  const refusal = { sessionId: 'usage-refusal' };
  await rpc(++id, 'session/prompt', { ...refusal, contentBlocks: [{ type: 'text', text: 'refusal' }] });
  await rpc(++id, 'session/wait', refusal);
  const refused = received.filter(frame => frame.params?.sessionId === refusal.sessionId).flatMap(frame => frame.params.event ?? []);
  assert.ok(!refused.some(event => event.type === 'assistant/message'));
  assert.equal(refused.find(event => event.type === 'turn/end').data.reason.error.code, 'CONTENT_REFUSED');
  const refusedAttempt = refused.find(event => event.type === 'assistant/attempt');
  assert.equal(refusedAttempt.surfaceOp, undefined);
  assert.deepEqual(refusedAttempt.data.stream.find(record => record.chunk?.type === 'usage')?.chunk.usage, expectedUsage);
  const lost = { sessionId: 'usage-stream-closed' };
  await rpc(++id, 'session/prompt', { ...lost, contentBlocks: [{ type: 'text', text: 'stream-closed' }] });
  await rpc(++id, 'session/wait', lost);
  const interrupted = received.filter(frame => frame.params?.sessionId === lost.sessionId).flatMap(frame => frame.params.event ?? []);
  assert.ok(!interrupted.some(event => event.type === 'assistant/message'));
  const closedAttempt = interrupted.find(event => event.type === 'assistant/attempt');
  assert.equal(closedAttempt.data.stream.at(-1).chunk.reason.failure.code, 'STREAM_CLOSED');
  assert.equal(interrupted.find(event => event.type === 'turn/end').data.reason.error.code, 'STREAM_CLOSED');
  assert.deepEqual(usageRequests, ['end_turn', 'max_tokens', 'invalid-usage', 'refusal', 'stream-closed']);
  const compact = { sessionId: 'usage-compaction' };
  for (const text of [historicPrompt, 'retain the last short turn']) {
    await rpc(++id, 'session/prompt', { ...compact, contentBlocks: [{ type: 'text', text }] });
    await rpc(++id, 'session/wait', compact);
  }
  const events = () => received.filter(frame => frame.params?.sessionId === compact.sessionId).flatMap(frame => frame.params.event ?? []);
  const query = () => rpc(++id, 'session/query', { ...compact, contentBlocks: [{ type: 'text', text: '/compact' }] });
  assert.equal((await query()).execution.result.kind, 'error');
  assert.ok(!events().some(event => event.type === 'compaction/summary'));
  assert.match(events().findLast(event => event.type === 'compaction/end').data.error, /truncated at the token cap/);
  assert.equal((await query()).execution.result.kind, 'success');
  assert.deepEqual(events().find(event => event.type === 'compaction/summary').data.usage, expectedUsage);
  assert.equal(summaryUsageAttempts, 2);
  const stopping = { sessionId: 'usage-shutdown' };
  await rpc(++id, 'session/prompt', { ...stopping, contentBlocks: [{ type: 'text', text: 'shutdown with delivered assistant fragments' }] });
  await interruptedPrefixSent.promise;
  await delay(125);
  await rpc(++id, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  const sessions = join(runtime, 'sessions');
  let prefix;
  for (const name of (await readdir(sessions, { recursive: true })).filter(name => name.endsWith('.jsonl'))) {
    const log = (await readFile(join(sessions, name), 'utf8')).trimEnd().split('\n').map(JSON.parse);
    const found = log.find(event => event.type === 'assistant/message' && event.data.interrupted === true);
    if (found) {
      assert.ok(!log.some(event => event.type === 'tool/call'));
      prefix = found;
    }
  }
  assert.deepEqual(prefix?.data.message.content, [{ type: 'reasoning', text: 'first thought' }, { type: 'text', text: 'keep this prefix' }]);
  assert.ok(prefix.data.stream.some(record => record.type === 'tool-call-chunks'));
  console.log(JSON.stringify({ version, mode, cumulativeUsage: true, cacheIncluded: true, maxTokensReason: 'max-tokens', discardedToolCalls: true, invalidUsage: reason.error.code, summaryUsage: true, durableTextFragments: true, failedAttemptStream: true, refusedAttemptUsage: true, packedToolDeltas: true, streamClosedAttempt: true, interruptedPrefix: true }));
}

async function runProviderErrors(rpc, received) {
  let id = 1;
  for (const [input, code, status, delayMs] of [['retry-once', 'RATE_LIMIT', 429, 35], ['auth-error', 'AUTH', 401], ['retry-after-too-long', 'RATE_LIMIT', 429, 30000]]) {
    const scope = { sessionId: `failure-${input}` };
    await rpc(++id, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: input }] });
    await rpc(++id, 'session/wait', scope);
    const events = received.filter(frame => frame.params?.sessionId === scope.sessionId).flatMap(frame => frame.params.event ?? []);
    const failed = events.find(event => event.type === 'assistant/attempt');
    const failure = failed.data.stream.at(-1).chunk.reason.failure;
    assert.equal(failure.code, code);
    assert.equal(failure.status, status);
    assert.equal(failure.providerRetryAfterMs, delayMs);
    assert.equal(events.filter(event => event.type === 'step/start').length, 1);
    const attempts = providerErrorRequests.get(input);
    const retry = events.find(event => event.type === 'llm/retry');
    const terminal = events.find(event => event.type === 'turn/end').data.reason;
    if (input === 'retry-once') {
      assert.equal(retry.data.delayMs, delayMs);
      assert.equal(retry.data.retry, 1);
      assert.equal(retry.data.maxRetries, 5);
      const started = events.find(event => event.type === 'llm/retry-started');
      assert.equal(started.data.retryId, retry.data.retryId);
      assert.ok(failed.seq < retry.seq && retry.seq < started.seq && started.seq < events.find(event => event.type === 'assistant/message').seq);
      assert.equal(attempts.length, 2);
      assert.equal(attempts[0].inputDigest, attempts[1].inputDigest);
      assert.ok(Number.isSafeInteger(attempts[0].logThrough) && attempts[1].logThrough > attempts[0].logThrough);
      assert.equal(terminal.kind, 'completed');
    } else {
      assert.equal(retry, undefined);
      assert.equal(attempts.length, 1);
      assert.equal(terminal.kind, 'error');
      assert.deepEqual(terminal.error, failure);
    }
  }
  const stopping = { sessionId: 'failure-cancel-backoff' };
  const scheduled = frame => frame.params?.sessionId === stopping.sessionId && frame.params?.event?.type === 'llm/retry';
  await rpc(++id, 'session/prompt', { ...stopping, contentBlocks: [{ type: 'text', text: 'cancel-backoff' }] });
  while (!received.some(scheduled)) {
    const frame = await input.next();
    assert.equal(frame.done, false);
    received.push(JSON.parse(frame.value));
  }
  assert.equal(received.find(scheduled).params.event.data.delayMs, 5000);
  await rpc(++id, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  assert.equal(providerErrorRequests.get('cancel-backoff').length, 1);
  assert.ok(!received.some(frame => frame.params?.sessionId === stopping.sessionId && frame.params?.event?.type === 'llm/retry-started'));
  console.log(JSON.stringify({ version, mode, rateLimited: true, retryAfterMs: 35, sameStepAndModelInput: true, extendedLogCursor: true, authTerminal: true, excessiveDelayTerminal: true, cancelledBackoff: true }));
}

async function runAutoCompaction(rpc, received) {
  const scope = { sessionId: 'context-recovery' };
  let id = 1;
  for (const text of [historicPrompt, 'keep recent context', overflowTrigger]) {
    await rpc(++id, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text }] });
    await rpc(++id, 'session/wait', scope);
  }
  const events = received.filter(frame => frame.params?.sessionId === scope.sessionId).flatMap(frame => frame.params.event ?? []);
  assert.deepEqual(overflowRequests, ['history', 'tail', 'overflow', 'summary', 'recovered']);
  const summary = events.find(event => event.type === 'compaction/summary');
  const first = events.find(event => event.type === 'assistant/attempt');
  const start = events.find(event => event.type === 'compaction/start');
  const header = events.find(event => event.type === 'request/header' && event.data.reason === 'series');
  const settled = events.findLast(event => event.type === 'assistant/message');
  assert.equal(start.data.turn, 3);
  assert.ok(first.seq < start.seq && start.seq < summary.seq && summary.seq < header.seq && header.seq < settled.seq);
  assert.ok(!events.some(event => event.type === 'llm/retry'));
  assert.equal(events.filter(event => event.type === 'step/start' && event.data.turn === 3).length, 1);
  assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
  await rpc(++id, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, errorBeforeSummary: true, requestSeriesAfterCheckpoint: true, sameStep: true }));
}

async function runPressureCompaction(rpc, received) {
  const scope = { sessionId: 'pressure-compaction' };
  let id = 1;
  for (const text of ['small synthetic request', pressureHistory, 'continue below the threshold']) {
    await rpc(++id, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text }] });
    await rpc(++id, 'session/wait', scope);
  }
  assert.deepEqual(pressureRequests, [
    { summary: false, history: false, checkpoint: false, tail: false, thirdInput: false },
    { summary: false, history: true, checkpoint: false, tail: false, thirdInput: false },
    { summary: true, history: true, checkpoint: false, tail: false, thirdInput: false },
    { summary: false, history: false, checkpoint: true, tail: true, thirdInput: true },
  ]);
  const events = received.filter(frame => frame.params?.sessionId === scope.sessionId).flatMap(frame => frame.params.event ?? []);
  const start = events.find(event => event.type === 'compaction/start');
  const end = events.find(event => event.type === 'compaction/end');
  const step = events.find(event => event.type === 'step/start' && event.data.turn === 3);
  const header = events.find(event => event.type === 'request/header' && event.data.reason === 'series');
  assert.equal(start?.data.turn, 3);
  assert.ok(start.seq < end.seq && end.seq < step.seq && step.seq < header.seq);
  assert.ok(!events.some(event => event.type === 'assistant/attempt'));
  assert.equal(events.findLast(event => event.type === 'turn/end').data.reason.kind, 'completed');
  await rpc(++id, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, compactedBeforeStep: true, preservedTail: true, attemptedProviderRequestBeforeSummary: false }));
}

async function runToolPrune(rpc, received) {
  const scope = { sessionId: 'tool-prune' };
  await rpc(2, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'Read the synthetic fixture.' }] });
  await rpc(3, 'session/wait', scope);
  const events = received.filter(frame => frame.params?.sessionId === scope.sessionId).flatMap(frame => frame.params.event ?? []);
  assert.deepEqual(pruneRequests, [
    { summary: false, toolCallId: undefined, head: false, tail: false, marker: false },
    { summary: false, toolCallId: toolIDs[0], head: true, tail: true, marker: true },
  ]);
  const [initial, replacement] = events.filter(event => event.type === 'tool/result');
  const prune = events.find(event => event.type === 'compaction/prune');
  const step = events.find(event => event.type === 'step/start' && event.data.step === 2);
  assert.equal(prune.seq + 1, replacement.seq);
  assert.ok(initial.seq < prune.seq && replacement.seq < step.seq);
  assert.deepEqual(replacement.sourceEventSeqs, [initial.seq]);
  assert.deepEqual(replacement.surfaceOp, { op: 'replace', startSeq: initial.seq, endSeq: initial.seq });
  assert.deepEqual(prune.data.shadowedSeqs, [initial.seq]);
  assert.ok(prune.data.shadowedTokenCount > 3000);
  assert.equal(replacement.data.message.toolCallId, initial.data.message.toolCallId);
  assert.ok(!events.some(event => event.type === 'compaction/start' || event.type === 'assistant/attempt'));
  await rpc(4, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, beforeNextStep: true, preservesToolPair: true, summaryCalls: 0 }));
}

async function runImagePressure(rpc, received) {
  const scope = { sessionId: 'image-pressure' };
  const shouldSummarize = mode === 'images-pressure-vision';
  const count = mode === 'images-pressure-offloaded' ? 1 : model === 'deepseek-flash' ? 6 : 0;
  await rpc(2, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'Keep the six synthetic attachments.' },
    ...Array.from({ length: 6 }, (_, index) => imageBlock(png, 'image/png', `synthetic-${index}.png`)),
  ] });
  await rpc(3, 'session/wait', scope);
  await rpc(4, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'Inspect the retained context.' }] });
  await rpc(5, 'session/wait', scope);
  assert.deepEqual(imagePressureRequests, shouldSummarize ? [
    { summary: false, images: 6, checkpoint: false },
    { summary: true, images: 6, checkpoint: false },
    { summary: false, images: 0, checkpoint: true },
  ] : [
    { summary: false, images: count, checkpoint: false },
    { summary: false, images: count, checkpoint: false },
  ]);
  const events = received.filter(frame => frame.params?.sessionId === scope.sessionId).flatMap(frame => frame.params.event ?? []);
  const summary = events.find(event => event.type === 'compaction/summary');
  assert.equal(Boolean(summary), shouldSummarize);
  if (summary) assert.ok(summary.seq < events.find(event => event.type === 'step/start' && event.data.turn === 2).seq);
  const attempts = events.filter(event => event.type === 'assistant/attempt');
  const budgetFailures = attempts.map(event => event.data.stream.findLast(record => record.chunk?.type === 'finish')?.chunk.reason.failure?.code);
  assert.deepEqual(budgetFailures, mode === 'images-pressure-offloaded' ? ['IMAGE_OFFLOAD_REQUIRED'] : []);
  await rpc(6, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, model, imagesSent: imagePressureRequests[0].images, pressureSummarized: shouldSummarize }));
}

async function runImageResize(rpc, received) {
  const { default: sharp } = await import('sharp');
  const scope = { sessionId: 'image-resize' };
  const sources = [pngRaster(1224, 1429), pngRaster(1224, 1429, true)];
  const receipt = await rpc(2, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'Keep the image reference.' },
    ...sources.map((data, index) => imageBlock(data, 'image/png', `synthetic-${index}.png`)),
  ] });
  await rpc(3, 'session/wait', scope);
  const input = received.map(frame => frame.params?.event).find(event => event?.type === 'user/message' && event.data.id === receipt.messageId);
  assert.deepEqual(input.data.content.filter(block => block.type === 'image').map(block =>
    [block.attachment.attachmentId, block.attachment.width, block.attachment.height]),
  sources.map(data => [imageID(data), 1224, 1429]));
  const variants = await Promise.all(imageRequests[0].filter(block => block.type === 'image').map(async block => {
    assert.equal(block.source.type, 'base64');
    const data = await sharp(Buffer.from(block.source.data, 'base64')).metadata();
    return [data.width, data.height, data.format, data.hasAlpha];
  }));
  assert.deepEqual(variants, [[1187, 1386, 'jpeg', false], [1187, 1386, 'webp', true]]);
  assert.equal(imageRequests[0].filter(block => block.type === 'text' && block.text.startsWith('Image ') &&
    block.text.includes('request preview 1187x1386px')).length, 2);
  const wireImages = index => imageRequests[index].filter(block => block.type === 'image').map(block => imageID(block.source.data));
  const firstWire = wireImages(0);
  const cache = join(runtime, 'cache', 'attachments', 'request-images');
  const cachePaths = (await readdir(cache, { recursive: true, withFileTypes: true }))
    .filter(entry => entry.isFile()).map(entry => join(entry.parentPath, entry.name)).sort();
  assert.equal(cachePaths.length, 2);
  assert.deepEqual(cachePaths.map(path => basename(path)), requestVariantKeys);
  const cachedImages = () => Promise.all(cachePaths.map(async path => imageID(await readFile(path))));
  const before = await cachedImages();
  assert.deepEqual(before.toSorted(), firstWire.toSorted());
  await rpc(4, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  const cacheTimestamps = () => Promise.all(cachePaths.map(async path => {
    const info = await stat(path, { bigint: true });
    return [info.ino, info.mtimeNs];
  }));
  const fileState = await cacheTimestamps();
  const resume = async start => {
    launch();
    await rpc(start, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
    await rpc(start + 1, 'session/resume', scope);
    await rpc(start + 2, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'Keep the previous previews.' }] });
    await rpc(start + 3, 'session/wait', scope);
    await rpc(start + 4, 'shutdown');
    assert.deepEqual(await closed, [0, null]);
  };
  await resume(5);
  assert.deepEqual(wireImages(1), firstWire);
  assert.deepEqual(await cacheTimestamps(), fileState);
  await writeFile(cachePaths[0], 'synthetic invalid cache entry');
  await resume(10);
  assert.deepEqual(wireImages(2), firstWire);
  assert.deepEqual(await cachedImages(), before);
  assert.deepEqual((await cacheTimestamps())[1], fileState[1]);
  console.log(JSON.stringify({ version, mode, sourceWidth: 1224, sourceHeight: 1429, variants,
    matchedVariantKeys: cachePaths.length, cachedAcrossRestart: 2, invalidCacheEntryRebuilt: true }));
}

async function runImageModelPolicy(rpc) {
  const { default: sharp } = await import('sharp');
  const scope = { sessionId: 'image-model-policy' };
  const raster = pngRaster(1224, 1429);
  const cache = join(runtime, 'cache', 'attachments', 'request-images');
  const results = [];
  const wires = [];
  let id = 2;
  for (const [index, route] of imagePolicyRoutes.entries()) {
    if (index > 0) {
      launch();
      await rpc(id++, 'initialize', { cwd: workspace, provider: 'deepseek-official', model: route.id });
      await rpc(id++, 'session/resume', scope);
    }
    await rpc(id++, 'session/prompt', { ...scope, contentBlocks: index === 0 ? [imageBlock(raster, 'image/png', 'source.png')]
      : [{ type: 'text', text: 'Use this model policy for the same image.' }] });
    await rpc(id++, 'session/wait', scope);
    assert.equal(requests[index].model, route.id);
    const images = imageRequests[index].filter(block => block.type === 'image').map(block => block.source);
    assert.equal(images.length, 1);
    const source = images[0];
    assert.equal(source.type, imagePolicyFiles ? 'file' : 'base64');
    const encoded = imagePolicyFiles ? uploads.find(upload => upload.id === source.file_id)?.data : source.data;
    assert.equal(typeof encoded, 'string');
    wires.push(encoded);
    const wire = Buffer.from(encoded, 'base64');
    const meta = await sharp(wire).metadata();
    assert.deepEqual([meta.width, meta.height], route.dimensions);
    assert.equal(meta.format, 'jpeg');
    const cached = (await readdir(cache, { recursive: true, withFileTypes: true })).filter(entry => entry.isFile());
    assert.deepEqual(cached.map(entry => entry.name).sort(), imagePolicyVariantKeys.slice(0, route.variants).sort());
    const filename = imagePolicyFiles ? uploads.find(upload => upload.id === source.file_id).filename : undefined;
    const key = filename && cached.find(entry => entry.name.startsWith(filename.split('-')[2].slice(0, 8)))?.name;
    if (imagePolicyFiles) assert.equal(key, imagePolicyVariantKeys[route.variants - 1]);
    results.push({ model: route.id, width: meta.width, height: meta.height, bytes: wire.length, variants: cached.length, variantKey: key });
    await rpc(id++, 'shutdown');
    assert.deepEqual(await closed, [0, null]);
  }
  assert.equal(wires[1], wires[2], 'equal low and numeric policy entries reuse the same variant');
  assert.equal(wires[1], wires[5], 'both oversized soft targets choose the same JPEG bytes');
  assert.ok(results[4].bytes > 1 && results[4].bytes <= results[1].bytes, 'encoded byte targets are preferred limits');
  if (imagePolicyFiles) {
    assert.equal(uploads.length, 5);
    const ids = imageRequests.map(blocks => blocks.find(block => block.type === 'image').source.file_id);
    assert.equal(ids[1], ids[2]);
    assert.notEqual(ids[1], ids[5], 'different transform policies reserve different Files ids even when bytes match');
  }
  console.log(JSON.stringify({ version, mode, results, sameAreaReused: true, uploads: uploads.length }));
}

async function runModelPolicyPressure(rpc, received) {
  const source = pngRaster(1224, 1429);
  const outcomes = [];
  let id = 2;
  for (const [index, route] of imagePressureRoutes.entries()) {
    if (index > 0) {
      launch();
      await rpc(id++, 'initialize', { cwd: workspace, provider: 'deepseek-official', model: route.id });
    }
    const scope = { sessionId: 'model-policy-pressure-' + index };
    const requestStart = imageRequests.length;
    await rpc(id++, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'Review these four occurrences.' },
      ...Array.from({ length: 4 }, (_, i) => imageBlock(source, 'image/png', `source-${i}.png`)),
    ] });
    await rpc(id++, 'session/wait', scope);
    await rpc(id++, 'session/prompt', { ...scope, contentBlocks: [{ type: 'text', text: 'Estimate this route.' }] });
    await rpc(id++, 'session/wait', scope);
    const summarize = index === 0;
    const calls = imageRequests.slice(requestStart);
    const imageCounts = calls.map(blocks => blocks.filter(block => block.type === 'image').length);
    assert.deepEqual(imageCounts, summarize ? [4, 4, 0] : [4, 4]);
    const events = received.flatMap(frame => frame.params?.sessionId === scope.sessionId && frame.params.event ? [frame.params.event] : []);
    assert.equal(events.some(event => event.type === 'compaction/summary'), summarize);
    outcomes.push({ model: route.id, imageCounts, summarize });
    await rpc(id++, 'shutdown');
    assert.deepEqual(await closed, [0, null]);
  }
  console.log(JSON.stringify({ version, mode, outcomes }));
}

async function runQueries(rpc, received) {
  const scoped = sessionId => ({ sessionId });
  const input = (sessionId, text) => ({ sessionId, contentBlocks: [{ type: 'text', text }] });
  const query = (id, sessionId, text) => rpc(id, 'session/query', input(sessionId, text));
  const wait = (id, sessionId) => rpc(id, 'session/wait', scoped(sessionId));
  if (mode === 'query') {
    assert.equal((await query(2, 'fallback', '  /compact  ')).kind, 'prompt');
    await wait(3, 'fallback');
    assert.equal((await query(4, 'unknown', '/unknown example')).kind, 'prompt');
    await wait(5, 'unknown');
    assert.equal(queryRequests.length, 2);
    assert.ok(queryRequests[0].slash && queryRequests[1].unsupported);
    assert.ok(!received.some(frame => frame.method === 'session.query.completed'));
  } else {
    const empty = (await query(2, 'empty', '\u3000/压缩')).execution;
    assert.deepEqual(empty.result, { kind: 'success', text: 'No compactable history yet.' });
    assert.equal(queryRequests.length, 0);
    assert.equal((await query(3, 'fallback', '/unknown example')).kind, 'prompt');
    await wait(4, 'fallback');
    await rpc(5, 'session/prompt', input('main', historicPrompt));
    await wait(6, 'main');
    const before = received.length;
    const compacted = (await query(7, 'main', '/compact')).execution;
    assert.equal(compacted.result.kind, 'success');
    const events = received.slice(before, -1).filter(frame => frame.method === 'session.event').map(frame => frame.params.event);
    assert.deepEqual(events.map(event => event.type), ['command/run', 'compaction/start', 'compaction/summary', 'user/message', 'compaction/end', 'command/done']);
    const [run, start, summary, replacement, end, done] = events;
    assert.equal(run.data.commandId, compacted.commandId);
    assert.equal(run.data.args, '');
    assert.equal(start.data.turn, null);
    assert.equal(end.data.turn, null);
    assert.equal(start.data.sourceCommandId, compacted.commandId);
    assert.equal(summary.seq, compacted.result.sourceEventSeq);
    assert.equal(done.data.sourceEventSeq, summary.seq);
    assert.equal(replacement.surfaceOp.op, 'replace');
    assert.ok(replacement.data.content.some(block => block.text === summaryText));
    const completion = received.slice(before).find(frame => frame.method === 'session.query.completed');
    assert.equal(completion.params.commandId, compacted.commandId);
    assert.equal(completion.params.finishReason, 'completed');
    assert.ok(queryRequests[2].summaryCall && queryRequests[2].historic);
    await rpc(8, 'session/prompt', input('main', 'after compaction'));
    await wait(9, 'main');
    assert.ok(queryRequests[3].followup && queryRequests[3].checkpoint && !queryRequests[3].historic);
  }
  await rpc(10, 'shutdown');
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, queries: queryRequests, lifecycleVerified: true }));
}

async function prepareToolFixture(content = `${fixtureText}\n`) {
  await writeFile(join(workspace, fixtureFile), content);
  await writeFile(toolPatch, `- id: tool-fs
  config:
    read: true
    readImage: false
    write: false
    edit: false
- id: persistent-bash
  disabled: true
- id: persistent-pwsh
  disabled: true
- id: session-log-deepseek
  disabled: true
- id: agent-loop
  config:
    agents: []
    maxParallelToolCalls: 1
`);
}

function toolResultWording(content) {
  const resultText = content.filter(block => block.type === 'text').map(block => block.text).join('\n');
  if (resultText.includes(fixtureText)) return 'read';
  if (/outcome is unknown.*read-only or idempotent/.test(resultText)) return 'unknown';
  if (/before the Harness recorded it as started/.test(resultText)) return 'not-started';
  return 'other';
}

async function runToolTail(rpc) {
  const sessionId = 'demo';
  assert.deepEqual(await rpc(3, 'session/wait', { sessionId }), {});
  assert.deepEqual(await rpc(4, 'shutdown'), {});
  assert.deepEqual(await closed, [0, null]);
  assert.deepEqual(toolRequests[0]?.tools, ['read']);
  assert.deepEqual(toolRequests[1]?.calls, toolIDs);
  assert.deepEqual(toolRequests[1]?.results, toolIDs.map(id => ({ id, isError: false, wording: 'read' })));
  assert.equal(toolRequests.length, 2);

  const sessions = join(runtime, 'sessions');
  const logs = (await readdir(sessions, { recursive: true })).filter(name => name.endsWith('.jsonl'));
  assert.equal(logs.length, 1);
  const log = join(sessions, logs[0]);
  const originalLines = (await readFile(log, 'utf8')).trimEnd().split('\n');
  const original = originalLines.map(line => JSON.parse(line));
  const cut = original.findIndex(event => event.type === 'tool/call' && event.data.callId === toolIDs[1]);
  assert.ok(cut >= 0, 'original log must include the second tool start');
  const tail = original.slice(0, cut + 1);
  const assistant = tail.find(event => event.type === 'assistant/message');
  assert.deepEqual(assistant?.data.message.content.filter(block => block.type === 'tool-call').map(block => block.id), toolIDs);
  const startedCalls = tail.filter(event => event.type === 'tool/call');
  assert.deepEqual(startedCalls.map(event => event.data.callId), toolIDs.slice(0, 2));
  const originalResults = tail.filter(event => event.type === 'tool/result');
  assert.deepEqual(originalResults.map(event => event.data.message.toolCallId), [toolIDs[0]]);
  assert.deepEqual(originalResults[0].sourceEventSeqs, [startedCalls[0].seq]);
  assert.equal(toolResultWording(originalResults[0].data.message.content), 'read');
  assert.ok(!tail.some(event => event.type === 'step/end' || event.type === 'turn/end'));
  const last = tail.at(-1);

  // Simulate the crash boundary with an exact byte prefix from the original writer.
  // Serial reads reach all three states without a race against a fast tool body.
  const prefix = originalLines.slice(0, cut + 1).join('\n') + '\n';
  await writeFile(log, prefix);
  lines.close();
  launch();
  await rpc(1, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
  assert.deepEqual(await rpc(2, 'session/resume', { sessionId }), {});
  assert.deepEqual(await rpc(3, 'session/wait', { sessionId }), {});
  assert.equal(toolRequests.length, 2, 'resume should not request the model by itself');

  const repaired = await readFile(log, 'utf8');
  assert.ok(repaired.startsWith(prefix), 'repair must preserve the original log prefix byte for byte');
  const appended = repaired.slice(prefix.length).trimEnd().split('\n').map(line => JSON.parse(line));
  const closers = appended.slice(0, 4);
  assert.deepEqual(closers.map(event => event.type), ['tool/result', 'tool/result', 'step/end', 'turn/end']);
  assert.deepEqual(closers.map(event => event.seq), [1, 2, 3, 4].map(offset => last.seq + offset));
  assert.ok(closers.every(event => event.time === last.time));
  assert.deepEqual(closers[2].data, { turn: last.data.turn, step: last.data.step });
  assert.deepEqual(closers[3].data, { turn: last.data.turn, reason: { kind: 'interrupted' } });
  const recovered = closers.slice(0, 2).map(event => ({
    id: event.data.message.toolCallId,
    source: event.data.message.source,
    role: event.data.message.role,
    isError: event.data.message.isError,
    error: event.data.error,
    sourceEventSeqs: event.sourceEventSeqs,
    wording: toolResultWording(event.data.message.content),
  }));
  assert.ok(closers.slice(0, 2).every(event => event.surfaceOp === 'append'
    && event.data.turn === last.data.turn && event.data.step === last.data.step));
  assert.deepEqual(recovered, [
    { id: toolIDs[1], source: { kind: 'tool', callId: toolIDs[1] }, role: 'tool', isError: true, wording: 'unknown',
      error: { name: 'ToolOutcomeUnknownError', code: 'TOOL_OUTCOME_UNKNOWN' }, sourceEventSeqs: [last.seq] },
    { id: toolIDs[2], source: { kind: 'tool', callId: toolIDs[2] }, role: 'tool', isError: true, wording: 'not-started',
      error: { name: 'ToolNotStartedError', code: 'TOOL_NOT_STARTED' }, sourceEventSeqs: undefined },
  ]);

  await rpc(4, 'session/prompt', { sessionId, contentBlocks: [{ type: 'text', text: newPrompt }] });
  assert.deepEqual(await rpc(5, 'session/wait', { sessionId }), {});
  assert.deepEqual(await rpc(6, 'shutdown'), {});
  assert.deepEqual(await closed, [0, null]);
  assert.equal(toolRequests.length, 3);
  assert.equal(requests.length, 3);
  assert.ok(requests.every(request => request.method === 'POST' && request.path === '/v1/messages'
    && request.model === model && request.stream));
  assert.deepEqual(toolRequests[2], {
    tools: ['read'], calls: toolIDs, followupReceived: true,
    results: [toolRequests[1].results[0], ...recovered.map(({ id, isError, wording }) => ({ id, isError, wording }))],
  });
  const finalLog = await readFile(log, 'utf8');
  assert.ok(finalLog.startsWith(repaired));
  const followup = finalLog.slice(repaired.length).trimEnd().split('\n').map(line => JSON.parse(line));
  assert.ok(!followup.some(event => event.type === 'tool/call' || event.type === 'tool/result'));
  assert.deepEqual(followup.filter(event => event.type === 'turn/end').map(event => event.data.reason.kind), ['completed']);
  console.log(JSON.stringify({
    version, mode, profile: 'sdk-minimal', tool: 'read', boundary: 'after-second-tool-call',
    originalPrefixPreserved: true, settledResultPreserved: true, resumeTriggeredProvider: false,
    recovered: recovered.map(({ error, sourceEventSeqs }) => ({ code: error.code, sourceEventSeqs })),
    closers: closers.map(event => event.type), modelToolResultOrder: toolRequests[2].results.map(result => result.wording),
    followupCompleted: true,
  }));
}

async function runDirectory(rpc, received) {
  const origin = await realpath(workspace);
  const childDirectory = await realpath(join(workspace, 'child'));
  const get = 'session/working-directory/get';
  const set = 'session/working-directory/set';
  const sessionId = 'demo';
  if (process.platform !== 'win32') {
    const pathSession = { sessionId: 'path-probe' };
    assert.deepEqual(await rpc(50, set, { ...pathSession, path: 'physical/..' }), { cwd: join(origin, 'child') });
    assert.equal((await rpc(51, set, { ...pathSession, path: 'missing/..' }, true)).code, -32603);
  }
  assert.deepEqual(await rpc(2, get, { sessionId }), { cwd: origin });
  assert.deepEqual(await rpc(3, set, { sessionId, path: 'alias' }), { cwd: childDirectory });
  assert.deepEqual(await rpc(4, set, { sessionId, path: '.' }), { cwd: childDirectory });
  assert.deepEqual(await rpc(5, get, { sessionId: 'other' }), { cwd: origin });
  assert.deepEqual(await rpc(6, 'session/wait', { sessionId }), {});
  assert.equal(directoryRequests.length, 0);
  await rpc(7, 'session/prompt', { sessionId, contentBlocks: [{ type: 'text', text: 'directory check' }] });
  assert.deepEqual(await rpc(8, 'session/wait', { sessionId }), {});
  assert.equal(directoryRequests.length, 1);
  assert.ok(directoryRequests[0].some(text => text.includes('Current working directory: ' + JSON.stringify(childDirectory))));
  const notice = 'The working directory changed from ' + JSON.stringify(origin) + ' to ' + JSON.stringify(childDirectory) + '.';
  const requestText = directoryRequests[0].join('\n');
  assert.ok(requestText.includes(notice) && requestText.indexOf(notice) < requestText.indexOf('directory check'));
  assert.deepEqual(await rpc(9, 'shutdown'), {});
  assert.deepEqual(await closed, [0, null]);
  const events = received.filter(frame => frame.method === 'session.event' && frame.params.sessionId === sessionId)
    .map(frame => frame.params.event);
  assert.deepEqual(events.filter(event => event.type === 'workspace-root/change').map(event => event.data), [{ cwd: childDirectory }]);
  assert.deepEqual(events.filter(event => event.type === 'agent/inbox/spliced' && event.data.target === 'next-step')
    .map(event => [event.data.inserted[0]?.source.kind, event.data.removedCount]), [['working-directory', undefined], [undefined, 1]]);
  lines.close();
  launch();
  await rpc(1, 'initialize', { cwd: childDirectory, provider: 'deepseek-official', model });
  assert.deepEqual(await rpc(2, 'session/resume', { sessionId }), {});
  assert.deepEqual(await rpc(3, get, { sessionId }), { cwd: childDirectory });
  await rm(join(workspace, 'child'), { recursive: true });
  assert.deepEqual(await rpc(4, get, { sessionId }), { cwd: origin });
  await rpc(5, 'session/prompt', { sessionId, contentBlocks: [{ type: 'text', text: 'directory after recovery' }] });
  assert.deepEqual(await rpc(6, 'session/wait', { sessionId }), {});
  assert.equal(directoryRequests.length, 2);
  assert.ok(directoryRequests[1].some(text => text.includes('Current working directory: ' + JSON.stringify(origin))));
  assert.ok(directoryRequests[1].some(text => text.includes('The working directory ' + JSON.stringify(childDirectory) + ' is unavailable.')));
  const alternate = join(origin, 'alternate');
  await mkdir(alternate);
  const offset = received.length;
  await rpc(7, 'session/prompt', { sessionId, contentBlocks: [{ type: 'text', text: 'move during request' }] });
  const inFlight = await Promise.race([directoryHold.promise, closed.then(() => { throw new Error('directory request did not start'); })]);
  assert.deepEqual(await rpc(8, set, { sessionId, path: 'alternate' }), { cwd: alternate });
  inFlight.writeHead(200, { 'Content-Type': 'text/event-stream' }).end(sse);
  assert.deepEqual(await rpc(9, 'session/wait', { sessionId }), {});
  assert.equal(directoryRequests.length, 4);
  assert.ok(directoryRequests[3].some(text => text.includes('Current working directory: ' + JSON.stringify(alternate))));
  const steps = received.slice(offset).filter(frame => frame.method === 'session.event' && frame.params.event.type === 'step/start')
    .map(frame => frame.params.event.data);
  assert.deepEqual(steps, [{ turn: 3, step: 1 }, { turn: 3, step: 2 }]);
  await rm(alternate, { recursive: true });
  await rpc(10, 'session/prompt', { sessionId, contentBlocks: [{ type: 'text', text: 'recover during request assembly' }] });
  assert.deepEqual(await rpc(11, 'session/wait', { sessionId }), {});
  const recoveryNotice = 'The working directory ' + JSON.stringify(alternate) + ' is unavailable.';
  assert.equal(directoryRequests.length, 6);
  assert.ok(directoryRequests[4].some(text => text.includes('Current working directory: ' + JSON.stringify(origin))));
  assert.ok(!directoryRequests[4].some(text => text.includes(recoveryNotice)));
  assert.ok(directoryRequests[5].some(text => text.includes(recoveryNotice)));
  assert.deepEqual(await rpc(12, 'shutdown'), {});
  assert.deepEqual(await closed, [0, null]);
  console.log(JSON.stringify({ version, mode, canonical: true, isolated: true, noModelOnGetOrSet: true,
    retainedAcrossRestart: true, providerObservedContextAndNotice: true, missingTargetRestoredOrigin: true,
    changeDuringRequestAppliedAtNextStep: true, assemblyRecoveryNoticesNextStep: true }));
}

try {
  await mkdir(workspace);
  if (mode === 'tool-tail') await prepareToolFixture();
  if (mode === 'tool-prune') {
    await prepareToolFixture(pruneSource);
    await writeFile(commandPatch, `- insert:
    - id: tool-result-pruner
      name: '@deepseek-ai/dsh-compaction-tool-result-pruner'
- id: compaction-basic
  config:
    thresholdRatio: 0.003
    retainTokens: 1
`);
  }
  if (imagePressureMode) await writeFile(commandPatch, `${mode === 'images-pressure-offloaded' ? `- id: llm-deepseek
  config:
    maxImagesPerRequest: 1
    imageOffloadCountQuantum: 1
` : ''}- id: compaction-basic
  config:
    thresholdRatio: ${mode === 'images-pressure-offloaded' ? 0.0015 : 0.0009}
    retainTokens: 1
- id: session-log-deepseek
  disabled: true
`);
  if (mode === 'tool-updates') await writeToolUpdatePatch(false);
  if (mode === 'read-image') {
    await mkdir(join(workspace, 'selected'));
    await writeFile(join(workspace, 'selected', 'fixture-image'), Buffer.from(png, 'base64'));
  }
  if (mode === 'images-offload-summary') await writeFile(imagesOffloadPatch, manualCompactionPatch);
  if (filesQuota) await writeFile(imagesOffloadPatch, `- id: llm-deepseek
  config:
    fileQuotaCleanupBatch: ${quotaParallel ? 2 : 1}
- id: session-log-deepseek
  disabled: true
`);
  if (imagePolicyMode) {
    const policy = imagePolicyPatch(imagePolicyPressure ? imagePressureRoutes : imagePolicyRoutes);
    await writeFile(imagesOffloadPatch, policy + `- id: compaction-basic
  config:
    ${imagePolicyPressure ? 'thresholdRatio: 0.003\n    retainTokens: 1' : 'auto: false'}
- id: session-log-deepseek
  disabled: true
`);
  }
  if (imageOffloadMode && mode !== 'images-offload-summary') await writeFile(imagesOffloadPatch, `- id: llm-deepseek
  config:
    maxImagesPerRequest: ${mode === 'images-offload-double' ? 4 : 2}
    imageOffloadCountQuantum: ${mode === 'images-offload-double' ? 2 : 1}
${mode === 'images-offload-double' ? `    maxInlineRequestImageBytes: ${2 * png.length}
    inlineImageOffloadByteQuantum: 1
` : ''}- id: compaction-basic
  config:
    auto: false
- id: session-log-deepseek
  disabled: true
`);
  if (['compact', 'headers', 'system-prompt', 'usage', 'context-pressure'].includes(mode)) await writeFile(commandPatch, manualCompactionPatch);
  if (mode === 'auto-compaction') await writeFile(commandPatch, `- id: compaction-basic
  config:
    retainTokens: 80
- id: session-log-deepseek
  disabled: true
`);
  if (mode === 'pressure-compaction') await writeFile(commandPatch, `- id: compaction-basic
  config:
    thresholdRatio: 0.002
    retainTokens: 1
- id: session-log-deepseek
  disabled: true
`);
  if (mode === 'directory') {
    await mkdir(join(workspace, 'child', 'nested'), { recursive: true });
    await symlink('child', join(workspace, 'alias'), 'dir');
    await symlink(join('child', 'nested'), join(workspace, 'physical'), 'dir');
  }
  if (bashMode) {
    await mkdir(join(workspace, 'sub'), { recursive: true });
    const patch = bashOutputPatch ? bashOutputPatch
      : bashReadinessScenario ? await bashReadinessPatch(root, workspace, bashReadinessScenario)
      : bashDisposalScenario ? await bashDisposalPatch(root, workspace, bashDisposalScenario)
      : bashStartupScenario ? await bashStartupPatch(root, bashStartupScenario) : mode === 'persistent-bash-limits' ? bashLimitsPatch
      : ['persistent-bash-interrupt', 'persistent-bash-backpressure'].includes(mode) ? bashInterruptPatch : '';
    await writeFile(commandPatch, patch + '- id: session-log-deepseek\n  disabled: true\n');
    if (bashTerminalScenario) {
      const executable = join(root, 'fixture-bash');
      await symlink('/bin/bash', executable);
      for (const patch of bashTerminalScenario.patches(executable)) {
        const path = join(root, `terminal-${bashTerminalPatches.length}.yml`);
        await writeFile(path, patch);
        bashTerminalPatches.push(path);
      }
    }
  }
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  launch();
  timer = setTimeout(() => child.kill('SIGKILL'), 30_000);
  const received = [];

  async function rpc(id, method, params, expectError = false) {
    child.stdin.write(JSON.stringify({ jsonrpc: '2.0', id, method, params }) + '\n');
    for (;;) {
      const frame = await input.next();
      assert.ok(!frame.done, `Original DSH closed before ${method} response`);
      const message = JSON.parse(frame.value);
      received.push(message);
      if (message.id === id) {
        if (expectError) {
          assert.ok(message.error, `Original DSH accepted invalid ${method}`);
          return message.error;
        }
        assert.ok(!message.error, `Original DSH rejected ${method}`);
        return message.result;
      }
    }
  }

  const initialized = await rpc(1, 'initialize', { cwd: workspace, provider: 'deepseek-official', model,
    ...(mode === 'headers' ? { maxTokens: 1536, reasoningEffort: 'low' } : {}) });
  assert.equal(initialized.serverInfo.name, 'deepseek-harness-sdk-runtime');
  const contentBlocks = [{ type: 'text', text: prompt }];
  if (!imageMode && !bashMode && !['directory', 'query', 'compact', 'headers', 'system-prompt', 'tool-updates', 'usage', 'usage-turns', 'usage-session', 'context-pressure', 'provider-errors', 'auto-compaction', 'pressure-compaction', 'tool-prune'].includes(mode)) {
    const receipt = await rpc(2, 'session/prompt', { sessionId: 'demo', contentBlocks });
    assert.equal(typeof receipt.messageId, 'string');
  }
  if (bashClosing) {
    await runPersistentBashClose(rpc);
  } else if (bashMode) {
    await runPersistentBash(rpc, received);
  } else if (mode === 'system-prompt') {
    await runSystemPrompt(rpc, received);
  } else if (mode === 'tool-updates') {
    await runToolUpdates(rpc, received);
  } else if (mode === 'usage') {
    await runUsage(rpc, received);
  } else if (mode === 'usage-turns') {
    await runTurnUsage(rpc, received);
  } else if (mode === 'usage-session') {
    await runSessionUsage(rpc, received);
  } else if (mode === 'context-pressure') {
    await runContextPressure(rpc, received);
  } else if (mode === 'provider-errors') {
    await runProviderErrors(rpc, received);
  } else if (mode === 'auto-compaction') {
    await runAutoCompaction(rpc, received);
  } else if (mode === 'pressure-compaction') {
    await runPressureCompaction(rpc, received);
  } else if (mode === 'tool-prune') {
    await runToolPrune(rpc, received);
  } else if (imagePressureMode) {
    await runImagePressure(rpc, received);
  } else if (mode === 'images-resize') {
    await runImageResize(rpc, received);
  } else if (imagePolicyPressure) {
    await runModelPolicyPressure(rpc, received);
  } else if (imagePolicyMode) {
    await runImageModelPolicy(rpc);
  } else if (mode === 'headers') {
    await runHeaders(rpc, received);
  } else if (mode === 'read-image') {
    await runReadImage(rpc, received);
  } else if (mode === 'images-offload') {
    await runImagesOffload(rpc, received);
  } else if (mode === 'images-offload-double') {
    await runDoubleImageOffload(rpc, received);
  } else if (mode === 'images-offload-summary') {
    await runImageOffloadSummary(rpc, received);
  } else if (filesQuota) {
    await runFilesQuota(rpc);
  } else if (mode === 'images-files-handoff') {
    await runFilesHandoff(rpc);
  } else if (imageMode) {
    await runImages(rpc, received);
  } else if (mode === 'directory') {
    await runDirectory(rpc, received);
  } else if (mode === 'query' || mode === 'compact') {
    await runQueries(rpc, received);
  } else if (mode === 'tool-tail') {
    await runToolTail(rpc);
  } else if (mode === 'crash') {
    const inboxOnDisk = async messageId => {
      const sessions = join(runtime, 'sessions');
      const names = await readdir(sessions, { recursive: true });
      for (const name of names.filter(name => name.endsWith('.jsonl'))) {
        for (const line of (await readFile(join(sessions, name), 'utf8')).trimEnd().split('\n')) {
          let event;
          try { event = JSON.parse(line); } catch { continue; }
          if (event.type === 'agent/inbox/spliced' && event.data.inserted.some(message => message.id === messageId)) return true;
        }
      }
      return false;
    };
    await Promise.race([providerArrived.promise, closed.then(() => { throw new Error('runtime closed before provider request'); })]);
    const queued = await rpc(3, 'session/prompt', { sessionId: 'demo', contentBlocks: [{ type: 'text', text: queuedPrompt }] });
    // The receipt and the writer are separate boundaries in the original.
    // Observe the append on disk before killing the child process.
    const expires = Date.now() + 5000;
    let observed = await inboxOnDisk(queued.messageId);
    while (!observed && Date.now() < expires) {
      await delay(20);
      observed = await inboxOnDisk(queued.messageId);
    }
    assert.ok(observed, 'queued input did not reach the original session log');
    assert.deepEqual(timelines, [['started']]);
    child.kill('SIGKILL');
    assert.deepEqual(await closed, [null, 'SIGKILL']);
    await providerClosed.promise;
    lines.close();
    restarted = true;
    received.length = 0;
    launch();
    await rpc(1, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
    assert.deepEqual(await rpc(2, 'session/resume', { sessionId: 'demo' }), {});
    assert.deepEqual(await rpc(3, 'session/wait', { sessionId: 'demo' }), {});
    const afterResume = structuredClone(timelines);
    assert.deepEqual(afterResume, [['started']]);
    const followup = await rpc(4, 'session/prompt', { sessionId: 'demo', contentBlocks: [{ type: 'text', text: newPrompt }] });
    assert.deepEqual(await rpc(5, 'session/wait', { sessionId: 'demo' }), {});
    const events = received.filter(frame => frame.method === 'session.event').map(frame => frame.params.event);
    const expectedUserIDs = [queued.messageId, followup.messageId];
    assert.deepEqual(events.filter(event => event.type === 'user/message' && expectedUserIDs.includes(event.data.id))
      .map(event => event.data.id), expectedUserIDs);
    const terminalEvents = events.filter(event => event.type === 'turn/end').map(event => event.data.reason.kind);
    assert.deepEqual(timelines, [['started'], ['started', 'queued'], ['started', 'queued', 'new']]);
    assert.deepEqual(terminalEvents, ['completed', 'completed']);
    assert.deepEqual(await rpc(6, 'shutdown'), {});
    assert.deepEqual(await closed, [0, null]);
    console.log(JSON.stringify({ version, mode, queuedWasOnDisk: observed, afterResume, timelines, terminalEvents }));
  } else if (mode !== 'complete') {
    await Promise.race([providerArrived.promise, closed.then(() => { throw new Error('runtime closed before provider request'); })]);
    if (mode === 'shutdown') assert.deepEqual(await rpc(3, 'shutdown'), {});
    else child.stdin.end();
    assert.deepEqual(await closed, [0, null]);
    await providerClosed.promise;
    assert.equal(requests.length, 1);
    console.log(JSON.stringify({ version, profile: 'sdk-minimal', mode, providerDisconnected: true, exit: 0 }));
  } else {
    assert.deepEqual(await rpc(3, 'session/wait', { sessionId: 'demo' }), {});
    const events = received.filter(frame => frame.method === 'session.event').map(frame => frame.params.event);
    const assistant = events.find(event => event.type === 'assistant/message');
    assert.ok(assistant && JSON.stringify(assistant).includes(text));
    assert.ok(events.some(event => event.type === 'turn/end'));
    assert.deepEqual(requests, [{ method: 'POST', path: '/v1/messages', model, stream: true, promptReceived: true }]);
    assert.deepEqual(await rpc(4, 'shutdown'), {});
    assert.deepEqual(await closed, [0, null]);
    assert.ok((await readdir(join(runtime, 'sessions'), { recursive: true })).some(name => name.endsWith('.jsonl')));
    console.log(JSON.stringify({
      version, profile: 'sdk-minimal', steps: ['initialize', 'session/prompt', 'session/wait', 'shutdown'],
      response: text, requests, events: events.map(event => event.type), persistedJsonl: true,
    }, null, 2));
  }
} finally {
  clearTimeout(timer);
  lines?.close();
  if (child && child.exitCode === null && child.signalCode === null) child.kill('SIGKILL');
  await closed?.catch(() => {});
  server.closeAllConnections();
  await new Promise(done => server.close(done));
  await rm(root, { recursive: true, force: true });
}
