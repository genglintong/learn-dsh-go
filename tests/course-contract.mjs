import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { appendFile, mkdtemp, readFile, readdir, rm, unlink, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';
import { ports, environment, cli, both, deadline, withModel } from './cli-fixture.mjs';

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

test('chapter 01 CLI separates usage, validation and escaped multiline output', () => {
  const usage = both(['run']);
  assert.equal(usage.status, 2);
  assert.match(usage.code, /^usage: dsh run/);
  assert.deepEqual(usage.output, []);
  assert.deepEqual(both(['run', '']), { status: 1, output: [], code: 'invalid_prompt' });
  const prompt = '  你好\n"第二行"  ';
  assert.equal(run(prompt).text, 'echo: ' + prompt);
});

test('chapter 01 single model response and stable event order', () => {
  const result = run('hello');
  assert.equal(result.text, 'echo: hello');
  eventTypes(result, ['turn.started', 'model.request', 'turn.completed']);
  assert.equal(result.events[1].round, 1);
  assert.deepEqual(both(['run', '  ']), { status: 1, output: [], code: 'invalid_prompt' });
});

test('chapter 02 quantity accepts both endpoints and rejects adjacent values', () => {
  for (const [quantity, expected] of [[0, 'invalid_arguments'], [1, 'total:7'], [100, 'total:700'], [101, 'invalid_arguments']]) {
    const result = run('total ' + quantity);
    assert.equal(result.events[3].text, expected);
    assert.equal(result.text, expected);
  }
});

test('chapter 02 round budget distinguishes exhaustion from invalid configuration', () => {
  assert.equal(run('hello', { DSH_MAX_ROUNDS: '1' }).text, 'echo: hello');
  assert.deepEqual(both(['run', 'report 3'], { DSH_MAX_ROUNDS: '1' }),
    { status: 1, output: [], code: 'round_limit' });
  for (const value of ['0', '21', '1x']) {
    assert.equal(both(['run', 'hello'], { DSH_MAX_ROUNDS: value }).code, 'invalid_config');
  }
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

test('chapter 03 authorization precedes decoding and preserves unknown tool errors', () => {
  const limited = { DSH_PROFILE: 'status-only' };
  assert.equal(run('total bad').events[3].code, 'invalid_arguments');
  assert.equal(run('total bad', limited).events[3].code, 'tool_denied');
  assert.equal(run('missing-tool', limited).events[3].code, 'unknown_tool');
});

test('chapter 03 profile denies undisclosed registered tools and rejects unknown configuration', () => {
  const result = run('report 3', { DSH_PROFILE: 'status-only' });
  assert.equal(result.text, 'catalog:ok | tool_denied');
  assert.equal(result.events[5].code, 'tool_denied');
  assert.deepEqual(both(['run', 'hello'], { DSH_PROFILE: 'misspelled' }),
    { status: 1, output: [], code: 'invalid_config' });
});

test('chapter 04 replay distinguishes gaps, unsupported versions and unpublished files', async t => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-course-replay-'));
  t.after(() => rm(root, { recursive: true, force: true }));
  const env = { DSH_STORE: root };
  const replay = () => both(['replay', 'demo'], env);
  assert.deepEqual(replay().output, [[]]);
  assert.equal(cli(ports[0], ['run', 'hello'], env).status, 0);
  const dir = join(root, 'demo');
  const first = join(dir, '00000001.json');
  const original = JSON.parse(await readFile(first, 'utf8'));
  await writeFile(join(dir, '.pending-test'), '{');
  assert.deepEqual(replay().output, [[original]]);
  await writeFile(first, JSON.stringify({ ...original, version: 2 }));
  assert.equal(replay().code, 'session_corrupt');
  await writeFile(first, JSON.stringify(original));
  await writeFile(join(dir, '00000003.json'), JSON.stringify({ ...original, revision: 3 }));
  assert.equal(replay().code, 'session_corrupt');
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

test('chapter 05 replays the same scoped tool calls as the pinned DSH loop', deadline, async () => {
  const sample = JSON.parse(await readFile(new URL('./fixtures/turn.json', import.meta.url), 'utf8'));
  const calls = sample.calls.map(({ id, name, args }) => ({
    id, type: 'function', function: { name, arguments: JSON.stringify(args) },
  }));
  for (const row of sample.cases) {
    await withModel((body, res) => {
      const delta = body.messages.length === 1
        ? { tool_calls: calls.map((call, index) => ({ index, ...call })) }
        : { content: 'done' };
      streamed(res, [delta]);
    }, async (env, requests) => {
      for (const port of ports) {
        const start = requests.length;
        const result = await asyncCli(port, ['run', sample.prompt], { ...env, DSH_PROFILE: row.profile });
        assert.equal(result.status, 0);
        const pair = requests.slice(start).map(request => request.body);
        assert.equal(pair.length, 2);
        for (const request of pair) {
          assert.deepEqual(request.tools.map(t => t.function.name), row.visible);
        }
        assert.deepEqual(pair[0].messages, [{ role: 'user', content: sample.prompt }]);
        const [user, assistant, ...tools] = pair[1].messages;
        assert.deepEqual(user, pair[0].messages[0]);
        assert.equal(assistant.role, 'assistant');
        assert.deepEqual(assistant.tool_calls, calls);
        assert.deepEqual(tools, row.replies.map(r => ({ role: 'tool', tool_call_id: r.id, content: r.course })));
        const results = result.body.events.filter(e => e.type === 'tool.result');
        assert.deepEqual(results.map(e => [e.callId, e.text, e.code]), row.replies.map(r =>
          [r.id, r.course, r.course === 'tool_denied' ? 'tool_denied' : undefined]));
        assert.equal(result.body.text, 'done');
      }
    });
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

test('chapter 06 typed IDs survive round trips and only absent IDs suppress replies', () => {
  const frames = [1, '1', undefined, null, 0].map(id => ({
    jsonrpc: '2.0', id, method: 'run', params: { prompt: 'hello' },
  }));
  const input = frames.map(frame => JSON.stringify(frame)).join('\n') + '\n';
  const response = both(['rpc'], {}, input);
  assert.equal(response.status, 0);
  assert.deepEqual(response.output.map(frame => frame.id), [1, '1', null, 0]);
  for (const frame of response.output) assert.equal(frame.result.text, 'echo: hello');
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
        const first = await output.next();
        assert.ok(!first.done, `${language} 在 replay 响应前已退出，请检查 rpc 入口和逐行读取`);
        const reply = JSON.parse(first.value);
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
    for (const port of ports) {
      const result = cli(port, ['attempts', 'demo'], { DSH_STORE: root });
      assert.equal(result.status, 0, `${port[0]} 需要先实现 attempts 命令，见第 08 阶段的尝试日志实验`);
    }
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

test('chapter 07 workbench fixes the synthetic source only after reading and rechecking it', () => {
  const env = { DSH_EXTENSIONS: 'workbench' };
  assert.equal(run('fix total').text, 'echo: fix total');
  for (let repeat = 0; repeat < 2; repeat++) {
    const result = run('fix total', env);
    const results = result.events.filter(event => event.type === 'tool.result');
    assert.deepEqual(results.map(e => [e.round, e.tool, e.callId]), [
      [1, 'read', 'inspect'], [2, 'edit', 'patch'], [3, 'read', 'verify'],
    ]);
    assert.match(results[0].text, /3: func Total\(q int\) int \{ return q \+ 7 \}/);
    assert.match(results[2].text, /3: func Total\(q int\) int \{ return q \* 7 \}/);
    assert.equal(result.text, 'verified: return q * 7');
  }
  assert.equal(both(['run', 'fix total'], { ...env, DSH_MAX_ROUNDS: '3' }).code, 'round_limit');
  for (const args of [['rpc'], ['--profile', 'sdk-minimal']]) {
    assert.equal(both(args, env, '').code, 'invalid_config');
  }
});

test('chapter 07 workbench applies literal edits and bounds file access through the HTTP loop', deadline, async () => {
  const file = { file_path: 'notes.go' };
  const edit = { ...file, old_string: '茶', new_string: '$&' };
  const calls = [
    ['write', { ...file, content: '茶\r\n茶\n' }], ['edit', edit],
    ['read', { ...file, offset: 2, limit: 1 }], ['edit', { ...edit, replace_all: true }],
    ['read', { ...file, limit: 1 }], ['edit', edit], ['read', { file_path: '../price.go' }],
    ['read', { ...file, offset: 0 }], ['edit', { ...edit, old_string: '' }],
    ['read', { file_path: 'absent.go' }], ['read', { ...file, extra: 1 }],
    ['edit', { ...file, old_string: '$&\n$&', new_string: 'a\r\nb' }],
    ['read', { ...file, offset: 2 }], ['write', { ...file, content: '' }], ['read', file],
  ];
  await withModel((body, res) => {
    if (body.messages.at(-1).role === 'tool') return streamed(res, [{ content: 'done' }]);
    return streamed(res, [{ tool_calls: calls.map(([name, args], index) => ({
      index, id: 'op-' + index, type: 'function', function: { name, arguments: JSON.stringify(args) },
    })) }]);
  }, async (env, requests) => {
    const config = { ...env, DSH_EXTENSIONS: 'workbench' };
    for (const port of ports) {
      const result = await asyncCli(port, ['run', 'edit'], config);
      assert.equal(result.status, 0);
      const tools = requests.at(-1).body.tools.slice(-3);
      assert.deepEqual(tools.map(t => t.function.name), ['read', 'write', 'edit']);
      assert.deepEqual(tools[2].function.parameters.required, ['file_path', 'old_string', 'new_string']);
      const replies = requests.at(-1).body.messages.filter(m => m.role === 'tool');
      assert.deepEqual(replies.map(m => m.tool_call_id), calls.map((_, i) => 'op-' + i));
      const envelope = body => '<path>notes.go</path>\n<type>file</type>\n<content>\n' + body + '\n</content>';
      assert.deepEqual(replies.map(m => m.content), [
        envelope('Created file'), 'ambiguous_match', envelope('2: 茶\n\n(End of file - total 2 lines)'),
        'The file notes.go has been updated. All occurrences were successfully replaced.',
        envelope('1: $&\n\n(Showing lines 1-1 of 2. Use offset=2 to continue.)'),
        'no_match', 'invalid_arguments', 'invalid_arguments', 'invalid_arguments', 'file_not_found',
        'invalid_arguments', 'The file notes.go has been updated successfully.',
        envelope('2: b\n\n(End of file - total 2 lines)'), envelope('Updated file'), envelope('(End of file - total 0 lines)'),
      ]);
      const denied = await asyncCli(port, ['run', 'edit'], { ...config, DSH_PROFILE: 'status-only' });
      assert.deepEqual(requests.at(-1).body.tools.map(t => t.function.name), ['catalog_status']);
      assert.equal(denied.status, 0);
      assert.deepEqual(denied.body.events.filter(e => e.type === 'tool.result').map(e => e.code), calls.map(() => 'tool_denied'));
    }
  });
});

test('chapter 07 workbench quotas count bytes and preserve a file on rejected changes', deadline, async () => {
  const target = { file_path: 'quota.go' };
  const content = 'a\n'.repeat(32768);
  const calls = [
    ['write', { ...target, content }], // exactly 64 KiB
    ['edit', { ...target, old_string: 'a', new_string: '茶', replace_all: true }],
    ['write', { ...target, content: content + 'b' }],
    ['read', { ...target, offset: 32768, limit: 1 }],
    ['read', { ...target, offset: 32769 }],
    ['read', { ...target, limit: 2001 }],
    ['read', { ...target, offset: 1e40 }],
    ...Array.from({ length: 31 }, (_, i) => ['write', { file_path: 'f' + i, content: 'ok' }]),
    ['write', { ...target, content: 'last' }],
  ];
  await withModel((body, res) => {
    if (body.messages.at(-1).role === 'tool') return streamed(res, [{ content: 'done' }]);
    return streamed(res, [{ tool_calls: calls.map(([name, args], index) => ({
      index, id: 'q-' + index, type: 'function', function: { name, arguments: JSON.stringify(args) },
    })) }]);
  }, async env => {
    for (const port of ports) {
      const result = await asyncCli(port, ['run', 'quota'], { ...env, DSH_EXTENSIONS: 'workbench' });
      assert.equal(result.status, 0);
      const replies = result.body.events.filter(event => event.type === 'tool.result');
      assert.deepEqual(replies.map(e => e.code ?? ''), [
        '', 'file_too_large', 'file_too_large', '', 'offset_out_of_range', 'invalid_arguments', 'invalid_arguments',
        ...Array(30).fill(''), 'file_limit', '',
      ]);
      assert.match(replies[3].text, /32768: a\n/);
      assert.match(replies.at(-1).text, /Updated file/);
    }
  });
});

test('chapter 05 HTTP generic Chat Completions omits DeepSeek thinking and requires an explicit endpoint', deadline, async () => {
  await withModel((body, res) => {
    if (Object.hasOwn(body, 'thinking')) { res.writeHead(400); res.end(); return; }
    if (body.messages.length === 1) {
      return streamed(res, [{ tool_calls: [{ index: 0, id: 'check', type: 'function',
        function: { name: 'catalog_status', arguments: '{}' } }] }]);
    }
    streamed(res, [{ content: 'ok' }]);
  }, async (env, requests) => {
    const settings = { ...env, DSH_PROVIDER: 'chat-completions' };
    assert.equal(both(['run', 'probe'], { ...settings, DSH_BASE_URL: '' }).code, 'invalid_config');
    for (const port of ports) {
      const actual = await asyncCli(port, ['run', 'probe'], settings);
      assert.equal(actual.status, 0, actual.code);
      assert.equal(actual.body.text, 'ok');
      assert.equal(requests.at(-1).body.messages.at(-1).tool_call_id, 'check');
    }
    assert.equal(requests.length, 4);
    for (const { body } of requests) assert.deepEqual(Object.keys(body).sort(), ['messages', 'model', 'stream', 'tools']);
  });
});

function childRequest(args, index = 0, tool = 'subagent') {
  return { index, id: 'op-' + index, type: 'function', function: { name: tool, arguments: JSON.stringify(args) } };
}

test('chapter 08 delegation separates activation from settlement and refuses ambient authority', () => {
  const reply = both(['delegate', 'report 3']);
  assert.equal(reply.status, 0);
  const [branch] = reply.output;
  assert.deepEqual(branch.activations, [{ kind: 'activation', name: 'price' }]);
  const summary = 'Background subagent price finished. It cannot receive follow-up messages.';
  assert.deepEqual(branch.notices, [{
    source: { kind: 'subagent-settled', form: 'notice', senderSessionId: 'child-price', stopReason: 'completed', summary },
    content: [summary, 'Its closing message:', 'catalog:ok | total:21'].map(text => ({ type: 'text', text })),
  }]);
  assert.equal(branch.text, 'catalog:ok | total:21');
  for (const env of [{ DSH_PROFILE: 'status-only' }, { DSH_EXTENSIONS: 'workbench' }, { DSH_STORE: 'unused' }]) {
    assert.deepEqual(both(['delegate', 'report 3'], env), { status: 1, code: 'invalid_config', output: [] });
  }
  assert.equal(both(['delegate', '  ']).code, 'invalid_prompt');
  // The scripted loop asks again once. With two rounds a worker has no room to answer.
  const failed = both(['delegate', 'loop'], { DSH_MAX_ROUNDS: '2' }).output[0];
  assert.equal(failed.notices[0].source.stopReason, 'error');
  assert.equal(failed.notices[0].content.at(-1).text, 'It left no closing message.');
  assert.equal(failed.text, 'Background subagent price failed before it finished.');
});

for (const port of ports) {
  test('chapter 08 delegation ' + port[0] + ' delivers completed children while siblings are still running', deadline, async () => {
    // A cannot finish until lead has seen B's notice. B cannot finish until
    // the parent has seen the two launch receipts. No wall-clock races.
    const gotReceipts = Promise.withResolvers();
    const gotFast = Promise.withResolvers();
    const seen = [];
    const errors = [];
    const ready = { description: 'read the price', name: 'slow', prompt: 'child A' };
    const tasks = [ready, ready, { ...ready, name: 'lead' }, { description: 'other', prompt: 'child B' },
      { ...ready, name: 'fast', model: 'extra' }, { ...ready, prompt: '' }, { ...ready, name: 'X' }];
    await withModel(async (body, res) => {
      const first = body.messages[0].content;
      const last = body.messages.at(-1);
      const tools = body.tools?.map(t => t.function.name) ?? [];
      if (first === 'parent only') {
        if (body.messages.length === 1) {
          seen.push('start');
          return streamed(res, [{ tool_calls: tasks.map((args, i) => childRequest(args, i)) }]);
        }
        if (last.role === 'tool') {
          seen.push('ack'); gotReceipts.resolve();
          return streamed(res, [{ content: 'waiting' }]);
        }
        if (last.content.includes('fast answer')) { seen.push('fast'); gotFast.resolve(); }
        else seen.push('slow');
        return streamed(res, [{ content: 'received ' + seen.at(-1) }]);
      }
      if (first !== 'child A' && first !== 'child B') errors.push('child inherited the parent');
      if (tools.join(',') !== 'catalog_status,catalog_total') errors.push('unexpected child authority');
      if (first === 'child A') {
        await gotFast.promise;
        return streamed(res, [{ content: 'slow answer' }]);
      }
      await gotReceipts.promise;
      if (last.role !== 'tool') {
        return streamed(res, [{ tool_calls: [
          childRequest(ready), childRequest({ quantity: 4 }, 1, 'catalog_total'),
        ] }]);
      }
      return streamed(res, [{ content: 'fast answer' }]);
    }, async (env, requests) => {
      try {
        const r = await asyncCli(port, ['delegate', 'parent only'], env);
        assert.equal(r.status, 0);
        assert.deepEqual(errors, []);
        assert.deepEqual(seen, ['start', 'ack', 'fast', 'slow']);
        const lead = requests.map(r => r.body).filter(b => b.messages[0].content === 'parent only');
        assert.deepEqual(lead[0].tools.map(t => t.function.name), ['subagent']);
        assert.deepEqual(lead[1].messages.filter(m => m.role === 'tool').map(m => m.content), [
          'started subagent slow', 'DUPLICATE_AGENT_NAME', 'INVALID_AGENT_NAME', 'started subagent agent-1',
          'invalid_arguments', 'invalid_arguments', 'INVALID_AGENT_NAME',
        ]);
        assert.deepEqual(lead.slice(-2).map(b => b.tools), [undefined, undefined]);
        assert.match(lead[2].messages.at(-1).content, /agent-1 finished.*fast answer/s);
        assert.match(lead[3].messages.at(-1).content, /slow finished.*slow answer/s);
        assert.ok(!JSON.stringify(lead).includes('total:28'), 'lead must not inherit child tool output');
        const child = requests.map(r => r.body).find(b => b.messages[0].content === 'child B' && b.messages.length > 1);
        assert.deepEqual(child.messages.slice(-2).map(m => m.content), ['unknown_tool', 'total:28']);
        assert.equal(r.body.text, 'received slow');
        assert.deepEqual(r.body.notices.map(n => n.source.senderSessionId), ['child-agent-1', 'child-slow']);
      } finally {
        gotReceipts.resolve(); gotFast.resolve();
      }
    });
  });

  test('chapter 08 delegation ' + port[0] + ' bounds launches and cancels in-flight HTTP when lead fails', deadline, async () => {
    const started = Promise.withResolvers();
    const closed = Promise.withResolvers();
    const tasks = Array.from({ length: 5 }, (_, i) => childRequest({ description: 'quote', prompt: 'price ' + i }, i));
    await withModel(async (body, res) => {
      if (body.messages[0].content === 'lead') {
        if (body.messages.length === 1) return streamed(res, [{ tool_calls: tasks }]);
        await started.promise;
        res.writeHead(400); res.end('untrusted text');
        return;
      }
      res.once('close', () => closed.resolve());
      started.resolve();
    }, async (env, requests) => {
      const r = await asyncCli(port, ['delegate', 'lead'], env);
      assert.deepEqual(r, { status: 1, code: 'provider_http', body: null });
      await closed.promise;
      const messages = requests.map(r => r.body).find(b => b.messages.at(-1).role === 'tool').messages;
      assert.deepEqual(messages.slice(-5).map(m => m.content), [
        'started subagent agent-1', 'started subagent agent-2', 'started subagent agent-3', 'started subagent agent-4', 'subagent_limit',
      ]);
      assert.equal(requests.some(r => r.body.messages[0].content === 'price 4'), false);
    });
  });
}
