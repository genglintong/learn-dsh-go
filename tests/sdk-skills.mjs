import assert from 'node:assert/strict';
import test from 'node:test';
import { mkdir, readFile, writeFile, symlink, unlink } from 'node:fs/promises';
import { dirname, join } from 'node:path';

export function registerSkillContracts({
  ports,
  projectPorts,
  projectPatch,
  projectRead,
  projectWrite,
  projectEdit,
  projectCall,
  projectDeadline,
  withProject,
  sendHookPrompt,
  sdkOK,
  commandQuery,
  nativeCompactionPrompt,
  deadline,
  projectText,
  commandHookPorts,
  lifecycleProject,
  patchTools,
  postToolProject,
}) {
  // Run these with a fresh project; both skill homes are synthetic too.
  const skillPatch = (provider = {}, tool = {}) =>
    projectPatch +
    `- insert:
    - id: skill
      name: "@deepseek-ai/dsh-skill"
    - id: skill-filesystem
      name: "@deepseek-ai/dsh-skill-filesystem"
      config: ` +
    JSON.stringify(provider) +
    `
    - id: tool-skill
      name: "@deepseek-ai/dsh-tool-skill"
      config: ` +
    JSON.stringify(tool) +
    '\n';
  const skillDoc = (name, description, body, options = {}) =>
    '---\n' +
    Object.entries({ name, description, ...options })
      .map(([k, v]) => k + ': ' + JSON.stringify(v))
      .join('\n') +
    '\n---\n\n' +
    body +
    '\n';
  const putSkill = async (root, name, body) => {
    const file = join(root, name);
    await mkdir(dirname(file), { recursive: true });
    await writeFile(file, body);
    return file;
  };
  const withSkills =
    (files, options = {}) =>
    async (root, port) => {
      for (const [path, body] of Object.entries(files)) await putSkill(root, path, body);
      const config = typeof options === 'function' ? options(root, port) : options;
      return skillPatch(config.fs, config.tool) + (config.extra ?? '');
    };
  const modelSkill = (id, name) => projectCall(id, 'skill', { name });
  const skillMessages = (events) =>
    events.filter((e) => e.type === 'user/message' && e.data.source.kind.startsWith('skill-')).map((e) => e.data);
  const catalogEntries = (events) =>
    skillMessages(events)
      .filter((m) => m.source.kind === 'skill-catalog')
      .map((m) => m.source);
  const skillPrompt = (dir, name, body) =>
    [
      '<skill_content name="' + name + '">',
      '<skill_resources>',
      'Base directory for this skill: ' +
        dir.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;'),
      'Resolve relative paths mentioned by this skill against the base directory before using them. Load referenced resources only as needed.',
      '</skill_resources>',
      '',
      '<skill_instructions>',
      body,
      '</skill_instructions>',
      '</skill_content>',
    ].join('\n');
  for (const port of projectPorts) {
    test(
      'chapter 10 SDK skills ' + port[0] + ' ranks project summaries and loads a single body on demand',
      projectDeadline(port),
      async (t) => {
        const files = {
          'project/.git': 'root',
          'project/.dsh/skills/price/SKILL.md': skillDoc('price', 'calc  <sum> & check', 'selected-body'),
          'project/.agents/skills/price.md': skillDoc('price', 'alt', 'ignored-1'),
          'home/skills/price/SKILL.md': skillDoc('price', 'from-home', 'ignored-2'),
          'agents/skills/abc.md': skillDoc('abc', 'summary', 'only-if-used'),
          'project/.dsh/skills/price/references/other.md': skillDoc('other', 'hidden', 'resource-only'),
          'home/skills/.system/SKILL.md': skillDoc('skip', 'hidden', 'ignore'),
        };
        await withProject(t, port, withSkills(files), async ({ workspace, requests, batch, events, shutdown }) => {
          const [answer] = await batch([modelSkill('load', 'price')]);
          await shutdown();
          const tool = requests[0].body.tools.find((x) => x.name === 'skill');
          const catalog = skillMessages(events())[0];
          assert.deepEqual(tool, {
            name: 'skill',
            description:
              'Load the full instructions for a skill. Call it before acting on a task that names or clearly matches a skill in the session skill catalog.',
            input_schema: {
              type: 'object',
              properties: {
                name: { type: 'string', description: 'The exact skill name from the available skills list.' },
              },
              required: ['name'],
            },
          });
          assert.equal(answer.meta, undefined);
          assert.deepEqual(catalog.source, {
            kind: 'skill-catalog',
            form: 'catalog',
            entries: [
              { name: 'abc', description: 'summary' },
              { name: 'price', description: 'calc <sum> & check' },
            ],
          });
          assert.match(catalog.content[0].text, /calc &lt;sum&gt; &amp; check/);
          assert.ok(!JSON.stringify(requests[0].body).includes('selected-body'));
          assert.ok(!JSON.stringify(requests[1].body).includes('only-if-used'));
          const dir = join(workspace, '.dsh/skills/price');
          assert.equal(projectText(answer), skillPrompt(dir, 'price', 'selected-body'));
          assert.equal(skillMessages(events()).length, 1);
        });
      }
    );
  }

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK skills ' +
        port[0] +
        ' separates user gestures, model permission and administrative exclusion',
      projectDeadline(port),
      async (t) => {
        const files = {
          'project/.git': 'project',
          'project/AGENTS.md': '/public Please do not expand embedded names',
          'project/.agents/skills/m.md': skillDoc('human-only', 'run explicitly', 'invoke-direct', {
            'disable-model-invocation': 'YES',
          }),
          'project/.agents/skills/a.md': skillDoc('model-only', 'model option', 'load-with-tool', {
            'user-invocable': 0,
          }),
          'project/.agents/skills/b.md': skillDoc('public', 'use when named', 'public-body'),
          'project/.agents/skills/c.md': skillDoc('private', 'unused', 'not-allowed'),
          'project/.agents/skills/legacy.md': skillDoc('legacy', 'wrong option', 'not-allowed', {
            userInvocable: true,
          }),
          'project/.agents/skills/bad.md': skillDoc('Upper', 'bad', 'not-allowed'),
          'project/.agents/skills/wrong.md': skillDoc('wrong', 'bad policy', 'not-allowed', {
            'disable-model-invocation': 'maybe',
          }),
        };
        const extra =
          '- insert:\n    - id: agent-instructions\n      name: "@deepseek-ai/dsh-agent-instructions"\n      config: {maxBytes: 65536}\n';
        await withProject(
          t,
          port,
          withSkills(files, { tool: { excludedSkills: ['private'] }, extra }),
          async ({ sdk, events, batch, requests, workspace, shutdown }) => {
            await sendHookPrompt(
              sdk,
              'run /human-only /model-only /bad /private /human-only post/public /public. /legacy'
            );
            await sdkOK(sdk, 'session/prompt', {
              sessionId: 'files',
              contentBlocks: [
                { type: 'text', text: '/public /public' },
                { type: 'text', text: '/human-only\n/public' },
              ],
            });
            await sdkOK(sdk, 'session/wait', { sessionId: 'files' });
            const [allowed, human, unknown, excluded, bad] = await batch([
              modelSkill('ok', 'model-only'),
              modelSkill('h', 'human-only'),
              modelSkill('x', 'unknown'),
              modelSkill('p', 'private'),
              modelSkill('b', 'BAD/NAME'),
            ]);
            await shutdown();
            const projected = events()
              .filter((e) => e.type === 'user/message')
              .map((e) => e.data.source.kind);
            const injections = skillMessages(events()).filter((m) => m.source.kind === 'skill-invocation');
            assert.deepEqual(
              injections.map((m) => m.source.name),
              ['human-only', 'public', 'human-only']
            );
            assert.equal(
              injections[0].content[0].text,
              skillPrompt(join(workspace, '.agents/skills'), 'human-only', 'invoke-direct')
            );
            assert.deepEqual(
              catalogEntries(events())[0].entries.map((e) => e.name),
              ['model-only', 'public']
            );
            assert.deepEqual(projected.slice(0, 5), [
              'user',
              'agent-instructions',
              'runtime-context',
              'skill-catalog',
              'skill-invocation',
            ]);
            assert.ok(!JSON.stringify(requests[0].body).includes('public-body'));
            assert.ok(!JSON.stringify(requests[0].body).includes('load-with-tool'));
            assert.equal(
              projectText(allowed),
              skillPrompt(join(workspace, '.agents/skills'), 'model-only', 'load-with-tool')
            );
            assert.deepEqual(
              [human, unknown, excluded, bad].map((r) => r.error?.code),
              ['SKILL_NOT_MODEL_INVOCABLE', 'SKILL_NOT_FOUND', 'SKILL_NOT_FOUND', 'INVALID_ARGS']
            );
            assert.deepEqual(
              [human, unknown, excluded, bad].map((r) => r.error?.name),
              ['SkillError', 'SkillError', 'SkillError', 'ToolArgsError']
            );
            assert.deepEqual([human, unknown, excluded, bad].map(projectText), [
              'Error: skill "human-only" is not available for model invocation',
              'Error: skill "unknown" is unknown or no longer available',
              'Error: skill "private" is unknown or no longer available',
              'Error: invalid arguments: invalid skill name "BAD/NAME"',
            ]);
          }
        );
      }
    );
    test(
      'chapter 10 SDK skills ' +
        port[0] +
        ' observes tool mutations at the next step and suppresses identical summaries',
      projectDeadline(port),
      async (t) => {
        const path = '.dsh/skills/quote/SKILL.md';
        await withProject(
          t,
          port,
          withSkills({ 'project/.git': 'repo', 'project/.dsh/skills/quote/.keep': '' }),
          async ({ workspace, requests, events, batch, shutdown }) => {
            const [write] = await batch([
              projectWrite('make', path, skillDoc('quote', 'summary one', 'first version')),
            ]);
            assert.ok(!write.message.isError);
            assert.ok(!JSON.stringify(requests[0].body).includes('<available_skills>'));
            assert.ok(JSON.stringify(requests[1].body).includes('<available_skills>'));
            const [changes] = await batch([projectEdit('body', path, 'first version', 'second version')]);
            assert.ok(!changes.message.isError);
            const [loaded] = await batch([modelSkill('load', 'quote')]);
            assert.equal(
              projectText(loaded),
              skillPrompt(join(workspace, '.dsh/skills/quote'), 'quote', 'second version')
            );
            await batch([projectEdit('change', path, 'summary one', 'summary two')]);
            await batch([
              projectEdit('disable', path, 'name: "quote"', 'name: "quote"\ndisable-model-invocation: true'),
            ]);
            await shutdown();
            const list = catalogEntries(events());
            assert.deepEqual(
              list.map((s) => [s.update ?? false, s.entries.map((e) => e.description)]),
              [
                [false, ['summary one']],
                [true, ['summary two']],
                [true, []],
              ]
            );
            assert.ok(
              requests
                .at(-1)
                .body.messages.at(-1)
                .content.some((b) => b.text?.includes('No skills are currently available'))
            );
          }
        );
      }
    );
    test(
      'chapter 10 SDK skills ' + port[0] + ' respects ranked roots, isolated configuration and a description cap',
      projectDeadline(port),
      async (t) => {
        const doc = (n, src) => skillDoc(n, 'use  this\nfor small sums', src);
        const files = {
          'project/.git': 'repo',
          'project/.dsh/skills/x.md': doc('dup', 'project'),
          'home/skills/f.md': doc('dup', 'home'),
          'agents/skills/g.md': doc('global', 'agents'),
          'external/pack/SKILL.md': doc('dup', 'custom'),
          'external/invalid.md': '---\nname: never\n---\nbody',
          'bundle/a.md': doc('dup', 'bundle'),
          'bundle/b.md': doc('unique', 'bundle'),
        };
        await withProject(
          t,
          port,
          withSkills(files, (root) => ({
            fs: {
              includeDefaultRoots: false,
              watch: false,
              customSkillDirs: [join(root, 'external')],
              bundledSkillDir: join(root, 'bundle'),
            },
            tool: { catalogDescriptionMaxLength: 12 },
          })),
          async ({ root, events, batch, shutdown }) => {
            const [loaded, unique] = await batch([modelSkill('d', 'dup'), modelSkill('u', 'unique')]);
            await shutdown();
            assert.deepEqual(catalogEntries(events())[0].entries, [
              { name: 'dup', description: 'use this ...' },
              { name: 'unique', description: 'use this ...' },
            ]);
            assert.equal(projectText(loaded), skillPrompt(join(root, 'external/pack'), 'dup', 'custom'));
            assert.equal(projectText(unique), skillPrompt(join(root, 'bundle'), 'unique', 'bundle'));
          }
        );
      }
    );
  }

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK skills ' + port[0] + ' keeps the same name from falling through to a less restrictive copy',
      projectDeadline(port),
      async (t) => {
        const files = {
          'project/.git': 'repo',
          'project/.dsh/skills/guard.md': skillDoc('deploy', 'only direct', 'restricted', {
            'disable-model-invocation': true,
          }),
          'home/skills/guard.md': skillDoc('deploy', 'low priority', 'unused'),
          'project/.dsh/skills/README.md': 'not a skill',
          'project/.agents/skills/shadow.md': skillDoc('none', 'hidden', 'forbidden', {
            'disable-model-invocation': true,
            'user-invocable': 'no',
          }),
        };
        await withProject(t, port, withSkills(files), async ({ sdk, batch, requests, events, shutdown }) => {
          await sendHookPrompt(sdk, '/none /deploy /deploy');
          const [result, missing, num, blank] = await batch([
            modelSkill('d', 'deploy'),
            projectCall('m', 'skill', {}),
            modelSkill('n', 12),
            modelSkill('b', ''),
          ]);
          await shutdown();
          assert.deepEqual(catalogEntries(events()), []);
          assert.deepEqual(
            skillMessages(events()).map((m) => m.source),
            [{ kind: 'skill-invocation', name: 'deploy', form: 'instructions' }]
          );
          assert.equal(result.error?.code, 'SKILL_NOT_MODEL_INVOCABLE');
          assert.ok(!JSON.stringify(requests[0].body).includes('unused'));
          assert.deepEqual(
            [missing, num, blank].map((r) => r.error?.code),
            ['INVALID_ARGS', 'INVALID_ARGS', 'INVALID_ARGS']
          );
          assert.deepEqual([missing, num, blank].map(projectText), [
            'Error: invalid arguments: missing required property "name"',
            'Error: invalid arguments: "name" must be a string',
            'Error: invalid arguments: invalid skill name ""',
          ]);
        });
      }
    );
    test(
      'chapter 10 SDK skills ' + port[0] + ' replaces an old catalog when the selected directory changes projects',
      projectDeadline(port),
      async (t) => {
        const files = {
          'project/.git': 'a',
          'project/sub/.git': 'b',
          'project/plain/.git': 'c',
          'project/.dsh/skills/top.md': skillDoc('status', 'top', 'old'),
          'project/sub/.agents/skills/status/SKILL.md': skillDoc('status', 'sub', 'new'),
        };
        await withProject(t, port, withSkills(files), async ({ sdk, workspace, events, requests, shutdown }) => {
          await sendHookPrompt(sdk, '/status');
          await sdkOK(sdk, 'session/working-directory/set', { sessionId: 'files', path: 'sub' });
          await sendHookPrompt(sdk, '/status');
          await sdkOK(sdk, 'session/working-directory/set', { sessionId: 'files', path: join(workspace, 'plain') });
          await sendHookPrompt(sdk, '/status');
          await sendHookPrompt(sdk, 'again');
          await shutdown();
          assert.deepEqual(
            catalogEntries(events()).map((s) => [s.update ?? false, s.entries.map((e) => e.description)]),
            [
              [false, ['top']],
              [true, ['sub']],
              [true, []],
            ]
          );
          assert.deepEqual(
            skillMessages(events())
              .filter((m) => m.source.kind === 'skill-invocation')
              .map((m) => m.content[0].text),
            [
              skillPrompt(join(workspace, '.dsh/skills'), 'status', 'old'),
              skillPrompt(join(workspace, 'sub/.agents/skills/status'), 'status', 'new'),
            ]
          );
          assert.ok(
            requests[2].body.messages
              .at(-1)
              .content.some((b) => b.text?.includes('Do not use names from earlier skill catalogs.'))
          );
          assert.equal(requests[3].body.messages.at(-1).content.filter((b) => b.type === 'text').length, 1);
        });
      }
    );
    test(
      'chapter 10 SDK skills ' +
        port[0] +
        ' rechecks the exact winning definition, including a policy edit after publishing',
      projectDeadline(port),
      async (t) => {
        const dir = 'project/.dsh/skills';
        const files = {
          'project/.git': 'a',
          [dir + '/x.md']: skillDoc('x', 'note', 'old'),
          [dir + '/y.md']: skillDoc('y', 'second', 'old'),
        };
        await withProject(
          t,
          port,
          withSkills(files, { fs: { watch: false } }),
          async ({ sdk, root, events, batch, shutdown }) => {
            await sendHookPrompt(sdk, 'snapshot');
            await putSkill(
              root,
              dir + '/x.md',
              skillDoc('x', 'note', 'fresh', { 'disable-model-invocation': true })
            );
            await putSkill(root, dir + '/y.md', skillDoc('y', 'second', 'new'));
            const [x, y] = await batch([modelSkill('x', 'x'), modelSkill('y', 'y')]);
            await shutdown();
            assert.equal(x.error?.code, 'SKILL_NOT_MODEL_INVOCABLE');
            assert.equal(projectText(y), skillPrompt(join(root, dir), 'y', 'new'));
            assert.equal(catalogEntries(events()).length, 1);
          }
        );
      }
    );
  }
  for (const writer of projectPorts)
    for (const reader of projectPorts) {
      test(
        'chapter 10 SDK skills ' +
          writer[0] +
          ' → ' +
          reader[0] +
          ' restores a published catalog without replaying the gesture, then retires a removed skill',
        [writer, reader].some((p) => p[0] === 'Original') ? { timeout: 20_000 } : deadline,
        async (t) => {
          const name = 'project/.dsh/skills/ping/SKILL.md';
          await withProject(
            t,
            writer,
            withSkills({ 'project/.git': 'repo', [name]: skillDoc('ping', 'check', 'direct body') }),
            async ({ sdk, open, events, shutdown, requests }) => {
              await sendHookPrompt(sdk, '/ping');
              assert.equal(skillMessages(events()).length, 2);
              await shutdown();
              await sdk.close();
              const next = await open(reader);
              try {
                await next.resume();
                await sendHookPrompt(next.sdk, 'after');
                assert.deepEqual(skillMessages(next.events()), []);
                await next
                  .batch([
                    projectWrite(
                      'disable',
                      '.dsh/skills/ping/SKILL.md',
                      skillDoc('ping', 'check', 'retired', { 'disable-model-invocation': true })
                    ),
                  ])
                  .then((rows) => {
                    if (rows[0].error?.code !== 'FS_NOT_OBSERVED')
                      throw Error('skill catalog cannot grant write observation');
                  });
                await next.batch([projectRead('observe', '.dsh/skills/ping/SKILL.md')]);
                await next.batch([
                  projectEdit(
                    'disable-now',
                    '.dsh/skills/ping/SKILL.md',
                    'name: "ping"',
                    'name: "ping"\ndisable-model-invocation: true'
                  ),
                ]);
                await next.shutdown();
                assert.deepEqual(catalogEntries(next.events()), [
                  { kind: 'skill-catalog', form: 'catalog', entries: [], update: true },
                ]);
                assert.equal(skillMessages(next.events()).length, 1);
                const replay = requests[1].body.messages
                  .flatMap((m) => m.content)
                  .filter((b) => b.text?.includes('<skill_content name="ping">'));
                assert.equal(replay.length, 1);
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
      'chapter 10 SDK skills ' + port[0] + ' treats a hidden catalog as previously published after compaction',
      projectDeadline(port),
      async (t) => {
        const files = {
          'project/.git': 'root',
          'project/.dsh/skills/price.md': skillDoc('price', 'unit price', 'only-direct'),
        };
        const extra =
          '- insert:\n    - id: commands\n      name: "@deepseek-ai/dsh-commands"\n    - id: command-compact\n      name: "@deepseek-ai/dsh-command-compact"\n';
        await withProject(t, port, withSkills(files, { extra }), async ({ sdk, events, requests, shutdown }) => {
          await sendHookPrompt(sdk, nativeCompactionPrompt);
          await sendHookPrompt(sdk, 'keep');
          const index = events().find((e) => e.type === 'user/message' && e.data.source.kind === 'skill-catalog');
          assert.ok(index);
          assert.equal((await commandQuery(sdk, 'files', '/compact')).execution.result.kind, 'success');
          const summary = events().find((e) => e.type === 'compaction/summary');
          assert.ok(summary.data.shadowedSeqs.includes(index.seq));
          await sendHookPrompt(sdk, 'go on');
          await sendHookPrompt(sdk, 'again');
          await shutdown();
          const catalogs = catalogEntries(events());
          assert.deepEqual(
            catalogs.map((s) => s.update ?? false),
            [false, true]
          );
          assert.deepEqual(catalogs[0].entries, catalogs[1].entries);
          assert.ok(
            requests
              .at(-2)
              .body.messages.at(-1)
              .content.some((b) => b.text?.includes('This complete catalog replaces every earlier'))
          );
          assert.ok(!JSON.stringify(requests.at(-1).body).includes('only-direct'));
        });
      }
    );
    test(
      'chapter 10 SDK skills ' +
        port[0] +
        ' invalidates a renamed definition without executing the new name through the old index',
      projectDeadline(port),
      async (t) => {
        const path = 'project/.agents/skills/x.md';
        await withProject(
          t,
          port,
          withSkills(
            { 'project/.git': 'root', [path]: skillDoc('old', 'first', 'old body') },
            { fs: { watch: false } }
          ),
          async ({ sdk, root, events, batch, shutdown }) => {
            await sendHookPrompt(sdk, 'initial');
            await putSkill(root, path, skillDoc('fresh', 'next', 'new body'));
            const [stale] = await batch([modelSkill('o', 'old')]);
            const [fresh] = await batch([modelSkill('new', 'fresh')]);
            await shutdown();
            assert.equal(stale.error?.code, 'SKILL_NOT_FOUND');
            assert.equal(
              projectText(fresh),
              skillPrompt(join(root, 'project/.agents/skills'), 'fresh', 'new body')
            );
            assert.deepEqual(
              catalogEntries(events()).map((c) => c.entries[0].name),
              ['old', 'fresh']
            );
          }
        );
      }
    );
    test(
      'chapter 10 SDK skills ' +
        port[0] +
        ' does not take a slash embedded in a filesystem result as a request from the user',
      projectDeadline(port),
      async (t) => {
        const body = 'line1\r\n---\r\nnext';
        const files = {
          'project/.git': 'root',
          'project/note': '/direct',
          'project/.dsh/skills/first.md': skillDoc('direct', 'A --- B', body).replaceAll(/(?<!\r)\n/g, '\r\n'),
          'project/.agents/skills/invalid.md': '---\nname: bad\ndescription: [\n---\nmalformed',
        };
        await withProject(t, port, withSkills(files), async ({ sdk, events, batch, workspace, shutdown }) => {
          await batch([projectRead('r', 'note')]);
          assert.deepEqual(
            skillMessages(events()).map((m) => m.source.kind),
            ['skill-catalog']
          );
          await sendHookPrompt(sdk, '/direct');
          await shutdown();
          assert.equal(
            skillMessages(events())[1].content[0].text,
            skillPrompt(join(workspace, '.dsh/skills'), 'direct', body)
          );
        });
      }
    );
    test(
      'chapter 10 SDK skills ' +
        port[0] +
        ' keeps unrelated sources when a configured skill root is temporarily inaccessible',
      projectDeadline(port),
      async (t) => {
        const files = { 'project/.git': 'root', 'home/skills/a.md': skillDoc('a', 'lower', 'low') };
        const configure = withSkills(files, (root) => ({
          fs: { watch: false, customSkillDirs: [join(root, 'missing-directory')] },
        }));
        await withProject(
          t,
          port,
          async (root, which) => {
            await symlink('missing-directory', join(root, 'missing-directory'));
            return configure(root, which);
          },
          async ({ root, sdk, events, shutdown }) => {
            await sendHookPrompt(sdk, 'begin');
            await unlink(join(root, 'missing-directory'));
            await putSkill(root, 'missing-directory/b.md', skillDoc('a', 'preferred', 'high'));
            await sendHookPrompt(sdk, 'recover');
            await shutdown();
            const catalogs = catalogEntries(events());
            assert.deepEqual(
              catalogs.map((c) => [!!c.incomplete, c.entries[0].description]),
              [
                [true, 'lower'],
                [false, 'preferred'],
              ]
            );
          }
        );
      }
    );
  }

  for (const port of commandHookPorts) {
    test(
      'chapter 10 SDK skills ' +
        port[0] +
        ' limits invocations to accepted user text even when a hook suggests a slash',
      projectDeadline(port),
      async (t) => {
        const setup = async (root, p) => {
          const suffix = (await lifecycleProject('UserPromptSubmit')(root, p)).slice(patchTools.length);
          const file = join(root, 'judge.mjs');
          await writeFile(file, (await readFile(file, 'utf8')).replace("hint('advice: test')", "hint('/build')"));
          await putSkill(
            root,
            'project/.dsh/skills/build.md',
            skillDoc('build', 'build locally', 'body-only', { 'disable-model-invocation': true })
          );
          await putSkill(root, 'project/.dsh/skills/lint.md', skillDoc('lint', 'check', 'lint-body'));
          return skillPatch() + suffix;
        };
        await withProject(t, port, setup, async ({ sdk, events, requests, shutdown }) => {
          await sendHookPrompt(sdk, 'verify');
          const first = events()
            .filter((e) => e.type === 'user/message')
            .map((e) => e.data);
          assert.equal(first.find((m) => m.source.kind === 'hooks-claude-code').content[0].text, '/build');
          assert.ok(!JSON.stringify(requests[0].body).includes('body-only'));
          await sendHookPrompt(sdk, '/build');
          await shutdown();
          assert.deepEqual(
            skillMessages(events()).map((m) => m.source.kind),
            ['skill-catalog', 'skill-invocation']
          );
          assert.ok(JSON.stringify(requests[1].body).includes('body-only'));
        });
      }
    );
  }
  for (const port of projectPorts) {
    test(
      'chapter 10 SDK skills ' +
        port[0] +
        ' runs the course patch through the real SDK with a skill created by the model',
      projectDeadline(port),
      async (t) => {
        const fixture = await readFile(new URL('../examples/skills.patch.yml', import.meta.url), 'utf8');
        await withProject(t, port, fixture, async ({ sdk, events, requests, batch, shutdown }) => {
          const path = '.dsh/skills/money/SKILL.md';
          const [created] = await batch([
            projectWrite('new', path, skillDoc('money', 'integer cents', 'round only once')),
          ]);
          assert.ok(!created.message.isError);
          assert.ok(!JSON.stringify(requests[0].body).includes('<available_skills>'));
          assert.deepEqual(
            catalogEntries(events()).map((s) => s.entries),
            [[{ name: 'money', description: 'integer cents' }]]
          );
          await sendHookPrompt(sdk, '/money');
          const [changed] = await batch([
            projectEdit('retire', path, 'name: "money"', 'name: "money"\ndisable-model-invocation: yes'),
          ]);
          assert.ok(!changed.message.isError);
          const [disabled] = await batch([modelSkill('no', 'money')]);
          await shutdown();
          assert.equal(disabled.error?.code, 'SKILL_NOT_MODEL_INVOCABLE');
          assert.deepEqual(catalogEntries(events()).at(-1), {
            kind: 'skill-catalog',
            form: 'catalog',
            update: true,
            entries: [],
          });
          assert.equal(skillMessages(events()).filter((m) => m.source.kind === 'skill-invocation').length, 1);
        });
      }
    );
    test(
      'chapter 10 SDK skills ' + port[0] + ' publishes unknown availability even if no other root contains a skill',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          async (root) => {
            await symlink('missing', join(root, 'missing'));
            return skillPatch({
              watch: false,
              includeDefaultRoots: false,
              customSkillDirs: [join(root, 'missing')],
            });
          },
          async ({ root, sdk, events, requests, shutdown }) => {
            await sendHookPrompt(sdk, 'first');
            await sendHookPrompt(sdk, 'retry');
            await unlink(join(root, 'missing'));
            await sendHookPrompt(sdk, 'now');
            await shutdown();
            assert.deepEqual(catalogEntries(events()), [
              { kind: 'skill-catalog', form: 'catalog', entries: [], incomplete: true },
              { kind: 'skill-catalog', form: 'catalog', entries: [], update: true },
            ]);
            assert.ok(JSON.stringify(requests[0].body).includes('No skills could be confirmed'));
            assert.ok(JSON.stringify(requests[2].body).includes('No skills are currently available'));
          }
        );
      }
    );
  }

  for (const port of commandHookPorts) {
    test(
      'chapter 10 SDK skills ' +
        port[0] +
        ' invalidates discovery at the write even when PostToolUse blocks the receipt',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          async (root, p) => {
            const suffix = (await postToolProject(root, p)).slice(patchTools.length);
            return skillPatch({ watch: false }) + suffix;
          },
          async ({ events, workspace, batch, shutdown }) => {
            const file = '.dsh/skills/review.md';
            const body = skillDoc('review', 'review changes', 'show the diff');
            const [blocked] = await batch([projectWrite('join', file, body)]);
            await shutdown();
            assert.equal(blocked.error?.code, 'HOOK_BLOCKED');
            assert.equal(await readFile(join(workspace, file), 'utf8'), body);
            assert.deepEqual(
              catalogEntries(events()).map((c) => c.entries.map((e) => e.name)),
              [['review']]
            );
          }
        );
      }
    );
  }

  // The status-only switch is a course restriction, not a native profile.
  for (const port of ports)
    test(
      'chapter 10 SDK skills ' +
        port[0] +
        ' suppresses both model guidance and direct loading for a hidden course tool',
      deadline,
      async (t) => {
        const files = { 'project/.dsh/skills/x.md': skillDoc('x', 'hidden summary', 'hidden body') };
        await withProject(
          t,
          port,
          withSkills(files),
          async ({ sdk, events, requests, shutdown }) => {
            await sendHookPrompt(sdk, '/x');
            await shutdown();
            assert.ok(!requests[0].body.tools.some((x) => x.name === 'skill'));
            assert.equal(skillMessages(events()).length, 0);
            assert.ok(!JSON.stringify(requests[0].body).includes('hidden body'));
          },
          { toolProfile: 'status-only' }
        );
      }
    );
}
