// Only local test fixtures are served. Original route handlers own validation,
// Markdown, V4 serialization, attachment lookup, lineage traversal and ZIP.
import { createServer } from 'node:http';
import { once } from 'node:events';
import { pipeline } from 'node:stream/promises';
import { Readable } from 'node:stream';
import { dirname } from 'node:path';
import { component } from './official-component.mjs';

const opt = (name) => process.argv[process.argv.indexOf('--' + name) + 1];
const root = opt('root');
const modules = await Promise.all(
  [
    'cordis',
    'dsh-session-projection',
    'dsh-session',
    'dsh-session-persistence-jsonl',
    'dsh-session-query-sqlite',
    'dsh-attachment-local',
    'dsh-commands',
    'dsh-session-log-export',
  ].map((n) => component(process.env.DSH_TEST_QUERY_ROOT, n))
);
const [
  { Context },
  { default: Projection },
  { default: Store },
  Persistence,
  { default: Query },
  { default: Attachments },
  { default: Commands },
  Download,
] = modules;
const routes = new Map();
const ctx = new Context();
ctx.provide('connection');
ctx.set('connection', {
  fetch: {
    register(route) {
      routes.set(route.path, route);
      return () => routes.delete(route.path);
    },
  },
});
const effects = [];
for (const [factory, config] of [
  [Projection],
  [Store],
  [Persistence, { root, compression: opt('compression') }],
  [Query, { path: ':memory:', openAt: 'never' }],
  [Attachments, { dshHome: dirname(root) }],
  [Commands],
  [Download],
]) {
  effects.push(await ctx.plugin(factory, config));
}
const http = createServer(async (req, res) => {
  try {
    const url = new URL(req.url, 'http://127.0.0.1');
    const route = routes.get(url.pathname);
    if (req.headers['x-dsh-lesson'] !== 'local' || req.headers.origin || !route?.methods.includes(req.method)) {
      res.writeHead(403).end();
      return;
    }
    const abort = new AbortController();
    res.once('close', () => abort.abort());
    const reply = await route.fetch(new Request(url, { method: req.method, signal: abort.signal }));
    res.writeHead(reply.status, Object.fromEntries(reply.headers));
    if (!reply.body) return res.end();
    await pipeline(Readable.fromWeb(reply.body), res);
  } catch {
    res.destroy();
  }
});
http.listen(0, '127.0.0.1');
await once(http, 'listening');
console.log(http.address().port);
process.stdin.resume();
await once(process.stdin, 'end');
http.closeAllConnections();
await new Promise((resolve) => http.close(resolve));
for (const effect of effects.reverse()) await effect.dispose();
