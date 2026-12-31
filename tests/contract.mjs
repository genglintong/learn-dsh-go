import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { appendFile, mkdtemp, readFile, rm, readdir, unlink, writeFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';

const ports = [
  ['Go', process.env.DSH_TEST_GO_BIN || './dist/dsh-go', []],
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

test('chapter 08 successful and failed attempts project independently from conversation history', async () => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-attempts-'));
  const env = { DSH_STORE: root, DSH_AUDIT: '1' };
  try {
    assert.equal(cli(ports[0], ['run', 'remember synthetic-phrase'], env).status, 0);
    assert.equal(cli(ports[1], ['run', 'loop'], { ...env, DSH_MAX_ROUNDS: '2' }).code, 'round_limit');
    const read = both(['attempts', 'demo'], env);
    assert.equal(read.status, 0);
    const attempts = read.output[0];
    assert.equal(attempts.length, 2);
    const committed = attempts.find(attempt => attempt.status === 'committed');
    assert.equal(committed.revision, 1);
    assert.deepEqual(committed.events.map(event => event.type), ['turn.started', 'model.request', 'turn.completed']);
    const failed = attempts.find(attempt => attempt.status === 'failed');
    assert.equal(failed.events.at(-1).code, 'round_limit');
    assert.deepEqual(failed.events.map(({ seq }) => seq), [1, 2, 3, 4, 5, 6]);
    assert.ok(!JSON.stringify(attempts).includes('synthetic-phrase'));
    assert.ok(!JSON.stringify(attempts).includes('catalog:ok'));
    for (const attempt of attempts) {
      const data = await readFile(join(root, '.attempts', 'demo', attempt.id + '.jsonl'), 'utf8');
      assert.ok(!data.includes('synthetic-phrase') && !data.includes('catalog:ok'));
      for (const line of data.trimEnd().split('\n')) {
        assert.ok(Object.keys(JSON.parse(line)).every(key => ['seq', 'type', 'round', 'code'].includes(key)));
      }
    }
    const records = both(['replay', 'demo'], env).output[0];
    assert.equal(records.length, 1);
    assert.equal(records[0].attemptId, committed.id);
    assert.equal(records[0].text, 'echo: remember synthetic-phrase');
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('chapter 08 RPC progress precedes provider completion and crash leaves only an unclosed attempt', deadline, async t => {
  const { createInterface } = await import('node:readline');
  const { once } = await import('node:events');
  const root = await mkdtemp(join(tmpdir(), 'dsh-crash-'));
  try {
    for (const port of ports) assert.equal(cli(port, ['attempts', 'demo'], { DSH_STORE: root }).status, 0);
    let onRequest;
    await withModel(() => onRequest(), async env => {
      const options = { ...env, DSH_STORE: root, DSH_AUDIT: '1' };
      for (const [language, bin, base] of ports) {
        const hit = new Promise(resolve => { onRequest = resolve; });
        const child = spawn(bin, [...base, 'rpc'], { env: environment(options) });
        const closed = once(child, 'close');
        const abort = () => child.kill();
        t.signal.addEventListener('abort', abort, { once: true });
        const lines = createInterface({ input: child.stdout });
        const output = lines[Symbol.asyncIterator]();
        try {
          const frame = JSON.stringify({ jsonrpc: '2.0', id: 5, method: 'run',
            params: { prompt: 'synthetic-crash', session: language, events: true } });
          child.stdin.write(frame + '\n');
          const received = [];
          for (let i = 0; i < 2; i++) received.push(JSON.parse((await output.next()).value));
          assert.deepEqual(received, ['turn.started', 'model.request'].map((type, i) => ({
            jsonrpc: '2.0', method: 'run/event', params: { requestId: 5, event: {
              seq: i + 1, type, ...(i ? { round: 1 } : {}),
            } },
          })));
          await hit; // Hold the actual SSE request open while checking durable progress.
          const [before] = cli(ports.find(([name]) => name !== language), ['attempts', language], options).output[0];
          assert.equal(before.status, 'unclosed');
          assert.deepEqual(before.events, received.map(message => message.params.event));
          child.kill('SIGKILL');
          await closed;
          assert.deepEqual(both(['attempts', language], options).output[0], [before]);
          assert.deepEqual(both(['replay', language], options).output[0], []);
        } finally {
          lines.close();
          child.stdin.destroy();
          t.signal.removeEventListener('abort', abort);
          if (child.exitCode === null && child.signalCode === null) child.kill();
        }
      }
    });
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('chapter 08 reports a complete corrupt row and ignores a torn last row', async () => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-audit-torn-'));
  const env = { DSH_STORE: root, DSH_AUDIT: '1' };
  try {
    assert.equal(cli(ports[0], ['run', 'hello'], env).status, 0);
    const before = both(['attempts', 'demo'], env);
    const [{ id }] = before.output[0];
    const file = join(root, '.attempts', 'demo', id + '.jsonl');
    await appendFile(file, '{"seq"');
    assert.deepEqual(both(['attempts', 'demo'], env), before);
    await appendFile(file, '\n');
    assert.deepEqual(both(['attempts', 'demo'], env), { status: 1, output: [], code: 'audit_corrupt' });
    assert.equal(both(['replay', 'demo'], env).output[0][0].text, 'echo: hello');
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('chapter 08 audit startup failure prevents any provider request', deadline, async () => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-audit-io-'));
  try {
    await writeFile(join(root, '.attempts'), 'synthetic obstruction');
    await withModel((_body, res) => streamed(res, [{ content: 'unexpected' }]), async (env, requests) => {
      const options = { ...env, DSH_STORE: root, DSH_AUDIT: '1' };
      const outcomes = await Promise.all(ports.map(port => asyncCli(port, ['run', 'should-not-run'], options)));
      assert.deepEqual(outcomes, ports.map(() => ({ status: 1, body: null, code: 'audit_io' })));
      assert.equal(requests.length, 0);
    });
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('chapter 08 live notifications correlate to IDs and precede a final result or error', () => {
  const input = [
    { id: 'ok', method: 'run', params: { prompt: 'hello', events: true } },
    { id: 'fail', method: 'run', params: { prompt: 'loop', events: true } },
    { method: 'run', params: { prompt: 'invisible', events: true } },
    { id: 'invalid', method: 'run', params: { prompt: 'hello', events: null } },
    { id: 4, method: 'shutdown' },
  ].map(request => JSON.stringify({ jsonrpc: '2.0', ...request })).join('\n') + '\n';
  const { status, output } = both(['rpc'], { DSH_MAX_ROUNDS: '1' }, input);
  assert.equal(status, 0);
  assert.deepEqual(output.map(frame => frame.params ? [frame.params.requestId, frame.params.event.type] :
    [frame.id, frame.error?.code]), [
    ['ok', 'turn.started'], ['ok', 'model.request'], ['ok', 'turn.completed'], ['ok', undefined],
    ['fail', 'turn.started'], ['fail', 'model.request'], ['fail', -32000],
    ['invalid', -32602], [4, undefined],
  ]);
  assert.equal(output[3].result.text, 'echo: hello');
  assert.equal(output[6].error.message, 'round_limit');
});

test('chapter 08 a committed reference makes missing attempt evidence explicit', async () => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-audit-missing-'));
  const env = { DSH_STORE: root, DSH_AUDIT: '1' };
  try {
    assert.equal(cli(ports[1], ['run', 'hello'], env).status, 0);
    const records = both(['replay', 'demo'], env).output[0];
    await unlink(join(root, '.attempts', 'demo', records[0].attemptId + '.jsonl'));
    assert.deepEqual(both(['attempts', 'demo'], env), { status: 1, output: [], code: 'audit_corrupt' });
    assert.deepEqual(both(['replay', 'demo'], env).output[0], records);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('chapter 08 attempt metadata requires canonical keys and accepts equivalent integers', async () => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-audit-keys-'));
  const env = { DSH_STORE: root, DSH_AUDIT: '1' };
  try {
    assert.equal(cli(ports[0], ['run', 'hello'], env).status, 0);
    const expected = both(['attempts', 'demo'], env);
    const [{ id }] = expected.output[0];
    const file = join(root, '.attempts', 'demo', id + '.jsonl');
    const original = await readFile(file, 'utf8');
    await writeFile(file, original.replace('"seq":1', '"seq":1.0'));
    assert.deepEqual(both(['attempts', 'demo'], env), expected);
    await writeFile(file, original.replace('"seq":1', '"SEQ":1'));
    assert.deepEqual(both(['attempts', 'demo'], env), { status: 1, output: [], code: 'audit_corrupt' });
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('chapter 08 a concurrent commit loser remains a failed attempt', deadline, async () => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-audit-race-'));
  let waiting;
  try {
    await withModel((_body, response) => {
      if (!waiting) {
        waiting = response;
        return;
      }
      streamed(waiting, [{ content: 'first-writer' }]);
      streamed(response, [{ content: 'second-writer' }]);
    }, async env => {
      const options = { ...env, DSH_STORE: root, DSH_AUDIT: '1' };
      const outcomes = await Promise.all(ports.map(port => execute(port, ['run', 'race'], options)));
      assert.deepEqual(outcomes.map(item => item.status).sort(), [0, 1]);
      const attempts = both(['attempts', 'demo'], options).output[0];
      assert.equal(attempts.length, 2);
      const [revision] = both(['replay', 'demo'], options).output[0];
      assert.equal(attempts.find(attempt => attempt.status === 'committed').id, revision.attemptId);
      const loser = attempts.find(attempt => attempt.status === 'failed');
      assert.deepEqual(loser.events.slice(-2).map(event => [event.type, event.code]),
        [['turn.completed', undefined], ['attempt.failed', 'session_conflict']]);
    });
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

// The pinned official SDK launches a line-JSON transport. Exercise the same
// process boundary with deterministic HTTP barriers before using the npm SDK.
async function sdkProcess(port, env, t) {
  const { createInterface } = await import('node:readline');
  const { once } = await import('node:events');
  const [, binary, base] = port;
  const child = spawn(binary, [...base, '--profile', 'sdk-minimal'], { env: environment(env) });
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
      const receiver = pending.get(frame.id);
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
  child.stderr.resume();
  let counter = 0;
  return {
    frames,
    request(method, params = {}) {
      const id = ++counter;
      return new Promise((resolve, reject) => {
        pending.set(id, { resolve, reject });
        child.stdin.write(JSON.stringify({ jsonrpc: '2.0', id, method, params }) + '\n', error => {
          if (error) { pending.delete(id); reject(error); }
        });
      });
    },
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

const sdkRoute = root => ({ cwd: root, provider: 'scripted', model: 'fixture' });
const sdkPrompt = (sessionId, text) => ({ sessionId, contentBlocks: [{ type: 'text', text }] });

function sdkEvents(frames, session) {
  return frames.filter(frame => frame.method === 'session.event' && frame.params.sessionId === session)
    .map(frame => frame.params.event);
}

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

function messagesAnswer(response, text) {
  const events = [
    { type: 'message_start', message: { id: 'fixture', model: 'fixture-model', content: [], usage: { input_tokens: 1 } } },
    { type: 'content_block_start', index: 0, content_block: { type: 'text', text: '' } },
    { type: 'content_block_delta', index: 0, delta: { type: 'text_delta', text } },
    { type: 'content_block_stop', index: 0 },
    { type: 'message_delta', delta: { stop_reason: 'end_turn' }, usage: { output_tokens: 1 } },
    { type: 'message_stop' },
  ];
  response.writeHead(200, { 'Content-Type': 'text/event-stream' });
  response.end(events.map(event => 'event: ' + event.type + '\ndata: ' + JSON.stringify(event) + '\n\n').join(''));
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
            { type: 'tool_result', tool_use_id: 'tool-status', content: [{ type: 'text', text: 'catalog:ok' }] },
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
      response.end('event: message_start\ndata: {"type":"message_start","message":{"content":[]}}\n\n');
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
          assert.equal(event.data.reason.error.message, 'provider_stream');
          assert.deepEqual(cli(port, ['replay', 'demo'], { DSH_STORE: store }).output[0], []);
          await sdk.request('shutdown');
          assert.deepEqual(await sdk.closed, [0, null]);
        } finally { await sdk.close(); }
      }
    });
  } finally { await rm(root, { recursive: true, force: true }); }
});
