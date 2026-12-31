// Runs inside the pinned DSH checkout. Use the real Session Controller and
// its fork algorithm. Only the host collaborators are fixtures.
import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdtemp, mkdir, readFile, readdir, realpath, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { createInterface } from 'node:readline';
import { expect, it, vi } from 'vitest';
import { SessionCommandController } from './packages/api/session-controller/src/commands.ts';

// Skip registration of the rest of the application. None of these modules
// provides the cut selection, the seed, or the event repair algorithm.
vi.mock('./packages/api/session-controller/src/agent.ts', () => ({}));
vi.mock('./packages/api/session-controller/src/catalog.ts', () => ({}));
vi.mock('./packages/api/session-controller/src/continuation.ts', () => ({}));
vi.mock('@deepseek-ai/dsh-attachment', () => ({}));
vi.mock('@deepseek-ai/dsh-session-title', () => ({}));
vi.mock('@deepseek-ai/dsh-session-query', () => ({}));

async function expectedBranch(header: any, events: any[], atSeq?: number, origin?: 'side') {
  let child: any;
  let released = false;
  const host = {
    workspaceRegistry: { list: () => [] },
    sessionQuery: { observeSession: async () => ({
      header, events, persistedEventCount: events.length, [Symbol.dispose]() { released = true; },
    }) },
    agentDefaultModel: { currentSelection: () => ({ provider: 'scripted', model: 'fixture' }) },
    agents: { create: async (options: any) => { child = options } },
  };
  const composer = { composeAgent: async () => ({}), presetForObservation: () => undefined };
  const controller = new SessionCommandController(host as any, composer as any, header.cwd);
  const result = await controller.fork({ sessionId: header.id, atSeq, origin });
  expect(child.sessionId).toBe(result.sessionId);
  expect(released).toBe(true);
  return child;
}

for (const port of ['Go', 'TypeScript']) {
  it('compares the real application controller with ' + port + ' including standalone events and exact cuts', async () => {
    const repo = process.env.DSH_LESSON_ROOT!;
    const dir = await realpath(await mkdtemp(join(tmpdir(), 'dsh-controller-')));
    const sessions = join(dir, 'sessions');
    const nested = join(dir, 'nested');
    await mkdir(nested);
    const [bin, ...args] = port === 'Go'
      ? [join(repo, 'dist/dsh-go')] : [process.execPath, join(repo, 'dist/ts/cli.js')];
    const child = spawn(bin!, [...args, '--profile', 'lesson-controller'], {
      cwd: dir, env: { DSH_HOME: dir, DSH_PROFILE: 'default', DSH_TELEMETRY_DISABLED: '1' },
    });
    child.stderr.resume();
    const exit = once(child, 'close');
    const lines = createInterface({ input: child.stdout });
    const frames = lines[Symbol.asyncIterator]();
    let id = 0;
    async function call(method: string, params: unknown) {
      child.stdin.write(JSON.stringify({ jsonrpc: '2.0', id: ++id, method, params }) + '\n');
      while (true) {
        const line = await frames.next();
        if (line.done) throw new Error('missing SDK response for ' + method);
        const frame = JSON.parse(line.value);
        if (frame.id !== id) continue;
        if (frame.error) throw new Error(method + ' failed: ' + frame.error.code);
        return frame.result;
      }
    }
    try {
      await call('initialize', { cwd: dir, provider: 'scripted', model: 'fixture' });
      const parent = { sessionId: 'lesson' };
      await call('session/prompt', { ...parent, contentBlocks: [{ type: 'text', text: 'report 3' }] });
      await call('session/wait', parent);
      await call('session/working-directory/set', { ...parent, path: nested });
      const file = (await readdir(sessions, { recursive: true })).find(p => p.endsWith('session.v4.jsonl'))!;
      const base = dirname(dirname(join(sessions, file)));
      const read = async (id: string) => (await readFile(join(base, id, 'session.v4.jsonl'), 'utf8')).trimEnd()
        .split('\n').map(line => JSON.parse(line));
      const [header, ...events] = await read(parent.sessionId);
      expect(events.at(-2).type).toBe('workspace-root/change');
      expect(events.at(-1).type).toBe('agent/inbox/spliced');
      const toolSeq = events.find(e => e.type === 'tool/call').seq;
      for (const atSeq of [undefined, toolSeq, events.length - 1]) {
        const origin = atSeq === toolSeq ? 'side' as const : undefined;
        const original = await expectedBranch(header, events, atSeq, origin);
        const actual = await call('session/fork', { ...parent, atSeq, origin });
        const [meta, ...seed] = await read(actual.sessionId);
        expect(meta.isSeeded).toBe(original.meta.isSeeded);
        expect(meta.origin).toBe(original.meta.origin);
        expect(meta.parentSession).toBe(original.meta.parentSession);
        expect(meta.cwd === original.meta.cwd).toBe(true);
        expect(seed).toEqual(original.seed);
        expect(seed.find(e => e.type === 'session/end-seed').seq).toEqual(original.inheritedEventCount);
        if (atSeq === undefined) expect(original.inheritedEventCount).toBe(events.length - 1);
      }
      await call('shutdown', {});
      expect((await exit)[0]).toBe(0);
    } finally {
      child.kill();
      await exit.catch(() => {});
      lines.close();
      await rm(dir, { recursive: true, force: true });
    }
  }, 15000);
}
