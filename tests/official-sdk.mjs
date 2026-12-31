import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { once } from 'node:events';
import { mkdir, mkdtemp, readdir, rm } from 'node:fs/promises';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { createInterface } from 'node:readline';

const entry = process.argv[2];
const node = process.argv[3] ?? process.execPath;
const version = '0.2.3-alpha.3';
const mode = process.argv[4] ?? 'complete';
if (!entry || !['complete', 'shutdown', 'eof'].includes(mode)) {
  console.error('Usage: npm run compare:official -- <official-dsh-lib/bin.js> [Node 24.22.3+ executable] [complete|shutdown|eof]');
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
const text = 'Hello 世界';
const model = 'deepseek-v4-pro';
const sse = [
  { type: 'message_start', message: { id: 'fixture-msg', model, usage: { input_tokens: 3, output_tokens: 0 } } },
  { type: 'content_block_start', index: 0, content_block: { type: 'text', text } },
  { type: 'content_block_stop', index: 0 },
  { type: 'message_delta', delta: { stop_reason: 'end_turn' }, usage: { output_tokens: 1 } },
  { type: 'message_stop' },
].map(event => `event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`).join('');
const providerArrived = Promise.withResolvers();
const providerClosed = Promise.withResolvers();
const server = createServer(async (request, response) => {
  try {
    const fragments = [];
    for await (const fragment of request) fragments.push(fragment);
    const body = JSON.parse(Buffer.concat(fragments).toString());
    requests.push({ method: request.method, path: request.url, model: body.model, stream: body.stream,
      promptReceived: body.messages.some(message => message.content.some(block => block.text === prompt)) });
    if (mode !== 'complete') {
      response.once('close', providerClosed.resolve);
      providerArrived.resolve();
      return;
    }
    response.writeHead(200, { 'Content-Type': 'text/event-stream' });
    response.end(sse);
  } catch {
    response.writeHead(400).end();
  }
});

let child;
let closed;
let lines;
let timer;
try {
  await mkdir(workspace);
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  child = spawn(node, [bin, '--profile', 'sdk-minimal'], {
    cwd: workspace,
    env: { ...env, DSH_HOME: runtime, DSH_AGENTS_HOME: join(root, 'agent-home'),
      DEEPSEEK_BASE_URL: 'http://127.0.0.1:' + server.address().port, DEEPSEEK_API_KEY: 'fixture-only' },
  });
  closed = once(child, 'close');
  child.stderr.resume();
  lines = createInterface({ input: child.stdout });
  const input = lines[Symbol.asyncIterator]();
  timer = setTimeout(() => child.kill('SIGKILL'), 20_000);
  const received = [];

  async function rpc(id, method, params) {
    child.stdin.write(JSON.stringify({ jsonrpc: '2.0', id, method, params }) + '\n');
    for (;;) {
      const frame = await input.next();
      assert.ok(!frame.done, `Original DSH closed before ${method} response`);
      const message = JSON.parse(frame.value);
      received.push(message);
      if (message.id === id) {
        assert.ok(!message.error, `Original DSH rejected ${method}`);
        return message.result;
      }
    }
  }

  const initialized = await rpc(1, 'initialize', { cwd: workspace, provider: 'deepseek-official', model });
  assert.equal(initialized.serverInfo.name, 'deepseek-harness-sdk-runtime');
  const contentBlocks = [{ type: 'text', text: prompt }];
  const receipt = await rpc(2, 'session/prompt', { sessionId: 'demo', contentBlocks });
  assert.equal(typeof receipt.messageId, 'string');
  if (mode !== 'complete') {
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
