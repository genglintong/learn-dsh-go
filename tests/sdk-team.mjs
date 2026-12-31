import assert from 'node:assert/strict';
import test from 'node:test';
import { readFile, writeFile } from 'node:fs/promises';

const teamPatch = await readFile(new URL('../examples/team.patch.yml', import.meta.url), 'utf8');
export function registerTeamContracts({
  controlCall,
  controlResult,
  spawnPorts,
  projectDeadline,
  withControlTree,
  currentInput,
  messagesToolCalls,
  controlSpawn,
  messagesAnswer,
  controlScope,
  leadSettlements,
  v4LogFor,
  readV4Rows,
  controlAnswered,
  deliverControl,
  deadline,
}) {
  // A root session owns the durable shared task board. Children may contend for the same revision.

  const teamCall = (id, op, input) => controlCall(id, 'team_task_' + op, input);
  const newTask = (id = 'new', extra = {}) =>
    teamCall(id, 'create', { subject: 'Fix price', description: 'Prove Total(3) = 21', ...extra });
  const updateTask = (id, action, expected_revision, extra = {}) =>
    teamCall(id, 'update', { task_id: 'task-1', expected_revision, action, ...extra });
  const teamEvents = (tree, id) => tree.events(id).filter((e) => e.type === 'team/task');
  const teamMode = (tree) =>
    tree
      .events()
      .filter((e) => e.type === 'team/mode')
      .map((e) => e.data);
  const teamText = (tree, id, agent) =>
    controlResult(tree.results(agent).find((e) => e.data.message.toolCallId === id));
  const teamResult = (tree, id, agent) => JSON.parse(teamText(tree, id, agent));
  for (const port of spawnPorts) {
    test(
      'chapter 10 SDK team ' + port[0] + ' only one child can claim the same revision of the shared task',
      projectDeadline(port),
      async (t) => {
        const barrier = Promise.withResolvers();
        const entrants = new Set();
        try {
          await withControlTree(
            t,
            port,
            async (body, res) => {
              const input = currentInput(body);
              if (input.hasText('start-team')) return messagesToolCalls(res, [newTask()]);
              if (input.hasResult('new'))
                return messagesToolCalls(res, [controlSpawn('alex', 'claim-alex'), controlSpawn('bo', 'claim-bo')]);
              const who = ['alex', 'bo'].find((x) => input.hasText('claim-' + x));
              if (who) {
                entrants.add(who);
                if (entrants.size === 2) barrier.resolve();
                await barrier.promise;
                return messagesToolCalls(res, [updateTask('take-' + who, 'claim', 1)]);
              }
              if (input.hasText('review-work'))
                return messagesToolCalls(res, [teamCall('check', 'get', { task_id: 'task-1' })]);
              return messagesAnswer(res, 'ack');
            },
            async (tree, { requests, config }) => {
              await tree.prompt('start-team');
              await tree.wait();
              assert.equal(entrants.size, 2);
              await tree.prompt('review-work');
              await tree.wait();
              await tree.shutdown();
              assert.deepEqual(teamMode(tree), [{ enabled: true }]);
              assert.equal(tree.lifecycle('started').length, 2);
              const ids = tree.lifecycle('started').map((x) => x.childSessionId);
              const views = teamEvents(tree);
              assert.deepEqual(
                views.map((e) => [e.data.version, e.data.teamId, e.data.task.status, e.data.task.revision]),
                [
                  [2, controlScope.sessionId, 'pending', 1],
                  [2, controlScope.sessionId, 'in_progress', 2],
                ]
              );
              assert.equal(teamEvents(tree, ids[0]).length + teamEvents(tree, ids[1]).length, 0);
              assert.ok(ids.includes(views[1].data.task.ownerId));
              assert.ok(entrants.has(views[1].data.task.ownerName));
              const results = ids
                .flatMap((id) => tree.results(id))
                .filter((e) => e.data.message.toolCallId.startsWith('take-'));
              assert.equal(results.length, 2);
              assert.equal(results.filter((e) => e.data.error?.code === 'TEAM_TASK_STALE_REVISION').length, 1);
              const latest = teamResult(tree, 'check');
              assert.equal(latest.owner, views[1].data.task.ownerName);
              assert.equal(latest.revision, 2);
              assert.equal(latest.ready, false);
              assert.equal(leadSettlements(tree).length, 2);
              const file = await v4LogFor(config.DSH_HOME, controlScope.sessionId);
              const rows = await readV4Rows(file);
              assert.deepEqual(
                rows.filter((e) => e.type === 'team/task'),
                views
              );
              for (const r of requests)
                assert.equal(r.body.tools.filter((t) => t.name.startsWith('team_task_')).length, 4);
            },
            teamPatch
          );
        } finally {
          barrier.resolve();
        }
      }
    );
  }

  const taskFault = (tree, id, agent) =>
    tree.results(agent).find((e) => e.data.message.toolCallId === id)?.data.error?.code;
  const taskList = (id, opts = {}) => teamCall(id, 'list', opts);
  const taskGet = (id, task_id = 'task-1') => teamCall(id, 'get', { task_id });
  const teamScript = (steps) => (body, res) => {
    const input = currentInput(body);
    for (const [message, calls] of Object.entries(steps))
      if (input.hasText(message)) return messagesToolCalls(res, calls);
    return messagesAnswer(res, 'board-ack');
  };
  const turn = async (tree, message) => {
    await tree.prompt(message);
    await tree.wait();
  };
  const teamConfig = (value) => teamPatch.replace('defaultEnabled: true, maxTasks: 256', value);
  const compactTask = (extra = {}) => ({
    id: 'task-1',
    revision: 1,
    subject: 'Fix price',
    description: 'Prove Total(3) = 21',
    status: 'pending',
    blockedBy: [],
    writeScopes: [],
    ready: true,
    writeScopeWarnings: [],
    ...extra,
  });
  for (const port of spawnPorts) {
    const run = (title, steps, check, patch = teamPatch) =>
      test('chapter 10 SDK team ' + port[0] + ' ' + title, projectDeadline(port), (t) =>
        withControlTree(
          t,
          port,
          teamScript(steps),
          async (tree, state) => {
            for (const msg of Object.keys(steps)) await turn(tree, msg);
            await tree.shutdown();
            await check(tree, state);
          },
          patch
        )
      );
    run(
      'mounts only in enabled roots and records the mode before the first input',
      {
        start: [
          newTask('init', {
            subject: '  Fix price  ',
            description: ' Prove Total(3) = 21\n',
            write_scopes: ['./lib/', 'lib', 'src\\foo/'],
          }),
        ],
      },
      (tree, { requests }) => {
        const names = requests[0].body.tools.filter((t) => t.name.startsWith('team_task_'));
        assert.deepEqual(
          names.map((t) => t.name),
          ['team_task_create', 'team_task_get', 'team_task_list', 'team_task_update']
        );
        assert.deepEqual(names.at(-1).input_schema.required, ['task_id', 'expected_revision', 'action']);
        assert.deepEqual(names.at(-1).input_schema.properties.action.enum, [
          'claim',
          'release',
          'edit',
          'set_dependencies',
          'complete',
          'reopen',
          'reassign',
          'delete',
        ]);
        assert.equal(tree.events()[0].type, 'team/mode');
        const policy = tree.events().find((e) => e.type === 'system/message').data.message;
        const section = policy.source.sections.find((s) => s.name === 'team:policy');
        assert.equal(section.order, 600);
        assert.ok(policy.content[section.contentIndex].text.includes('Write-scope overlap is advisory'));
        const task = compactTask({ writeScopes: ['lib', 'src/foo'] });
        assert.deepEqual(teamResult(tree, 'init'), task);
        const result = controlAnswered(tree, 'init');
        assert.equal(controlResult(result), JSON.stringify(task));
        const [event] = teamEvents(tree);
        assert.ok(tree.events().find((e) => e.type === 'tool/call').seq < event.seq && event.seq < result.seq);
        assert.deepEqual(Object.keys(event.data.task).sort(), [
          'blockedBy',
          'description',
          'id',
          'revision',
          'status',
          'subject',
          'writeScopes',
        ]);
      }
    );
    run(
      'keeps mode off unless the creation policy enables it',
      { start: [controlCall('ls', 'list_agents')] },
      (tree, { requests }) => {
        assert.deepEqual(teamMode(tree), []);
        assert.ok(!requests[0].body.tools.some((t) => t.name.startsWith('team_task_')));
        assert.ok(
          !tree.events().some((e) => e.data.message?.source?.sections?.some((s) => s.name === 'team:policy'))
        );
      },
      teamConfig('maxTasks: 2')
    );
    run(
      'distinguishes pending ready running and deleted while assigning with compare-and-set',
      {
        a: [
          newTask(),
          updateTask('start', 'claim', 1),
          updateTask('stale', 'release', 1),
          updateTask('already', 'claim', 2),
          updateTask('edit', 'edit', 2, { subject: 'Adjusted', write_scopes: ['x'] }),
        ],
        b: [
          updateTask('drop', 'release', 3),
          updateTask('assign', 'reassign', 4, { owner: 'lead' }),
          updateTask('detach', 'reassign', 5),
          updateTask('resume', 'claim', 6),
          updateTask('done', 'complete', 7),
        ],
        c: [
          updateTask('repeat', 'complete', 8),
          updateTask('open', 'reopen', 8),
          updateTask('remove', 'delete', 9),
          updateTask('gone', 'claim', 10),
          taskGet('still'),
          taskList('none'),
          newTask('later'),
        ],
      },
      (tree) => {
        assert.deepEqual(
          teamEvents(tree).map((e) => e.data.task.revision),
          [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 1]
        );
        assert.equal(teamResult(tree, 'start').owner, 'lead');
        assert.equal(teamResult(tree, 'drop').owner, undefined);
        assert.equal(teamResult(tree, 'assign').owner, 'lead');
        assert.equal(teamResult(tree, 'detach').ready, true);
        assert.equal(teamResult(tree, 'done').status, 'completed');
        assert.equal(teamResult(tree, 'done').owner, 'lead');
        assert.equal(teamResult(tree, 'open').owner, undefined);
        assert.equal(teamResult(tree, 'still').status, 'deleted');
        assert.deepEqual(teamResult(tree, 'none'), { tasks: [] });
        assert.equal(teamResult(tree, 'later').id, 'task-2');
        assert.deepEqual(
          ['stale', 'already', 'repeat', 'gone'].map((id) => taskFault(tree, id)),
          ['TEAM_TASK_STALE_REVISION', 'TEAM_TASK_BLOCKED', 'TEAM_TASK_INVALID_TRANSITION', 'TEAM_TASK_DELETED']
        );
        assert.equal(teamText(tree, 'stale'), 'Error: stale team task "task-1" revision 1; current revision is 2');
      }
    );
    const second = (id, action, n, extra = {}) => updateTask(id, action, n, { task_id: 'task-2', ...extra });
    run(
      'rejects cycles and derives blockers without mutating dependents',
      {
        plan: [
          newTask(),
          newTask('b', { blocked_by: ['task-1'] }),
          newTask('c', { blocked_by: ['task-2'] }),
          updateTask('loop', 'set_dependencies', 1, { blocked_by: ['task-3'] }),
          updateTask('self', 'set_dependencies', 1, { blocked_by: ['task-1'] }),
        ],
        blocked: [
          second('take-b', 'claim', 1),
          second('delegate-b', 'reassign', 1, { owner: 'lead' }),
          updateTask('remove', 'delete', 1),
          second('dup', 'set_dependencies', 1, { blocked_by: ['task-1', 'task-1'] }),
          taskGet('no-task', 'task-88'),
        ],
        unlock: [
          updateTask('own', 'claim', 1),
          updateTask('finish', 'complete', 2),
          taskGet('check-b', 'task-2'),
          second('work-b', 'claim', 1),
          second('clear', 'set_dependencies', 2, { blocked_by: [] }),
          updateTask('delete', 'delete', 3),
        ],
      },
      (tree) => {
        assert.equal(teamResult(tree, 'b').ready, false);
        assert.equal(teamResult(tree, 'check-b').ready, true);
        assert.equal(teamResult(tree, 'check-b').revision, 1);
        assert.equal(teamResult(tree, 'work-b').status, 'in_progress');
        assert.deepEqual(teamResult(tree, 'clear').blockedBy, []);
        assert.equal(teamResult(tree, 'delete').status, 'deleted');
        assert.deepEqual(
          ['loop', 'self', 'take-b', 'delegate-b', 'remove', 'dup', 'no-task'].map((id) => taskFault(tree, id)),
          [
            'TEAM_TASK_DEPENDENCY_CYCLE',
            'TEAM_TASK_DEPENDENCY_CYCLE',
            'TEAM_TASK_BLOCKED',
            'TEAM_TASK_BLOCKED',
            'TEAM_TASK_HAS_DEPENDENTS',
            'TEAM_INVALID_ARGUMENT',
            'TEAM_TASK_NOT_FOUND',
          ]
        );
        assert.equal(teamText(tree, 'loop'), 'Error: task dependency cycle includes "task-1"');
      }
    );
    run(
      'computes path-boundary warnings and filtered pagination from live rows',
      {
        setup: [
          newTask('a', { write_scopes: ['./lib//'] }),
          updateTask('work', 'claim', 1),
          newTask('b', { write_scopes: ['lib/price.go'] }),
          newTask('c', { write_scopes: ['library'] }),
          newTask('d', { write_scopes: ['lib', 'lib/deep'] }),
        ],
        review: [
          taskList('first', { ready: true, limit: 2 }),
          taskList('last', { ready: true, limit: 2, cursor: 2 }),
          taskList('none', { cursor: 8 }),
          taskList('mine', { owner: 'lead' }),
          taskList('taken', { unowned: false }),
          taskList('todo', { unowned: true, status: 'pending' }),
        ],
        overlap: [
          second('also', 'claim', 1),
          taskGet('warn'),
          updateTask('done', 'complete', 2),
          taskGet('after', 'task-2'),
          taskList('closed', { status: 'completed' }),
        ],
      },
      (tree) => {
        assert.deepEqual(teamResult(tree, 'b').writeScopeWarnings, ['write scopes overlap with task-1']);
        assert.deepEqual(teamResult(tree, 'c').writeScopeWarnings, []);
        assert.deepEqual(teamResult(tree, 'd').writeScopeWarnings, ['write scopes overlap with task-1']);
        assert.equal(teamResult(tree, 'first').nextCursor, 2);
        assert.equal(teamResult(tree, 'last').nextCursor, undefined);
        assert.deepEqual(
          teamResult(tree, 'last').tasks.map((t) => t.id),
          ['task-4']
        );
        assert.deepEqual(teamResult(tree, 'none'), { tasks: [] });
        assert.deepEqual(teamResult(tree, 'mine'), teamResult(tree, 'taken'));
        assert.equal(teamResult(tree, 'mine').tasks.length, 1);
        assert.equal(teamResult(tree, 'todo').tasks.length, 3);
        assert.deepEqual(teamResult(tree, 'warn').writeScopeWarnings, ['write scopes overlap with task-2']);
        assert.deepEqual(teamResult(tree, 'after').writeScopeWarnings, []);
        assert.equal(teamResult(tree, 'closed').tasks.length, 1);
      }
    );
    run(
      'bounds live capacity and trims text in UTF-16 units',
      {
        limits: [
          newTask('empty', { subject: '\t' }),
          newTask('large', { subject: '🍐'.repeat(101) }),
          newTask('max', { subject: '🍐'.repeat(100) }),
          newTask('over'),
          updateTask('gone', 'delete', 1),
          newTask('next'),
        ],
      },
      (tree) => {
        assert.equal(teamText(tree, 'empty'), 'Error: subject must be non-empty');
        assert.equal(teamText(tree, 'large'), 'Error: subject exceeds 200 characters');
        assert.equal(teamResult(tree, 'max').subject.length, 200);
        assert.equal(taskFault(tree, 'over'), 'TEAM_TASK_LIMIT');
        assert.equal(teamResult(tree, 'next').id, 'task-2');
      },
      teamConfig('maxTasks: 1, defaultEnabled: true')
    );
    run(
      'refuses unsafe scopes and invalid graph edges before allocating an id',
      {
        invalid: [
          ...['..', '../dir', 'a//b', '/lib', 'C:\\dir', '././x', ''].map((s, i) =>
            newTask('path' + i, { write_scopes: [s] })
          ),
          newTask('absent', { blocked_by: ['task-7'] }),
        ],
        okay: [
          newTask('normal'),
          updateTask('no-edit', 'edit', 1),
          updateTask('no-deps', 'set_dependencies', 1),
          updateTask('rename', 'edit', 1, { write_scopes: [] }),
        ],
      },
      (tree) => {
        for (let i = 0; i < 7; i++) assert.equal(taskFault(tree, 'path' + i), 'TEAM_INVALID_WRITE_SCOPE');
        assert.equal(taskFault(tree, 'absent'), 'TEAM_TASK_NOT_FOUND');
        assert.equal(teamResult(tree, 'normal').id, 'task-1');
        assert.equal(taskFault(tree, 'no-edit'), 'TEAM_INVALID_ARGUMENT');
        assert.equal(taskFault(tree, 'no-deps'), 'TEAM_INVALID_ARGUMENT');
        assert.deepEqual(
          teamEvents(tree).map((e) => e.data.task.id),
          ['task-1', 'task-1']
        );
      }
    );
    run(
      'rejects bad schemas and inconsistent filters without persisting tool input',
      {
        invalid: [
          teamCall('missing', 'create', { unexpected: 1 }),
          taskGet('bad', 3),
          taskList('filter', { status: 'deleted' }),
          taskList('limit', { limit: 101 }),
          taskList('cur', { cursor: -1 }),
          taskList('both', { owner: 'lead', unowned: false }),
          taskList('unknown', { owner: 'absent' }),
        ],
        errors: [
          taskList('more', { cursor: 1.1, ready: 1 }),
          updateTask('no', 'unknown', 1),
          newTask('shape', { write_scopes: [1] }),
          updateTask('rev', 'complete', '2'),
        ],
      },
      (tree) => {
        assert.deepEqual(teamEvents(tree), []);
        assert.deepEqual(teamResult(tree, 'unknown'), { tasks: [] });
        for (const id of ['missing', 'bad', 'filter', 'limit', 'cur', 'both', 'more', 'no', 'shape', 'rev'])
          assert.equal(taskFault(tree, id), 'INVALID_ARGS');
        assert.equal(
          teamText(tree, 'limit'),
          'Error: invalid arguments: limit must be an integer from 1 through 100'
        );
        assert.equal(
          teamText(tree, 'missing'),
          'Error: invalid arguments: missing required property "subject"; missing required property "description"'
        );
        assert.equal(
          teamText(tree, 'more'),
          'Error: invalid arguments: "ready" must be a boolean; "cursor" must be an integer'
        );
      }
    );
  }

  for (const port of spawnPorts) {
    test(
      'chapter 10 SDK team ' +
        port[0] +
        ' assigns dormant children without waking them and enforces member authority',
      projectDeadline(port),
      async (t) => {
        const steps = {
          roster: [newTask(), controlSpawn('price', 'start-price'), controlSpawn('stock', 'start-stock')],
          assign: [
            updateTask('miss', 'reassign', 1, { owner: 'absent' }),
            updateTask('hand', 'reassign', 1, { owner: 'price' }),
            taskList('price-only', { owner: 'price' }),
          ],
          nonowner: [deliverControl('poke-stock', 'stock', 'try-mutate')],
          'try-mutate': [
            updateTask('edit-other', 'edit', 2, { subject: 'cannot' }),
            updateTask('claim-other', 'claim', 2),
            updateTask('reassign-other', 'reassign', 2, { owner: 'stock' }),
          ],
          owner: [deliverControl('poke-price', 'price', 'finish-owned')],
          'finish-owned': [updateTask('mine', 'complete', 2)],
          review: [taskGet('record')],
        };
        await withControlTree(
          t,
          port,
          teamScript(steps),
          async (tree, { config }) => {
            await turn(tree, 'roster');
            assert.equal(tree.lifecycle('started').length, 2);
            const ids = Object.fromEntries(
              tree
                .events()
                .filter((e) => e.type === 'subagent/catalog')
                .map((e) => [e.data.name, e.data.childId])
            );
            await turn(tree, 'assign');
            assert.equal(taskFault(tree, 'miss'), 'TEAM_MEMBER_NOT_FOUND');
            assert.equal(teamResult(tree, 'hand').owner, 'price');
            assert.equal(teamResult(tree, 'price-only').tasks.length, 1);
            assert.equal(tree.lifecycle('started').length, 2);
            assert.equal(leadSettlements(tree).length, 2);
            await turn(tree, 'nonowner');
            assert.deepEqual(
              ['edit-other', 'claim-other', 'reassign-other'].map((id) => taskFault(tree, id, ids.stock)),
              ['TEAM_TASK_UNAUTHORIZED', 'TEAM_TASK_ALREADY_CLAIMED', 'TEAM_LEAD_REQUIRED']
            );
            await turn(tree, 'owner');
            await turn(tree, 'review');
            await tree.shutdown();
            assert.equal(teamResult(tree, 'mine', ids.price).status, 'completed');
            assert.equal(teamResult(tree, 'record').owner, 'price');
            assert.equal(teamEvents(tree).at(-1).data.task.ownerId, ids.price);
            for (const id of Object.values(ids)) {
              const rows = await readV4Rows(await v4LogFor(config.DSH_HOME, id));
              assert.ok(!rows.some((e) => e.type?.startsWith('team/')));
              const identity = rows
                .find((e) => e.type === 'user/message' && e.data.source.kind === 'runtime-context')
                .data.source.sections.at(-1);
              assert.ok(!identity.text.includes('When you finish, use send_message'));
            }
          },
          teamPatch
        );
      }
    );
    test(
      'chapter 10 SDK team ' + port[0] + ' reads inherited messages but directs forked writes to the live root',
      projectDeadline(port),
      async (t) => {
        const steps = {
          begin: [newTask()],
          branch: [
            controlCall('delegate', 'subagent_fork', {
              name: 'check',
              description: 'check board',
              prompt: 'read-board',
            }),
          ],
          'read-board': [taskGet('check'), updateTask('accept', 'claim', 1)],
        };
        await withControlTree(
          t,
          port,
          teamScript(steps),
          async (tree, { config }) => {
            await turn(tree, 'begin');
            await turn(tree, 'branch');
            await tree.shutdown();
            const id = tree.lifecycle('started')[0].childSessionId;
            assert.equal(teamResult(tree, 'check', id).ready, true);
            assert.equal(teamResult(tree, 'accept', id).owner, 'check');
            assert.equal(teamEvents(tree).length, 2);
            const disk = await readV4Rows(await v4LogFor(config.DSH_HOME, id));
            const end = disk.findIndex((e) => e.type === 'session/end-seed');
            assert.ok(end > 0);
            assert.equal(disk.slice(0, end).filter((e) => e.type === 'team/task').length, 1);
            assert.ok(!disk.slice(end).some((e) => e.type.startsWith('team/')));
          },
          teamPatch
        );
      }
    );
    test(
      'chapter 10 SDK team ' + port[0] + ' keeps disabled history off on resume',
      projectDeadline(port),
      async (t) => {
        let initial = true;
        await withControlTree(
          t,
          port,
          teamScript({
            before: [controlCall('live', 'list_agents')],
            after: [controlCall('again', 'list_agents')],
          }),
          async (tree, { open, requests }) => {
            await turn(tree, 'before');
            await tree.shutdown();
            await tree.sdk.close();
            initial = false;
            const next = await open();
            try {
              await next.resume();
              await turn(next, 'after');
              await next.shutdown();
              assert.ok(requests.every((r) => !r.body.tools.some((t) => t.name === 'team_task_list')));
              assert.deepEqual(teamMode(next), []);
            } finally {
              await next.sdk.close();
            }
          },
          () => (initial ? teamConfig('defaultEnabled: false') : teamPatch)
        );
      }
    );
  }
  for (const writer of spawnPorts)
    for (const reader of spawnPorts) {
      const compressed = writer[0] === 'TypeScript' && reader[0] === 'Go';
      test(
        'chapter 10 SDK team ' +
          writer[0] +
          ' → ' +
          reader[0] +
          ' resumes an enabled board even when the new default is off' +
          (compressed ? ' zstd' : ''),
        [writer, reader].some((p) => p[0] === 'Original') ? { timeout: 20000 } : deadline,
        async (t) => {
          let initial = true;
          const steps = {
            save: [newTask(), updateTask('first', 'claim', 1), newTask('next', { blocked_by: ['task-1'] })],
            recover: [
              taskGet('old'),
              updateTask('stale', 'release', 1),
              updateTask('finish', 'complete', 2),
              taskList('available', { ready: true }),
              newTask('again'),
            ],
          };
          await withControlTree(
            t,
            writer,
            teamScript(steps),
            async (tree, { open }) => {
              await turn(tree, 'save');
              await tree.shutdown();
              await tree.sdk.close();
              initial = false;
              const next = await open(reader);
              try {
                await next.resume();
                await turn(next, 'recover');
                await next.shutdown();
                assert.deepEqual(teamMode(next), []);
                assert.deepEqual(
                  teamResult(next, 'old'),
                  compactTask({ revision: 2, owner: 'lead', status: 'in_progress', ready: false })
                );
                assert.equal(taskFault(next, 'stale'), 'TEAM_TASK_STALE_REVISION');
                assert.equal(teamResult(next, 'finish').revision, 3);
                assert.deepEqual(
                  teamResult(next, 'available').tasks.map((t) => t.id),
                  ['task-2']
                );
                assert.equal(teamResult(next, 'again').id, 'task-3');
                assert.equal(teamEvents(next).length, 2);
              } finally {
                await next.sdk.close();
              }
            },
            () =>
              (initial ? teamPatch : teamConfig('defaultEnabled: false')) +
              (compressed ? '- id: sessions\n  config: {root: CONTROL_SESSION_PATH, compression: zstd}\n' : '')
          );
        }
      );
    }

  for (const port of spawnPorts)
    for (const kind of ['legacy', 'missing', 'disabled', 'foreign']) {
      test(
        'chapter 10 SDK team ' + port[0] + ' projects a ' + kind + ' persisted board safely before new mutations',
        projectDeadline(port),
        async (t) => {
          const steps = {
            seed: [newTask(), updateTask('start', 'claim', 1)],
            inspect: [taskList('rows'), newTask('add')],
          };
          await withControlTree(
            t,
            port,
            (body, res) => {
              if (currentInput(body).hasText('inspect') && kind === 'disabled')
                return messagesAnswer(res, 'closed');
              return teamScript(steps)(body, res);
            },
            async (tree, { open, config, requests }) => {
              await turn(tree, 'seed');
              await tree.shutdown();
              await tree.sdk.close();
              const file = await v4LogFor(config.DSH_HOME, controlScope.sessionId);
              const rows = await readV4Rows(file);
              const mode = rows.find((e) => e.type === 'team/mode');
              const tasks = rows.filter((e) => e.type === 'team/task');
              if (kind === 'legacy') {
                mode.type = 'session/end-seed';
                mode.data = {};
              }
              if (kind === 'missing') tasks[1].data.task.revision = 4;
              if (kind === 'disabled') mode.data.enabled = false;
              if (kind === 'foreign') for (const task of tasks) task.data.teamId = 'not-this-tree';
              await writeFile(file, rows.map((r) => JSON.stringify(r)).join('\n') + '\n');
              const other = await open();
              try {
                await other.resume();
                await turn(other, 'inspect');
                await other.shutdown();
                assert.equal(teamMode(other).length, 0);
                if (kind === 'disabled') {
                  assert.ok(!requests.at(-1).body.tools.some((t) => t.name === 'team_task_list'));
                } else if (kind === 'missing') {
                  assert.equal(taskFault(other, 'rows'), 'TEAM_STATE_CORRUPT');
                  assert.equal(taskFault(other, 'add'), 'TEAM_STATE_CORRUPT');
                  assert.equal(teamEvents(other).length, 0);
                } else {
                  assert.deepEqual(
                    teamResult(other, 'rows').tasks.map((t) => t.owner),
                    kind === 'legacy' ? ['lead'] : []
                  );
                  assert.equal(teamResult(other, 'add').id, kind === 'legacy' ? 'task-2' : 'task-1');
                }
              } finally {
                await other.sdk.close();
              }
            },
            teamPatch
          );
        }
      );
    }

  for (const port of spawnPorts) {
    test(
      'chapter 10 SDK team ' +
        port[0] +
        ' does not turn inherited mode and tasks into authority for an independent branch',
      projectDeadline(port),
      async (t) => {
        await withControlTree(
          t,
          port,
          teamScript({ write: [newTask()] }),
          async (tree, { open, requests, config }) => {
            await turn(tree, 'write');
            await tree.shutdown();
            await tree.sdk.close();
            const path = await v4LogFor(config.DSH_HOME, controlScope.sessionId);
            const [header, ...rows] = await readV4Rows(path);
            header.isSeeded = true;
            for (const row of rows) if (row.type === 'team/task') row.data.teamId = 'former-root';
            rows.push({ seq: rows.length, time: Date.now(), type: 'session/end-seed', data: { inherited: true } });
            await writeFile(path, [header, ...rows].map((x) => JSON.stringify(x)).join('\n') + '\n');
            const next = await open();
            try {
              await next.resume();
              await turn(next, 'independent');
              await next.shutdown();
              assert.deepEqual(teamMode(next), []);
              assert.ok(!requests.at(-1).body.tools.some((x) => x.name.startsWith('team_task_')));
            } finally {
              await next.sdk.close();
            }
          },
          teamPatch
        );
      }
    );
  }
}
