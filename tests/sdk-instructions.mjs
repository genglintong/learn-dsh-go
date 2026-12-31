import assert from 'node:assert/strict';
import test from 'node:test';
import { createHash } from 'node:crypto';
import { mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { basename, dirname, join } from 'node:path';

const compactInstructionPatch = await readFile(
  new URL('../examples/instructions.patch.yml', import.meta.url),
  'utf8'
);
export function registerInstructionContracts({
  projectPorts,
  projectPatch,
  projectRead,
  projectWrite,
  projectEdit,
  projectPatchCall,
  projectDeadline,
  withProject,
  sendHookPrompt,
  sdkOK,
  commandQuery,
  nativeCompactionPrompt,
  deadline,
}) {
  // The project and both instruction homes are synthetic, including when running
  // against the separately installed upstream CLI. No files from a real HOME.
  const instructionPatch = (overrides = {}) =>
    projectPatch.replace('applyPatch: false', 'applyPatch: true') +
    `- insert:
    - id: agent-instructions
      name: "@deepseek-ai/dsh-agent-instructions"
      config: ` +
    JSON.stringify({ maxBytes: 65536, ...overrides }) +
    '\n';
  const instructionMessages = (events) =>
    events
      .filter((e) => e.type === 'user/message' && e.data.source.kind === 'agent-instructions')
      .map((e) => e.data);
  const ruleText = (request) =>
    request.body.messages
      .at(-1)
      .content.filter((b) => b.type === 'text')
      .map((b) => b.text);
  const fixtureDocs = (files, overrides) => async (root) => {
    for (const [name, text] of Object.entries(files)) {
      const file = join(root, name);
      await mkdir(dirname(file), { recursive: true });
      await writeFile(file, text);
    }
    return instructionPatch(overrides);
  };
  const ruleChange = (directory, path, text, action = 'set') => ({
    action,
    scope: directory + '\0' + basename(path),
    path,
    ...(action === 'remove' ? {} : { digest: createHash('sha1').update(text).digest('hex') }),
  });
  const ruleIntro =
    'The following workspace instructions may be relevant to your work. Use them as guidance when applicable. More specific instructions take precedence over broader ones. They do not override system, developer, or direct user instructions.';
  const ruleFrame = (...sections) =>
    '<system-reminder>\n' +
    sections.join('\n\n').replaceAll('</system-reminder>', '<\\/system-reminder>') +
    '\n</system-reminder>';
  const ruleSection = (name, text) => 'Instructions from: ' + name + '\n\n' + text;
  const defaultRuleIdentity = (projectRoot = '', overrides = {}) =>
    JSON.stringify({
      projectRoot,
      projectRootMarkers: ['.git'],
      maxBytes: 65536,
      maxSourceBytes: 1048576,
      instructionFileCandidates: ['AGENTS.md', 'CLAUDE.md'],
      localInstructionFileCandidates: ['AGENTS.local.md', 'CLAUDE.local.md'],
      ...overrides,
    });
  const ruleSource = (changes, baselineIdentity) => ({
    kind: 'agent-instructions',
    form: 'instructions',
    ...(baselineIdentity === undefined ? {} : { baseline: true, baselineIdentity }),
    changes,
  });
  for (const port of projectPorts) {
    test(
      'chapter 10 SDK instructions ' + port[0] + ' builds one ordered baseline and keeps scopes separate',
      projectDeadline(port),
      async (t) => {
        const files = {
          'home/AGENTS.md': 'shared',
          'agents/AGENTS.md': 'other',
          '.git': 'repo',
          'AGENTS.md': 'shared',
          'CLAUDE.md': ' shared\n',
          'project/AGENTS.md': 'shared',
          'project/CLAUDE.md': '本地</system-reminder>',
          'project/AGENTS.local.md': 'debug',
          'project/CLAUDE.local.md': 'debug  ',
          'project/later/AGENTS.md': 'nested',
        };
        await withProject(t, port, fixtureDocs(files), async ({ sdk, requests, events, shutdown }) => {
          await sendHookPrompt(sdk, 'ready');
          await sendHookPrompt(sdk, 'again');
          await shutdown();
          const messages = instructionMessages(events());
          assert.equal(messages.length, 1);
          const ordered = [
            ['user-global', '$DSH_HOME/AGENTS.md', 'shared'],
            ['agents-global', '$DSH_AGENTS_HOME/AGENTS.md', 'other'],
            ['.', 'AGENTS.md', 'shared'],
            ['project', 'project/AGENTS.md', 'shared'],
            ['project', 'project/CLAUDE.md', files['project/CLAUDE.md']],
            ['project', 'project/AGENTS.local.md', 'debug'],
          ];
          const text = ruleFrame(ruleIntro, ...ordered.map(([, path, body]) => ruleSection(path, body)));
          assert.deepEqual(
            messages[0].source,
            ruleSource(
              ordered.map((row) => ruleChange(...row)),
              defaultRuleIdentity('..')
            )
          );
          assert.deepEqual(messages[0].content, [{ type: 'text', text }]);
          assert.deepEqual(ruleText(requests[0]).slice(0, 2), ['ready', text]);
          assert.match(ruleText(requests[0])[2], /Current working directory/);
          assert.deepEqual(ruleText(requests[1]), ['again']);
        });
      }
    );
  }

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK instructions ' +
        port[0] +
        ' activates a descendant only on success, then replaces and removes before another model call',
      projectDeadline(port),
      async (t) => {
        const name = 'lib/db/AGENTS.md';
        const files = {
          'project/.git': 'repo',
          'project/AGENTS.md': 'root',
          'project/lib/CLAUDE.md': 'layer',
          ['project/' + name]: 'old',
          'project/lib/db/a': 'code',
        };
        await withProject(
          t,
          port,
          fixtureDocs(files),
          async ({ sdk, workspace, requests, events, batch, shutdown }) => {
            await batch([projectRead('miss', 'lib/db/missing')]);
            assert.equal(instructionMessages(events()).length, 1);
            await batch([projectRead('touch', 'lib/db/a')]);
            const first = instructionMessages(events());
            assert.equal(first.length, 2);
            const lifecycle = events().filter(
              (e) =>
                e.type === 'step/end' ||
                e.type === 'step/start' ||
                (e.type === 'agent/inbox/spliced' && e.data.target === 'next-step') ||
                (e.type === 'user/message' && e.data.source.kind === 'agent-instructions')
            );
            assert.deepEqual(
              lifecycle
                .slice(-6)
                .map((e) =>
                  e.type === 'agent/inbox/spliced'
                    ? [e.data.start, e.data.removedCount ?? 0, ...e.data.inserted.map((m) => m.source.kind)]
                    : e.type
                ),
              ['step/end', [0, 0, 'agent-instructions'], [0, 1], 'step/start', 'user/message', 'step/end']
            );
            assert.deepEqual(
              first[1].source,
              ruleSource([ruleChange('lib', 'lib/CLAUDE.md', 'layer'), ruleChange('lib/db', name, 'old')])
            );
            assert.match(
              first[1].content[0].text,
              /Additional instructions from: lib\/CLAUDE\.md[\s\S]*Additional instructions from: lib\/db\/AGENTS\.md/
            );
            assert.deepEqual(ruleText(requests[3]), [first[1].content[0].text]);
            await writeFile(join(workspace, name), 'new');
            await sendHookPrompt(sdk, 'refresh');
            await rm(join(workspace, name));
            await sendHookPrompt(sdk, 'removed');
            await sendHookPrompt(sdk, 'again');
            await shutdown();
            const msgs = instructionMessages(events());
            assert.equal(msgs.length, 4);
            assert.deepEqual(
              msgs.slice(2).map((m) => m.source),
              [
                ruleSource([ruleChange('lib/db', name, 'new', 'replace')]),
                ruleSource([ruleChange('lib/db', name, '', 'remove')]),
              ]
            );
            const update = ruleFrame(
              'Updated instructions from: ' +
                name +
                '\n\nThis file changed after it was loaded. Use the following content instead of the previously loaded instructions from this file.\n\nnew'
            );
            const remove = ruleFrame(
              'Instructions removed: ' +
                name +
                '\n\nThe previously loaded instructions from this file no longer apply.'
            );
            assert.deepEqual(requests.slice(4).map(ruleText), [
              ['refresh', update],
              ['removed', remove],
              ['again'],
            ]);
          }
        );
      }
    );
    test(
      'chapter 10 SDK instructions ' +
        port[0] +
        ' replays visible history, compares new contents on disk, and replaces the baseline on cd',
      projectDeadline(port),
      async (t) => {
        const files = { 'project/.git': 'repo', 'project/AGENTS.md': 'root', 'project/app/AGENTS.md': 'scoped' };
        await withProject(t, port, fixtureDocs(files), async ({ sdk, workspace, requests, open, shutdown }) => {
          await sendHookPrompt(sdk, 'first');
          await shutdown();
          await sdk.close();
          const next = await open();
          try {
            await next.resume();
            await sendHookPrompt(next.sdk, 'same');
            await writeFile(join(workspace, 'AGENTS.md'), 'new');
            await sendHookPrompt(next.sdk, 'updated');
            await sdkOK(next.sdk, 'session/working-directory/set', { sessionId: 'files', path: 'app' });
            await sendHookPrompt(next.sdk, 'inside');
            await next.shutdown();
            const msgs = instructionMessages(next.events());
            assert.deepEqual(
              msgs.map((m) => m.source),
              [
                ruleSource([ruleChange('.', 'AGENTS.md', 'new', 'replace')]),
                ruleSource(
                  [ruleChange('.', 'AGENTS.md', 'new'), ruleChange('app', 'app/AGENTS.md', 'scoped')],
                  defaultRuleIdentity('..')
                ),
              ]
            );
            assert.deepEqual(ruleText(requests[1]), ['same']);
            assert.match(ruleText(requests[2])[1], /Updated instructions from:/);
            assert.ok(
              ruleText(requests[3]).some((text) =>
                text.includes(
                  'This complete workspace instruction baseline replaces all earlier workspace instruction baselines.'
                )
              )
            );
          } finally {
            await next.sdk.close();
          }
        });
      }
    );
    test(
      'chapter 10 SDK instructions ' +
        port[0] +
        ' distinguishes read size, per-chain byte budget, and duplicate groups',
      projectDeadline(port),
      async (t) => {
        const options = { maxSourceBytes: 500, maxBytes: 425 };
        const files = {
          'home/AGENTS.md': 'g'.repeat(180),
          'agents/AGENTS.md': ' ' + 'g'.repeat(180),
          'project/.git': 'repo',
          'project/AGENTS.md': 'base',
          'project/CLAUDE.md': '甲'.repeat(151),
          'project/AGENTS.local.md': 'z'.repeat(501),
        };
        await withProject(t, port, fixtureDocs(files, options), async ({ sdk, requests, events, shutdown }) => {
          await sendHookPrompt(sdk, 'first');
          await sendHookPrompt(sdk, 'second');
          await shutdown();
          const msgs = instructionMessages(events());
          assert.equal(msgs.length, 1);
          const text = msgs[0].content[0].text;
          const length = Buffer.byteLength(text);
          assert.equal(length, 526);
          assert.equal(
            text,
            ruleFrame(
              'Workspace instruction budget 425 bytes: omitted AGENTS.md; truncated $DSH_HOME/AGENTS.md from 180 to 19 bytes, CLAUDE.md from 453 to 18 bytes',
              ruleIntro,
              ruleSection('$DSH_HOME/AGENTS.md', 'g'.repeat(19)),
              ruleSection('CLAUDE.md', '甲'.repeat(6))
            )
          );
          assert.ok(!text.includes('\ufffd'));
          assert.match(text, /Workspace instruction budget 425 bytes: omitted AGENTS.md; truncated /);
          assert.ok(!text.includes('AGENTS.local.md'));
          assert.deepEqual(
            msgs[0].source,
            ruleSource(
              [
                ruleChange('user-global', '$DSH_HOME/AGENTS.md', files['home/AGENTS.md']),
                ruleChange('.', 'CLAUDE.md', files['project/CLAUDE.md']),
              ],
              defaultRuleIdentity('', options)
            )
          );
          assert.deepEqual(ruleText(requests[1]), ['second']);
        });
      }
    );
  }

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK instructions ' +
        port[0] +
        ' activates write and edit paths, ignores patch and batches sibling reads',
      projectDeadline(port),
      async (t) => {
        const files = {
          'project/.git': 'repo',
          'project/AGENTS.md': 'root',
          'project/src/AGENTS.md': 'src',
          'project/src/item': 'one',
          'project/pkg/AGENTS.md': 'pkg',
          'project/pkg/item': 'two',
          'project/bin/AGENTS.md': 'bin',
          'project/bin/item': 'three',
          'project/api/AGENTS.md': 'api',
          'project/api/item': 'four',
        };
        await withProject(t, port, fixtureDocs(files), async ({ sdk, batch, events, workspace, shutdown }) => {
          const [patch] = await batch([projectPatchCall('patched', '*** Add File: src/other', '+data')]);
          assert.ok(!patch.message.isError);
          assert.equal(instructionMessages(events()).length, 1);
          const [write] = await batch([projectWrite('write', 'pkg/new', 'hello')]);
          assert.ok(!write.message.isError);
          assert.deepEqual(
            instructionMessages(events()).at(-1).source,
            ruleSource([ruleChange('pkg', 'pkg/AGENTS.md', 'pkg')])
          );
          await batch([
            projectRead('read', 'src/item'),
            projectRead('tool', 'bin/item'),
            projectRead('item', 'api/item'),
          ]);
          const newPaths = instructionMessages(events())
            .at(-1)
            .source.changes.map((c) => c.path)
            .sort();
          assert.deepEqual(newPaths, ['api/AGENTS.md', 'bin/AGENTS.md', 'src/AGENTS.md']);
          await mkdir(join(workspace, 'newdir'));
          await writeFile(join(workspace, 'newdir', 'file'), 'before');
          await batch([projectRead('observe', 'newdir/file')]);
          await writeFile(join(workspace, 'newdir', 'CLAUDE.md'), 'only-after-edit');
          await sendHookPrompt(sdk, 'still-unobserved');
          assert.equal(instructionMessages(events()).length, 3);
          await batch([projectEdit('edit', 'newdir/file', 'before', 'after')]);
          await shutdown();
          assert.deepEqual(
            instructionMessages(events()).at(-1).source,
            ruleSource([ruleChange('newdir', 'newdir/CLAUDE.md', 'only-after-edit')])
          );
        });
      }
    );
    test(
      'chapter 10 SDK instructions ' +
        port[0] +
        ' honors custom names and rolls back the whole group if one file exceeds its read cap',
      projectDeadline(port),
      async (t) => {
        const options = {
          projectRootMarkers: ['rootfile'],
          instructionFileCandidates: ['..', '../AGENTS.md', 'HOWTO', 'Rules'],
          localInstructionFileCandidates: [],
          maxSourceBytes: 20,
        };
        const files = {
          rootfile: 'ok',
          HOWTO: 'repo',
          'project/AGENTS.md': 'skip',
          'project/HOWTO': 'base',
          'project/Rules': 'second',
        };
        await withProject(t, port, fixtureDocs(files, options), async ({ sdk, workspace, events, shutdown }) => {
          await sendHookPrompt(sdk, 'before');
          await writeFile(join(workspace, 'HOWTO'), 'revised');
          await writeFile(join(workspace, 'Rules'), 'z'.repeat(21));
          await sendHookPrompt(sdk, 'over');
          assert.equal(instructionMessages(events()).length, 1);
          await writeFile(join(workspace, 'Rules'), 'revised ');
          await sendHookPrompt(sdk, 'back');
          await shutdown();
          assert.deepEqual(
            instructionMessages(events()).map((m) => m.source),
            [
              ruleSource(
                [
                  ruleChange('.', 'HOWTO', 'repo'),
                  ruleChange('project', 'project/HOWTO', 'base'),
                  ruleChange('project', 'project/Rules', 'second'),
                ],
                defaultRuleIdentity('..', { ...options, instructionFileCandidates: ['HOWTO', 'Rules'] })
              ),
              ruleSource([
                ruleChange('project', 'project/HOWTO', 'revised', 'replace'),
                ruleChange('project', 'project/Rules', '', 'remove'),
              ]),
            ]
          );
        });
      }
    );
    test(
      'chapter 10 SDK instructions ' +
        port[0] +
        ' sends an explicit empty replacement once when the workspace loses its last rule',
      projectDeadline(port),
      async (t) => {
        const files = { '.git': 'repo', 'AGENTS.md': 'higher', 'project/sub/.git': 'inner' };
        await withProject(t, port, fixtureDocs(files), async ({ sdk, events, shutdown }) => {
          await sendHookPrompt(sdk, 'higher');
          await sdkOK(sdk, 'session/working-directory/set', { sessionId: 'files', path: 'sub' });
          await sendHookPrompt(sdk, 'lower');
          await sendHookPrompt(sdk, 'again');
          await shutdown();
          const [baseline, reset, ...tail] = instructionMessages(events());
          assert.deepEqual(
            baseline.source,
            ruleSource([ruleChange('.', 'AGENTS.md', 'higher')], defaultRuleIdentity('..'))
          );
          assert.deepEqual(
            reset.source,
            ruleSource([ruleChange('.', 'AGENTS.md', '', 'remove')], defaultRuleIdentity())
          );
          assert.equal(
            reset.content[0].text,
            ruleFrame(
              'This complete workspace instruction baseline replaces all earlier workspace instruction baselines. No workspace instructions are currently active.'
            )
          );
          assert.equal(tail.length, 0);
        });
      }
    );
  }

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK instructions ' + port[0] + ' rebuilds a baseline only if a command summary shadowed it',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          compactInstructionPatch,
          async ({ sdk, workspace, requests, events, shutdown }) => {
            await writeFile(join(workspace, '.git'), 'root');
            await writeFile(join(workspace, 'AGENTS.md'), 'before-reduction');
            await sendHookPrompt(sdk, nativeCompactionPrompt);
            await sendHookPrompt(sdk, 'keep short');
            const first = events().find(
              (e) => e.type === 'user/message' && e.data.source.kind === 'agent-instructions'
            );
            const command = await commandQuery(sdk, 'files', '/compact');
            assert.equal(command.execution.result.kind, 'success');
            const summary = events().find((e) => e.type === 'compaction/summary');
            assert.ok(summary.data.shadowedSeqs.includes(first.seq));
            await writeFile(join(workspace, 'AGENTS.md'), 'after-reduction');
            await sendHookPrompt(sdk, 'continue');
            await sendHookPrompt(sdk, 'confirm');
            await shutdown();
            const inputs = instructionMessages(events());
            assert.deepEqual(
              inputs.map((m) => m.source),
              ['before-reduction', 'after-reduction'].map((s) =>
                ruleSource([ruleChange('.', 'AGENTS.md', s)], defaultRuleIdentity())
              )
            );
            assert.ok(
              ruleText(requests.at(-2)).includes(ruleFrame(ruleIntro, ruleSection('AGENTS.md', 'after-reduction')))
            );
            assert.ok(!JSON.stringify(requests.at(-1).body.messages).includes('before-reduction'));
            assert.deepEqual(ruleText(requests.at(-1)), ['confirm']);
          }
        );
      }
    );
  }
  for (const writer of projectPorts)
    for (const reader of projectPorts) {
      test(
        'chapter 10 SDK instructions ' +
          writer[0] +
          ' → ' +
          reader[0] +
          ' restores the descendant version even when it changes while offline',
        [writer, reader].some((p) => p[0] === 'Original') ? { timeout: 20_000 } : deadline,
        async (t) => {
          const files = {
            'project/.git': 'here',
            'project/AGENTS.md': 'global',
            'project/site/AGENTS.md': 'yesterday',
            'project/site/card': 'card',
          };
          await withProject(
            t,
            writer,
            fixtureDocs(files),
            async ({ sdk, batch, open, shutdown, requests, workspace }) => {
              await batch([projectRead('into', 'site/card')]);
              await shutdown();
              await sdk.close();
              await writeFile(join(workspace, 'site/AGENTS.md'), 'today');
              const next = await open(reader);
              try {
                await next.resume();
                await sendHookPrompt(next.sdk, 'refresh');
                await sendHookPrompt(next.sdk, 'again');
                await next.shutdown();
                assert.deepEqual(
                  instructionMessages(next.events()).map((m) => m.source),
                  [ruleSource([ruleChange('site', 'site/AGENTS.md', 'today', 'replace')])]
                );
                assert.equal(requests.length, 4);
                assert.deepEqual(ruleText(requests[3]), ['again']);
                const texts = requests[2].body.messages
                  .flatMap((m) => m.content)
                  .filter((b) => b.type === 'text')
                  .map((b) => b.text);
                for (const end of ['global', 'yesterday', 'today'])
                  assert.equal(texts.filter((x) => x.endsWith(end + '\n</system-reminder>')).length, 1);
              } finally {
                await next.sdk.close();
              }
            }
          );
        }
      );
    }
}
