import assert from 'node:assert/strict';
import { componentInternals } from './official-component.mjs';

const [port, mode] = process.argv.slice(2);
const original = port === 'Original';
const impl = original
  ? await componentInternals(process.env.DSH_TEST_AUTH_ROOT, 'dsh-headless', ['projectJsonRun', 'boundJsonLine'])
  : await import('../dist/ts/headless-output.js');
const lines = [];
const sink = (line) => {
  assert.ok(line.endsWith('\n'));
  lines.push(JSON.parse(line));
};
const session = {};
let project, observe, finish;
if (original) {
  const ctx = {
    on(event, handler) {
      assert.equal(event, 'session/event');
      observe = handler;
      return () => {};
    },
  };
  project = impl.projectJsonRun(ctx, { session, id: 'lead' }, { write: sink }, { cwd: '/work' });
  finish = () => {
    project.finish('counted', { kind: 'completed' });
    project.dispose();
  };
} else {
  project = new impl.RunOutput('lead', true, sink, sink);
  await project.begin('/work', 0);
  observe = (who, event) => project.observe(who === session ? 'lead' : 'other', event);
  finish = () => project.finish();
}
let seq = 0;
const send = (type, data = {}, surfaceOp = 'append', who = session) =>
  observe(who, { seq: seq++, type, data, surfaceOp });
const usage = (inputTokens, extra = {}) => ({ inputTokens, outputTokens: 1, ...extra });
const record = (u) => ({ type: 'chunk', time: 0, chunk: { type: 'usage', usage: u } });
const message = (stream = [], u) => ({
  stream,
  usage: u,
  message: { content: [{ type: 'text', text: 'counted' }] },
});
const bounded = (event) => (original ? impl.boundJsonLine(event) + '\n' : impl.boundLine(event));
await send('turn/start', { turn: 1 });
await send('step/start', { turn: 1, step: 1 });
switch (mode) {
  case 'RetryUsage': {
    await send('assistant/attempt', {
      stream: [record(usage(40)), record(usage(3, { totalTokens: 4, cacheReadTokens: 2 }))],
    });
    await send('assistant/message', message([], usage(9, { totalTokens: 10, reasoningTokens: 3 })));
    await send('step/end', { turn: 1, step: 1 });
    assert.deepEqual(lines.at(-1).usage, { inputTokens: 12, outputTokens: 2, totalTokens: 14 });
    break;
  }
  case 'IncompleteUsage': {
    await send('assistant/attempt', { stream: [] });
    await send('assistant/message', message([record(usage(8))]));
    await send('step/end', { turn: 1, step: 1 });
    assert.ok(!Object.hasOwn(lines.at(-1), 'usage'));
    await send('step/start', { turn: 1, step: 2 });
    await send('assistant/message', message([record(usage(7))]));
    await send('step/end', { turn: 1, step: 2 });
    assert.deepEqual(lines.at(-1).usage, usage(7));
    break;
  }
  case 'CallAndResult': {
    const call = { callId: 'buy', name: 'stock' };
    for (const [raw, expected] of [
      ['', {}],
      ['[3]', [3]],
      ['[1e400]', '[1e400]'],
      ['{', '{'],
    ]) {
      await send('tool/call', { ...call, arguments: raw });
      assert.deepEqual(lines.at(-1).input, expected);
    }
    const data = {
      message: {
        toolCallId: 'buy',
        content: [{ type: 'text', text: 'se' }, { type: 'image' }, { type: 'text', text: 'ven' }],
      },
    };
    await send('tool/result', data, 'append', {});
    await send('tool/result', data, 'replace');
    await send('tool/result', data);
    assert.deepEqual(
      lines.filter((r) => r.type === 'tool_result'),
      [{ type: 'tool_result', callId: 'buy', result: 'seven', status: 'completed' }]
    );
    break;
  }
  case 'StringAndDepth': {
    let nest = 'kept';
    for (let i = 0; i < 70; i++) nest = [nest];
    const key = '货'.repeat(3000);
    const row = JSON.parse(bounded({ type: 'inspect', nest, [key]: 'one', ['__proto__']: 'two' }));
    assert.equal(row['货'.repeat(2730)], 'one');
    assert.equal(row.__proto__, 'two');
    assert.equal(row.truncated, true);
    let v = row.nest,
      depth = 0;
    while (Array.isArray(v)) {
      v = v[0];
      depth++;
    }
    assert.equal(depth, 63);
    assert.equal(v, '[truncated: depth]');
    break;
  }
  case 'ByteBudget': {
    const a = 'x'.repeat(8000);
    const event = { type: 'tool_call', other: null, input: [a, a, a, ''] };
    const n = 32768 - Buffer.byteLength(JSON.stringify(event) + '\n');
    // Keep each individual scalar below 8 KiB.
    event.input.push('b'.repeat(1000));
    event.input[3] = 'b'.repeat(n - 1003);
    const line = bounded(event);
    assert.equal(Buffer.byteLength(line), 32768);
    assert.ok(!JSON.parse(line).truncated);
    event.input[3] += 'c';
    assert.deepEqual(JSON.parse(bounded(event)), { type: 'tool_call', truncated: true, other: null });
    assert.deepEqual(JSON.parse(bounded({ type: 'tool_call', a, b: a, c: a, d: a, e: a })), {
      type: 'tool_call',
      truncated: true,
    });
    break;
  }
  default:
    throw new Error('unknown projection case');
}
await send('turn/end', { turn: 1, reason: { kind: 'completed' } });
await finish();
assert.equal(lines.at(-1).type, 'final');
console.log('ok');
