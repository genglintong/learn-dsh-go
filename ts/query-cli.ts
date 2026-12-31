import { createInterface } from 'node:readline';
import { once } from 'node:events';
import { QueryFailure, field, text, fail } from './query-projection.js';
import { SessionQuery } from './query-service.js';

function demoSource() {
  const user = (seq: number, text: string, source?: number) => ({
    type: 'user/message',
    time: 10 + seq,
    seq,
    data: { role: 'user', id: 'line-' + seq, source: { kind: 'user' }, content: [{ type: 'text', text }] },
    ...(source === undefined
      ? { surfaceOp: 'append' }
      : { surfaceOp: { op: 'replace', startSeq: source, endSeq: source }, sourceEventSeqs: [source] }),
  });
  return {
    header: { version: 4, id: 'alpha', createdAt: 10, cwd: '/src', isSeeded: false, delegationDepth: 0 },
    events: [
      user(0, 'blue apple apple'),
      { type: 'session/end-seed', time: 11, seq: 1, data: {} },
      user(2, 'green apple', 0),
      user(3, 'small apple'),
      { type: 'todo/write', time: 14, seq: 4, data: { todos: [{ status: 'pending', content: 'apple receipt' }] } },
      user(5, 'apple', 2),
    ],
  };
}

function configure(args: string[], demo: boolean) {
  const opts = new Map<string, string>();
  for (let i = 0; i < args.length; i += 2) {
    if (
      ![
        '--root',
        '--index',
        '--open-at',
        '--compression',
        '--snippet',
        '--default-limit',
        '--max-limit',
        '--window',
      ].includes(args[i]) ||
      !args[i + 1]
    )
      fail('INVALID_CONFIG');
    opts.set(args[i], args[i + 1]);
  }
  return new SessionQuery({
    root: demo ? '' : (opts.get('--root') ?? fail('INVALID_CONFIG')),
    index: opts.get('--index') ?? ':memory:',
    openAt: opts.get('--open-at') ?? 'first-search',
    compression: opts.get('--compression') ?? 'none',
    snippet: Number(opts.get('--snippet') ?? 240),
    defaultLimit: Number(opts.get('--default-limit') ?? 20),
    maxLimit: Number(opts.get('--max-limit') ?? 100),
    window: Number(opts.get('--window') ?? 50),
  });
}

async function start() {
  const args = process.argv.slice(2),
    demo = args.length === 1 && args[0] === '--demo';
  const service = configure(demo ? [] : args, demo);
  try {
    if (demo) await service.query('publishLive', demoSource());
    for await (const line of createInterface({ input: process.stdin })) {
      let response;
      try {
        const input = field(JSON.parse(line));
        response = { result: await service.query(text(input.method), field(input.params)) };
      } catch (e) {
        response = {
          error:
            e instanceof QueryFailure
              ? e.message
              : e instanceof SyntaxError
                ? 'SESSION_QUERY_INVALID_FILTER'
                : 'SESSION_QUERY_PERSISTENCE_FAILED',
        };
      }
      if (!process.stdout.write(JSON.stringify(response) + '\n')) await once(process.stdout, 'drain');
    }
  } finally {
    await service.close();
  }
}
start().catch((e) => {
  console.error(e instanceof QueryFailure ? e.message : 'SESSION_QUERY_INVALID_CONFIG');
  process.exitCode = 2;
});
