import { messagesAnswer, messagesToolCalls, currentInput } from './sdk-messages-fixture.mjs';
import * as zlib from 'node:zlib';
import assert from 'node:assert/strict';
import test from 'node:test';
import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';
import {
  readdir,
  mkdtemp,
  mkdir,
  readFile,
  writeFile,
  rm,
  appendFile,
  stat,
  realpath,
  symlink,
} from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';

const ports = [
  ['Go', process.env.DSH_TEST_QUERY_GO || './dist/dsh-query-go', []],
  ['TypeScript', process.execPath, ['dist/ts/query-cli.js']],
  ...(process.env.DSH_TEST_QUERY_ROOT
    ? [['Original', process.env.DSH_TEST_QUERY_NODE || process.execPath, ['tests/query-official.mjs']]]
    : []),
];

const header = (id, createdAt, extra = {}) => ({
  version: 4,
  id,
  createdAt,
  cwd: '/src',
  isSeeded: false,
  delegationDepth: 0,
  ...extra,
});
const user = (text, i = 0, t = 10 + i, extra = {}) => ({
  seq: i,
  time: t,
  type: 'user/message',
  data: { id: 'line-' + i, role: 'user', source: { kind: 'user' }, content: [{ type: 'text', text }] },
  surfaceOp: 'append',
  ...extra,
});
const record = (type, seq, data) => ({ type, seq, time: 10 + seq, data });
const replaced = (text, i, from, to = from) =>
  user(text, i, 10 + i, { surfaceOp: { op: 'replace', startSeq: from, endSeq: to }, sourceEventSeqs: [from] });
const answer = (text, seq) => ({
  ...record('assistant/message', seq, {
    turn: 1,
    step: 1,
    stream: [],
    message: {
      id: 'reply',
      role: 'assistant',
      source: { kind: 'model', provider: 'mock', model: 'stub' },
      content: [
        { type: 'reasoning', text: 'unlistedtoken' },
        { type: 'text', text },
      ],
    },
  }),
  surfaceOp: 'append',
});
const fullTurn = () => [
  record('turn/start', 0, { turn: 1 }),
  record('step/start', 1, { turn: 1, step: 1 }),
  user('A trial', 2),
  answer('visible token', 3),
  record('step/end', 4, { turn: 1, step: 1 }),
  record('turn/end', 5, { turn: 1, reason: { kind: 'completed' } }),
];
const advertised = () => {
  const a = answer('tool', 3);
  a.data.message.content = [{ type: 'tool-call', id: 'read-doc', name: 'read', arguments: '{}' }];
  return a;
};
const callEvt = () =>
  record('tool/call', 4, { turn: 1, step: 1, callId: 'read-doc', name: 'read', arguments: '{}' });

const alpha = () => [
  user('blue apple apple'),
  record('session/end-seed', 1, {}),
  replaced('green apple', 2, 0),
  user('small apple', 3),
  record('todo/write', 4, { todos: [{ status: 'pending', content: 'apple receipt' }] }),
  replaced('apple', 5, 2),
];
const lines = (items) => items.map((row) => JSON.stringify(row) + '\n').join('');
async function seed(root, meta, events) {
  const dir = join(root, '--src--', meta.id);
  await mkdir(dir, { recursive: true });
  const file = join(dir, 'session.v4.jsonl');
  await writeFile(file, lines([{ type: 'session', ...meta }, ...events]), { mode: 0o600 });
  return file;
}
async function run(t, port, fn, extra = [], existing) {
  const work = existing ?? (await realpath(await mkdtemp(join(tmpdir(), 'dsh-query-test-'))));
  const root = join(work, 'sessions');
  await mkdir(root, { recursive: true });
  const [name, program, args] = port;
  const cli = spawn(
    program,
    [
      ...args,
      ...(extra.includes('--demo') ? [] : ['--root', root]),
      ...extra.map((x) =>
        x === 'REDIRECT' ? join(work, 'linked', 'search.sqlite') : x === 'INDEX' ? join(work, 'derived.db') : x
      ),
    ],
    {
      env: {
        HOME: work,
        TMPDIR: work,
        PATH: process.env.PATH,
        DSH_TEST_QUERY_ROOT: process.env.DSH_TEST_QUERY_ROOT,
      },
      stdio: ['pipe', 'pipe', 'pipe'],
    }
  );
  const done = new Promise((resolve, reject) => {
    cli.once('error', reject);
    cli.once('close', resolve);
  });
  done.catch(() => {});
  cli.stdin.on('error', () => {});
  cli.stderr.resume();
  const abort = () => cli.kill();
  t.signal.addEventListener('abort', abort, { once: true });
  const out = createInterface({ input: cli.stdout })[Symbol.asyncIterator]();
  const request = async (method, params = {}) => {
    cli.stdin.write(JSON.stringify({ method, params }) + '\n');
    const row = await out.next();
    assert.ok(!row.done, 'query host closed before ' + method);
    return JSON.parse(row.value);
  };
  const call = async (method, params) => {
    const r = await request(method, params);
    assert.equal(r.error, undefined, method + ' rejected ' + String(r.error));
    return r.result;
  };
  const reject = async (method, params, code) =>
    assert.equal((await request(method, params)).error, 'SESSION_QUERY_' + code, method + ' should reject ' + code);
  try {
    await fn({ work, root, request, call, reject, put: (h, e) => seed(root, h, e) });
    cli.stdin.end();
    assert.equal(await done, 0, name + ' query cleanup');
  } finally {
    t.signal.removeEventListener('abort', abort);
    cli.stdin.end();
    cli.kill();
    await done.catch(() => {});
    if (!existing) await rm(work, { force: true, recursive: true });
  }
}
export const queryFiles={seed,header,user,answer,record,lines,fullTurn,replaced};
const sessionId = 'alpha';
const filter = (kind, ...values) => ({ kind, values });
const seqs = (items) => items.map((i) => i.seq);
const ids = (items) => items.map((i) => i.header.id);
export function registerQueryContracts({ spawnPorts, withControlTree, controlPatch, controlSpawn }) {
  for (const port of ports) {
    if (port[0] !== 'Original') {
      test(
        'session query ' + port[0] + ' demonstrates a memory-only surface and its shadow history',
        { timeout: 20000 },
        (t) =>
          run(
            t,
            port,
            async ({ call, root, work }) => {
              const both = await call('listSessions');
              assert.equal(both.length, 1);
              assert.equal(both[0].live, true);
              assert.equal(both[0].persisted, false);
              assert.deepEqual(seqs((await call('readSurface', { sessionId })).events), [5, 3]);
              assert.deepEqual((await call('traceEvent', { sessionId, seq: 0 })).replacementChain, [2, 5]);
              assert.deepEqual(seqs((await call('searchEvents', { sessionId, query: 'blue' })).items), [0]);
              assert.deepEqual(await readdir(root), []);
            },
            ['--demo']
          )
      );
    }
    // These logs come from real SDK writers using a loopback model. Open
    // each read-only with a fresh query service after the writer has exited.
    for (const writer of spawnPorts)
      for (const compression of zlib.zstdCompressSync ? ['none', 'zstd'] : ['none']) {
        test(
          'session query ' + port[0] + ' reads ' + writer[0] + ' SDK tree after shutdown ' + compression,
          { timeout: 20000 },
          (t) =>
            withControlTree(
              t,
              writer,
              (body, res) => {
                const q = currentInput(body);
                if (q.hasText('catalogprobe')) return messagesToolCalls(res, [controlSpawn('price', 'probeprice')]);
                if (q.hasText('probeprice')) return messagesAnswer(res, 'sapphirequote');
                return messagesAnswer(res, 'received');
              },
              async (tree, { config }) => {
                await tree.prompt('catalogprobe');
                await tree.wait();
                const children = tree.lifecycle('started');
                assert.equal(children.length, 1);
                const child = children[0].childSessionId,
                  rootId = children[0].parentSessionId;
                await tree.shutdown();
                await tree.sdk.close();
                const root = join(config.DSH_HOME, 'sessions'),
                  sources = (await readdir(root, { recursive: true })).filter((name) =>
                    name.endsWith(compression === 'none' ? '.jsonl' : '.jsonl.zstd')
                  );
                assert.equal(sources.length, 2);
                const capture = () => Promise.all(sources.map((name) => readFile(join(root, name)))),
                  before = await capture();
                await run(
                  t,
                  port,
                  async ({ call }) => {
                    assert.equal((await call('listSessions')).length, 2);
                    const trace = await call('traceSession', { sessionId: child });
                    assert.ok(trace.complete);
                    assert.ok(trace.root.header.id === rootId);
                    const view = await call('readSurface', { sessionId: child });
                    assert.ok(view.events.some((e) => e.type === 'assistant/message'));
                    const reply = await call('searchSessions', {
                      query: 'sapphirequote',
                      eventFilters: [filter('type', 'assistant/message')],
                    });
                    assert.equal(reply.items.length, 1);
                    assert.ok(reply.items[0].header.id === child);
                    const request = await call('searchEvents', {
                      sessionId: rootId,
                      query: 'catalogprobe',
                      filters: [filter('type', 'user/message')],
                    });
                    assert.equal(request.items.length, 1);
                    const window = await call('readEvent', {
                      sessionId: rootId,
                      seq: request.items[0].seq,
                      before: 1,
                      after: 1,
                    });
                    assert.equal(window.target.type, 'user/message');
                  },
                  ['--compression', compression],
                  config.DSH_HOME
                );
                assert.ok((await capture()).every((buf, n) => before[n].equals(buf)));
              },
              controlPatch +
                '- id: sessions\n  config: {root: CONTROL_SESSION_PATH, compression: ' +
                compression +
                '}\n'
            )
        );
      }

    const variant = (label, fn, extra = []) =>
      test('session query ' + port[0] + ' ' + label, { timeout: 20000 }, (t) => run(t, port, fn, extra));
    variant('separates raw events, replacements and a bounded context window', async ({ call, reject, put }) => {
      const events = alpha(),
        h = header(sessionId, 10),
        path = await put(h, events);
      const before = await readFile(path);
      const raw = await call('readSession', { sessionId });
      assert.deepEqual(raw.session, h);
      assert.equal(raw.inheritedEventCount, 0);
      assert.deepEqual(seqs(raw.events), [0, 1, 2, 3, 4, 5]);
      const list = await call('listEvents', { sessionId });
      assert.deepEqual(
        list.map((e) => e.surface),
        ['shadowed', 'log-only', 'shadowed', 'current', 'log-only', 'current']
      );
      const view = await call('readSurface', { sessionId });
      assert.deepEqual(seqs(view.events), [5, 3]);
      assert.equal(view.capturedThroughSeq, 5);
      const trace = await call('traceEvent', { sessionId, seq: 0 });
      assert.deepEqual(trace.target, list[0]);
      assert.equal(trace.replacedBy, 2);
      assert.deepEqual(trace.replacementChain, [2, 5]);
      assert.deepEqual(trace.derivedEventSeqs, [2]);
      const summary = await call('traceEvent', { sessionId, seq: 5 });
      assert.deepEqual(summary.replacedEventSeqs, [2]);
      assert.deepEqual(summary.sourceEventSeqs, [2]);
      const read = await call('readEvent', { sessionId, seq: 1, before: 2, after: 1 });
      assert.deepEqual([read.startSeq, read.endSeq, read.target.seq], [0, 2, 1]);
      assert.deepEqual(seqs(read.events), [0, 1, 2]);
      await reject('readEvent', { sessionId, seq: 0, after: 51 }, 'INVALID_WINDOW');
      await reject('traceEvent', { sessionId, seq: 9 }, 'EVENT_NOT_FOUND');
      await reject('listEvents', { sessionId: 'gone' }, 'SESSION_NOT_FOUND');
      assert.ok((await readFile(path)).equals(before));
    });
    variant('groups exact phrase hits and filters before ranking', async ({ call, reject, put }) => {
      await put(header(sessionId, 10), alpha());
      await put(header('beta', 20), [user('apple juice')]);
      await put(header('zero', 30), [user('pineapple')]);
      const hits = await call('searchSessions', { query: ' apple ' });
      assert.deepEqual(ids(hits.items), ['alpha', 'beta']);
      assert.deepEqual(
        hits.items.map((h) => h.bestMatch.seq),
        [0, 0]
      );
      const scope = await call('searchSessions', { query: 'apple', eventFilters: [filter('surface', 'current')] });
      assert.equal(scope.items[0].bestMatch.seq, 5);
      const one = await call('searchEvents', { sessionId, query: 'apple' });
      assert.deepEqual(seqs(one.items), [0, 5, 3, 2, 4]);
      assert.equal(one.items.at(-1).snippet, 'pending apple receipt');

      assert.equal((await call('searchSessions', { query: 'APPLE   juice' })).items.length, 1);
      assert.deepEqual(
        ids(
          (await call('searchSessions', { query: 'apple', sessionFilters: [{ kind: 'created-at', from: 20 }] }))
            .items
        ),
        ['beta']
      );
      const matches = await call('filterEvents', { sessionId: 'zero', filters: [{ kind: 'text', text: 'apple' }] });
      assert.deepEqual(seqs(matches), [0]);
      await reject(
        'searchEvents',
        { sessionId, query: 'apple', filters: [{ kind: 'text', text: 'juice' }] },
        'INVALID_FILTER'
      );
      await reject('searchSessions', { query: ' \t ' }, 'INVALID_QUERY');
      await reject('searchSessions', { query: 'apple', limit: 101 }, 'INVALID_LIMIT');
    });
    variant('does not index reasoning or opaque fields', async ({ call, put }) => {
      await put(header(sessionId, 10), fullTurn());
      const raw = await call('readSession', { sessionId });
      assert.ok(JSON.stringify(raw.events[3]).includes('unlistedtoken'));
      assert.equal((await call('searchSessions', { query: 'unlistedtoken' })).items.length, 0);
      assert.equal(
        (await call('searchSessions', { query: 'visible' })).items[0].bestMatch.snippet,
        'visible token'
      );
      assert.deepEqual(seqs(await call('filterEvents', { sessionId, filters: [] })), [2, 3]);
    });

    variant(
      'lists and traces parentage, unresolved ancestors, cycles and manual titles',
      async ({ call, reject, put }) => {
        const child = (id, time, parent) =>
          header(id, time, { parentSession: parent, origin: 'subagent', delegationDepth: 1 });
        const h = header(sessionId, 10),
          title = { title: 'Manual note', messageSeqs: [], source: { kind: 'user' } };
        await put(h, [user('old wording'), record('session/title', 1, title)]);
        await put(child('second', 14, sessionId), [user('second')]);
        await put(child('first', 14, sessionId), [user('first')]);
        await put(child('deep', 17, 'first'), [user('math')]);
        await put(child('lost', 13, 'absent'), [user('unresolved')]);
        const list = await call('listSessions');
        assert.deepEqual(ids(list), ['deep', 'first', 'second', 'lost', 'alpha']);
        assert.ok(list.every((item) => item.formatStatus === 'current' && !item.live && item.persisted));
        assert.deepEqual(ids(await call('filterSessions', { filters: [filter('parent', null)] })), [sessionId]);
        assert.deepEqual(
          ids(
            await call('filterSessions', {
              filters: [filter('parent', 'alpha'), filter('availability', 'persisted'), filter('cwd', '/src')],
            })
          ),
          ['first', 'second']
        );
        const root = await call('traceSession', { sessionId });
        assert.equal(root.complete, true);
        assert.deepEqual(
          root.descendants.map((x) => x.session.header.id),
          ['first', 'second']
        );
        assert.equal(root.descendants[0].descendants[0].session.header.id, 'deep');
        const leaf = await call('traceSession', { sessionId: 'deep' });
        assert.deepEqual(ids(leaf.ancestors), ['first', 'alpha']);
        assert.equal(leaf.root.header.id, 'alpha');
        const lost = await call('traceSession', { sessionId: 'lost' });
        assert.equal(lost.complete, false);
        assert.equal(lost.unresolvedParentId, 'absent');
        const display = { ...title, eventSeq: 1, updatedAt: 11 };
        assert.deepEqual(await call('readTitle', { sessionId }), display);
        assert.deepEqual(await call('readTitleSnapshot', { sessionId }), { session: h, title: display });
        assert.equal(await call('readTitle', { sessionId: 'first' }), null);
        await put(child('ring', 21, 'circle'), [user('one')]);
        await put(child('circle', 22, 'ring'), [user('two')]);
        await reject('traceSession', { sessionId: 'ring' }, 'INVALID_LINEAGE');
      }
    );
    variant(
      'binds pagination to the normalized request and relevant corpus',
      async ({ call, reject, put }) => {
        const h = header(sessionId, 10),
          a = [user('book list'), user('book list page', 1), user('a longer book list page', 2)];
        const b = header('beta', 21);
        await put(h, a);
        await put(b, [user('book list beta')]);
        const within = {
          sessionId,
          query: ' book  list ',
          limit: 1,
          filters: [filter('type', 'user/message', 'assistant/message'), { kind: 'time', from: 0 }],
        };
        const global = { query: 'book list', limit: 1 };
        const one = await call('searchEvents', within),
          groups = await call('searchSessions', global);
        assert.ok(
          one.nextCursor === (await call('searchEvents', { ...within, query: 'book list' })).nextCursor,
          'same observation and page must be stable'
        );
        if (port[0] !== 'Original') {
          const token = Buffer.from(one.nextCursor, 'base64url');
          assert.ok(!token.includes('book list') && !token.includes(sessionId));
          token[0] ^= 1;
          await reject('searchEvents', { ...within, cursor: token.toString('base64url') }, 'INVALID_CURSOR');
        }

        assert.deepEqual(seqs(one.items), [0]);
        assert.ok(typeof one.nextCursor === 'string' && typeof groups.nextCursor === 'string');
        const next = {
          ...within,
          cursor: one.nextCursor,
          query: 'book list',
          filters: [{ kind: 'time', from: 0 }, filter('type', 'assistant/message', 'user/message')],
        };
        assert.deepEqual(seqs((await call('searchEvents', next)).items), [1]);
        await reject('searchEvents', { ...next, query: 'book' }, 'INVALID_CURSOR');
        await reject('searchEvents', { ...next, limit: 2 }, 'INVALID_CURSOR');
        await reject('searchEvents', { ...next, cursor: groups.nextCursor }, 'INVALID_CURSOR');
        await reject('searchEvents', { ...next, cursor: 'broken' }, 'INVALID_CURSOR');
        await put(b, [user('revised book list'), user('changed elsewhere', 1)]);
        await reject('searchSessions', { ...global, cursor: groups.nextCursor }, 'STALE_CURSOR');
        const second = await call('searchEvents', next);
        assert.deepEqual(seqs(second.items), [1]);
        const last = await call('searchEvents', { ...next, cursor: second.nextCursor });
        assert.deepEqual(seqs(last.items), [2]);
        assert.ok(!last.nextCursor);
        await put(h, [...a, user('another book list', 3)]);
        await reject('searchEvents', next, 'STALE_CURSOR');
      },
      ['--index', 'INDEX']
    );
    variant(
      'matches literal FTS phrases, quotes and bounded Unicode snippets',
      async ({ call, reject, put }) => {
        const texts = [
          'BRAID',
          '面包 AI bread',
          'red OR blue',
          'red blue',
          'NEAR * words',
          'Café   au  lait',
          '💡 AI 1234567890 abc',
          'a "quoted" word',
        ];
        await put(
          header(sessionId, 10),
          texts.map((s, i) => user(s, i))
        );
        const match = async (query) => (await call('searchEvents', { sessionId, query })).items;
        assert.deepEqual(seqs(await match('ai')), [1, 6]);
        assert.deepEqual(seqs(await match('red OR blue')), [2]);
        assert.deepEqual(seqs(await match('NEAR * words')), [4]);
        assert.deepEqual(seqs(await match('a "quoted" word')), [7]);
        assert.deepEqual(seqs(await match('CAFÉ   au\tlait')), [5]);
        assert.deepEqual(seqs(await match('red *')), [3, 2]);
        assert.ok(
          (await match('ai')).every((e) => Array.from(e.snippet).length <= 9 && !/[\uFDD0\uFDD1]/u.test(e.snippet))
        );
        assert.equal((await match('1234567890'))[0].snippet, '…AI 1234…');
        await reject('searchSessions', { query: 'go\0query' }, 'INVALID_QUERY');
        await reject('filterEvents', { sessionId, filters: [{ kind: 'text', text: '   ' }] }, 'INVALID_FILTER');
        await reject('filterSessions', { filters: [{ kind: 'created-at', from: 5, to: 0 }] }, 'INVALID_FILTER');
        await reject(
          'searchEvents',
          { sessionId, query: 'a', filters: [filter('surface', 'all')] },
          'INVALID_FILTER'
        );
      },
      ['--snippet', '9']
    );
    variant(
      'keeps exact observation available when FTS is disabled',
      async ({ call, reject, put, work }) => {
        await put(header(sessionId, 10), alpha());
        assert.equal((await call('listEvents', { sessionId })).length, 6);
        assert.equal(
          (await call('filterEvents', { sessionId, filters: [{ kind: 'text', text: 'APPLE\t receipt' }] }))[0].seq,
          4
        );
        await reject('searchSessions', { query: 'apple' }, 'SEARCH_DISABLED');
        await reject('searchEvents', { sessionId, query: 'apple' }, 'SEARCH_DISABLED');
        await assert.rejects(stat(join(work, 'derived.db')), { code: 'ENOENT' });
      },
      ['--open-at', 'never', '--index', 'INDEX']
    );
    variant(
      'honors metadata across all surfaces and removes old indexed rows',
      async ({ call, put }) => {
        const name = header(sessionId, 10),
          path = await put(name, alpha());
        const page = (filters) => call('searchEvents', { sessionId, query: 'apple', filters });
        assert.deepEqual(seqs((await page([filter('surface', 'shadowed')])).items), [0, 2]);
        assert.deepEqual(
          seqs(
            (
              await page([
                { kind: 'seq', from: 2, to: 4 },
                { kind: 'time', to: 13 },
              ])
            ).items
          ),
          [3, 2]
        );
        const logs = await call('searchSessions', {
          query: 'apple',
          eventFilters: [filter('surface', 'log-only')],
          sessionFilters: [filter('availability', 'persisted')],
        });
        assert.equal(logs.items[0].bestMatch.seq, 4);
        await put(name, [user('pear')]);
        assert.deepEqual((await page([])).items, []);
        assert.equal((await call('searchSessions', { query: 'pear' })).items.length, 1);
        await rm(path);
        assert.deepEqual((await call('searchSessions', { query: 'pear' })).items, []);
      },
      ['--open-at', 'startup', '--index', 'INDEX']
    );
    variant(
      'prefers a live owner, reports flags and excludes it from a persistent index',
      async ({ put, call, work }) => {
        const h = header(sessionId, 10);
        await put(h, [user('durabletext')]);
        await call('publishLive', { header: h, events: [user('memoryonly')] });
        const list = await call('listSessions');
        assert.equal(list.length, 1);
        assert.equal(list[0].live, true);
        assert.equal(list[0].persisted, true);
        const live = await call('searchSessions', { query: 'memoryonly' });
        assert.equal(live.items.length, 1);
        assert.equal(live.items[0].live, true);
        assert.equal(live.items[0].persisted, true);
        assert.deepEqual((await call('searchSessions', { query: 'durabletext' })).items, []);
        assert.ok(!(await readFile(join(work, 'derived.db'))).includes('memoryonly'));
      },
      ['--index', 'INDEX']
    );
    variant('detects conflicting live identity before indexing', async ({ call, put, reject }) => {
      await put(header(sessionId, 10), [user('on paper')]);
      await call('publishLive', { header: header(sessionId, 11), events: [user('in memory')] });
      const direct = await call('readSession', { sessionId });
      assert.equal(direct.session.createdAt, 11);
      assert.equal(direct.events[0].data.content[0].text, 'in memory');
      assert.equal((await call('readTitleSnapshots', { sessionIds: [sessionId] }))[0].value.session.createdAt, 11);

      await reject('searchSessions', { query: 'memory' }, 'SOURCE_CONFLICT');
      await reject('listSessions', {}, 'SOURCE_CONFLICT');
    });
    variant('reads one ordered title batch with per-session failures', async ({ put, call }) => {
      const h = header(sessionId, 1),
        b = header('beta', 2),
        title = { title: 'Latest', messageSeqs: [], source: { kind: 'user' } };
      await put(h, [record('session/title', 0, { ...title, title: 'Old' }), record('session/title', 1, title)]);
      await put(b, []);
      await put(header('bad', 3), [answer('invalid', 0)]);
      const sessionIds = ['beta', 'absent', 'beta', 'bad', sessionId, 'absent'];
      assert.deepEqual(await call('readTitleSnapshots', { sessionIds }), [
        { sessionId: 'beta', status: 'fulfilled', value: { session: b } },
        { sessionId: 'absent', status: 'rejected', reason: { code: 'SESSION_QUERY_SESSION_NOT_FOUND' } },
        { sessionId: 'bad', status: 'rejected', reason: { code: 'SESSION_QUERY_CORRUPT_SESSION' } },
        { sessionId, status: 'fulfilled', value: { session: h, title: { ...title, updatedAt: 11, eventSeq: 1 } } },
      ]);
      assert.deepEqual(await call('readTitleSnapshots', { sessionIds: [] }), []);
    });
    variant('projects interrupted tools without writing repairs back to the source', async ({ put, call }) => {
      for (const started of [false, true]) {
        const source = fullTurn()
          .slice(0, 3)
          .concat(advertised(), ...(started ? [callEvt()] : []));
        const path = await put(header(sessionId, 1), source),
          before = await readFile(path);
        const { events } = await call('readSession', { sessionId });
        assert.deepEqual(events.slice(0, source.length), source);
        const [result, step, end] = events.slice(source.length),
          n = source.length;
        assert.deepEqual(
          events.slice(n).map((e) => e.type),
          ['tool/result', 'step/end', 'turn/end']
        );
        assert.equal(result.seq, n);
        assert.equal(result.data.message.id, 'interrupted-tool-result-read-doc-' + n);
        assert.equal(result.data.message.toolCallId, 'read-doc');
        assert.equal(result.data.message.isError, true);
        assert.equal(result.data.error.code, started ? 'TOOL_OUTCOME_UNKNOWN' : 'TOOL_NOT_STARTED');
        assert.deepEqual(result.sourceEventSeqs, started ? [4] : undefined);
        assert.deepEqual(step.data, { turn: 1, step: 1 });
        assert.equal(end.data.reason.kind, 'interrupted');
        assert.ok(events.slice(n).every((e) => e.time === source.at(-1).time));
        assert.deepEqual((await call('readSession', { sessionId })).events, events);
        assert.equal((await call('searchEvents', { sessionId, query: result.data.error.code })).items[0].seq, n);
        assert.ok(before.equals(await readFile(path)));
      }
    });
    variant('stops at an uncommitted gap and rejects a broken closed turn', async ({ put, call, reject }) => {
      const good = fullTurn();
      const bad = [...good.slice(0, 3), user('skipped', 9)];
      const file = await put(header(sessionId, 1), bad),
        orig = await readFile(file);
      const view = await call('readSession', { sessionId });
      assert.deepEqual(
        view.events.map((e) => e.type),
        ['turn/start', 'step/start', 'user/message', 'step/end', 'turn/end']
      );
      assert.equal(view.events.at(-1).time, 12);
      assert.equal(view.events.at(-1).data.reason.kind, 'interrupted');
      assert.ok(orig.equals(await readFile(file)));
      await appendFile(file, lines(good.slice(4)));
      await reject('readSession', { sessionId }, 'CORRUPT_SESSION');
      await reject('searchSessions', { query: 'trial' }, 'PERSISTENCE_FAILED');
      assert.deepEqual(ids(await call('listSessions')), [sessionId]);
      for (const rows of [
        [answer('early', 0)],
        [record('turn/start', 0, { turn: 5 })],
        [user('x', 0, 10, { data: { ...user('x').data, source: undefined } })],
        [...good.slice(0, 3), advertised(), ...good.slice(4)],
        [...good.slice(0, 3), { ...good[3], data: { ...good[3].data, step: 2 } }, ...good.slice(4)],
      ]) {
        await put(header(sessionId, 1), rows);
        await reject('listEvents', { sessionId }, 'CORRUPT_SESSION');
      }
    });

    variant('charges ten document bindings plus the limit and offset', async ({ put, call, reject }) => {
      await put(header(sessionId, 1), [user('apple')]);
      const within = (n) => ({
        sessionId,
        query: 'apple',
        filters: [{ kind: 'type', values: Array(n).fill('user/message') }],
      });
      const global = (n) => ({
        query: 'apple',
        sessionFilters: [{ kind: 'id', values: Array(n).fill(sessionId) }],
      });
      assert.equal((await call('searchSessions', global(32754))).items.length, 1);
      await reject('searchSessions', global(32755), 'INVALID_FILTER');
      assert.equal((await call('searchEvents', within(32753))).items.length, 1);
      await reject('searchEvents', within(32754), 'INVALID_FILTER');
    });

    variant('honors cursor scope and the FTS outer predicate boundary', async ({ call, reject, put }) => {
      await put(header(sessionId, 10), alpha());
      const repeated = (n) => Array.from({ length: n }, () => filter('type', 'user/message'));
      const all = await call('searchSessions', { query: 'apple', eventFilters: repeated(14) });
      assert.equal(all.items.length, 1);
      await reject('searchSessions', { query: 'apple', eventFilters: repeated(15) }, 'INVALID_FILTER');
      const within = await call('searchEvents', { sessionId, query: 'apple', filters: repeated(13) });
      assert.equal(within.items.length, 4);
      const either = Array.from({ length: 15 }, () => filter('availability', 'persisted', 'live'));
      assert.equal((await call('searchSessions', { query: 'apple', sessionFilters: either })).items.length, 1);
      await reject('searchEvents', { sessionId, query: 'apple', filters: repeated(14) }, 'INVALID_FILTER');
      await reject(
        'searchEvents',
        {
          sessionId,
          query: 'apple',
          filters: Array.from({ length: 7 }, () => ({ kind: 'time', from: 1, to: 50 })),
        },
        'INVALID_FILTER'
      );
    });
    variant('reads a committed prefix without repairing the partial tail', async ({ call, put }) => {
      const path = await put(header(sessionId, 10), [user('prefix')]);
      await appendFile(path, '{"seq":1,"time":11,"type":"user/message"');
      const before = await readFile(path);
      assert.deepEqual(seqs(await call('listEvents', { sessionId })), [0]);
      assert.equal((await call('searchSessions', { query: 'prefix' })).items.length, 1);
      assert.ok(before.equals(await readFile(path)));
    });
    variant('retains the true inherited length and the raw coordinates of a side branch', async ({ call, put }) => {
      const h = header('side', 15, { isSeeded: true, parentSession: 'alpha', origin: 'side' });
      await put(header('alpha', 10), fullTurn());
      const events = fullTurn();
      events.push(
        record('session/end-seed', 6, { inherited: true }),
        user('second words', 7),
        record('session/end-seed', 8, {})
      );
      await put(h, events);
      const sessionId = 'side',
        snapshot = await call('readSession', { sessionId });
      assert.equal(snapshot.inheritedEventCount, 6);
      const page = await call('readEvent', { sessionId, seq: 7, before: 1, after: 5 });
      assert.deepEqual(seqs(page.events), [6, 7, 8]);
      assert.equal(page.inheritedEventCount, 6);
      const hits = await call('searchSessions', { query: 'second' });
      assert.equal(hits.items.length, 1);
      assert.equal(hits.items[0].header.isSeeded, true);
      assert.equal(hits.items[0].header.origin, undefined);
      const found = await call('searchEvents', { sessionId, query: 'second' });
      assert.equal(snapshot.session.origin, 'side');
      assert.equal(found.session.origin, undefined);
      assert.equal(found.items[0].seq, 7);
    });
    if (zlib.zstdCompressSync)
      variant(
        'reads separate header and event frames from a compressed source',
        async ({ root, call }) => {
          const dir = join(root, '--src--', sessionId);
          await mkdir(dir, { recursive: true });
          const frame = (items) =>
            zlib.zstdCompressSync(lines(items), { params: { [zlib.constants.ZSTD_c_checksumFlag]: 1 } });
          const path = join(dir, 'session.v4.jsonl.zstd');
          const bytes = Buffer.concat([frame([{ type: 'session', ...header(sessionId, 10) }]), frame(alpha())]);
          await writeFile(path, bytes);
          assert.deepEqual(seqs((await call('readSurface', { sessionId })).events), [5, 3]);
          assert.deepEqual(seqs((await call('searchEvents', { sessionId, query: 'blue' })).items), [0]);
          assert.ok(bytes.equals(await readFile(path)));
        },
        ['--compression', 'zstd']
      );
    if (port[0] !== 'Original') {
      variant(
        'refuses an unrelated index and never writes through a symlink',
        async ({ work, call, reject, put }) => {
          const path = join(work, 'derived.db'),
            other = join(work, 'private-file');
          await put(header(sessionId, 10), alpha());
          const before = Buffer.alloc(120, 65);
          await writeFile(path, before, { mode: 0o600 });
          await reject('searchSessions', { query: 'apple' }, 'INDEX_FAILED');
          assert.ok(before.equals(await readFile(path)));
          await rm(path);
          await writeFile(other, Buffer.alloc(0));
          await symlink(other, path);
          await reject('searchSessions', { query: 'apple' }, 'INDEX_FAILED');
          assert.equal((await stat(other)).size, 0);
          assert.equal((await call('listEvents', { sessionId })).length, 6);
        },
        ['--index', 'INDEX']
      );
      variant(
        'refuses an index redirected by its parent or journal file',
        async ({ work, root, put, reject }) => {
          await put(header(sessionId, 1), alpha());
          const dest = join(work, 'other'),
            link = join(work, 'linked');
          await mkdir(dest);
          await symlink(dest, link);
          await reject('searchSessions', { query: 'apple' }, 'INDEX_FAILED');
          await assert.rejects(stat(join(dest, 'search.sqlite')), { code: 'ENOENT' });
          await rm(link);
          await mkdir(link);
          const target = join(root, 'journal');
          await writeFile(target, 'safe');
          await symlink(target, join(link, 'search.sqlite-journal'));
          await reject('searchSessions', { query: 'apple' }, 'INDEX_FAILED');
          assert.equal(await readFile(target, 'utf8'), 'safe');
        },
        ['--index', 'REDIRECT']
      );

      variant('does not follow sources outside the requested root', async ({ work, root, call }) => {
        const outside = join(work, 'outside');
        const path = await seed(outside, header('external', 10), [user('outsideword')]);
        await mkdir(join(root, '--src--', 'external'), { recursive: true });
        await symlink(path, join(root, '--src--', 'external', 'session.v4.jsonl'));
        await symlink(join(outside, '--src--'), join(root, 'project-alias'));
        assert.deepEqual(await call('listSessions'), []);
        assert.equal((await call('searchSessions', { query: 'outsideword' })).items.length, 0);
      });
      for (const target of ports.filter((p) => p[0] !== 'Original'))
        test(
          'session query ' + port[0] + ' to ' + target[0] + ' reuses only a recognized derived index',
          { timeout: 20000 },
          async (t) => {
            const work = await realpath(await mkdtemp(join(tmpdir(), 'dsh-index-')));
            try {
              let cursor, source;
              await run(
                t,
                port,
                async ({ put, call }) => {
                  source = await put(header(sessionId, 10), alpha());
                  cursor = (await call('searchEvents', { sessionId, query: 'apple', limit: 1 })).nextCursor;
                  assert.ok(cursor);
                },
                ['--index', 'INDEX'],
                work
              );
              const index = join(work, 'derived.db'),
                previous = await stat(index);
              assert.equal(previous.mode & 0o077, 0);
              await run(
                t,
                target,
                async ({ call, reject, put }) => {
                  await reject('searchEvents', { sessionId, query: 'apple', limit: 1, cursor }, 'INVALID_CURSOR');
                  assert.equal((await call('searchSessions', { query: 'blue' })).items.length, 1);
                  assert.equal((await stat(index)).ino, previous.ino);
                  await put(header(sessionId, 10), [user('newword')]);
                  assert.equal((await call('searchSessions', { query: 'blue' })).items.length, 0);
                  assert.equal((await call('searchSessions', { query: 'newword' })).items.length, 1);
                  assert.ok((await readFile(source, 'utf8')).includes('newword'));
                },
                ['--index', 'INDEX'],
                work
              );
            } finally {
              await rm(work, { recursive: true, force: true });
            }
          }
        );
    }
  }
}
