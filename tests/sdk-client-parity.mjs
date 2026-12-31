import assert from 'node:assert/strict';
import { mkdir, mkdtemp, readFile, realpath, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { withModel } from './cli-fixture.mjs';
import { currentInput, messagesAnswer, messagesToolCalls } from './sdk-messages-fixture.mjs';
import { imageBlock, imageID, png } from './image-fixtures.mjs';

const packageDirectory = process.argv[2];
const selection = process.argv[3] ?? 'both';
if (!packageDirectory || !['go', 'ts', 'both'].includes(selection)) {
  console.error('Usage: npm run compare:sdk-client -- <official-sdk-package-dir> [go|ts|both]');
  process.exit(2);
}
const directory = resolve(packageDirectory);
const manifest = JSON.parse(await readFile(join(directory, 'package.json'), 'utf8'));
assert.equal(manifest.name, '@deepseek-ai/dsh-sdk-client');
assert.equal(manifest.version, '0.2.3-alpha.3');
const { DeepSeekHarness, HarnessClient } = await import(pathToFileURL(join(directory, manifest.main)));

const temporary = await mkdtemp(join(tmpdir(), 'dsh-sdk-client-parity-'));
const ports = [
  { name: 'go', command: resolve('dist/dsh-go'), args: [] },
  { name: 'ts', command: process.execPath, args: [resolve('dist/ts/cli.js')] },
].filter(port => selection === 'both' || port.name === selection);
const summary = [];

function client(port, store = port.name, compact = false) {
  const runtime = {
    command: port.command,
    args: [...port.args, '--profile', 'sdk-minimal'],
    cwd: temporary,
    environment: () => ({ PATH: process.env.PATH, DSH_STORE: join(temporary, store), DSH_MAX_ROUNDS: '2', DSH_PROFILE: 'default',
      ...(compact ? { DSH_SDK_COMMANDS: 'compact' } : {}) }),
    description: 'course ' + port.name,
    initializeTimeoutMs: 4000,
    requestTimeoutMs: 4000,
    shutdownTimeoutMs: 2000,
  };

  // The pinned SDK uses these process injection seams for its own runtime tests.
  // Only launch changes. Every request, event filter and result is SDK code.
  return new DeepSeekHarness({ cwd: temporary, provider: 'scripted', model: 'fixture' },
    () => new HarnessClient({}, runtime));
}

async function bounded(action) {
  let timer;
  try {
    return await Promise.race([
      action(),
      new Promise((_, reject) => { timer = setTimeout(() => reject(new Error('SDK activity did not settle')), 8000); }),
    ]);
  } finally { clearTimeout(timer); }
}

async function interact(port) {
  const sessionId = 'portable-session';
  const initial = client(port);
  let toolRounds;
  try {
    await bounded(() => initial.start());
    const first = await bounded(() => initial.run('report 3', { sessionId }));
    assert.equal(first.finalResponse, 'catalog:ok | total:21');
    assert.equal(first.finishReason, 'completed');
    const admission = first.events[0];
    assert.equal(admission.type, 'agent/inbox/spliced');
    const user = first.events.find(event => event.type === 'user/message');
    assert.equal(user.data.id, admission.data.inserted[0].id);
    assert.equal(user.surfaceOp, 'append');
    assert.equal(user.sourceEventSeqs, undefined);
    toolRounds = first.events.filter(event => event.type === 'step/start').length;
    assert.equal(toolRounds, 2);
    const failed = await bounded(() => initial.run('loop', { sessionId: 'failed-session' }));
    assert.equal(failed.finishReason, 'error');
    assert.equal(failed.events.findLast(event => event.type === 'turn/end').data.reason.error.message, 'round_limit');
    await bounded(() => initial.run('remember go-ts-compat', { sessionId }));
    const slash = await bounded(() => initial.run('  /compact  ', { sessionId: 'slash-fallback' }));
    assert.equal(slash.finalResponse, 'echo:   /compact  ');
    const picture = await bounded(() => initial.run([
      { type: 'text', text: 'synthetic image' },
      imageBlock(png, 'image/png', 'fixture.png'),
    ], { sessionId: 'image-session' }));
    assert.equal(picture.finishReason, 'completed');
    assert.equal(picture.finalResponse, 'echo: synthetic image');
    assert.equal(picture.events.find(event => event.type === 'user/message').data.content[1].attachment.attachmentId, imageID(png));
    assert.ok(!JSON.stringify(picture.events).includes(png));
  } finally { await initial.close(); }

  const restarted = client(port);
  try {
    const restored = await bounded(() => restarted.resumeSession(sessionId));
    assert.equal(await bounded(() => restored.getWorkingDirectory()), await realpath(temporary));
    const selected = join(await realpath(temporary), 'selected');
    await mkdir(selected, { recursive: true });
    assert.equal(await bounded(() => restored.setWorkingDirectory('selected')), selected);
    assert.equal(await bounded(() => restored.getWorkingDirectory()), selected);
    const reply = await bounded(() => restored.run('recall'));
    assert.equal(reply.finalResponse, 'recall: go-ts-compat');
    assert.equal(reply.finishReason, 'completed');
    return { language: port.name, officialClientVersion: manifest.version, toolRounds,
      observedError: 'round_limit', resumedText: reply.finalResponse, workingDirectory: true, imageUpload: true };
  } finally { await restarted.close(); }
}

async function compactCommand(port) {
  const harness = client(port, port.name + '-compact', true);
  try {
    const response = await bounded(() => harness.run('/压缩', { sessionId: 'empty-compaction' }));
    assert.equal(response.finalResponse, 'No compactable history yet.');
    assert.equal(response.finishReason, 'completed');
    assert.deepEqual(response.events.map(event => event.type), ['command/run', 'command/done']);
    return true;
  } finally { await harness.close(); }
}

// The high-level run() stops at the first parent idle notification.
// Use the client's filtered subscription plus session/wait for the tree.
async function childTree(port) {
  const release = Promise.withResolvers();
  const root = 'price-desk';
  const scope = { sessionId: root };
  let checked = false;
  await withModel(async (body, res) => {
    const input = currentInput(body);
    if (input.hasText('other-session')) return messagesAnswer(res, 'other-result');
    if (input.hasText('child-partial')) return messagesAnswer(res, 'needs-review');
    if (input.hasText('child-proof')) {
      await release.promise;
      return messagesAnswer(res, 'child-partial', 1, 'max_tokens');
    }
    if (input.hasResult('task-call')) return messagesAnswer(res, 'pending');
    if (!input.hasText('lead-request')) return messagesAnswer(res, 'unexpected input');
    messagesToolCalls(res, [{ type: 'tool_use', id: 'task-call', name: 'subagent',
      input: { name: 'price', description: 'check price', prompt: 'child-proof' } }]);
  }, async (env, requests) => {
    const client = new HarnessClient({}, {
      command: port.command, args: [...port.args, '--profile', 'sdk-minimal', '--patch', resolve('examples/spawn.patch.yml')],
      cwd: temporary, description: 'session tree ' + port.name,
      initializeTimeoutMs: 4000, requestTimeoutMs: 4000, shutdownTimeoutMs: 2000,
      environment: () => ({ PATH: process.env.PATH, DSH_HOME: join(temporary, 'tree-' + port.name),
        DSH_PROFILE: '', DSH_STORE: '', DEEPSEEK_BASE_URL: env.DSH_BASE_URL, DEEPSEEK_API_KEY: env.DEEPSEEK_API_KEY }),
    });
    const tree = client.subscribeSessionTree(root);
    const missing = client.subscribeSessionTree('unrelated');
    const frames = [];
    try {
      await client.initialize({ cwd: temporary, provider: 'deepseek-official', model: 'deepseek-v4-pro' });
      await client.prompt(root, [{ type: 'text', text: 'lead-request' }]);
      await bounded(async () => {
        for (;;) {
          const f = await tree.next();
          frames.push(f);
          if (f.method === 'session.status' && f.params.sessionId === root && f.params.status === 'idle') break;
        }
      });
      assert.ok(frames.some(f => f.method === 'subagent.started'));
      assert.ok(!frames.some(f => f.method === 'subagent.finished'));
      const wait = client.request('session/wait', scope);
      wait.catch(() => {});
      await client.prompt('other', [{ type: 'text', text: 'other-session' }]);
      await client.request('session/wait', { sessionId: 'other' });
      release.resolve();
      await wait;
      for (let f; (f = tree.tryNext()) !== undefined;) frames.push(f);
      assert.equal(missing.tryNext(), undefined);
      assert.ok(!frames.some(f => f.params.sessionId === 'other'));
      const started = frames.find(f => f.method === 'subagent.started').params;
      const ended = frames.filter(f => f.method === 'subagent.finished');
      assert.equal(ended.length, 1);
      assert.equal(ended[0].params.childSessionId, started.childSessionId);
      assert.equal(ended[0].params.status, 'error');
      assert.equal(ended[0].params.stopReason, 'max-tokens');
      const turns = id => frames.filter(f => f.method === 'session.event' && f.params.sessionId === id
        && f.params.event.type === 'turn/end').map(f => f.params.event.data.reason.kind);
      assert.deepEqual(turns(started.childSessionId), ['max-tokens']);
      assert.deepEqual(turns(root), ['completed', 'completed']);
      assert.equal(requests.length, 5);
      assert.ok(currentInput(requests.at(-1).body).hasText('child-partial'));
      checked = true;
    } finally {
      release.resolve();
      tree.close();
      missing.close();
      await client.close();
    }
  });
  return checked;
}

async function crossLanguage() {
  const sessionId = 'cross-language';
  const go = client(ports[0], 'shared');
  try {
    await bounded(() => go.run('remember from-go', { sessionId }));
  } finally { await go.close(); }
  const ts = client(ports[1], 'shared');
  try {
    const handle = await bounded(() => ts.resumeSession(sessionId));
    assert.equal((await bounded(() => handle.run('recall'))).finalResponse, 'recall: from-go');
    await bounded(() => handle.run('remember from-ts'));
  } finally { await ts.close(); }
  const restored = client(ports[0], 'shared');
  try {
    const handle = await bounded(() => restored.resumeSession(sessionId));
    assert.equal((await bounded(() => handle.run('recall'))).finalResponse, 'recall: from-ts');
  } finally { await restored.close(); }
  return ['go', 'ts', 'go'];
}

try {
  for (const port of ports) summary.push({ ...await interact(port), nativeCompact: await compactCommand(port), tree: await childTree(port) });
  const resumedAcrossLanguages = selection === 'both' ? await crossLanguage() : undefined;
  console.log(JSON.stringify({ clients: summary, resumedAcrossLanguages }, null, 2));
} finally {
  await rm(temporary, { recursive: true, force: true });
}
