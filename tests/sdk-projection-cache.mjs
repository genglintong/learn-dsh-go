import test from 'node:test';
import { isDeepStrictEqual } from 'node:util';
import assert from 'node:assert/strict';
import { readFile, writeFile, readdir, mkdir, stat, mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';

const patch = await readFile(new URL('../examples/cache.patch.yml', import.meta.url), 'utf8');
const readPatch = await readFile(new URL('../examples/read.patch.yml', import.meta.url), 'utf8');
const identity = (id) => ({ sessionId: id });
const pathFor = (root, id) => join(root, 'home', 'storages', 'session_projcache', 'sessions', id + '.json');
const versions = {
  tokenMeasurement: 2,
  sandboxMode: 1,
  systemSections: 4,
  turnBoundary: 2,
  tokenUsage: 2,
  contextPressure: 6,
  workingDirectory: 3,
  title: 1,
  llmRetry: 1,
  contextBreakdown: 7,
  modelSelection: 3,
  titleInput: 3,
  inbox: 3,
  compactionAnsweredRoute: 1,
};
// The SDK response and the write-behind file have different completion points.
async function visible(file, seq, signal) {
  for (let i = 0; i < 160; i++) {
    let doc;
    try {
      doc = JSON.parse(await readFile(file, 'utf8'));
    } catch (e) {
      if (e.code !== 'ENOENT' && !(e instanceof SyntaxError)) throw e;
    }
    if (doc?.record?.rows?.turnBoundary?.seq >= seq) return doc;
    await delay(15, undefined, { signal });
  }
  assert.fail('checkpoint did not catch the committed prefix');
}
function verify(doc, header, events) {
  const rows = doc.record.rows;
  assert.equal(doc.version, 7);
  assert.deepEqual(doc.record.identity, {
    formatVersion: 4,
    createdAt: header.createdAt,
    cwd: header.cwd,
    isSeeded: false,
    inheritedEventCount: 0,
  });
  assert.deepEqual(Object.fromEntries(Object.entries(rows).map(([key, row]) => [key, row.ver])), versions);
  const end = events.at(-1).seq;
  for (const [name, row] of Object.entries(rows)) assert.equal(row.seq, end, name);
  const last = (type) => events.findLast((e) => e.type === type);
  assert.equal(rows.title.val, last('session/title')?.data.title ?? null);
  const prompts = events.filter((e) => e.type === 'user/message' && e.data.source?.kind === 'user');
  assert.equal(rows.titleInput.val.count, prompts.length);
  assert.equal(rows.titleInput.val.first?.seq, prompts[0]?.seq);
  assert.equal(rows.titleInput.val.lastSeq, prompts.at(-1)?.seq ?? null);
  assert.equal(rows.workingDirectory.val, last('workspace-root/change')?.data.cwd ?? header.cwd);
  assert.deepEqual(rows.turnBoundary.val, {
    openTurnStartSeq: null,
    lastStepStartSeq: last('step/start').seq,
    lastStepBoundary: { kind: 'end', seq: last('step/end').seq },
    lastTurn: last('turn/start').data.turn,
  });
  assert.deepEqual(rows.tokenUsage.val.totals, {
    uncachedInputTokens: prompts.length,
    outputTokens: prompts.length,
    cacheReadTokens: 0,
    cacheWriteTokens: 0,
  });
  assert.equal(rows.tokenUsage.val.last.turn, last('turn/start').data.turn);
  assert.equal(rows.contextPressure.val.pressureTokens, 1);
  assert.equal(rows.contextPressure.val.contextWindow, last('request/context').data.contextWindow);
  const breakdown = rows.contextBreakdown.val.breakdown;
  assert.equal(rows.contextPressure.val.surfaceTokens, breakdown.messageTokens + breakdown.systemTokens);
  assert.ok(breakdown.toolsTokens > 0 && breakdown.messageTokens > 0 && breakdown.systemTokens > 0);
  assert.equal(rows.tokenMeasurement.val.headerSeq, last('request/header').seq);
  assert.equal(rows.tokenMeasurement.val.stepStart, null);
  assert.equal(rows.tokenMeasurement.val.invalidSeq, null);
  assert.equal(rows.tokenMeasurement.val.anchor.assistantTokens, 9);
  assert.equal(rows.modelSelection.val.lastUsed.model, last('request/header').data.header.config.model);
  assert.equal(rows.modelSelection.val.pending, null);
  assert.equal(rows.compactionAnsweredRoute.val.model, last('assistant/message').data.message.source.model);
  assert.deepEqual(rows.llmRetry.val, {});
  const queues = { 'next-turn': [], 'next-step': [] };
  for (const { type, data } of events)
    if (type === 'agent/inbox/spliced') {
      queues[data.target].splice(data.start, data.removedCount ?? 0, ...data.inserted);
    }
  assert.deepEqual(rows.inbox.val, {
    queues,
    claim: { pending: [], interrupted: [] },
  });
  assert.ok(rows.systemSections.val.sections.length > 0);
  assert.equal(rows.sandboxMode.val, null);
}

export function registerProjectionCache({
  cli,
  projectPorts,
  projectDeadline,
  withProject,
  sdkOK,
  sdkPrompt,
  v4LogFor,
  readV4Rows,
}) {
  async function durable(t, root, id, complete) {
    const file = await v4LogFor(root, id, t);
    for (;;) {
      let rows;
      try {
        rows = await readV4Rows(file);
      } catch (e) {
        if (!(e instanceof SyntaxError)) throw e;
      }
      if (rows && complete(rows.slice(1))) return rows;
      await delay(10, undefined, { signal: t.signal });
    }
  }

  async function turn(t, client, root, id, word) {
    await sdkOK(client.sdk, 'session/prompt', sdkPrompt(id, word));
    await sdkOK(client.sdk, 'session/wait', identity(id));
    const [header, ...events] = await durable(
      t,
      root,
      id,
      (rows) =>
        rows.at(-1)?.type === 'turn/end' &&
        rows.some((e) => e.type === 'user/message' && e.data.content.some((b) => b.text === word))
    );
    assert.equal(events.at(-1).type, 'turn/end');
    return { header, events };
  }
  async function check(t, client, root, id, word) {
    const { header, events } = await turn(t, client, root, id, word);
    const file = pathFor(root, id);
    const doc = await visible(file, events.at(-1).seq, t.signal);
    verify(doc, header, events);
    if (process.platform !== 'win32') assert.equal((await stat(file)).mode & 0o777, 0o600);
    return doc;
  }
  async function finish(client) {
    await client.shutdown();
    await client.sdk.close();
  }
  const original = projectPorts.find((p) => p[0] === 'Original');
  if (original)
    for (const target of projectPorts)
      for (const kind of ['turn', 'read']) {
        test('SDK projection replay Original ' + kind + ' to ' + target[0], projectDeadline(original), (t) =>
          withProject(t, original, patch + (kind === 'read' ? readPatch : ''), async (first) => {
            const { root } = first;
            const file = pathFor(root, 'demo');
            let expected;
            if (kind === 'read') {
              await writeFile(join(first.workspace, 'price.txt'), '7\n');
              await first.batch(
                [{ id: 'read7', type: 'tool_use', name: 'read', input: { file_path: 'price.txt' } }],
                'demo'
              );
              const rows = await durable(
                t,
                root,
                'demo',
                (ev) => ev.at(-1)?.type === 'turn/end' && ev.some((e) => e.type === 'tool/result')
              );
              expected = await visible(file, rows.at(-1).seq, t.signal);
            } else expected = await check(t, first, root, 'demo', 'basket price');
            await finish(first);
            await writeFile(file, '{', { mode: 0o600 });
            const resumed = await first.open(target);
            try {
              await resumed.resume('demo');
              const boundary = expected.record.rows.turnBoundary.seq + 1;
              const rows = await durable(t, root, 'demo', (events) => events.at(-1)?.seq >= boundary);
              assert.equal(rows[boundary + 1].type, 'session/end-seed');
              assert.deepEqual(rows[boundary + 1].data, {});
              const actual = await visible(file, boundary, t.signal);
              assert.equal(actual.version, expected.version);
              assert.ok(isDeepStrictEqual(actual.record.identity, expected.record.identity), 'lifecycle');
              assert.deepEqual(Object.keys(actual.record.rows).sort(), Object.keys(versions).sort());
              // An empty resume marker advances all cursors without changing their values.
              const diff = Object.keys(versions).filter(
                (k) => !isDeepStrictEqual({ ...expected.record.rows[k], seq: boundary }, actual.record.rows[k])
              );
              assert.deepEqual(diff, []);
              await resumed.shutdown();
            } finally {
              await resumed.sdk.close();
            }
          })
        );
      }

  for (const port of projectPorts) {
    const run = (name, fn, text = patch) =>
      test('SDK projection cache ' + port[0] + ' ' + name, projectDeadline(port), (t) =>
        withProject(t, port, text, (client) => fn(t, client))
      );
    run(
      'committed rows and directory interval',
      async (t, client) => {
        const { root, workspace } = client;
        const doc = await check(t, client, root, 'demo', 'basket price');
        const next = join(workspace, 'nested');
        await mkdir(next);
        await sdkOK(client.sdk, 'session/working-directory/set', { sessionId: 'demo', path: next });
        const [header, ...events] = await durable(t, root, 'demo', (rows) =>
          rows.some((e) => e.type === 'workspace-root/change' && e.data.cwd === next)
        );
        const value = await visible(pathFor(root, 'demo'), events.at(-1).seq, t.signal);
        const seq = value.record.rows.turnBoundary.seq;
        const prefix =
          seq === events.at(-1).seq
            ? events
            : (await durable(t, root, 'demo', (rows) => rows.at(-1)?.seq >= seq)).slice(1, seq + 2);
        verify(value, header, prefix);
        assert.ok(value.record.rows.workingDirectory.seq > doc.record.rows.workingDirectory.seq);
        await finish(client);
      },
      patch.replace('writeIntervalMs: 5000', 'writeIntervalMs: 80')
    );
    run(
      'default leaves no cache',
      async (t, client) => {
        await turn(t, client, client.root, 'demo', 'basket price');
        await finish(client);
        await assert.rejects(stat(pathFor(client.root, 'demo')), { code: 'ENOENT' });
      },
      ''
    );
    run('cache write failure leaves the log usable', async (t, client) => {
      await mkdir(pathFor(client.root, 'demo'), { recursive: true, mode: 0o700 });
      await turn(t, client, client.root, 'demo', 'basket price');
      await finish(client);
      const restored = await client.open(port, '');
      try {
        await restored.resume('demo');
        const { events } = await turn(t, restored, client.root, 'demo', 'second price');
        assert.equal(events.filter((e) => e.type === 'turn/end').length, 2);
        await restored.shutdown();
      } finally {
        await restored.sdk.close();
      }
    });
    run('nested inherited markers', async (t, client) => {
      const { root } = client;
      await check(t, client, root, 'demo', 'basket price');
      await finish(client);
      const writer = projectPorts.find((p) => p[0] === 'Go');
      for (const [parent, child, turns] of [
        ['demo', 'copy', 2],
        ['copy', 'copy2', 3],
      ]) {
        const receipt = cli(writer, ['fork', parent, child], { DSH_HOME: join(root, 'home'), DSH_STORE: '' });
        assert.equal(receipt.status, 0);
        const resumed = await client.open();
        try {
          await resumed.resume(child);
          const { events } = await turn(t, resumed, root, child, 'next ' + turns);
          const doc = await visible(pathFor(root, child), events.at(-1).seq, t.signal);
          const cut = events.filter((e) => e.type === 'session/end-seed' && e.data.inherited === true);
          assert.equal(cut.length, turns - 1);
          assert.equal(doc.record.identity.isSeeded, true);
          assert.equal(doc.record.identity.inheritedEventCount, cut.at(-1).seq);
          assert.equal(doc.record.rows.titleInput.val.count, turns);
          assert.equal(doc.record.rows.turnBoundary.val.lastTurn, turns);
          await resumed.shutdown();
        } finally {
          await resumed.sdk.close();
        }
      }
    });

    if (port[0] !== 'Original') runInvalid(port);
    function runInvalid(port) {
      test(
        'SDK projection config ' + port[0] + ' is opt-in and accepts only the storage template',
        projectDeadline(port),
        async () => {
          const root = await mkdtemp(join(tmpdir(), 'dsh-cache-config-'));
          try {
            const file = join(root, 'cache.yml');
            for (const [name, text, home] of [
              ['missing home', patch, ''],
              ['unknown root', patch.replace("dshHomePath('storages')", "dshHomePath('unknown')"), root],
              [
                'missing backend',
                patch.replace(/    - id: storage-json[\s\S]+?(?=    - id: storage-domain)/, ''),
                root,
              ],
              ['count', patch.replace('Events: 200', 'Events: 0'), root],
              ['interval', patch.replace('Ms: 5000', 'Ms: 0.1'), root],
              ['unknown property', patch + '        capture: true\n', root],
            ]) {
              await writeFile(file, text);
              const response = cli(
                port,
                ['--profile', 'sdk-minimal', '--patch', file],
                { DSH_STORE: '', DSH_HOME: home },
                ''
              );
              assert.equal(response.code, 'invalid_config', name);
              // With an explicit home, profile selection precedes application
              // validation. Enumerate the entire tree after every rejection:
              // no storage, session, scratch file or writer lock may survive.
              const profileDir = join('profiles', 'sdk-minimal');
              const expected = home ? [
                '.profile-locks', 'cache.yml', 'profiles', profileDir,
                ...['cordis.patch.yml', 'cordis.yml', 'package.json', 'pnpm-workspace.yaml']
                  .map(entry => join(profileDir, entry)),
              ] : ['cache.yml'];
              assert.deepEqual((await readdir(root, { recursive: true })).sort(), expected.sort(), name);
              assert.ok((await readFile(file, 'utf8')) === text, name + ' changed the input patch');
            }
          } finally {
            await rm(root, { recursive: true, force: true });
          }
        }
      );
    }
    for (const bad of ['section', 'retry', 'sandbox'])
      run('invalid ' + bad + ' triggers a complete rebuild', async (t, client) => {
        const { root } = client;
        const expected = await check(t, client, root, 'demo', 'basket price');
        await finish(client);
        const copy = structuredClone(expected);
        if (bad === 'section') copy.record.rows.systemSections.val.sections[0].name = [];
        if (bad === 'retry') copy.record.rows.llmRetry.val = { x: { retry: -1, retryId: 'x' } };
        if (bad === 'sandbox') copy.record.rows.sandboxMode.val = 'not-a-mode';
        copy.record.rows.titleInput.val.count = 147;
        const file = pathFor(root, 'demo');
        await writeFile(file, JSON.stringify(copy));
        const restored = await client.open();
        try {
          await restored.resume('demo');
          const doc = await visible(file, expected.record.rows.titleInput.seq + 1, t.signal);
          assert.ok(
            isDeepStrictEqual(doc.record.rows.systemSections.val, expected.record.rows.systemSections.val),
            'typed section'
          );
          assert.equal(doc.record.rows.titleInput.val.count, 1);
          assert.equal(doc.record.rows.sandboxMode.val, null);
          assert.deepEqual(doc.record.rows.llmRetry.val, {});
          await restored.shutdown();
        } finally {
          await restored.sdk.close();
        }
      });

    for (const fault of ['record', 'future', 'foreign', 'truncated']) {
      run('repair ' + fault, async (t, client) => {
        const { root } = client;
        const doc = await check(t, client, root, 'demo', 'basket price');
        await finish(client);
        const file = pathFor(root, 'demo');
        if (fault === 'record') delete doc.record.rows.title.val;
        if (fault === 'future') {
          doc.record.rows.title.seq += 1000;
          doc.record.rows.title.val = 'stale';
        }
        if (fault === 'foreign') {
          doc.record.identity.createdAt++;
          doc.record.rows.title.val = 'stale';
        }
        await writeFile(file, fault === 'truncated' ? '{' : JSON.stringify(doc), { mode: 0o600 });
        const restored = await client.open();
        try {
          await restored.resume('demo');
          await check(t, restored, root, 'demo', 'second price');
          const files = await readdir(dirname(file));
          assert.equal(
            files.some((f) => f.startsWith('demo.json.bak.')),
            fault === 'record'
          );
          await restored.shutdown();
        } finally {
          await restored.sdk.close();
        }
      });
    }
    for (const next of projectPorts) {
      const deadline = [port, next].find((p) => p[0] === 'Original') ?? port;
      test('SDK projection cache handoff ' + port[0] + ' to ' + next[0], projectDeadline(deadline), async (t) => {
        await withProject(t, port, patch, async (first) => {
          const { root } = first;
          const before = await check(t, first, root, 'demo', 'basket price');
          await finish(first);
          const resumed = await first.open(next);
          try {
            await resumed.resume('demo');
            const after = await check(t, resumed, root, 'demo', 'second price');
            assert.deepEqual(after.record.identity, before.record.identity);
            assert.equal(after.record.rows.titleInput.val.first.seq, before.record.rows.titleInput.val.first.seq);
            assert.equal(after.record.rows.titleInput.val.count, 2);
            await resumed.shutdown();
          } finally {
            await resumed.sdk.close();
          }
        });
      });
    }
  }
}
