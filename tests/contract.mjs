import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { mkdtemp, rm, readdir } from 'node:fs/promises';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';

const ports = [
  ['Go', './dist/dsh-go', []],
  ['TypeScript', process.execPath, ['dist/ts/cli.js']],
];
const environment = (extra = {}) => ({
  ...Object.fromEntries(Object.entries(process.env).filter(([key]) => !key.startsWith('DSH_') && key !== 'DEEPSEEK_API_KEY')),
  ...extra,
});
function cli(port, args, extra, input) {
  const [language, bin, base] = port;
  const result = spawnSync(bin, [...base, ...args], {
    env: environment(extra), input, encoding: 'utf8', timeout: 5000,
  });
  assert.ifError(result.error);
  assert.ok([0, 1, 2].includes(result.status), language);
  const output = result.stdout.trim().split('\n').filter(Boolean).map(line => JSON.parse(line));
  return { status: result.status, output, code: result.stderr.trim() };
}
function both(args, env, input) {
  const results = ports.map(port => cli(port, args, env, input));
  assert.deepEqual(results[0], results[1]);
  return results[0];
}
function run(prompt, env) {
  const result = both(['run', prompt], env);
  assert.equal(result.status, 0, result.code);
  assert.equal(result.output.length, 1);
  assert.equal(result.code, '');
  return result.output[0];
}
function eventTypes(result, expected) {
  assert.deepEqual(result.events.map(event => event.type), expected);
  assert.deepEqual(result.events.map(event => event.seq), expected.map((_, i) => i + 1));
}
function execute(port, args, extra) {
  const [, bin, base] = port;
  const child = spawn(bin, [...base, ...args], { env: environment(extra) });
  const chunks = [];
  child.stderr.on('data', chunk => chunks.push(chunk));
  child.stdout.resume();
  return new Promise((resolve, reject) => {
    child.on('error', reject);
    child.on('close', status => resolve({ status, code: Buffer.concat(chunks).toString().trim() }));
  });
}

test('chapter 01 single model response and stable event order', () => {
  const result = run('hello');
  assert.equal(result.text, 'echo: hello');
  eventTypes(result, ['turn.started', 'model.request', 'turn.completed']);
  assert.equal(result.events[1].round, 1);
  assert.deepEqual(both(['run', '  ']), { status: 1, output: [], code: 'invalid_prompt' });
});

test('chapter 02 tool calls preserve order and results return to the model', () => {
  const result = run('report 3');
  assert.equal(result.text, 'catalog:ok | total:21');
  eventTypes(result, ['turn.started', 'model.request', 'tool.request', 'tool.result',
    'tool.request', 'tool.result', 'model.request', 'turn.completed']);
  assert.deepEqual(result.events.filter(event => event.type === 'tool.result').map(({ callId, text }) => [callId, text]),
    [['call-1', 'catalog:ok'], ['call-2', 'total:21']]);
  assert.equal(run('total bad').events[3].code, 'invalid_arguments');
  assert.equal(run('missing-tool').events[3].code, 'unknown_tool');
  assert.deepEqual(both(['run', 'loop'], { DSH_MAX_ROUNDS: '2' }),
    { status: 1, output: [], code: 'round_limit' });
});

test('chapter 03 profile denies undisclosed registered tools and rejects unknown configuration', () => {
  const result = run('report 3', { DSH_PROFILE: 'status-only' });
  assert.equal(result.text, 'catalog:ok | tool_denied');
  assert.equal(result.events[5].code, 'tool_denied');
  assert.deepEqual(both(['run', 'hello'], { DSH_PROFILE: 'misspelled' }),
    { status: 1, output: [], code: 'invalid_config' });
});

test('chapter 04 restart, cross-language history, and failed turns stay out of the journal', async () => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-store-test-'));
  const env = { DSH_STORE: root };
  try {
    assert.equal(cli(ports[0], ['run', 'remember 京东订单'], env).status, 0);
    assert.equal(cli(ports[1], ['run', 'loop'], { ...env, DSH_MAX_ROUNDS: '2' }).code, 'round_limit');
    assert.equal(cli(ports[1], ['run', 'recall'], env).output[0].text, 'recall: 京东订单');
    assert.equal(cli(ports[0], ['run', 'recall'], env).output[0].text, 'recall: 京东订单');
    const { status, output } = both(['replay', 'demo'], env);
    assert.equal(status, 0);
    assert.deepEqual(output[0].map(turn => [turn.revision, turn.text]),
      [[1, 'echo: remember 京东订单'], [2, 'recall: 京东订单'], [3, 'recall: 京东订单']]);
    assert.equal(both(['run', 'hello'], { ...env, DSH_SESSION: '../escape' }).code, 'invalid_session');
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

const deadline = { timeout: 10000 };
async function withModel(handler, run) {
  const requests = [];
  const server = createServer(async (req, res) => {
    try {
      const parts = [];
      for await (const part of req) parts.push(part);
      const body = JSON.parse(Buffer.concat(parts));
      requests.push({ method: req.method, url: req.url, body });
      await handler(body, res);
    } catch {
      res.destroy();
    }
  });
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  const env = {
    DSH_PROVIDER: 'deepseek', DSH_BASE_URL: `http://127.0.0.1:${server.address().port}`,
    DSH_MODEL: 'test-model', DEEPSEEK_API_KEY: 'synthetic-fixture',
  };
  try {
    await run(env, requests);
  } finally {
    server.closeAllConnections();
    await new Promise(resolve => server.close(resolve));
  }
}
function streamed(res, deltas) {
  res.writeHead(200, { 'Content-Type': 'text/event-stream' });
  res.end(deltas.map(delta => 'data: ' + JSON.stringify({ choices: [{ index: 0, delta }] }) + '\r\n\r\n').join('')
    + 'data: [DONE]\r\n\r\n');
}
function asyncCli(port, args, env) {
  const [, bin, base] = port;
  return new Promise((resolve, reject) => {
    const child = spawn(bin, [...base, ...args], { env: environment(env) });
    const output = [], errors = [];
    child.stdout.on('data', chunk => output.push(chunk));
    child.stderr.on('data', chunk => errors.push(chunk));
    child.on('error', reject);
    child.on('close', status => {
      const body = Buffer.concat(output).toString().trim();
      resolve({ status, body: body ? JSON.parse(body) : null, code: Buffer.concat(errors).toString().trim() });
    });
  });
}

test('chapter 05 concurrent Go and TS turns cannot overwrite a revision', deadline, async () => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-store-race-'));
  let waiting;
  try {
    await withModel((_body, res) => {
      if (!waiting) { waiting = res; return; }
      streamed(waiting, [{ content: 'a' }]);
      streamed(res, [{ content: 'b' }]);
    }, async env => {
      const options = { ...env, DSH_STORE: root };
      const outcomes = await Promise.all(ports.map(port => execute(port, ['run', 'one'], options)));
      assert.deepEqual(outcomes.map(item => item.status).sort(), [0, 1]);
      assert.equal(outcomes.find(item => item.status === 1).code, 'session_conflict');
      assert.deepEqual(await readdir(join(root, 'demo')), ['00000001.json']);
    });
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('chapter 05 HTTP sends schemas and merges fragmented concurrent tool calls over SSE', deadline, async () => {
  await withModel((body, res) => {
    if (body.messages.at(-1).role === 'tool') return streamed(res, [{ content: '合' }, { content: '计' }]);
    return streamed(res, [
      { tool_calls: [
        { index: 1, id: 'call-b', type: 'function', function: { name: 'catalog_', arguments: '{"quantity":' } },
        { index: 0, id: 'call-a', type: 'function', function: { name: 'catalog_status', arguments: '{}' } },
      ] },
      { tool_calls: [{ index: 1, function: { name: 'total', arguments: '3}' } }] },
    ]);
  }, async (env, requests) => {
    const results = await Promise.all(ports.map(port => asyncCli(port, ['run', 'report'], env)));
    assert.deepEqual(results[0], results[1]);
    assert.equal(results[0].body.text, '合计');
    assert.deepEqual(results[0].body.events.filter(e => e.type === 'tool.result').map(e => e.text),
      ['catalog:ok', 'total:21']);
    assert.equal(requests.length, 4);
    for (const req of requests) {
      assert.equal(req.url, '/chat/completions');
      assert.equal(req.method, 'POST');
      assert.equal(req.body.model, 'test-model');
      assert.equal(req.body.stream, true);
      assert.equal(req.body.thinking.type, 'disabled');
      assert.deepEqual(req.body.tools.map(tool => tool.function.name), ['catalog_status', 'catalog_total']);
    }
    for (const req of requests.filter(({ body }) => body.messages.length > 1)) {
      assert.deepEqual(req.body.messages.slice(-2), [
        { role: 'tool', tool_call_id: 'call-a', content: 'catalog:ok' },
        { role: 'tool', tool_call_id: 'call-b', content: 'total:21' },
      ]);
    }
    const restricted = await asyncCli(ports[0], ['run', 'report'], { ...env, DSH_PROFILE: 'status-only' });
    assert.equal(restricted.status, 0);
    assert.deepEqual(requests.at(-2).body.tools.map(tool => tool.function.name), ['catalog_status']);
    const restrictedTS = await asyncCli(ports[1], ['run', 'report'], { ...env, DSH_PROFILE: 'status-only' });
    assert.deepEqual(restricted, restrictedTS);
    assert.deepEqual(requests.at(-2).body.tools.map(tool => tool.function.name), ['catalog_status']);
  });
});

test('chapter 05 rejects HTTP failure, invalid SSE, and a stream without DONE', deadline, async () => {
  await withModel((body, res) => {
    const prompt = body.messages[0].content;
    if (prompt === 'http') {
      res.writeHead(429);
      res.end('untrusted provider error');
      return;
    }
    res.writeHead(200);
    res.end(prompt === 'invalid' ? 'data: nope\n\n' : 'data: {"choices":[]}\n\n');
  }, async env => {
    for (const [prompt, code] of [['http', 'provider_http'], ['invalid', 'provider_stream'], ['truncated', 'provider_stream']]) {
      const outcomes = await Promise.all(ports.map(port => asyncCli(port, ['run', prompt], env)));
      assert.deepEqual(outcomes, ports.map(() => ({ status: 1, body: null, code })));
    }
  });
});

test('chapter 06 JSON-RPC framing, notifications and error recovery over the same stdio stream', () => {
  const input = [
    'malformed',
    JSON.stringify({ jsonrpc: '2.0', method: 'run', id: 1, params: { prompt: 'total 2' } }),
    JSON.stringify({ jsonrpc: '2.0', method: 'run', params: { prompt: 'hello' } }),
    JSON.stringify({ jsonrpc: '2.0', method: 'missing', id: 'next' }),
    JSON.stringify({ jsonrpc: '2.0', method: 'run', id: 3, params: { prompt: 4 } }),
    JSON.stringify({ jsonrpc: '2.0', method: 'run', id: 4, params: { prompt: 'loop' } }),
    JSON.stringify({ jsonrpc: '2.0', method: 'shutdown', id: 5 }),
    JSON.stringify({ jsonrpc: '2.0', method: 'run', id: 6, params: { prompt: 'never' } }),
  ].join('\n') + '\n';
  const { status, output, code } = both(['rpc'], { DSH_MAX_ROUNDS: '2' }, input);
  assert.equal(status, 0);
  assert.equal(code, '');
  assert.deepEqual(output.map(item => [item.jsonrpc, item.id, item.error?.code]), [
    ['2.0', null, -32700], ['2.0', 1, undefined], ['2.0', 'next', -32601],
    ['2.0', 3, -32602], ['2.0', 4, -32000], ['2.0', 5, undefined],
  ]);
  assert.equal(output[1].result.text, 'total:14');
  assert.equal(output[4].error.message, 'round_limit');
  assert.equal(output[5].result, null);
});

test('chapter 06 live RPC reads one frame before EOF and persists a notification', deadline, async () => {
  const { createInterface } = await import('node:readline');
  const { once } = await import('node:events');
  const root = await mkdtemp(join(tmpdir(), 'dsh-rpc-test-'));
  try {
    for (const [language, bin, base] of ports) {
      const child = spawn(bin, [...base, 'rpc'], { env: environment({ DSH_STORE: root }) });
      const closed = once(child, 'close');
      const lines = createInterface({ input: child.stdout });
      const output = lines[Symbol.asyncIterator]();
      const send = (method, params, id) =>
        child.stdin.write(JSON.stringify({ jsonrpc: '2.0', id, method, params }) + '\n');
      try {
        send('run', { prompt: 'remember synthetic-order', session: language });
        send('replay', { session: language }, null);
        const reply = JSON.parse((await output.next()).value);
        assert.equal(reply.id, null);
        assert.equal(reply.result[0].text, 'echo: remember synthetic-order');
        const cross = cli(ports.find(([name]) => name !== language), ['replay', language], { DSH_STORE: root });
        assert.deepEqual(cross.output[0], reply.result);
        send('shutdown', {}, 2);
        assert.deepEqual(JSON.parse((await output.next()).value), { jsonrpc: '2.0', id: 2, result: null });
        assert.deepEqual(await closed, [0, null]);
      } finally {
        lines.close();
        child.stdin.destroy();
        if (child.exitCode === null) child.kill();
      }
    }
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('chapter 05 SSE framing survives UTF-8 chunk cuts, multi-line data, and comments', deadline, async () => {
  await withModel(async (_body, res) => {
    const prefix = Buffer.from(': keepalive\r\nid: 7\r\ndata: {"choices": [\r\ndata: {"index":0,"delta":{"content":"合');
    res.writeHead(200, { 'Content-Type': 'text/event-stream' });
    res.write(prefix.subarray(0, -1));
    await new Promise(resolve => setImmediate(resolve));
    res.end(Buffer.concat([prefix.subarray(-1), Buffer.from('"}}]}\r\n\r\ndata: [DONE]\r\n\r\n')]));
  }, async env => {
    const results = await Promise.all(ports.map(port => asyncCli(port, ['run', 'hello'], env)));
    assert.deepEqual(results[0], results[1]);
    assert.equal(results[0].status, 0);
    assert.equal(results[0].body.text, '合');
  });
});

test('chapter 07 installs an opt-in tool plugin in both runtimes', () => {
  assert.equal(run('label 3').text, 'unknown_tool');
  const enabled = { DSH_EXTENSIONS: 'catalog-label' };
  assert.equal(run('label 3', enabled).text, 'label:3');
  assert.equal(run('label 0', enabled).events[3].code, 'invalid_arguments');
  assert.equal(run('label 3', { ...enabled, DSH_PROFILE: 'status-only' }).events[3].code, 'tool_denied');
  assert.deepEqual(both(['run', 'hello'], { DSH_EXTENSIONS: 'catalog-label,catalog-label' }),
    { status: 1, output: [], code: 'duplicate_tool' });
  assert.deepEqual(both(['run', 'hello'], { DSH_EXTENSIONS: 'typo' }),
    { status: 1, output: [], code: 'invalid_config' });
});

test('chapter 07 plugin schema reaches the real provider boundary only when allowed', deadline, async () => {
  await withModel((_body, res) => streamed(res, [{ content: 'ready' }]), async (env, requests) => {
    const enabled = { ...env, DSH_EXTENSIONS: 'catalog-label' };
    for (const port of ports) {
      assert.equal((await asyncCli(port, ['run', 'hello'], enabled)).status, 0);
      const names = requests.at(-1).body.tools.map(tool => tool.function.name);
      assert.deepEqual(names, ['catalog_status', 'catalog_total', 'catalog_label']);
      assert.equal((await asyncCli(port, ['run', 'hello'], { ...enabled, DSH_PROFILE: 'status-only' })).status, 0);
      assert.deepEqual(requests.at(-1).body.tools.map(tool => tool.function.name), ['catalog_status']);
    }
  });
});

test('chapter 06 malformed UTF-8 and bare carriage returns do not split frames', () => {
  const request = id => JSON.stringify({ jsonrpc: '2.0', id, method: 'run', params: { prompt: 'hello' } });
  const broken = Buffer.from(request(1).replace('hello', '\u00ff'), 'latin1');
  const input = Buffer.concat([
    broken, Buffer.from('\n' + request(2) + '\r' + request(3) + '\n' + request(4) + '\r\n'),
  ]);
  const { status, output, code } = both(['rpc'], {}, input);
  assert.equal(status, 0);
  assert.equal(code, '');
  assert.deepEqual(output.map(item => [item.id, item.error?.code]), [[null, -32700], [null, -32700], [4, undefined]]);
  assert.equal(output.at(-1).result.text, 'echo: hello');
});

test('chapter 05 rejects a non-array tool delta and oversized UTF-8 data line', deadline, async () => {
  await withModel((body, res) => {
    const large = body.messages[0].content === 'large';
    streamed(res, [large ? { content: '中'.repeat(400_000) } : { content: 'partial', tool_calls: '' }]);
  }, async env => {
    for (const prompt of ['malformed', 'large']) {
      const outcomes = await Promise.all(ports.map(port => asyncCli(port, ['run', prompt], env)));
      assert.deepEqual(outcomes.map(item => [item.status, item.code]), [[1, 'provider_stream'], [1, 'provider_stream']]);
      assert.ok(outcomes.every(item => item.body === null));
    }
  });
});
