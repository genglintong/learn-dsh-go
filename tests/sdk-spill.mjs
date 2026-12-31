import assert from 'node:assert/strict';
import test from 'node:test';
import { createHash } from 'node:crypto';
import { mkdir, readFile, writeFile, readdir, stat, symlink, unlink, utimes } from 'node:fs/promises';
import { join, dirname, basename } from 'node:path';
import * as zlib from 'node:zlib';
import sharp from 'sharp';

const overflowTools = await readFile(new URL('../examples/search.patch.yml', import.meta.url), 'utf8');
export function registerSpillContracts({
  ports,
  projectPorts,
  commandHookPorts,
  patchTools,
  lifecycleProject,
  projectCall,
  projectRead,
  projectWrite,
  projectEdit,
  projectText,
  projectDeadline,
  withProject,
  deadline,
  imagePolicyPatch,
  readImageCall,
  pngRaster,
  imageID,
}) {
  // Large results have two limits: a search page and the final inline budget.

  const spillDir = (root, id = 'files') =>
    join(root, 'archive', 'session-' + createHash('sha256').update(id).digest('hex').slice(0, 12));
  const spillPatch =
    (opts = {}) =>
    async (root) => {
      let patch = overflowTools.replace(
        '{sampleOverCapGlobResults: false}',
        JSON.stringify({
          sampleOverCapGlobResults: true,
          globMaxResults: 2,
          grepMaxMatches: 1,
          grepMaxLineBytes: 6,
          ...opts.search,
        })
      );
      if (opts.store !== false)
        patch +=
          '    - id: spill-local\n      name: "@deepseek-ai/dsh-spill-local"\n      config: ' +
          JSON.stringify({ root: join(root, 'archive'), cleanupPeriodDays: 0 }) +
          '\n';
      if (opts.tokens !== undefined)
        patch +=
          '    - id: spill-policy\n      name: "@deepseek-ai/dsh-spill-policy"\n      config: ' +
          JSON.stringify({ maxInlineTokens: opts.tokens }) +
          '\n';
      return patch;
    };
  const spillGrep = (id, pattern, path) => projectCall(id, 'grep', { pattern, ...(path ? { path } : {}) });
  const spillGlob = (id) => projectCall(id, 'glob', { pattern: '*.go' });
  const makeSpillProject = async (workspace) => {
    let time = 1600000000;
    for (const [name, body] of Object.entries({
      'a/one.go': 'X中😀end\nXtwo\nXthree\n',
      'a/two.go': 'third\n',
      'b/else.go': 'other\n',
    })) {
      const file = join(workspace, name);
      await mkdir(dirname(file), { recursive: true });
      await writeFile(file, body);
      await utimes(file, time, time);
      time += 10;
    }
  };
  const spillHint = 'Use read with offset/limit, or grep this path to search within it.';
  const spillFile = async (root, result, filename, kind, id = 'files') => {
    const out = projectText(result);
    const marker = 'Full ' + kind + ' result stored at: ';
    assert.ok(out.includes(marker), 'no stored ' + kind + ' result');
    const path = out
      .split(marker)
      .at(-1)
      .split('. ' + spillHint)[0];
    assert.equal(dirname(path), spillDir(root, id));
    assert.match(basename(path), /^[0-9a-f]{12}-/);
    assert.equal(basename(path).slice(13), filename);
    assert.ok(out.endsWith('. ' + spillHint + ')'));
    if (process.platform !== 'win32') {
      assert.equal((await stat(path)).mode & 0o777, 0o600);
      assert.equal((await stat(dirname(path))).mode & 0o777, 0o700);
    }
    return path;
  };
  const formattedSearch = 'Found 3 matches\n\na/one.go\nLine 1: X中 (line truncated)\nLine 2: Xtwo\nLine 3: Xthree';
  for (const port of projectPorts) {
    test(
      'chapter 10 SDK spill ' +
        port[0] +
        ' stores all sorted paths and every previewed matching line before exposing a smaller page',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, spillPatch(), async ({ root, workspace, batch, shutdown }) => {
          await makeSpillProject(workspace);
          const [paths, hit] = await batch([spillGlob('paths'), spillGrep('hit', 'X')]);
          assert.ok(!paths.message.isError && !hit.message.isError);
          const whole = await spillFile(root, paths, 'glob-results.txt', 'sorted');
          const all = await spillFile(root, hit, 'grep-results.txt', 'grep');
          assert.equal(await readFile(whole, 'utf8'), 'a/one.go\na/two.go\nb/else.go');
          assert.equal(await readFile(all, 'utf8'), formattedSearch);
          assert.ok(projectText(paths).startsWith('a/one.go\nb/else.go\n\n(Showing 2 of 3 paths'));
          assert.ok(projectText(hit).startsWith('Found 1 of 3 matches\n\na/one.go\nLine 1: X中 (line truncated)'));
          assert.deepEqual(paths.meta, {
            shape: 'paths',
            total: 3,
            paths: ['a/one.go', 'b/else.go'],
            truncated: true,
          });
          assert.equal(hit.meta.total, 3);
          assert.equal(hit.meta.files[0].matches.length, 1);
          const [window, again, small] = await batch([
            projectRead('window', all, { offset: 5, limit: 1 }),
            spillGrep('again', 'Xthree', all),
            spillGrep('small', 'Xtwo'),
          ]);
          await shutdown();
          assert.ok(projectText(window).includes('5: Line 2: Xtwo'));
          assert.ok(projectText(again).includes('Line 6: Line 3'));
          assert.ok(!projectText(small).includes('result stored at:'));
          assert.equal((await readdir(spillDir(root))).length, 2);
        });
      }
    );
    test(
      'chapter 10 SDK spill ' + port[0] + ' falls back when the local backend fails while saving results',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          async (root) => {
            await writeFile(join(root, 'archive'), 'file');
            return spillPatch()(root);
          },
          async ({ root, workspace, batch, shutdown }) => {
            await makeSpillProject(workspace);
            const out = await batch([spillGlob('paths'), spillGrep('hit', 'X')]);
            await shutdown();
            assert.ok(
              out.every(
                (r) =>
                  !r.message.isError &&
                  r.meta.truncated &&
                  r.meta.total === 3 &&
                  projectText(r).includes('complete result could not be saved')
              )
            );
            assert.equal(await readFile(join(root, 'archive'), 'utf8'), 'file');
          }
        );
      }
    );
  }

  const longSpill = 'HEADER' + '中😀x'.repeat(380) + 'FOOTER';
  const longOutput = 'Found 1 match\n\nlarge\nLine 1: ' + longSpill;
  const fullPage = (opts) => spillPatch({ search: { grepMaxLineBytes: 12000 }, ...opts });
  const spillGap = '\n\n[...]\n\n';
  const textCost = (text) => 4 + Math.ceil(text.length / 4);
  const textNotice = (bytes, path) =>
    '(Omitted ' + bytes + ' bytes. Full formatted result stored at: ' + path + '. ' + spillHint + ')';
  const verifyNotice = (output, original, path, limit) => {
    const [head, more] = output.split(spillGap);
    assert.ok(head.length > 0 && more);
    const tail = more.split('\n\n(Omitted ')[0];
    assert.ok(original.startsWith(head) && original.endsWith(tail) && head.length + tail.length < original.length);
    const bytes = Buffer.byteLength(original) - Buffer.byteLength(head) - Buffer.byteLength(tail);
    assert.equal(output, head + spillGap + tail + '\n\n' + textNotice(bytes, path));
    const reserved = textCost(spillGap) + textCost('\n\n' + textNotice(Buffer.byteLength(original), path));
    const budget = limit - reserved;
    assert.ok(Math.ceil(budget / 2) - textCost(head) < 2 && Math.ceil(budget / 2) >= textCost(head));
    assert.ok(Math.floor(budget / 2) - textCost(tail) < 2 && Math.floor(budget / 2) >= textCost(tail));
    assert.ok(!output.includes('\ufffd'));
  };
  for (const port of projectPorts) {
    test(
      'chapter 10 SDK spill ' +
        port[0] +
        ' keeps UTF-16 priced ends, exact omitted bytes and does not spill read again',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, fullPage({ tokens: 192 }), async ({ root, workspace, batch, shutdown }) => {
          await writeFile(join(workspace, 'large'), longSpill);
          const [hit] = await batch([spillGrep('wide', 'HEADER')]);
          const path = await spillFile(root, hit, 'grep.txt', 'formatted');
          assert.equal(await readFile(path, 'utf8'), longOutput);
          verifyNotice(projectText(hit), longOutput, path, 192);
          assert.equal(hit.meta?.files?.[0].matches[0].line, longSpill);
          const [page] = await batch([projectRead('read', path)]);
          await shutdown();
          assert.ok(!page.message.isError && projectText(page).includes(longSpill));
          assert.equal((await readdir(spillDir(root))).length, 1);
        });
      }
    );
    test(
      'chapter 10 SDK spill ' + port[0] + ' skips exact fits and keeps data inline when even the notice cannot fit',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          fullPage({ tokens: textCost(longOutput) }),
          async ({ root, workspace, batch, shutdown, open, sdk }) => {
            await writeFile(join(workspace, 'large'), longSpill);
            const [hit] = await batch([spillGrep('wide', 'HEADER')]);
            assert.equal(projectText(hit), longOutput);
            await shutdown();
            await sdk.close();
            await assert.rejects(stat(spillDir(root)), { code: 'ENOENT' });
            const second = await open(port, await fullPage({ tokens: 0 })(root));
            try {
              const [small] = await second.batch([spillGrep('tiny', 'HEADER')], 'limit');
              await second.shutdown();
              assert.equal(projectText(small), longOutput);
              assert.equal((await readdir(spillDir(root, 'limit'))).length, 1);
            } finally {
              await second.sdk.close();
            }
          }
        );
      }
    );
    test(
      'chapter 10 SDK spill ' + port[0] + ' preserves the complete inline result when the storage plugin is absent',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          fullPage({ tokens: 128, store: false }),
          async ({ workspace, batch, shutdown }) => {
            await writeFile(join(workspace, 'large'), longSpill);
            const [result] = await batch([spillGrep('large', 'HEADER')]);
            await shutdown();
            assert.equal(projectText(result), longOutput);
            assert.ok(!result.message.isError);
          }
        );
      }
    );
    test(
      'chapter 10 SDK spill ' + port[0] + ' separates storage for repeated and parallel calls in two sessions',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, spillPatch(), async ({ root, workspace, batch, shutdown }) => {
          await makeSpillProject(workspace);
          const [one, two] = await batch([spillGrep('a', 'X'), spillGrep('b', 'X')]);
          const [three] = await batch([spillGrep('c', 'X')], 'second');
          await shutdown();
          const locators = await Promise.all(
            [one, two, three].map((r, i) =>
              spillFile(root, r, 'grep-results.txt', 'grep', i === 2 ? 'second' : 'files')
            )
          );
          assert.equal(new Set(locators).size, 3);
          assert.deepEqual(
            await Promise.all(locators.map((p) => readFile(p, 'utf8'))),
            Array(3).fill(formattedSearch)
          );
        });
      }
    );
  }

  for (const writer of projectPorts)
    for (const reader of projectPorts) {
      test(
        'chapter 10 SDK spill ' +
          writer[0] +
          ' → ' +
          reader[0] +
          ' reads a saved result from the restored session without repeating the original lookup',
        [writer, reader].some((p) => p[0] === 'Original') ? { timeout: 20_000 } : deadline,
        async (t) => {
          await withProject(
            t,
            writer,
            spillPatch(),
            async ({ root, workspace, requests, batch, shutdown, sdk, open }) => {
              await makeSpillProject(workspace);
              const [out] = await batch([spillGrep('find', 'X')]);
              const path = await spillFile(root, out, 'grep-results.txt', 'grep');
              await shutdown();
              await sdk.close();
              await writeFile(join(workspace, 'a', 'one.go'), 'now unrelated');
              const next = await open(reader);
              try {
                await next.resume();
                const [page] = await next.batch([projectRead('more', path, { offset: 6, limit: 1 })]);
                await next.shutdown();
                assert.ok(projectText(page).includes('6: Line 3: Xthree'));
                assert.equal((await readdir(spillDir(root))).length, 1);
                assert.equal(requests.length, 4);
                const tools = requests[2].body.messages
                  .flatMap((m) => m.content)
                  .filter((b) => b.type === 'tool_result');
                assert.deepEqual(
                  tools.map((x) => x.tool_use_id),
                  ['find']
                );
                assert.equal(tools[0].content[0].text, projectText(out));
              } finally {
                await next.sdk.close();
              }
            }
          );
        }
      );
    }
  for (const port of ports) {
    test(
      'chapter 10 SDK spill ' +
        port[0] +
        ' keeps an outside archive read-only, rejects foreign owners, malformed paths and aliases',
      deadline,
      async (t) => {
        await withProject(t, port, spillPatch(), async ({ workspace, root, batch, shutdown }) => {
          await makeSpillProject(workspace);
          const [out] = await batch([spillGrep('find', 'X')]);
          const path = await spillFile(root, out, 'grep-results.txt', 'grep');
          const [owned, edit, write] = await batch([
            projectRead('read', path),
            projectEdit('edit', path, 'Xtwo', 'other'),
            projectWrite('write', path, 'overwrite'),
          ]);
          assert.ok(!owned.message.isError);
          assert.equal(await readFile(path, 'utf8'), formattedSearch);
          const outsider = await batch([projectRead('foreign', path), spillGrep('outside', 'X', path)], 'other');
          const dir = dirname(path);
          const name = join(dir, 'not-a-result');
          await writeFile(name, 'unrelated');
          const alias = join(dir, '000011112222-alias.txt');
          await symlink(name, alias);
          const malformed = await batch([
            projectRead('text', name),
            projectRead('dir', dir),
            projectRead('link', alias),
            spillGrep('dirscan', 'X', dir),
            spillGrep('alias-scan', 'X', alias),
          ]);
          await shutdown();
          for (const r of [edit, write, ...outsider, ...malformed])
            assert.equal(r.error?.code, 'FS_PERMISSION_DENIED');
        });
      }
    );
  }
  const spillHook = async (root, port) => {
    const patch = await lifecycleProject('PostToolUse')(root, port);
    await writeFile(
      join(root, 'judge.mjs'),
      [
        "import { readFileSync } from 'node:fs';",
        "const c = JSON.parse(readFileSync(0,'utf8'));",
        "if(c.tool_name==='grep')process.stdout.write(JSON.stringify({decision:'block',reason:c.tool_response.includes('result stored at:')?'already-saved':'blocked-inline'}));",
      ].join('\n')
    );
    return (await spillPatch({ tokens: 128 })(root)) + patch.slice(patchTools.length);
  };
  for (const port of commandHookPorts)
    test(
      'chapter 10 SDK spill ' + port[0] + ' honors a post-tool refusal before saving a search page',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, spillHook, async ({ root, workspace, batch, shutdown }) => {
          await makeSpillProject(workspace);
          const [blocked] = await batch([spillGrep('blocked', 'X')]);
          await shutdown();
          assert.equal(blocked.error?.code, 'HOOK_BLOCKED');
          assert.equal(projectText(blocked), 'blocked-inline');
          await assert.rejects(stat(spillDir(root)), { code: 'ENOENT' });
        });
      }
    );

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK spill ' +
        port[0] +
        ' keeps the process-private root shared across sessions when no root was configured',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          async (root) =>
            (await spillPatch()(root)).replace(
              JSON.stringify({ root: join(root, 'archive'), cleanupPeriodDays: 0 }),
              '{cleanupPeriodDays: 0}'
            ),
          async ({ root, workspace, batch, shutdown }) => {
            await makeSpillProject(workspace);
            const [one] = await batch([spillGlob('one')]);
            const [two] = await batch([spillGlob('two')], 'other');
            await shutdown();
            const [a, b] = [one, two].map(
              (r) =>
                projectText(r)
                  .split('Full sorted result stored at: ')[1]
                  ?.split('. ' + spillHint)[0]
            );
            assert.ok(a && b);
            const archive = dirname(dirname(a));
            assert.equal(dirname(archive), root);
            assert.equal(dirname(dirname(b)), archive);
            assert.match(basename(archive), /^dsh-spill-[A-Za-z0-9]{6}$/);
            assert.notEqual(dirname(a), dirname(b));
            assert.equal(await readFile(a, 'utf8'), await readFile(b, 'utf8'));
          }
        );
      }
    );
    test(
      'chapter 10 SDK spill ' +
        port[0] +
        ' sweeps expired regular files in a trusted session directory, never follows aliases',
      projectDeadline(port),
      async (t) => {
        const prepare = async (root) => {
          const dir = spillDir(root),
            old = join(dir, '000011112222-expired.txt'),
            outside = join(root, 'safe.txt');
          await mkdir(dir, { recursive: true, mode: 0o700 });
          for (const name of [old, outside]) {
            await writeFile(name, 'keep outside', { mode: 0o600 });
            await utimes(name, 1600000000, 1600000000);
          }
          await writeFile(join(dir, '000011112222-new.txt'), 'fresh', { mode: 0o600 });
          await symlink(outside, join(dir, '000011112222-link.txt'));
          return (await spillPatch()(root)).replace('"cleanupPeriodDays":0', '"cleanupPeriodDays":2');
        };
        await withProject(t, port, prepare, async ({ root, sdk, shutdown, batch, workspace }) => {
          // The pinned runtime instantiates the worker lazily. Initialize alone
          // does not run the cleanup effect.
          await writeFile(join(workspace, 'sample'), 'inside');
          await batch([projectRead('ready', 'sample')]);
          await shutdown();
          await sdk.close();
          assert.equal(await readFile(join(root, 'safe.txt'), 'utf8'), 'keep outside');
          assert.deepEqual((await readdir(spillDir(root))).sort(), [
            '000011112222-link.txt',
            '000011112222-new.txt',
          ]);
        });
      }
    );
    test(
      'chapter 10 SDK spill ' + port[0] + ' applies page spill and policy spill at two distinct boundaries',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, fullPage({ tokens: 192 }), async ({ root, workspace, batch, shutdown }) => {
          await writeFile(join(workspace, 'large'), longSpill + '\nSECOND\n');
          const [hit] = await batch([spillGrep('double', 'HEADER|SECOND')]);
          await shutdown();
          const file = await spillFile(root, hit, 'grep.txt', 'formatted');
          const inline = await readFile(file, 'utf8');
          const path = inline.split('Full grep result stored at: ')[1]?.split('. ' + spillHint)[0];
          assert.ok(path && basename(path).endsWith('-grep-results.txt'));
          assert.equal(
            await readFile(path, 'utf8'),
            longOutput.replace('Found 1 match', 'Found 2 matches') + '\nLine 2: SECOND'
          );
          assert.equal((await readdir(spillDir(root))).length, 2);
          verifyNotice(projectText(hit), inline, file, 192);
        });
      }
    );
  }

  for (const port of projectPorts)
    test(
      'chapter 10 SDK spill ' +
        port[0] +
        ' saves a recoverable picture reference and accounts for omitted images independently',
      projectDeadline(port),
      async (t) => {
        const vision = imagePolicyPatch([{ id: 'deepseek-v4-pro', inputModalities: ['text', 'image'] }]);
        await withProject(
          t,
          port,
          async (root) => (await spillPatch({ tokens: 192 })(root)) + vision,
          async ({ root, workspace, batch, shutdown, requests }) => {
            const image = await sharp({
              create: { width: 1024, height: 768, channels: 3, background: { r: 85, g: 27, b: 40 } },
            })
              .png()
              .toBuffer();
            await writeFile(join(workspace, 'sample.png'), image);
            const [result] = await batch([readImageCall('pic', 'sample.png')]);
            await shutdown();
            assert.ok(!result.message.isError);
            assert.equal(result.message.content.length, 1);
            const out = projectText(result);
            assert.ok(out.includes('Omitted 1 images.'));
            const name = await spillFile(root, result, 'read_image.txt', 'formatted');
            const saved = await readFile(name, 'utf8');
            const m = /\n\[Image: (".*"); image\/png; 1024x768\. Use read_image to view it\.\]\n$/.exec(saved);
            assert.ok(m);
            const path = JSON.parse(m[1]);
            assert.ok(path.startsWith(root + '/'));
            const data = await readFile(path);
            assert.ok(image.equals(data));
            const left = out.split(spillGap)[0];
            const omitted = Number(/Omitted (\d+) bytes\./.exec(out)?.[1]);
            assert.ok(saved.startsWith(left));
            assert.equal(omitted, Buffer.byteLength(saved.slice(0, m.index)) - Buffer.byteLength(left));
            assert.equal(
              requests
                .at(-1)
                .body.messages.at(-1)
                .content.filter((b) => b.type === 'tool_result')[0].content.length,
              1
            );
          }
        );
      }
    );

  function extraChunk(source, kind, data) {
    const header = Buffer.alloc(4),
      crc = Buffer.alloc(4);
    header.writeUInt32BE(data.length);
    const payload = Buffer.concat([Buffer.from(kind, 'ascii'), data]);
    crc.writeUInt32BE(zlib.crc32(payload));
    return Buffer.concat([source.subarray(0, 33), header, payload, crc, source.subarray(33)]);
  }
  for (const port of projectPorts)
    test(
      'chapter 10 SDK spill ' +
        port[0] +
        ' distinguishes PNG density and color information from a text comment during image intake',
      projectDeadline(port),
      async (t) => {
        const base = Buffer.from(pngRaster(1024, 768), 'base64');
        const coords = Buffer.alloc(32);
        [31270, 32900, 64000, 33000, 30000, 60000, 15000, 6000].forEach((v, i) => coords.writeUInt32BE(v, i * 4));
        const fields = [
          ['pHYs', Buffer.from('00000b1300000b1301', 'hex')],
          ['gAMA', Buffer.from('0000b18f', 'hex')],
          ['sRGB', Buffer.from([0])],
          ['cHRM', coords],
          ['tEXt', Buffer.from('Comment\0private-note')],
        ];
        await withProject(
          t,
          port,
          async (root) =>
            (await spillPatch({ tokens: 192 })(root)) +
            imagePolicyPatch([{ id: 'deepseek-v4-pro', inputModalities: ['text', 'image'] }]),
          async ({ root, workspace, batch, shutdown }) => {
            const inputs = fields.map(([kind, data]) => extraChunk(base, kind, data));
            for (let i = 0; i < inputs.length; i++)
              await writeFile(join(workspace, 'sample' + i + '.png'), inputs[i]);
            const results = await batch(inputs.map((_, i) => readImageCall('sample' + i, 'sample' + i + '.png')));
            await shutdown();
            const seen = [];
            for (const [index, r] of results.entries()) {
              const name = await spillFile(root, r, 'read_image.txt', 'formatted');
              const m = /\n\[Image: (".*"); (image\/\w+); 1024x768\. Use read_image to view it\.\]\n$/.exec(
                await readFile(name, 'utf8')
              );
              assert.ok(m);
              const bytes = await readFile(JSON.parse(m[1]));
              assert.ok(!bytes.includes('private-note'));
              seen.push(bytes.equals(inputs[index]));
            }
            assert.deepEqual(seen, [true, true, true, true, false]);
          }
        );
      }
    );

  for (const port of projectPorts)
    test(
      'chapter 10 SDK spill ' +
        port[0] +
        ' reloads the retained PNG with read_image after the source disappears and the inline budget changes',
      projectDeadline(port),
      async (t) => {
        const vision = imagePolicyPatch([{ id: 'deepseek-v4-pro', inputModalities: ['text', 'image'] }]);
        await withProject(
          t,
          port,
          async (root) => (await spillPatch({ tokens: 192 })(root)) + vision,
          async ({ root, workspace, batch, shutdown, sdk, open, requests }) => {
            const source = join(workspace, 'original.png'),
              data = pngRaster(1024, 768);
            await writeFile(source, Buffer.from(data, 'base64'));
            const [first] = await batch([readImageCall('first', 'original.png')]);
            const saved = await spillFile(root, first, 'read_image.txt', 'formatted');
            const locator = JSON.parse(/\[Image: (".*");/.exec(await readFile(saved, 'utf8'))[1]);
            await shutdown();
            await sdk.close();
            await unlink(source);
            const next = await open(port, (await spillPatch({ tokens: 12000 })(root)) + vision);
            try {
              await next.resume();
              const [second] = await next.invoke([readImageCall('reopen', locator)]);
              await next.shutdown();
              assert.ok(!second.message.isError);
              const images = second.message.content.filter((b) => b.type === 'image');
              assert.equal(images.length, 1);
              assert.equal(images[0].attachment.attachmentId, imageID(data));
              const blocks = requests.at(-1).body.messages.at(-1).content;
              const embedded = blocks
                .flatMap((b) => (b.type === 'tool_result' ? b.content : [b]))
                .filter((b) => b.type === 'image');
              assert.equal(embedded.length, 1);
              assert.equal((await readdir(spillDir(root))).length, 1);
            } finally {
              await next.sdk.close();
            }
          }
        );
      }
    );
}
