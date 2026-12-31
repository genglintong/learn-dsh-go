import { component } from './official-component.mjs';
const [{ Context }, { default: Store }, { default: Projections }, Persistence, { default: Query }] =
  await Promise.all(
    [
      'cordis',
      'dsh-session',
      'dsh-session-projection',
      'dsh-session-persistence-jsonl',
      'dsh-session-query-sqlite',
    ].map((n) => component(process.env.DSH_TEST_QUERY_ROOT, n))
  );
import { createInterface } from 'node:readline';
const args = Object.fromEntries(
  Array.from({ length: (process.argv.length - 2) / 2 }, (_, i) => process.argv.slice(i * 2 + 2, i * 2 + 4))
);
const ctx = new Context();
const projections = await ctx.plugin(Projections);
const store = await ctx.plugin(Store);
const persistence = await ctx.plugin(Persistence, {
  root: args['--root'],
  compression: args['--compression'] ?? 'none',
});
const engine = await ctx.plugin(Query, {
  path: args['--index'] ?? ':memory:',
  openAt: args['--open-at'] ?? 'first-search',
  snippetChars: Number(args['--snippet'] ?? 240),
});
const q = ctx.sessionQuery;
async function execute(method, p) {
  switch (method) {
    case 'listSessions':
      return q.listSessions();
    case 'readTitleSnapshots':
      return (await q.readTitleSnapshots(p.sessionIds)).map((r) =>
        r.status === 'fulfilled' ? r : { ...r, reason: { code: r.reason.code } }
      );

    case 'traceSession':
    case 'listEvents':
    case 'readSession':
    case 'readSurface':
    case 'readTitle':
    case 'readTitleSnapshot':
      return q[method](p.sessionId);
    case 'filterSessions':
      return q.filterSessions(p.filters);
    case 'filterEvents':
      return q.filterEvents(p.sessionId, p.filters);
    case 'searchSessions':
    case 'searchEvents':
    case 'traceEvent':
    case 'readEvent':
      return q[method](p);
    case 'publishLive': {
      const { id, ...meta } = p.header,
        session = ctx.sessions.create(id, { meta });
      for (const event of p.events) {
        const { type, data, surfaceOp, sourceEventSeqs, time } = event;
        session.append(type, data, { surfaceOp, sourceEventSeqs, time });
      }
      return true;
    }
    default:
      throw new Error('unrecognized fixture operation');
  }
}
try {
  for await (const line of createInterface({ input: process.stdin })) {
    const { method, params } = JSON.parse(line);
    try {
      const result = await execute(method, params);
      console.log(JSON.stringify({ result: result ?? null }));
    } catch (e) {
      console.log(JSON.stringify({ error: e.code ?? 'original_failure' }));
    }
  }
} finally {
  for (const component of [engine, persistence, store, projections]) await component.dispose();
}
