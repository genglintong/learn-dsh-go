import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';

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

function client(port, store = port.name) {
  const runtime = {
    command: port.command,
    args: [...port.args, '--profile', 'sdk-minimal'],
    cwd: temporary,
    environment: () => ({ PATH: process.env.PATH, DSH_STORE: join(temporary, store), DSH_MAX_ROUNDS: '2' }),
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
  } finally { await initial.close(); }

  const restarted = client(port);
  try {
    const restored = await bounded(() => restarted.resumeSession(sessionId));
    const reply = await bounded(() => restored.run('recall'));
    assert.equal(reply.finalResponse, 'recall: go-ts-compat');
    assert.equal(reply.finishReason, 'completed');
    return { language: port.name, officialClientVersion: manifest.version, toolRounds,
      observedError: 'round_limit', resumedText: reply.finalResponse };
  } finally { await restarted.close(); }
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
  for (const port of ports) summary.push(await interact(port));
  const resumedAcrossLanguages = selection === 'both' ? await crossLanguage() : undefined;
  console.log(JSON.stringify({ clients: summary, resumedAcrossLanguages }, null, 2));
} finally {
  await rm(temporary, { recursive: true, force: true });
}
