// Opt-in only. No upstream key, conversation, or model text in the report.
import { createServer } from 'node:http';
import { once } from 'node:events';
import { mkdir, mkdtemp, readFile, realpath, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { isDeepStrictEqual } from 'node:util';
import { rgPath } from '@vscode/ripgrep';

const gateway = 'http://127.0.0.1:3425/v1';
const prompt =
  'Use exactly three tool calls, in separate steps. First call glob with only pattern "*.go". Then call grep with only pattern "func Total" and include "*.go". Then use read with only file_path set to the matching path (project-relative, no ./). Never call any other tools. Compute Total(3) from the file and reply only in the format TOTAL=<number>.';
const plan = [
  ['glob', { pattern: '*.go' }],
  ['grep', { pattern: 'func Total', include: '*.go' }],
  ['read', { file_path: 'lib/price.go' }],
];
// Keep the original stream, including reasoning signatures, intact. Forward it
// only once every tool input can be checked against the synthetic exercise.
function conforms(stream, step) {
  const calls = [];
  let current;
  let finished = false;
  for (const record of stream.replaceAll('\r\n', '\n').split('\n\n')) {
    if (!record.trim() || (record.trim().startsWith(':') && !record.includes('\ndata:'))) continue;
    const payload = record
      .split('\n')
      .filter((s) => s.startsWith('data:'))
      .map((s) => s.slice(5).trimStart())
      .join('\n');
    if (!payload || payload === '[DONE]') continue;
    const e = JSON.parse(payload);
    if (e.type === 'content_block_start') {
      if (current) return false;
      if (e.content_block.type === 'tool_use') {
        current = { index: e.index, name: e.content_block.name, initial: e.content_block.input, raw: '' };
      } else if (!['text', 'thinking', 'redacted_thinking'].includes(e.content_block.type)) return false;
    }
    if (e.type === 'content_block_delta' && e.delta.type === 'input_json_delta') {
      if (!current || current.index !== e.index) return false;
      current.raw += e.delta.partial_json;
    }
    if (e.type === 'content_block_stop' && current) {
      if (e.index !== current.index) return false;
      const args = current.raw ? JSON.parse(current.raw) : current.initial;
      if (current.raw && Object.keys(current.initial ?? {}).length) return false;
      calls.push([current.name, args]);
      current = undefined;
    }
    if (e.type === 'message_stop') finished = true;
  }
  return !current && finished && isDeepStrictEqual(calls, step < plan.length ? [plan[step]] : []);
}
async function boundedBody(stream) {
  const blocks = [];
  let n = 0;
  for await (const chunk of stream) {
    n += chunk.length;
    if (n > 1024 * 1024) throw Error();
    blocks.push(chunk);
  }
  return Buffer.concat(blocks).toString('utf8');
}
async function exercise(Client, SDK, port, model) {
  const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-locate-')));
  const project = join(root, 'sample'),
    patch = join(root, 'tools.yml');
  const started = Date.now();
  let accepted = 0,
    attempts = 0,
    stage = 'setup',
    sdk;
  const server = createServer(async (req, res) => {
    try {
      if (req.method !== 'POST' || req.url !== '/v1/messages' || ++attempts > 4) throw Error();
      const body = await boundedBody(req);
      const parsed = JSON.parse(body);
      stage = 'request';
      if (
        parsed.model !== model ||
        parsed.stream !== true ||
        parsed.tools?.some((t) => ['edit', 'write', 'apply_patch'].includes(t.name))
      )
        throw Error();
      stage = 'gateway';
      const reply = await fetch(gateway + '/messages', {
        method: 'POST',
        redirect: 'error',
        signal: AbortSignal.timeout(45000),
        headers: {
          'content-type': 'application/json',
          'anthropic-version': '2023-06-01',
          'x-api-key': 'local-demo',
        },
        body,
      });
      stage = 'http-' + reply.status;
      if (!reply.ok || !reply.headers.get('content-type')?.includes('text/event-stream')) throw Error();
      const stream = await boundedBody(reply.body);
      stage = 'unexpected-output';
      if (!conforms(stream, accepted)) throw Error();
      accepted++;
      res.writeHead(200, { 'Content-Type': 'text/event-stream' });
      res.end(stream);
      stage = 'runtime';
    } catch {
      res.writeHead(403);
      res.end();
    }
  });
  try {
    await mkdir(join(project, 'lib'), { recursive: true });
    await writeFile(join(project, 'lib', 'price.go'), 'package lib\nfunc Total(q int) int {\n return q + 7\n}\n');
    await writeFile(join(project, 'library.go'), 'package library\n');
    const fixture = await readFile(resolve('examples/search.patch.yml'), 'utf8');
    if (!fixture.includes('readImage: true, write: true, edit: true')) throw Error();
    await writeFile(
      patch,
      fixture.replace('readImage: true, write: true, edit: true', 'readImage: false, write: false, edit: false') +
        (port.name === 'Original' ? '- id: session-log-deepseek\n  disabled: true\n' : '')
    );
    server.listen(0, '127.0.0.1');
    await once(server, 'listening');
    const runtime = {
      command: port.command,
      args: [...port.args, '--profile', 'sdk-minimal', '--patch', patch],
      cwd: project,
      description: 'isolated search lab',
      initializeTimeoutMs: 6000,
      requestTimeoutMs: 60000,
      shutdownTimeoutMs: 3000,
      environment: () => ({
        PATH: process.env.PATH,
        HOME: root,
        DSH_HOME: join(root, 'home'),
        DSH_AGENTS_HOME: join(root, 'agents'),
        DSH_TELEMETRY_DISABLED: '1',
        DSH_STORE: '',
        DSH_PROFILE: '',
        DSH_RG_PATH: rgPath,
        DEEPSEEK_API_KEY: 'local-demo',
        DEEPSEEK_BASE_URL: 'http://127.0.0.1:' + server.address().port,
      }),
    };
    stage = 'start';
    sdk = new SDK({ cwd: project, provider: 'deepseek-official', model }, () => new Client({}, runtime));
    await sdk.start();
    stage = 'run';
    const r = await sdk.run(prompt, { sessionId: 'locate' });
    const receipts = r.events.filter((e) => e.type === 'tool/result');
    const passed =
      r.finishReason === 'completed' &&
      attempts === 4 &&
      accepted === 4 &&
      receipts.length === 3 &&
      !receipts.some((e) => e.data.error || e.data.message.isError) &&
      r.finalResponse.trim() === 'TOTAL=10';
    if (!passed) throw Error();
    stage = 'ok';
  } catch {
    process.exitCode = 1;
  } finally {
    await sdk?.close().catch(() => {
      process.exitCode = 1;
      stage = 'close';
    });
    server.close();
    server.closeAllConnections();
    await rm(root, { recursive: true, force: true });
    console.log(port.name, { stage, attempts, accepted, elapsedMs: Date.now() - started });
  }
}

async function main() {
  const [directory, exe, bin, which] = process.argv.slice(2);
  if (!directory || !exe || !bin) throw Error();
  const manifest = JSON.parse(await readFile(resolve(directory, 'package.json'), 'utf8'));
  if (manifest.name !== '@deepseek-ai/dsh-sdk-client' || manifest.version !== '0.2.3-alpha.3') throw Error();
  const original = JSON.parse(await readFile(resolve(bin, '..', '..', 'package.json'), 'utf8'));
  if (original.name !== '@deepseek-ai/dsh' || original.version !== manifest.version) throw Error();
  const { HarnessClient, DeepSeekHarness } = await import(pathToFileURL(resolve(directory, manifest.main)));
  const response = await fetch(gateway + '/models', { redirect: 'error', signal: AbortSignal.timeout(5000) });
  if (!response.ok) throw Error();
  const ids = (await response.json()).data.filter((x) => /kimi/i.test(x.id) && /(^|\/)k3\.1-pro$/i.test(x.id));
  if (ids.length !== 1) throw Error();
  const ports = [
    { name: 'Go', command: resolve('dist/dsh-go'), args: [] },
    { name: 'TypeScript', command: process.execPath, args: [resolve('dist/ts/cli.js')] },
    { name: 'Original', command: resolve(exe), args: [resolve(bin)] },
  ].filter((p) => !which || which === p.name);
  if (!ports.length) throw Error();
  for (const port of ports) await exercise(HarnessClient, DeepSeekHarness, port, ids[0].id);
}
main().catch(() => {
  console.error('Check the local Kimi K3.1 Pro route and pinned SDK paths.');
  process.exitCode = 1;
});
