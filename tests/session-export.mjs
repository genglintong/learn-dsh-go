import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { once } from 'node:events';
import {
  readdir,
  mkdtemp,
  mkdir,
  rm,
  readFile,
  writeFile,
  realpath,
  symlink,
  stat,
  appendFile,
} from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { createInterface } from 'node:readline';
import test from 'node:test';
import { zstdCompressSync } from 'node:zlib';
import { unzipSync } from 'fflate';
import { png, imageID, imageBlock } from './image-fixtures.mjs';
import { queryFiles } from './session-query.mjs';

const { seed, header, user, answer, record, lines, fullTurn, replaced } = queryFiles;
const ports = [
  ['Go', process.env.DSH_TEST_EXPORT_GO || './dist/dsh-export-go', []],
  ['TypeScript', process.execPath, ['dist/ts/export-cli.js']],
  ...(process.env.DSH_TEST_QUERY_ROOT
    ? [['Original', process.env.DSH_TEST_QUERY_NODE || process.execPath, ['tests/export-official.mjs']]]
    : []),
];
const readPatch = await readFile(new URL('../examples/read.patch.yml', import.meta.url), 'utf8');
const log = 'session.v4.jsonl';
const markdown = '/api/session.markdown?sessionId=alpha';
const zip = '/api/session.export?sessionId=alpha';
const text = (buf) => Buffer.from(buf).toString('utf8');
const local = { 'x-dsh-lesson': 'local' };
function clean(work) {
  return {
    PATH: process.env.PATH,
    TMPDIR: work,
    HOME: work,
    DSH_HOME: work,
    DSH_TEST_QUERY_ROOT: process.env.DSH_TEST_QUERY_ROOT,
  };
}
async function temp(t, fn) {
  const work = await realpath(await mkdtemp(join(tmpdir(), 'dsh-export-test-')));
  try {
    const root = join(work, 'sessions');
    await mkdir(root);
    return await fn({ work, root, put: (h, events) => seed(root, h, events) });
  } finally {
    await rm(work, { recursive: true, force: true });
  }
}
async function exercise(t, port, fn, { compression = 'none', show = true, media = true, existing } = {}) {
  const run = existing ? (_t, action) => action({ work: existing, root: join(existing, 'sessions') }) : temp;
  await run(t, async (fixture) => {
    const { work, root } = fixture;
    const cli = spawn(
      port[1],
      [
        ...port[2],
        '--serve',
        '--root',
        root,
        '--compression',
        compression,
        ...(media ? ['--attachment-home', work] : []),
        ...(show ? ['--include-path'] : []),
      ],
      { env: clean(work), stdio: ['pipe', 'pipe', 'pipe'] }
    );
    const done = once(cli, 'close');
    done.catch(() => {});
    cli.stderr.resume();
    cli.stdin.on('error', () => {});
    const stop = () => cli.kill();
    t.signal.addEventListener('abort', stop, { once: true });
    try {
      const first = await createInterface({ input: cli.stdout })[Symbol.asyncIterator]().next();
      assert.ok(!first.done && /^\d+$/.test(first.value), 'loopback export host did not start');
      const request = (url, method = 'GET', headers = local) =>
        fetch('http://127.0.0.1:' + first.value + url, { method, headers, signal: t.signal });
      const unpack = async (url) => {
        const res = await request(url);
        assert.equal(res.status, 200);
        assert.equal(res.headers.get('content-type'), 'application/zip');
        assert.equal(res.headers.get('content-disposition'), 'attachment; filename="dsh-session-alpha.zip"');
        return unzipSync(new Uint8Array(await res.arrayBuffer()));
      };
      const read = async () => {
        const res = await request(markdown);
        assert.equal(res.status, 200);
        assert.equal(res.headers.get('content-type'), 'text/markdown; charset=utf-8');
        return res.text();
      };
      await fn({ ...fixture, request, unpack, read });
      cli.stdin.end();
      assert.equal((await done)[0], 0);
    } finally {
      t.signal.removeEventListener('abort', stop);
      cli.stdin.end();
      cli.kill();
      await done.catch(() => {});
    }
  });
}
function toolTurn() {
  const rows = fullTurn().slice(0, 3);
  rows[2] = user('unit\r\n\r\nprice\n', 2);
  const a = answer('inspect </details>\n \t<summary>\n\t<summary>\n```go\n<summary>', 3);
  const args = '{"qty":6,"item":"pencil"}';
  a.data.message.content.push({ type: 'tool-call', id: 'price', name: 'lookup', arguments: args });
  const tool = {
    ...record('tool/result', 5, {
      turn: 1,
      step: 1,
      message: {
        id: 'result',
        role: 'tool',
        source: { kind: 'tool', callId: 'price' },
        toolCallId: 'price',
        isError: true,
        content: [{ type: 'text', text: 'A```B' }],
      },
      error: { name: 'Missing', code: 'FIXTURE', reason: 'missing </summary>' },
    }),
    surfaceOp: 'append',
    sourceEventSeqs: [4],
  };
  const final = answer('\nTotal 42\n~~~go\nunit := 7\n', 8);
  final.data.step = 2;
  final.data.message.id = 'end';
  rows.push(
    a,
    record('tool/call', 4, { turn: 1, step: 1, callId: 'price', name: 'lookup', arguments: args }),
    tool,
    record('step/end', 6, { turn: 1, step: 1 }),
    record('step/start', 7, { turn: 1, step: 2 }),
    final,
    record('step/end', 9, { turn: 1, step: 2 }),
    record('turn/end', 10, { turn: 1, reason: { kind: 'completed' } }),
    record('session/title', 11, { title: 'First', messageSeqs: [], source: { kind: 'user' } }),
    record('session/title', 12, { title: 'Price sheet', messageSeqs: [], source: { kind: 'user' } }),
    record('feedback/record', 13, { text: 'log-only-remark' })
  );
  return rows;
}
function media() {
  const photo = Buffer.from(png, 'base64');
  const image = {
    type: 'image',
    attachment: {
      attachmentId: imageID(png),
      name: 'one.png',
      mediaType: 'image/png',
      width: 1,
      height: 1,
      bytes: photo.length,
    },
  };
  const bytes = Buffer.alloc(195027, 0x2a),
    hash = createHash('sha256').update(bytes).digest('hex');
  const file = {
    type: 'file',
    attachment: { attachmentId: 'sha256:' + hash, bytes: bytes.length, name: 'unit.txt' },
  };
  return { image, file, bytes, hash, photo };
}
async function save(work, ref, bytes) {
  const hash = ref.attachment.attachmentId.slice(7);
  const path = join(
    work,
    'attachments',
    'v1',
    ref.type === 'image' ? 'objects' : 'files',
    hash.slice(0, 2),
    hash,
    ...(ref.type === 'image' ? [] : [ref.attachment.name])
  );
  await mkdir(dirname(path), { recursive: true });
  await writeFile(path, bytes, { mode: 0o600 });
  return path;
}
function withMedia(...refs) {
  const u = user('see below');
  u.data.content.push(...refs);
  return [u];
}
const parseLines = (data) =>
  text(data)
    .trimEnd()
    .split('\n')
    .map((row) => JSON.parse(row));

export function registerExportContracts({ projectPorts, projectDeadline, withProject, sdkOK, sdkPrompt }) {
  test(
    'session export TypeScript flushes each owner before streaming and stops on cancellation',
    { timeout: 10000 },
    (t) =>
      temp(t, async ({ root, put }) => {
        const { Source } = await import('../dist/ts/export-archive.js');
        const h = (id) =>
          header(
            id,
            id === 'alpha' ? 1 : 2,
            id === 'alpha' ? {} : { origin: 'subagent', parentSession: 'alpha', delegationDepth: 1 }
          );
        await put(h('child'), [user('stale')]);
        const order = [];
        const config = {
          root,
          compression: 'none',
          attachmentHome: '',
          level: 1,
          includePath: false,
          async flush(id) {
            order.push(id);
            await put(h(id), [user('fresh ' + id)]);
          },
        };
        const source = new Source(config);
        assert.equal(await source.read('alpha', false, t.signal), undefined);
        const snap = await source.read('alpha', true, t.signal);
        const chunks = [];
        for await (const c of source.body(snap, true, true, t.signal)) chunks.push(c);
        const items = unzipSync(Buffer.concat(chunks));
        assert.deepEqual(order, ['alpha', 'child']);
        for (const [name, id] of [
          [log, 'alpha'],
          ['subagents/child/' + log, 'child'],
        ]) {
          assert.equal(parseLines(items[name])[1].data.content[0].text, 'fresh ' + id);
        }
        const cut = new AbortController();
        const stop = new Source({
          ...config,
          async flush() {
            cut.abort();
          },
        });
        await assert.rejects(stop.read('alpha', true, cut.signal), { name: 'AbortError' });
        const cancel = new AbortController();
        const iter = source.body(snap, true, true, cancel.signal);
        assert.equal((await iter.next()).done, false);
        cancel.abort();
        await assert.rejects(iter.next(), { name: 'AbortError' });
        assert.deepEqual(order, ['alpha', 'child']);
      })
  );

  for (const port of ports) {
    const official = port[0] === 'Original';
    const check = (name, fn, options) =>
      test('session export ' + port[0] + ' ' + name, { timeout: 10000 }, (t) => exercise(t, port, fn, options));
    check('validates before sending headers and makes HEAD bodyless', async ({ put, request }) => {
      for (const value of [
        '/api/session.export',
        '/api/session.markdown?sessionId=',
        zip + '&includeDescendants=1',
      ]) {
        const res = await request(value);
        assert.equal(res.status, 400);
        assert.equal(await res.text(), 'missing or invalid sessionId query parameter');
      }
      for (const url of [markdown, zip]) {
        const res = await request(url);
        assert.equal(res.status, 404);
        assert.equal(await res.text(), 'session not found');
        const missing = await request(url, 'HEAD');
        assert.equal(missing.status, 404);
        assert.equal(await missing.text(), '');
      }
      await put(header('alpha', 11), fullTurn());
      for (const url of [markdown, zip]) {
        const head = await request(url, 'HEAD');
        assert.equal(head.status, 200);
        assert.equal(
          head.headers.get('content-type'),
          url === zip ? 'application/zip' : 'text/markdown; charset=utf-8'
        );
        assert.equal(await head.text(), '');
      }
    });
    check(
      'formats turns, pairs tools, preserves code and excludes hidden events',
      async ({ put, read, unpack }) => {
        const events = toolTurn();
        const path = await put(header('alpha', 10), events);
        const md = await read();
        assert.ok(md.includes(path));
        const clean = md.replace(path, 'LOG');
        const want = [
          '# Price sheet',
          'Session file:\n\n```text\nLOG\n```',
          '> unit\n>\n> price',
          '<details><summary>2 previous messages</summary>',
          '**Assistant**',
          'inspect &lt;/details>\n \t&lt;summary>\n\t<summary>\n```go\n<summary>\n```',
          '**Tool: `lookup`**',
          '```json\n{\n  "qty": 6,\n  "item": "pencil"\n}\n```',
          '**Result (error)**',
          'Error: missing &lt;/summary>',
          '````\nA```B\n````',
          '</details>',
          'Total 42\n~~~go\nunit := 7\n~~~\n',
        ].join('\n\n');
        assert.equal(clean, want);
        const files = await unpack(zip);
        assert.deepEqual(Object.keys(files), [log]);
        const rows = parseLines(files[log]);
        assert.equal(rows[0].id, 'alpha');
        assert.equal(rows[0].version, 4);
        assert.equal(rows.at(-1).data.text, 'log-only-remark');
        assert.deepEqual(rows.slice(1), events);
      }
    );
    check('includes only subagent descendants and orders nested logs depth first', async ({ put, unpack }) => {
      await put(header('alpha', 1), [user('root')]);
      for (const [id, parentSession, origin, created] of [
        ['bee', 'alpha', 'subagent', 5],
        ['side', 'alpha', 'side', 3],
        ['ant', 'alpha', 'subagent', 2],
        ['nested', 'ant', 'subagent', 6],
        ['other', 'side', 'subagent', 7],
      ]) {
        await put(
          header(id, created, { origin, parentSession, delegationDepth: parentSession === 'alpha' ? 1 : 2 }),
          [user(id)]
        );
      }
      assert.deepEqual(Object.keys(await unpack(zip + '&includeDescendants=false')), [log]);
      const files = await unpack(zip + '&includeDescendants=true');
      assert.deepEqual(Object.keys(files), [
        log,
        ...['ant', 'nested', 'bee'].map((id) => 'subagents/' + id + '/' + log),
      ]);
      assert.equal(parseLines(files['subagents/nested/' + log])[0].parentSession, 'ant');
    });
    check(
      'deduplicates image bytes by id and files by id and display name',
      async ({ work, put, read, unpack }) => {
        const { image, file, photo, bytes, hash } = media();
        const alias = { type: 'file', attachment: { ...file.attachment, name: '报价.txt' } };
        await put(header('alpha', 1), withMedia(image, file, file));
        await put(
          header('child', 2, { origin: 'subagent', parentSession: 'alpha', delegationDepth: 1 }),
          withMedia(alias, image)
        );
        for (const ref of [image, file, alias]) await save(work, ref, ref.type === 'image' ? photo : bytes);
        const files = await unpack(zip + '&includeDescendants=true');
        const path = 'files/' + hash.slice(0, 2) + '/' + hash + '/',
          pic = 'media/' + image.attachment.attachmentId + '.png';
        assert.deepEqual(Object.keys(files), [
          log,
          'subagents/child/' + log,
          pic,
          path + 'unit.txt',
          path + '报价.txt',
        ]);
        assert.equal(Buffer.compare(files[pic], photo), 0);
        assert.equal(Buffer.compare(files[path + '报价.txt'], bytes), 0);
        const md = await read();
        assert.ok(md.includes('[Image: one.png (1×1, ' + photo.length + ' bytes)]'));
        assert.ok(md.includes('[File: unit.txt (195027 bytes)]'));
        assert.ok(!md.includes('报价.txt'));
      }
    );
    check('records missing objects and never substitutes a local path', async ({ put, unpack }) => {
      const { image, file, hash } = media();
      await put(header('alpha', 1), withMedia(image, file));
      const files = await unpack(zip);
      assert.deepEqual(Object.keys(files), [log, 'attachments-missing.txt']);
      assert.equal(
        text(files['attachments-missing.txt']),
        'media/' +
          image.attachment.attachmentId +
          '.png\tAttachment object is missing.\nfiles/' +
          hash.slice(0, 2) +
          '/' +
          hash +
          '/unit.txt\tFile attachment object is missing.\n'
      );
    });
    check(
      'reads zstd and emits plain V4 newline-delimited records',
      async ({ root, unpack, read }) => {
        const events = fullTurn();
        const dir = join(root, '--src--', 'alpha');
        await mkdir(dir, { recursive: true });
        const records = [{ type: 'session', ...header('alpha', 1) }, ...events];
        await writeFile(
          join(dir, log + '.zstd'),
          Buffer.concat(records.map((r) => zstdCompressSync(Buffer.from(lines([r])))))
        );
        const files = await unpack(zip);
        assert.deepEqual(parseLines(files[log]), records);
        assert.ok((await read()).endsWith('visible token\n'));
      },
      { compression: 'zstd' }
    );
    check('does not rewrite an interrupted log while building the archive', async ({ put, unpack }) => {
      const rows = fullTurn().slice(0, 3);
      const path = await put(header('alpha', 3), rows);
      await appendFile(path, '{"seq":3');
      const before = await readFile(path);
      const box = await unpack(zip);
      assert.deepEqual(
        parseLines(box[log]).map((e) => e.type),
        ['session', 'turn/start', 'step/start', 'user/message']
      );
      assert.equal(Buffer.compare(await readFile(path), before), 0);
    });
    check(
      'keeps the last duplicate value in the first key slot and pretty prints like JavaScript',
      async ({ put, read }) => {
        const events = toolTurn(),
          encoded = '{"z":"first","11":0,"8":1.0,"z":"\\u003e","a":-0}';
        events[3].data.message.content.at(-1).arguments = encoded;
        events[4].data.arguments = encoded;
        events[5].data.message.content = [];
        delete events[5].data.error;
        await put(header('alpha', 11), events);
        const body = await read();
        assert.ok(body.includes('```json\n{\n  "8": 1,\n  "11": 0,\n  "z": ">",\n  "a": 0\n}\n```'));
        assert.ok(body.includes('(no output)'));
      }
    );
    check('hides non-user, reasoning and replacement text but keeps attachment labels', async ({ put, read }) => {
      const rows = fullTurn();
      rows[2].data.source.kind = 'tool';
      rows[3].data.message.content.push({
        type: 'file',
        attachment: { bytes: 13, name: ' unit \n] memo ', attachmentId: 'fixture' },
      });
      rows.push(user('outside\n\nlast', 6), replaced('hidden replacement', 7, 6));
      await put(header('alpha', 11), rows);
      const md = await read();
      for (const hidden of ['A trial', 'unlistedtoken', 'hidden replacement', 'fixture'])
        assert.ok(!md.includes(hidden));
      assert.ok(md.includes('[File: unit \\] memo (13 bytes)]'));
      assert.ok(md.endsWith('> outside\n>\n> last\n'));
    });
    for (const writer of projectPorts) {
      test(
        'session export ' + port[0] + ' reads ' + writer[0] + ' SDK images after the owner shuts down',
        projectDeadline(writer),
        async (t) => {
          await withProject(t, writer, readPatch, async ({ sdk, root, shutdown }) => {
            const prompt = sdkPrompt('alpha', 'sample-quote');
            prompt.contentBlocks.push(imageBlock(png, 'image/png', 'one.png'));
            await sdkOK(sdk, 'session/prompt', prompt);
            await sdkOK(sdk, 'session/wait', { sessionId: 'alpha' });
            await shutdown();
            await sdk.close();
            await exercise(
              t,
              port,
              async ({ read, unpack }) => {
                const body = await read();
                assert.ok(body.includes('sample-quote') && body.includes('one.png') && body.includes('done'));
                const data = await unpack(zip);
                assert.ok(parseLines(data[log]).some((e) => e.type === 'user/message'));
                assert.equal(Buffer.compare(data['media/' + imageID(png) + '.png'], Buffer.from(png, 'base64')), 0);
              },
              { existing: join(root, 'home'), show: false }
            );
          });
        }
      );
    }
    if (official) continue;
    check(
      'omits untrusted path components and does not follow symlink objects',
      async ({ work, put, unpack, request }) => {
        const { file, bytes } = media();
        const bad = { ...file, attachment: { ...file.attachment, name: '../secret.txt' } };
        await put(header('alpha', 11), withMedia(bad));
        const pack = await unpack(zip);
        assert.deepEqual(Object.keys(pack), [log, 'attachments-missing.txt']);
        assert.ok(!text(pack['attachments-missing.txt']).includes('secret.txt'));
        if (process.platform === 'win32') return;
        const path = await save(work, file, bytes);
        const linked = join(work, 'outside.txt');
        await writeFile(linked, bytes);
        await rm(path);
        await symlink(linked, path);
        await put(header('alpha', 11), withMedia(file));
        await assert.rejects(async () => {
          const res = await request(zip);
          await res.arrayBuffer();
        });
        assert.equal((await request(markdown)).status, 200);
      }
    );
    check(
      'suppresses object reads unless the home is explicit',
      async ({ work, put, unpack }) => {
        const { image, photo } = media();
        await save(work, image, photo);
        await put(header('alpha', 3), withMedia(image));
        assert.deepEqual(Object.keys(await unpack(zip)), [log, 'attachments-missing.txt']);
      },
      { media: false }
    );
    check('does not echo a corrupt stored log or host location in a failure', async ({ put, request, work }) => {
      const path = await put(header('alpha', 9), []);
      await writeFile(path, 'bad-head-private-probe\n');
      for (const url of [markdown, zip]) {
        const response = await request(url),
          body = await response.text();
        assert.equal(response.status, 500);
        assert.ok(!body.includes(work) && !body.includes('private-probe'));
        assert.equal(
          body,
          'session ' + (url === zip ? 'log' : 'markdown') + ' export failed to read the stored log'
        );
      }
    });
    const cliCase = (label, fn) =>
      test('session export ' + port[0] + ' ' + label, { timeout: 10000 }, (t) =>
        temp(t, async (fixture) => {
          const cli = async (...args) => {
            const proc = spawn(port[1], [...port[2], ...args], {
              env: clean(fixture.work),
              signal: t.signal,
              stdio: ['ignore', 'pipe', 'pipe'],
            });
            const done = once(proc, 'close'),
              errors = [],
              stdout = [];
            proc.stderr.on('data', (b) => errors.push(b));
            proc.stdout.on('data', (b) => stdout.push(b));
            const [status] = await done;
            assert.ok(!Buffer.concat(errors).toString().includes(fixture.work));
            assert.equal(Buffer.concat(stdout).length, 0);
            return { status, error: Buffer.concat(errors).toString().trim() };
          };
          await fn({ ...fixture, cli });
        })
      );
    cliCase('writes exclusive private outputs and does not replace a previous export', async ({ work, cli }) => {
      const out = join(work, 'sample.md');
      assert.equal((await cli('--demo', '--out', out)).status, 0);
      const original = await readFile(out, 'utf8');
      assert.equal(original, '# Untitled Session\n\n> 6 × 7 = 42\n');
      if (process.platform !== 'win32') assert.equal((await stat(out)).mode & 0o777, 0o600);
      const duplicate = await cli('--demo', '--format', 'zip', '--out', out);
      assert.notEqual(duplicate.status, 0);
      assert.match(duplicate.error, /SESSION_EXPORT_DESTINATION_EXISTS/u);
      assert.equal(await readFile(out, 'utf8'), original);
      for (const level of ['0', '9']) {
        const file = join(work, 'demo' + level + '.zip');
        assert.equal((await cli('--demo', '--format', 'zip', '--level', level, '--out', file)).status, 0);
        assert.equal(parseLines(unzipSync(await readFile(file))[log]).at(-1).type, 'feedback/record');
      }
    });
    cliCase(
      'leaves no destination or temporary file after a late digest mismatch',
      async ({ work, root, cli, put }) => {
        const { file, bytes } = media();
        await put(header('alpha', 9), withMedia(file));
        const damaged = Buffer.from(bytes);
        damaged[damaged.length - 1] ^= 1;
        await save(work, file, damaged);
        const output = join(work, 'result.zip');
        const result = await cli(
          '--root',
          root,
          '--attachment-home',
          work,
          '--id',
          'alpha',
          '--out',
          output,
          '--format',
          'zip'
        );
        assert.notEqual(result.status, 0);
        assert.match(result.error, /SESSION_EXPORT_FAILED/u);
        await assert.rejects(stat(output), { code: 'ENOENT' });
        assert.ok(!(await readdir(work)).some((f) => f.startsWith('.dsh-export-')));
      }
    );

    check(
      'keeps path private by default and rejects cross-origin reads',
      async ({ work, put, request, read }) => {
        await put(header('alpha', 10), [user('A'), replaced('hidden replacement', 1, 0)]);
        assert.equal(await read(), '# Untitled Session\n\n> A\n');
        for (const headers of [{}, { ...local, origin: 'https://example.invalid' }])
          assert.equal((await request(zip, 'GET', headers)).status, 403);
        assert.equal((await request(zip, 'POST')).status, 405);
        assert.equal((await request('/unknown')).status, 404);
        const bad = await request('/api/session.export?sessionId=..%2Fsecret');
        assert.ok([400, 404].includes(bad.status));
        assert.ok(!(await bad.text()).includes(work));
      },
      { show: false }
    );
  }
}
