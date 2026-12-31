import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { PassThrough } from 'node:stream';
import { pathToFileURL } from 'node:url';

const commit = '841f76d3c51966375ebed9b25512ebce4ac02079';
const source = 'packages/sdk/protocol/src/transport.ts';
const directory = process.argv[2];
if (!directory) {
  console.error('Usage: npm run compare:rpc -- <path-to-upstream-dsh-git-checkout>');
  process.exit(2);
}

const checkout = spawnSync('git', ['-C', directory, 'show', `${commit}:${source}`], { encoding: 'utf8' });
if (checkout.status !== 0) {
  console.error(`Cannot read ${source} at ${commit} from the supplied checkout`);
  process.exit(2);
}

const request = (id, prompt) => JSON.stringify({ jsonrpc: '2.0', id, method: 'run', params: { prompt } });
const input = Buffer.from(`bad-json\r\n${request('r1', '你好 Harness')}\r\n${request(undefined, 'notify')}\n${request(null, 'null-id')}\n`);
const parse = output => output.trim().split('\n').filter(Boolean).map(line => JSON.parse(line));

function course(binary, args) {
  const env = Object.fromEntries(Object.entries(process.env).filter(([key]) =>
    !key.startsWith('DSH_') && key !== 'DEEPSEEK_API_KEY'));
  const result = spawnSync(binary, args, { input, encoding: 'utf8', env, timeout: 5000 });
  assert.ifError(result.error);
  assert.equal(result.status, 0, result.stderr);
  const frames = parse(result.stdout);
  assert.equal(frames[1]?.result?.text, 'echo: 你好 Harness');
  assert.equal(frames[2]?.result?.text, 'echo: null-id');
  return frames.map(frame => frame.error ? { id: frame.id, code: frame.error.code } :
    { id: frame.id, text: frame.result.text });
}

async function original(file) {
  const { JsonRpcLineTransport } = await import(pathToFileURL(file));
  const fromClient = new PassThrough();
  const toClient = new PassThrough();
  const bytes = [];
  const handledNotifications = [];
  toClient.on('data', data => bytes.push(data));
  const endpoint = new JsonRpcLineTransport(fromClient, toClient);
  // Use the same safe handler semantics at the transport boundary.
  endpoint.onRequest(async (method, params) => {
    assert.equal(method, 'run');
    return { text: 'echo: ' + params.prompt };
  });
  endpoint.onNotification((method) => handledNotifications.push(method));
  endpoint.start();
  try {
    const split = input.indexOf(Buffer.from('你好')) + 1;
    fromClient.write(input.subarray(0, split)); // split the first UTF-8 character
    fromClient.end(input.subarray(split));
    await new Promise(resolve => setImmediate(resolve));
    await endpoint.flush();
    const responses = parse(Buffer.concat(bytes).toString()).map(frame => ({ id: frame.id, text: frame.result.text }));
    assert.deepEqual(responses, [{ id: 'r1', text: 'echo: 你好 Harness' }]);
    assert.deepEqual(handledNotifications, ['run', 'run']);
    return { responses, handledNotifications: handledNotifications.length };
  } finally {
    endpoint.close();
  }
}

const temporary = await mkdtemp(join(tmpdir(), 'dsh-rpc-comparison-'));
try {
  const file = join(temporary, 'transport.ts');
  await writeFile(file, checkout.stdout);
  const go = course('./dist/dsh-go', ['rpc']);
  const ts = course(process.execPath, ['dist/ts/cli.js', 'rpc']);
  assert.deepEqual(go, ts);
  assert.deepEqual(go, [
    { id: null, code: -32700 }, { id: 'r1', text: 'echo: 你好 Harness' }, { id: null, text: 'echo: null-id' },
  ]);
  console.log(JSON.stringify({ upstream: { commit, source, ...await original(file) }, course: { go, ts } }, null, 2));
} finally {
  await rm(temporary, { recursive: true, force: true });
}
