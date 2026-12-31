// Executed inside an unmodified archive of the pinned upstream commit.
// Call real DSH name admission and notice projection. The two course ports
// run as stand-alone processes against the same scripted or loopback input.
import { execFile } from 'node:child_process';
import { createServer } from 'node:http';
import { join } from 'node:path';
import { promisify } from 'node:util';
import { expect, it } from 'vitest';
import { SiblingNameReservations } from './packages/subagent/subagent/src/names.ts';
import { createSettlementMessage } from './packages/subagent/subagent/src/continuation-messages.ts';
import { apply as registerSpawn } from './packages/subagent/subagent-spawn-in-process/src/index.ts';

const invoke = promisify(execFile);
const root = process.env.DSH_LESSON_ROOT!;
const command = {
  Go: [join(root, 'dist/dsh-go')],
  TypeScript: [process.execPath, join(root, 'dist/ts/cli.js')],
};

it('checks that the real spawn provider supplies no inherited conversation', async () => {
  let provider: any;
  registerSpawn({ subagents: { registerProvider: (p: unknown) => { provider = p } } } as any, { providerName: 'spawn' });
  expect(provider.inheritsParentContext).toBe(false);
  expect(await provider.prepareContinuable()).toEqual({});
});

for (const [language, [bin, ...args]] of Object.entries(command)) {
  for (const success of [true, false]) {
    it(language + ' projects the same closing notice on ' + (success ? 'success' : 'failure'), async () => {
      const prompt = success ? 'report 3' : 'loop';
      const [answer, reason] = success ? ['catalog:ok | total:21', 'completed'] : ['', 'error'];
      const message = createSettlementMessage('child-price' as any, 'price', {
        stopReason: reason, output: answer ? [{ type: 'text', text: answer }] : [],
      } as any, false);
      const { stdout } = await invoke(bin!, [...args, 'delegate', prompt], { env: { DSH_MAX_ROUNDS: '2' } });
      const got = JSON.parse(stdout);
      expect(got.activations).toEqual([{ kind: 'activation', name: 'price' }]);
      expect(got.notices).toEqual([{ source: message.source, content: message.content }]);
    });
  }

  it(language + ' selects names and rejects reserved and duplicate names like the upstream manager', async () => {
    const parent = {} as any;
    const names = new SiblingNameReservations();
    const taken = new Set<string>();
    const tasks = ['lead', 'A', 'a'.repeat(33), 'agent-2', 'agent-2', undefined, undefined, 'a'.repeat(32)];
    const expected = tasks.map(requested => {
      try {
        const ticket = names.reserve(parent, taken, requested);
        taken.add(ticket.name);
        ticket.release();
        return 'started subagent ' + ticket.name;
      } catch (e: any) { return e.code }
    });
    const inputs: string[] = [];
    const acks: string[] = [];
    const http = createServer(async (req, res) => {
      const chunks = [];
      for await (const c of req) chunks.push(c);
      const { messages } = JSON.parse(Buffer.concat(chunks).toString());
      let delta: unknown = { content: 'end' };
      if (messages[0].content !== 'lead-only') inputs.push(messages[0].content);
      else if (messages.length === 1) {
        delta = { tool_calls: tasks.map((name, index) => ({
          type: 'function', index, id: 'child-' + index,
          function: { name: 'subagent', arguments: JSON.stringify({ description: 'quote', prompt: 'task-' + index, name }) },
        })) };
      } else if (messages.at(-1).role === 'tool') {
        for (const message of messages) if (message.role === 'tool') acks.push(message.content);
      }
      res.writeHead(200, { 'Content-Type': 'text/event-stream' });
      res.end('data: ' + JSON.stringify({ choices: [{ index: 0, delta }] }) + '\n\ndata: [DONE]\n\n');
    });
    await new Promise<void>(resolve => http.listen(0, '127.0.0.1', resolve));
    try {
      const address = http.address() as {port: number};
      const { stdout } = await invoke(bin!, [...args, 'delegate', 'lead-only'], { env: {
        DSH_BASE_URL: 'http://127.0.0.1:' + address.port, DSH_PROVIDER: 'chat-completions',
        DSH_MODEL: 'fixture', DEEPSEEK_API_KEY: 'synthetic-fixture',
      } });
      expect(acks).toEqual(expected);
      expect(inputs.sort()).toEqual(['task-3', 'task-5', 'task-6', 'task-7']);
      expect(JSON.parse(stdout).notices).toHaveLength(4);
    } finally {
      http.closeAllConnections();
      await new Promise<void>(resolve => http.close(() => resolve()));
    }
  });
}
