import { execFile } from 'node:child_process';
import { promisify } from 'node:util';

import assert from 'node:assert/strict';
import test from 'node:test';
import { mkdir, readFile, writeFile, symlink, utimes } from 'node:fs/promises';
import { dirname, join } from 'node:path';

// A file search sees only deterministic inputs under a disposable project.
const searchFixture = await readFile(new URL('../examples/search.patch.yml', import.meta.url), 'utf8');
const budgetPlugin = await readFile(new URL('../examples/timeout.patch.yml', import.meta.url), 'utf8');
export function registerSearchContracts({
  ports,
  projectPorts,
  projectPatch,
  projectRead,
  projectEdit,
  projectCall,
  projectDeadline,
  withProject,
  sendHookPrompt,
  sdkOK,
  deadline,
  projectText,
}) {
  const searchPatch = (config = {}) =>
    searchFixture.replace(
      '{sampleOverCapGlobResults: false}',
      JSON.stringify({ sampleOverCapGlobResults: false, ...config })
    );
  const populateSearch = async (workspace, entries) => {
    await mkdir(join(workspace, '.git'), { recursive: true });
    let mtime = 1600000000;
    for (const [name, body] of Object.entries(entries)) {
      const path = join(workspace, name);
      await mkdir(dirname(path), { recursive: true });
      await writeFile(path, body);
      await utimes(path, mtime, mtime);
      mtime += 20;
    }
  };
  const searchGlob = (id, pattern, path) =>
    projectCall(id, 'glob', { pattern, ...(path !== undefined ? { path } : {}) });
  const searchGrep = (id, pattern, path, include) =>
    projectCall(id, 'grep', {
      pattern,
      ...(path !== undefined ? { path } : {}),
      ...(include !== undefined ? { include } : {}),
    });
  const grepGuidance =
    'Use the grep tool — not shell grep or rg — to search file contents. Use read on a matched file when you need surrounding context.';
  const globGuidance = 'Use the glob tool — not shell find — to discover files by path pattern.';
  for (const port of projectPorts) {
    test(
      'chapter 10 SDK search ' + port[0] + ' projects glob and grep guidance, grouped matches and no-match exits',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, searchFixture, async ({ requests, workspace, batch, shutdown }) => {
          await populateSearch(workspace, {
            'pkg/price.go': 'package price\r\nfunc Total(q int) int {\r\n return q + 7\r\n}\r\n',
            'store.go': 'package store\n',
            'pkg/shop.md': 'unrelated',
          });
          const [paths, hits, missing, empty] = await batch([
            searchGlob('g', '*.go'),
            searchGrep('q', 'Total|return', 'pkg', '*.go'),
            searchGlob('none', '*.rs'),
            searchGrep('empty', 'unmatched'),
          ]);
          await shutdown();
          const body = requests[0].body;
          const tools = body.tools.filter((x) => ['glob', 'grep'].includes(x.name));
          assert.deepEqual(
            tools.map((x) => x.name),
            ['glob', 'grep']
          );
          assert.deepEqual(
            tools.map((x) => Object.keys(x.input_schema.properties)),
            [
              ['pattern', 'path'],
              ['pattern', 'path', 'include'],
            ]
          );
          assert.ok(
            tools.every(
              (x) =>
                x.input_schema.type === 'object' &&
                x.input_schema.required.join(',') === 'pattern' &&
                !Object.hasOwn(x.input_schema, 'additionalProperties')
            )
          );
          assert.ok(tools[0].description.includes('up to 100 paths'));
          assert.ok(tools[1].description.includes('up to 250 matches'));
          assert.ok(JSON.stringify(body.system).includes(globGuidance));
          assert.ok(JSON.stringify(body.system).includes(grepGuidance));
          assert.equal(projectText(paths), 'pkg/price.go\nstore.go');
          assert.deepEqual(paths.meta, {
            shape: 'paths',
            paths: ['pkg/price.go', 'store.go'],
            truncated: false,
            total: 2,
          });
          assert.equal(
            projectText(hits),
            'Found 2 matches\n\npkg/price.go\nLine 2: func Total(q int) int {\nLine 3:  return q + 7'
          );
          assert.deepEqual(hits.meta, {
            shape: 'matches',
            files: [
              {
                path: 'pkg/price.go',
                matches: [
                  { lineNumber: 2, line: 'func Total(q int) int {' },
                  { lineNumber: 3, line: ' return q + 7' },
                ],
              },
            ],
            truncated: false,
            total: 2,
          });
          assert.deepEqual([projectText(missing), projectText(empty)], ['No files found', 'No matches found']);
          assert.deepEqual(
            [missing.meta, empty.meta],
            [
              { shape: 'paths', paths: [], truncated: false, total: 0 },
              { shape: 'matches', files: [], truncated: false, total: 0 },
            ]
          );
          assert.ok(!missing.message.isError && !empty.message.isError);
        });
      }
    );
  }

  const globSummary = (paths, truncated = false, total = paths.length) => ({
    shape: 'paths',
    paths,
    truncated,
    total,
  });
  const unavailableGlob = 'The complete result could not be saved; narrow pattern or path to see more.';
  const unavailableGrep = 'The complete result could not be saved; narrow pattern, path, or include to see more.';
  const allSearchFiles = {
    'a/aa.go': 'a1',
    'a/ab.go': 'a2',
    'b/b1.go': 'b1',
    'a/ac.go': 'a3',
    'c/c.go': 'c1',
    'b/b2.go': 'b2',
  };
  for (const port of projectPorts) {
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' distinguishes hidden and ignored glob paths from grep defaults, excluding VCS directories',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, searchFixture, async ({ workspace, batch, shutdown }) => {
          const dirs = ['.git', '.svn', '.hg', '.bzr', '.jj', '.sl'];
          await populateSearch(workspace, {
            '.gitignore': 'generated/\n',
            '.hidden.go': 'needle',
            'generated/ignored.go': 'needle',
            'pkg/show.go': 'needle',
            'pkg/test/test.go': 'fixture',
            'src/other.rs': 'needle',
            ...Object.fromEntries(dirs.map((name) => ['pkg/' + name + '/ref.go', 'trace'])),
          });
          const [all, show, flat, content, foo] = await batch([
            searchGlob('all', '*.go'),
            searchGlob('deep', 'pkg/**/*.go'),
            searchGlob('flat', 'pkg/*.go'),
            searchGrep('default', 'needle'),
            searchGlob('nested', '*.go', 'pkg'),
          ]);
          await shutdown();
          assert.deepEqual(
            all.meta,
            globSummary(['.hidden.go', 'generated/ignored.go', 'pkg/show.go', 'pkg/test/test.go'])
          );
          assert.deepEqual(show.meta, globSummary(['pkg/show.go', 'pkg/test/test.go']));
          assert.deepEqual(flat.meta, globSummary(['pkg/show.go']));
          assert.deepEqual(foo.meta, show.meta);
          assert.deepEqual(content.meta.files.map((f) => f.path).sort(), ['pkg/show.go', 'src/other.rs']);
          assert.equal(content.meta.total, 2);
        });
      }
    );
    test(
      'chapter 10 SDK search ' + port[0] + ' reports a prefix, a grouped sample and an independent metadata budget',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          searchPatch({ globMaxResults: 4, sampleOverCapGlobResults: true }),
          async ({ workspace, batch, shutdown, requests }) => {
            await populateSearch(
              workspace,
              Object.fromEntries(Object.entries(allSearchFiles).map(([k, v]) => ['top/' + k, v]))
            );
            const [sample] = await batch([searchGlob('over', '*.go', 'top')]);
            await shutdown();
            const paths = ['top/a/aa.go', 'top/a/ab.go', 'top/b/b1.go', 'top/c/c.go'];
            assert.equal(
              projectText(sample),
              paths.join('\n') +
                '\n\n(Showing 4 of 6 paths, sampled across 3 of the 3 top-level entries this pattern matched instead of taken in modification-time order. ' +
                unavailableGlob +
                ')'
            );
            assert.deepEqual(sample.meta, globSummary(paths, true, 6));
            assert.ok(
              requests[0].body.tools
                .find((x) => x.name === 'glob')
                .description.includes('up to 4 paths in modification-time order; a larger result is sampled')
            );
          }
        );
      }
    );
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' keeps modification order when sampling is off and never cuts off the first metadata row',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          searchPatch({ globMaxResults: 3, searchMetaMaxBytes: 1 }),
          async ({ workspace, batch, shutdown }) => {
            await populateSearch(workspace, allSearchFiles);
            const [prefix, under] = await batch([searchGlob('over', '*.go'), searchGlob('two', 'b/*.go')]);
            await shutdown();
            assert.equal(
              projectText(prefix),
              'a/aa.go\na/ab.go\nb/b1.go\n\n(Showing 3 of 6 paths. ' + unavailableGlob + ')'
            );
            assert.deepEqual(prefix.meta, globSummary(['a/aa.go'], true, 6));
            assert.equal(projectText(under), 'b/b1.go\nb/b2.go');
            assert.deepEqual(under.meta, globSummary(['b/b1.go'], true, 2));
          }
        );
      }
    );
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' truncates grep by whole UTF-8 code points, preserves line numbers and redacts invalid bytes',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          searchPatch({ grepMaxMatches: 2, grepMaxLineBytes: 6 }),
          async ({ workspace, batch, shutdown, requests }) => {
            await populateSearch(workspace, {
              'p/price.txt': 'zero\nX中😀end\r\nXab\nXcd\n',
              'bad.txt': Buffer.from([88, 0xff, 10]),
            });
            const [matches, bad] = await batch([
              searchGrep('txt', 'X', join(workspace, 'p', 'price.txt')),
              searchGrep('binary', 'X', 'bad.txt'),
            ]);
            await shutdown();
            const mark = 'X中 (line truncated)';
            assert.equal(
              projectText(matches),
              'Found 2 of 3 matches\n\np/price.txt\nLine 2: ' + mark + '\nLine 3: Xab\n\n(' + unavailableGrep + ')'
            );
            assert.deepEqual(matches.meta, {
              shape: 'matches',
              files: [
                {
                  path: 'p/price.txt',
                  matches: [
                    { lineNumber: 2, line: mark },
                    { lineNumber: 3, line: 'Xab' },
                  ],
                },
              ],
              truncated: true,
              total: 3,
            });
            assert.equal(projectText(bad), 'Found 1 match\n\nbad.txt\nLine 1: (line  (line truncated)');
            assert.ok(
              requests[0].body.tools.find((x) => x.name === 'grep').description.includes('up to 2 matches')
            );
          }
        );
      }
    );
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' bounds raw output before parsing, classifies invalid patterns and treats missing targets as failures',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          searchPatch({ rawOutputMaxBytes: 8 }),
          async ({ workspace, batch, shutdown }) => {
            await populateSearch(workspace, { 'longfilename.go': 'needle\n' });
            const [overflow, grep, noTarget, bad, invalid] = await batch([
              searchGlob('glob', '*.go'),
              searchGrep('grep', 'needle'),
              searchGrep('missing', 'abc', 'missing'),
              searchGrep('invalid', '['),
              searchGlob('globinvalid', '{abc'),
            ]);
            await shutdown();
            assert.deepEqual(
              [overflow, grep, noTarget, bad, invalid].map((r) => r.error?.code),
              [
                'SEARCH_RAW_OUTPUT_OVERFLOW',
                'SEARCH_RAW_OUTPUT_OVERFLOW',
                'SEARCH_FAILED',
                'SEARCH_INVALID_PATTERN',
                'SEARCH_INVALID_PATTERN',
              ]
            );
            assert.ok(
              [overflow, grep, noTarget, bad, invalid].every(
                (r) => r.error.name === 'SearchError' && r.message.isError && !r.meta
              )
            );
            assert.equal(
              projectText(overflow),
              'Error: glob produced more raw output than the subprocess seam retained within the 8-byte cap; narrow pattern, path, or include and retry'
            );
            assert.match(projectText(bad), /grep pattern rejected by ripgrep/);
            assert.match(projectText(noTarget), /grep search failed \(exit 2\)/);
          }
        );
      }
    );
  }

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' checks one positive include glob, whitespace and literal dash-prefixed inputs',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, searchFixture, async ({ workspace, batch, shutdown }) => {
          await populateSearch(workspace, {
            '-src/p.go': '-literal\nsecond line\n',
            '-src/web.js': 'second line\n',
            '-src/note.md': '-literal\n',
          });
          const [dash, files, space, skip] = await batch([
            searchGrep('dash', '-literal', '-src', '*.{go,js}'),
            searchGlob('path', '*.go', '-src'),
            searchGrep('space', ' ', '-src/p.go'),
            searchGrep('blank', '-literal', '-src/p.go', ''),
          ]);
          const errors = await batch([
            searchGlob('empty', '   '),
            searchGrep('pattern', ''),
            searchGrep('path-space', 'a', '  '),
            searchGrep('raw', 'a', undefined, '  '),
            searchGrep('negative', 'a', undefined, '!*.go'),
            searchGrep('list', 'a', undefined, '*.go,*.js'),
            projectCall('missing', 'glob', {}),
            projectCall('number', 'grep', { pattern: 123 }),
            projectCall('badtype', 'glob', { pattern: 'x', path: false }),
          ]);
          await shutdown();
          assert.ok(errors.every((r) => r.error?.code === 'INVALID_ARGS' && r.error?.name === 'ToolArgsError'));
          assert.deepEqual(
            errors.map(projectText),
            [
              'pattern must be a non-empty string',
              'pattern must be a non-empty string',
              'path must be a non-empty string when given',
              'include must be a non-empty glob when given',
              'include must be a positive glob filter; negated patterns ("!…") are not supported',
              'include must be one glob, not a comma-separated list (use {a,b} alternation instead)',
              'missing required property "pattern"',
              '"pattern" must be a string',
              '"path" must be a string',
            ].map((s) => 'Error: invalid arguments: ' + s)
          );
          assert.equal(projectText(dash), 'Found 1 match\n\n-src/p.go\nLine 1: -literal');
          assert.equal(projectText(files), '-src/p.go');
          assert.equal(projectText(space), 'Found 1 match\n\n-src/p.go\nLine 2: second line');
          assert.equal(projectText(skip), projectText(dash));
        });
      }
    );
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' groups metadata by file independently of model text and accepts an absolute project directory',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          searchPatch({ searchMetaMaxBytes: 1 }),
          async ({ workspace, batch, shutdown }) => {
            await populateSearch(workspace, {
              'src/a/x.go': 'TAGa\nTAGa2\n',
              'src/b/y.go': 'TAGb\nTAGb2\n',
              'src/c/z.go': 'TAGc\nTAGc2\n',
            });
            const [hit] = await batch([searchGrep('query', 'TAG', join(workspace, 'src'))]);
            await shutdown();
            assert.equal(hit.meta.total, 6);
            assert.ok(hit.meta.truncated);
            assert.equal(hit.meta.files.length, 1);
            const f = hit.meta.files[0];
            assert.equal(f.matches.length, 2);
            assert.ok(
              projectText(hit).startsWith('Found 6 matches\n\n' + f.path + '\nLine 1: ' + f.matches[0].line)
            );
            assert.ok(
              ['a/x', 'b/y', 'c/z'].every((v) => projectText(hit).includes('src/' + v + '.go\nLine 1: TAG'))
            );
            assert.ok(!projectText(hit).includes(workspace));
          }
        );
      }
    );
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' does not count a search hit as an observed write version and follows the selected cwd',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, searchFixture, async ({ workspace, sdk, batch, shutdown }) => {
          await populateSearch(workspace, { 'price.go': 'return q + 7\n', 'pkg/price.go': 'return q + 8\n' });
          const [top, blind] = await batch([
            searchGrep('hit', 'return', 'price.go'),
            projectEdit('blind', 'price.go', 'q + 7', 'q * 7'),
          ]);
          assert.match(projectText(top), /q \+ 7/);
          assert.equal(blind.error?.code, 'FS_NOT_OBSERVED');
          await sdkOK(sdk, 'session/working-directory/set', { sessionId: 'files', path: 'pkg' });
          const [sub, hit, read, edit] = await batch([
            searchGlob('match', '*.go'),
            searchGrep('sub', 'return'),
            projectRead('r', 'price.go'),
            projectEdit('change', 'price.go', 'q + 8', 'q * 8'),
          ]);
          await shutdown();
          assert.equal(projectText(sub), 'price.go');
          assert.equal(projectText(hit), 'Found 1 match\n\nprice.go\nLine 1: return q + 8');
          assert.ok(!read.message.isError && !edit.message.isError);
          assert.equal(await readFile(join(workspace, 'price.go'), 'utf8'), 'return q + 7\n');
          assert.equal(await readFile(join(workspace, 'pkg/price.go'), 'utf8'), 'return q * 8\n');
        });
      }
    );
  }
  for (const writer of projectPorts)
    for (const reader of projectPorts) {
      test(
        'chapter 10 SDK search ' +
          writer[0] +
          ' → ' +
          reader[0] +
          ' reopens search metadata and advances a tool request in the same project',
        [writer, reader].some((p) => p[0] === 'Original') ? { timeout: 20_000 } : deadline,
        async (t) => {
          await withProject(
            t,
            writer,
            searchFixture,
            async ({ workspace, requests, batch, shutdown, sdk, open }) => {
              await populateSearch(workspace, { 'lib/price.go': 'func Total(q int) int { return q + 7 }\n' });
              await batch([searchGlob('find', '*.go'), searchGrep('hit', 'Total')]);
              await shutdown();
              await sdk.close();
              const next = await open(reader);
              try {
                await next.resume();
                const [out] = await next.batch([searchGrep('again', 'return', 'lib')]);
                await next.shutdown();
                assert.equal(
                  projectText(out),
                  'Found 1 match\n\nlib/price.go\nLine 1: func Total(q int) int { return q + 7 }'
                );
                const tools = requests[2].body.messages
                  .flatMap((m) => m.content)
                  .filter((b) => b.type === 'tool_result');
                assert.deepEqual(
                  tools.map((r) => r.tool_use_id),
                  ['find', 'hit']
                );
                assert.equal(tools[0].content[0].text, 'lib/price.go');
                assert.equal(tools[1].content[0].text, projectText(out));
                assert.equal(JSON.stringify(requests[2].body.system).split(globGuidance).length - 1, 1);
              } finally {
                await next.sdk.close();
              }
            }
          );
        }
      );
    }

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' separates an option-like pattern from the process options and clips too many top-level groups',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          searchPatch({ globMaxResults: 2, sampleOverCapGlobResults: true }),
          async ({ workspace, batch, shutdown }) => {
            await populateSearch(workspace, {
              'a/a.go': '--version\n',
              'a/b.go': 'blank',
              'b/b.go': 'blank',
              'c/c.go': 'blank',
              'd/d.go': 'blank',
            });
            const [sample, option, negative, nested] = await batch([
              searchGlob('folders', '*.go'),
              searchGrep('literal', '--version'),
              searchGlob('negative', '--version'),
              searchGlob('sub', '*.go', 'a'),
            ]);
            await shutdown();
            assert.equal(
              projectText(sample),
              'a/a.go\nb/b.go\n\n(Showing 2 of 5 paths, sampled across 2 of the 4 top-level entries this pattern matched instead of taken in modification-time order. Narrow path to inspect a specific subtree. ' +
                unavailableGlob +
                ')'
            );
            assert.equal(projectText(option), 'Found 1 match\n\na/a.go\nLine 1: --version');
            assert.equal(projectText(negative), 'No files found');
            assert.equal(projectText(nested), 'a/a.go\na/b.go');
          }
        );
      }
    );
    test(
      'chapter 10 SDK search ' + port[0] + ' reopens without the search plugin and checks the current inventory',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, searchFixture, async ({ sdk, workspace, batch, open, requests, shutdown }) => {
          await populateSearch(workspace, { 'p.go': 'func Total(){}' });
          await batch([searchGlob('g', '*.go')]);
          await shutdown();
          await sdk.close();
          const next = await open(port, projectPatch);
          try {
            await next.resume();
            await sendHookPrompt(next.sdk, 'inspect');
            await next.shutdown();
            const req = requests.at(-1).body;
            assert.ok(!req.tools.some((tool) => tool.name === 'glob' || tool.name === 'grep'));
            assert.ok(JSON.stringify(req.system).includes(globGuidance)); // Historical system message survives plugin removal.
            assert.ok(req.messages.flatMap((m) => m.content).some((b) => b.tool_use_id === 'g'));
          } finally {
            await next.sdk.close();
          }
        });
      }
    );
  }
  for (const port of ports)
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' refuses an explicit directory outside the course workspace and an alias to it',
      deadline,
      async (t) => {
        await withProject(t, port, searchFixture, async ({ root, workspace, batch, shutdown }) => {
          const outside = join(root, 'other');
          await mkdir(outside);
          await writeFile(join(outside, 'outside.txt'), 'external-sentinel');
          await symlink(outside, join(workspace, 'alias'));
          await writeFile(join(workspace, 'inside.txt'), 'harmless');
          const [a, b, c, d, e, f] = await batch([
            searchGlob('relative', '*', '../other'),
            searchGrep('absolute', 'sentinel', outside),
            searchGlob('alias', '*', 'alias'),
            searchGrep('symlink', 'sentinel', 'alias/outside.txt'),
            searchGrep('scan', 'external-sentinel'),
            searchGlob('ok', 'outside.txt'),
          ]);
          await shutdown();
          for (const failed of [a, b, c, d]) {
            assert.equal(failed.error?.code, 'FS_PERMISSION_DENIED');
            assert.equal(failed.error.name, 'FsError');
            assert.ok(!projectText(failed).includes(outside));
          }
          assert.equal(projectText(e), 'No matches found');
          assert.equal(projectText(f), 'No files found');
        });
      }
    );

  for (const port of projectPorts)
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' distinguishes no searchable file from a completed search with no match',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, searchFixture, async ({ workspace, batch, shutdown }) => {
          await writeFile(join(workspace, '.hidden'), 'marker');
          const [none, empty] = await batch([searchGrep('skip', 'marker'), searchGlob('empty', '*.go')]);
          await writeFile(join(workspace, 'public'), 'visible');
          const [done] = await batch([searchGrep('done', 'marker')]);
          await shutdown();
          assert.equal(none.error?.code, 'SEARCH_FAILED');
          assert.ok(projectText(none).includes('No files were searched'));
          assert.equal(projectText(empty), 'No files found');
          assert.equal(projectText(done), 'No matches found');
        });
      }
    );

  for (const port of projectPorts)
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' counts UTF-8 separators as 3 bytes in the card and preserves literal escape sequences',
      projectDeadline(port),
      async (t) => {
        const names = ['a\u2028.go', 'b\u2029.go', 'c\\u2028.go'];
        if (process.platform === 'win32') names[2] = 'c.go';
        const exact = globSummary(names);
        await withProject(
          t,
          port,
          searchPatch({ searchMetaMaxBytes: Buffer.byteLength(JSON.stringify(exact)) }),
          async ({ workspace, batch, shutdown }) => {
            await populateSearch(workspace, Object.fromEntries(names.map((n) => [n, 'text'])));
            const [result] = await batch([searchGlob('unicode', '*.go')]);
            await shutdown();
            assert.equal(projectText(result), names.join('\n'));
            assert.deepEqual(result.meta, exact);
          }
        );
      }
    );

  for (const port of ports) {
    test(
      'chapter 10 SDK search ' + port[0] + ' rejects missing or relative host executables',
      deadline,
      async (t) => {
        await withProject(
          t,
          port,
          searchFixture,
          async ({ batch, shutdown }) => {
            const [failed] = await batch([searchGlob('missing', '*')]);
            await shutdown();
            assert.equal(failed.error?.code, 'SEARCH_FAILED');
            assert.equal(
              projectText(failed),
              'Error: glob could not start its search command (ripgrep launch failed)'
            );
          },
          { searchProgram: async () => 'project-rg' }
        );
      }
    );
    if (process.platform === 'win32') continue;
    test(
      'chapter 10 SDK search ' +
        port[0] +
        ' drains a timed-out process, distinguishes signal death and limits stderr before classification',
      deadline,
      async (t) => {
        const searchProgram = async (root) => {
          const file = join(root, 'fixture-rg');
          await writeFile(
            file,
            [
              '#!/bin/sh',
              '[ "$1" = --check-fixture ] && { printf ready; exit 0; }',
              '[ "$1" = --no-config ] && [ "$2" = --json ] || exit 9',
              'case "$3" in',
              '  --regexp=timeout) exec /bin/sleep 5 ;;',
              '  --regexp=signal) kill -TERM $$ ;;',
              '  --regexp=tail) printf "regex parse error: abcdefgh" >&2; exit 2 ;;',
              "  --regexp=malformed) printf '%s\\n' '{\"type\":\"begin\"}' 'broken' ;;",
              '  --regexp=nomatch) printf "ignore"; exit 1 ;;',
              '  *) exit 9 ;;',
              'esac',
              '',
            ].join('\n'),
            { mode: 0o700 }
          );
          // A freshly created executable can spend the entire signal test
          // in first-use startup on macOS. Check only the test helper here.
          // Keep the SDK's 400 ms timeout and the full 10 s test deadline.
          const preflight = await promisify(execFile)(file, ['--check-fixture'], {
            env: { LC_ALL: 'C' },
            signal: t.signal,
          });
          assert.equal(preflight.stdout, 'ready');
          return file;
        };
        await withProject(
          t,
          port,
          searchPatch({ timeoutMs: 400, graceMs: 60, stderrMaxBytes: 8 }) + budgetPlugin,
          async ({ batch, shutdown }) => {
            const [slow, signal, tail, broken, empty] = await batch(
              ['timeout', 'signal', 'tail', 'malformed', 'nomatch'].map((x) => searchGrep(x, x))
            );
            await shutdown();
            assert.equal(slow.error?.code, 'TOOL_TIMEOUT');
            assert.equal(slow.error?.name, 'ToolTimeoutError');
            assert.equal(projectText(slow), 'Error: tool call timed out after 400ms');
            assert.equal(signal.error?.code, 'SEARCH_FAILED');
            assert.equal(projectText(signal), 'Error: grep search command was killed by signal SIGTERM');
            assert.equal(tail.error?.code, 'SEARCH_FAILED');
            assert.equal(projectText(tail), 'Error: grep search failed (exit 2): abcdefgh [stderr truncated]');
            assert.equal(broken.error?.code, 'SEARCH_FAILED');
            assert.equal(
              projectText(broken),
              'Error: grep received malformed ripgrep --json output (a line is not JSON)'
            );
            assert.equal(projectText(empty), 'No matches found');
          },
          { searchProgram }
        );
      }
    );
  }
  // One search definition, two SDK compositions. Only the policy owns the deadline.

  for (const port of projectPorts) {
    for (const timed of [false, true]) {
      const configured =
        searchFixture.replace('sampleOverCapGlobResults: false', 'sampleOverCapGlobResults: false, timeoutMs: 1') +
        (timed ? budgetPlugin : '');
      test(
        'chapter 10 SDK deadline ' +
          port[0] +
          (timed
            ? ' classifies its own deadline and restores the next tool'
            : ' leaves an unenforced budget inert without the policy'),
        projectDeadline(port),
        (t) =>
          withProject(t, port, configured, async ({ workspace, batch, shutdown }) => {
            await writeFile(join(workspace, 'price.go'), 'package price\n');
            const [a, b] = await batch([
              projectCall('find', 'grep', { pattern: 'price' }),
              projectCall('files', 'glob', { pattern: '*.go' }),
            ]);
            if (timed)
              for (const r of [a, b]) {
                assert.equal(r.message.isError, true);
                assert.equal(r.error?.name, 'ToolTimeoutError');
                assert.equal(r.error?.code, 'TOOL_TIMEOUT');
                assert.equal(projectText(r), 'Error: tool call timed out after 1ms');
                assert.ok(!Object.hasOwn(r.error, 'reason'));
              }
            else {
              assert.ok(!a.message.isError && !b.message.isError);
              assert.match(projectText(a), /package price/);
              assert.match(projectText(b), /price.go/);
            }
            const [next] = await batch([projectCall('show', 'read', { file_path: 'price.go' })]);
            assert.equal(next.message.isError, false);
            assert.match(projectText(next), /package price/);
            await shutdown();
          })
      );
    }
    test(
      'chapter 10 SDK deadline ' + port[0] + ' preserves ordinary errors and non-budgeted commands',
      projectDeadline(port),
      (t) =>
        withProject(t, port, searchFixture + budgetPlugin, async ({ workspace, batch, shutdown }) => {
          await writeFile(join(workspace, 'price.go'), 'package price\n');
          const [bad, ok] = await batch([
            projectCall('bad', 'grep', {}),
            projectCall('ok', 'glob', { pattern: '*.go' }),
          ]);
          assert.equal(bad.error?.code, 'INVALID_ARGS');
          assert.equal(projectText(ok), 'price.go');
          await shutdown();
        })
    );
  }
}
