import assert from 'node:assert/strict';
import test from 'node:test';
import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

const todoPatch = await readFile(new URL('../examples/todo.patch.yml', import.meta.url), 'utf8');
export function registerTodoContracts({
  projectPorts,
  ports,
  commandHookPorts,
  patchTools,
  lifecycleProject,
  withProject,
  projectDeadline,
  deadline,
  projectCall,
  projectRead,
  projectText,
  sendHookPrompt,
  nativeCompactionPrompt,
  commandQuery,
}) {
  // Todo lists record accepted writes; repeated-call detection has a different lifetime.
  const todoHead =
    '<system-reminder>\nAn open task list has remained unchanged while the work continued. Reconcile it with actual progress before proceeding when the list is still useful. Invoke `todo_write` with `todos` set to the entire replacement array: move finished work to `completed` as soon as it finishes, mark work currently underway `in_progress`, and leave later work `pending`. Rebuild the array when its items no longer match the task. If tracking adds no value, clear the recorded list with `todos: []`. Keep this maintenance note out of the response to the user.\n\nCurrent todo list:';
  const todoOmission =
    '[todo items outside this excerpt omitted; rebuild or clear the list instead of guessing their contents]';
  const todoRender = (...lines) => [todoHead, ...lines, '</system-reminder>'].join('\n');
  const todoGentle =
    'You are repeating the exact same tool call with identical arguments. Carefully analyze the previous result before calling again: if the task is not complete, try a different approach or different arguments instead of repeating the call.';
  const todoDetail = (name, n, args) =>
    'Repeated tool call detected:\n- tool: ' +
    name +
    '\n- consecutive_calls: ' +
    n +
    '\n- arguments: ' +
    args +
    '\nThe repeated calls are not making progress. Do not call this tool with these exact arguments again. Inspect the latest result and choose a different action, different arguments, or finish the task if enough evidence has been gathered.';

  const todoCall = (id, todos) => projectCall(id, 'todo_write', { todos });
  const task = (content, status = 'pending') => ({ content, status });
  const todoUpdates = (events) => events.filter((e) => e.type === 'todo/write').map((e) => e.data.todos);
  const todoNotices = (events, kind = 'todo-reminder') =>
    events.filter((e) => e.type === 'user/message' && e.data.source?.kind === kind).map((e) => e.data);
  for (const port of projectPorts) {
    test(
      'chapter 10 SDK todo ' + port[0] + ' replaces the whole list, trims before counting, accepts an empty list',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, todoPatch, async ({ events, batch, requests, shutdown }) => {
          const [a, b, c] = await batch([
            todoCall('one', [task('  locate  ', 'in_progress'), task('inspect'), task('fix', 'completed')]),
            todoCall('two', [task('test')]),
            todoCall('three', []),
          ]);
          await shutdown();
          assert.deepEqual(todoUpdates(events()), [
            [task('locate', 'in_progress'), task('inspect'), task('fix', 'completed')],
            [task('test')],
            [],
          ]);
          assert.deepEqual([a, b, c].map(projectText), [
            'Updated todo list: 1 pending, 1 in progress, 1 completed.',
            'Updated todo list: 1 pending, 0 in progress, 0 completed.',
            'Updated todo list: 0 pending, 0 in progress, 0 completed.',
          ]);
          assert.ok(requests[0].body.tools.some((p) => p.name === 'todo_write'));
        });
      }
    );
    test(
      'chapter 10 SDK todo ' + port[0] + ' warns on the second and third canonical call without stopping execution',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, todoPatch, async ({ events, invoke, requests, workspace, shutdown }) => {
          await writeFile(join(workspace, 'test.go'), 'yes\n');
          const hits = await invoke([
            projectRead('a', 'test.go', { offset: 1 }),
            projectCall('b', 'read', { offset: 1, file_path: 'test.go' }),
            projectRead('c', 'test.go', { offset: 1 }),
          ]);
          await shutdown();
          assert.equal(hits.length, 3);
          const messages = todoNotices(events(), 'repeat-tool-reminder');
          assert.deepEqual(
            messages.map((m) => m.source),
            [2, 3].map((count) => ({ kind: 'repeat-tool-reminder', form: 'notice', summary: 'read × ' + count }))
          );
          const expected = [todoGentle, todoDetail('read', 3, '{"file_path":"test.go","… (+10 more chars)')];
          assert.deepEqual(
            messages.map((m) => m.content[0].text),
            expected
          );
          const last = requests.at(-1).body.messages.at(-1).content;
          assert.deepEqual(
            last.map((b) => b.type),
            ['tool_result', 'tool_result', 'tool_result', 'text', 'text']
          );
          assert.deepEqual(
            last.slice(-2).map((b) => b.text),
            expected
          );
          const es = events(),
            firstInbox = es.findIndex(
              (e) =>
                e.type === 'agent/inbox/spliced' && e.data.inserted?.[0]?.source?.kind === 'repeat-tool-reminder'
            );
          assert.ok(
            firstInbox > es.findLastIndex((e) => e.type === 'tool/result') &&
              firstInbox < es.findIndex((e) => e.type === 'step/end')
          );
        });
      }
    );
  }

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK todo ' + port[0] + ' rejects invalid snapshots without writing a partial event',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, todoPatch, async ({ events, batch, shutdown }) => {
          const failures = await batch([
            todoCall('dupe', [task(' x '), task('x')]),
            todoCall('empty', [task(' \n\t')]),
            todoCall('many', [task('A', 'in_progress'), task('B', 'in_progress')]),
            todoCall('status', [task('A', 'done')]),
            todoCall('missing', [{ status: 'pending' }]),
            todoCall('extra', [{ ...task('A'), id: 99 }]),
            todoCall('wrong', 'hello'),
            todoCall('null', [null]),
            todoCall('number', [task(12)]),
            projectCall('absent', 'todo_write', {}),
          ]);
          await shutdown();
          assert.deepEqual(todoUpdates(events()), []);
          assert.ok(failures.every((f) => f.error?.code === 'INVALID_ARGS' && f.error.name === 'ToolArgsError'));
          assert.deepEqual(
            failures.map(projectText),
            [
              'todos[1].content duplicates "x"',
              'todos[0].content must be a non-empty string',
              'at most one task may be in_progress (got 2)',
              '"todos[0].status" must be one of ["pending","in_progress","completed"]',
              'missing required property "todos[0].content"',
              '"todos[0].id" is not a declared property (additionalProperties: false)',
              '"todos" must be an array',
              '"todos[0]" must be an object',
              '"todos[0].content" must be a string',
              'missing required property "todos"',
            ].map((x) => 'Error: invalid arguments: ' + x)
          );
        });
      }
    );
    test(
      'chapter 10 SDK todo ' + port[0] + ' keeps the reminder clock when a new user clears the visible list',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, todoPatch, async ({ events, batch, invoke, requests, workspace, shutdown }) => {
          await writeFile(join(workspace, 'a'), 'X');
          await batch([todoCall('plan', [task('go', 'completed'), task(' x '), task('test', 'in_progress')])]);
          await invoke([projectRead('read1', 'a')]);
          await shutdown();
          const text = todoRender('1. [completed] "go"', '2. [pending] "x"', '3. [in_progress] "test"');
          assert.deepEqual(
            todoNotices(events()).map((n) => n.source),
            [{ kind: 'todo-reminder', form: 'snapshot', sections: [{ name: 'todo-reminder', text }] }]
          );
          assert.equal(requests.at(-1).body.messages.at(-1).content.at(-1).text, text);
          assert.ok(
            !requests.slice(0, -1).some((r) => r.body.messages.at(-1).content.some((b) => b.text === text))
          );
        });
      }
    );
  }

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK todo ' +
        port[0] +
        ' accepts parallel work only when configured and shows the matching input schema',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          todoPatch.replace('allowParallelInProgress: false', 'allowParallelInProgress: true'),
          async ({ batch, requests, events, shutdown }) => {
            const items = [task('A', 'in_progress'), task('B', 'in_progress')];
            await batch([todoCall('ok', items)]);
            await shutdown();
            assert.deepEqual(todoUpdates(events()), [items]);
            const definition = requests[0].body.tools.find((t) => t.name === 'todo_write');
            assert.match(definition.description, /several only when work runs in parallel/);
            assert.deepEqual(definition.input_schema.required, ['todos']);
            const schema = definition.input_schema.properties.todos.items;
            assert.deepEqual(schema.required, ['content', 'status']);
            assert.equal(schema.additionalProperties, false);
            assert.deepEqual(schema.properties.status.enum, ['pending', 'in_progress', 'completed']);
            const order = events().map((e) => e.type);
            assert.ok(
              order.indexOf('tool/call') < order.indexOf('todo/write') &&
                order.indexOf('todo/write') < order.indexOf('tool/result')
            );
          }
        );
      }
    );
    test(
      'chapter 10 SDK todo ' +
        port[0] +
        ' counts assistant messages across tool batches and resets only on its snapshot or a new write',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          todoPatch,
          async ({ workspace, invoke, requests, events, shutdown }) => {
            await writeFile(join(workspace, 'f'), 'X');
            const plan = todoCall('plan', [task('todo')]);
            const read = (n) => projectRead('f' + n, 'f');
            await invoke([[plan], [read(1), read(2), read(3)], [read(4)], [read(5)], [read(6)]]);
            const text = todoRender('1. [pending] "todo"');
            const visible = () =>
              requests
                .map((r, i) => (r.body.messages.at(-1).content.some((b) => b.text === text) ? i + 1 : 0))
                .filter(Boolean);
            assert.deepEqual(visible(), [4, 6]);
            assert.deepEqual(
              todoNotices(events(), 'repeat-tool-reminder').map((m) => m.source.summary),
              ['read × 2', 'read × 3']
            );
            await invoke([[todoCall('complete', [task('todo', 'completed')])], [read(7)], [read(8)]]);
            await invoke([[todoCall('open', [task('go')])], [todoCall('clear', [])], [read(9)], [read(10)]]);
            await shutdown();
            assert.equal(todoNotices(events()).length, 2);
            assert.deepEqual(visible(), [4, 6]);
          },
          { modelSteps: 6 }
        );
      }
    );
    test(
      'chapter 10 SDK todo ' +
        port[0] +
        ' clips whole lines around unfinished work in UTF-16 units, resetting on identical replacement',
      projectDeadline(port),
      async (t) => {
        const lines = ['2. [completed] "ok"', '3. [pending] "🚙"', '4. [pending] "next"'];
        const excerpt = todoRender(...lines, todoOmission);
        const patch = todoPatch.replace('1024', String(excerpt.length));
        await withProject(
          t,
          port,
          patch,
          async ({ workspace, invoke, events, requests, shutdown }) => {
            await writeFile(join(workspace, 'f'), 'abc');
            const items = [
              task('omitted '.repeat(18), 'completed'),
              task('ok', 'completed'),
              task('🚙'),
              task('next'),
              task('a'.repeat(103)),
            ];
            await invoke([
              [todoCall('one', items)],
              [projectRead('a', 'f')],
              [todoCall('two', items)],
              [projectRead('b', 'f')],
              [projectRead('c', 'f', { offset: 1 })],
            ]);
            assert.equal(requests.length, 6);
            assert.equal(requests.at(-1).body.messages.at(-1).content.at(-1).text, excerpt);
            assert.deepEqual(
              todoNotices(events()).map((m) => m.content[0].text),
              [excerpt]
            );
            await invoke([
              [todoCall('too-long', [task('a'.repeat(1024))])],
              [projectRead('d', 'f')],
              [projectRead('e', 'f', { offset: 1 })],
            ]);
            await shutdown();
            assert.deepEqual(
              todoNotices(events()).map((m) => m.content[0].text),
              [excerpt, todoRender(todoOmission)]
            );
          },
          { modelSteps: 6 }
        );
      }
    );
    test(
      'chapter 10 SDK todo ' +
        port[0] +
        ' ignores bookkeeping for repeats and restarts a chain on a successful named result, not an error',
      projectDeadline(port),
      async (t) => {
        const patch = todoPatch.replace(
          'exclude: [todo_write]',
          'include: ["r*"]\n        exclude: ["todo_*"]\n        restartCountAfter: ["todo_*"]'
        );
        await withProject(t, port, patch, async ({ events, invoke, workspace, shutdown }) => {
          const read = (id) => projectRead(id, 'f');
          await writeFile(join(workspace, 'f'), 'ok');
          await invoke([read('a'), todoCall('invalid', [task(' ')]), read('b'), todoCall('yes', []), read('c')]);
          await invoke([read('d')]);
          await invoke([read('e'), read('f')], 'other');
          await shutdown();
          assert.deepEqual(
            todoNotices(events(), 'repeat-tool-reminder').map((m) => m.source.summary),
            ['read × 2']
          );
          assert.deepEqual(
            todoNotices(events('other'), 'repeat-tool-reminder').map((m) => m.source.summary),
            ['read × 2']
          );
        });
      }
    );
    test(
      'chapter 10 SDK todo ' + port[0] + ' compares full arguments before abbreviating them and counts failures',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          todoPatch
            .replace('thresholds: [2, 3]', 'thresholds: [4, 2]')
            .replace('argumentsPreviewChars: 24', 'argumentsPreviewChars: 6'),
          async ({ events, invoke, shutdown }) => {
            const read = (id, file = 'missing.go') => projectRead(id, file);
            const results = await invoke([
              read('1'),
              read('2', 'missing.txt'),
              read('3'),
              todoCall('x', []),
              read('4'),
              read('5'),
              read('6'),
              read('7'),
            ]);
            await shutdown();
            assert.equal(results.filter((r) => r.error?.code === 'FS_NOT_FOUND').length, 7);
            const args = JSON.stringify({ file_path: 'missing.go' });
            assert.deepEqual(
              todoNotices(events(), 'repeat-tool-reminder').map((m) => m.content[0].text),
              [todoGentle, todoDetail('read', 4, args.slice(0, 6) + '… (+' + (args.length - 6) + ' more chars)')]
            );
          }
        );
      }
    );
  }
  for (const writer of projectPorts)
    for (const reader of projectPorts) {
      test(
        'chapter 10 SDK todo ' +
          writer[0] +
          ' → ' +
          reader[0] +
          ' replays task writes and reminders while repeated calls start fresh',
        writer[0] === 'Original' || reader[0] === 'Original' ? { timeout: 20000 } : deadline,
        async (t) => {
          await withProject(
            t,
            writer,
            todoPatch,
            async ({ workspace, invoke, events, shutdown, open, requests }) => {
              await writeFile(join(workspace, 'a'), 'X');
              await invoke([
                [todoCall('plan', [task('verify')])],
                [projectRead('once', 'a'), projectRead('twice', 'a')],
              ]);
              await shutdown();
              assert.equal(todoNotices(events(), 'repeat-tool-reminder').length, 1);
              assert.equal(todoNotices(events()).length, 0);
              const latest = requests.length;
              const next = await open(reader);
              try {
                await next.resume();
                await next.invoke([projectRead('again', 'a')]);
                const reminder = todoRender('1. [pending] "verify"');
                const seen = requests[latest].body.messages
                  .at(-1)
                  .content.filter((b) => b.type === 'text')
                  .map((b) => b.text);
                assert.ok(seen.includes(reminder));
                assert.ok(
                  requests[latest].body.messages
                    .slice(0, -1)
                    .some((m) => m.content.some((b) => b.text === todoGentle))
                );
                assert.equal(
                  requests
                    .at(-1)
                    .body.messages.at(-1)
                    .content.filter((b) => b.type === 'text' && b.text.includes('Repeated tool')).length,
                  0
                );
                await next.shutdown();
              } finally {
                await next.sdk.close();
              }
            }
          );
        }
      );
    }

  const todoClockOff = todoPatch.split('        reminder:')[0];
  const todoOnlyRepeat =
    todoPatch.slice(0, todoPatch.indexOf('    - id: tool-todo')) +
    todoPatch.slice(todoPatch.indexOf('    - id: repeat-tool-reminder'));
  for (const port of projectPorts) {
    test(
      'chapter 10 SDK todo ' + port[0] + ' defaults to no scheduler and keeps the repeat plugin independent',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, todoClockOff, async ({ events, invoke, shutdown, requests, open }) => {
          await invoke([
            [todoCall('one', [task('a')])],
            [projectRead('x', 'missing'), projectRead('y', 'missing')],
          ]);
          await invoke([projectRead('z', 'missing')]);
          assert.equal(todoNotices(events()).length, 0);
          assert.equal(todoNotices(events(), 'repeat-tool-reminder').length, 0);
          await shutdown();
          const next = await open(port, todoOnlyRepeat);
          try {
            await next.resume();
            await next.invoke([projectRead('after1', 'missing'), projectRead('after2', 'missing')]);
            await next.shutdown();
            assert.equal(todoNotices(next.events(), 'repeat-tool-reminder').length, 1);
            assert.ok(!requests.at(-1).body.tools.some((t) => t.name === 'todo_write'));
          } finally {
            await next.sdk.close();
          }
        });
      }
    );
    test(
      'chapter 10 SDK todo ' +
        port[0] +
        ' recovers the unfinished list from events even when the visible prompt was compacted',
      projectDeadline(port),
      async (t) => {
        const extra =
          '- insert:\n    - id: commands\n      name: "@deepseek-ai/dsh-commands"\n    - id: command-compact\n      name: "@deepseek-ai/dsh-command-compact"\n';
        await withProject(
          t,
          port,
          todoPatch.replace('intervalSteps: 2', 'intervalSteps: 3') + extra,
          async ({ invoke, requests, sdk, events, shutdown, open }) => {
            await invoke([todoCall('one', [task('finish')])]);
            await sendHookPrompt(sdk, nativeCompactionPrompt);
            await sendHookPrompt(sdk, 'keep');
            assert.equal(todoNotices(events()).length, 0);
            assert.equal((await commandQuery(sdk, 'files', '/compact')).execution.result.kind, 'success');
            await shutdown();
            const next = await open();
            try {
              await next.resume();
              await sendHookPrompt(next.sdk, 'new step');
              await next.shutdown();
              assert.deepEqual(
                todoNotices(next.events()).map((m) => m.content[0].text),
                [todoRender('1. [pending] "finish"')]
              );
              assert.ok(
                requests
                  .at(-1)
                  .body.messages.at(-1)
                  .content.some((b) => b.text === todoRender('1. [pending] "finish"'))
              );
            } finally {
              await next.sdk.close();
            }
          }
        );
      }
    );
    test(
      'chapter 10 SDK todo ' + port[0] + ' orders both kinds of reminders after a tool batch in one request',
      projectDeadline(port),
      async (t) => {
        await withProject(
          t,
          port,
          todoPatch.replace('intervalSteps: 2', 'intervalSteps: 1'),
          async ({ invoke, requests, events, shutdown }) => {
            await invoke([[todoCall('one', [task('finish')])], [projectRead('a', 'aa'), projectRead('b', 'aa')]]);
            const tail = requests.at(-1).body.messages.at(-1).content;
            await shutdown();
            assert.deepEqual(
              tail.map((b) => b.type),
              ['tool_result', 'tool_result', 'text', 'text']
            );
            assert.deepEqual(
              tail.slice(-2).map((b) => b.text),
              [todoGentle, todoRender('1. [pending] "finish"')]
            );
            assert.deepEqual(
              events()
                .filter((e) => e.type === 'user/message')
                .slice(-2)
                .map((e) => e.data.source.kind),
              ['repeat-tool-reminder', 'todo-reminder']
            );
          }
        );
      }
    );
  }
  for (const port of commandHookPorts) {
    test(
      'chapter 10 SDK todo ' + port[0] + ' preserves the completed write if its post-tool receipt is rejected',
      projectDeadline(port),
      async (t) => {
        const patch = async (root, port) => {
          const hooks = await lifecycleProject('PostToolUse')(root, port);
          await writeFile(
            join(root, 'judge.mjs'),
            "process.stdout.write(JSON.stringify({decision:'block', reason:'rejected after write'}))\n"
          );
          return todoPatch.replace('intervalSteps: 2', 'intervalSteps: 1') + hooks.slice(patchTools.length);
        };
        await withProject(t, port, patch, async ({ invoke, events, shutdown }) => {
          const [result] = await invoke([todoCall('one', [task('kept')])]);
          assert.equal(result.error?.code, 'HOOK_BLOCKED');
          await invoke([projectRead('next', 'missing')]);
          await shutdown();
          assert.deepEqual(todoUpdates(events()), [[task('kept')]]);
          assert.deepEqual(
            todoNotices(events()).map((m) => m.content[0].text),
            [todoRender('1. [pending] "kept"'), todoRender('1. [pending] "kept"')]
          );
        });
      }
    );
  }
  for (const port of ports) {
    test(
      'chapter 10 SDK todo ' +
        port[0] +
        ' hides the tool under the restricted course profile and disables its reminder',
      deadline,
      async (t) => {
        await withProject(
          t,
          port,
          todoPatch,
          async ({ invoke, requests, events, shutdown }) => {
            await invoke([todoCall('one', [task('denied')])]);
            await shutdown();
            assert.ok(!requests[0].body.tools?.some((t) => t.name === 'todo_write'));
            assert.equal(todoUpdates(events()).length, 0);
            assert.equal(todoNotices(events()).length, 0);
          },
          { toolProfile: 'status-only' }
        );
      }
    );
  }

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK todo ' +
        port[0] +
        ' aggregates schema errors before domain checks and compares nested objects but preserves array order',
      projectDeadline(port),
      async (t) => {
        const patch = todoPatch.replace('exclude: [todo_write]', 'include: ["todo_*"]');
        await withProject(t, port, patch, async ({ events, batch, shutdown }) => {
          const values = [{ status: 'done', more: 1 }, task(3)];
          const a = task('a'),
            b = task('b');
          const results = await batch([
            todoCall('a', values),
            todoCall('b', values),
            todoCall('c', [{ extra: null, status: 2, content: 3 }]),
            todoCall('d', [{ content: 42 }]),
            todoCall('e', [a, b]),
            todoCall('f', [{ status: 'pending', content: 'a' }, b]),
            todoCall('g', [b, a]),
            projectCall('h', 'todo_write', { todos: [], ignored: 3 }),
          ]);
          await shutdown();
          const combined =
            'missing required property "todos[0].content"; "todos[0].status" must be one of ["pending","in_progress","completed"]; "todos[0].more" is not a declared property (additionalProperties: false); "todos[1].content" must be a string';
          assert.deepEqual(
            results.slice(0, 4).map(projectText),
            [
              combined,
              combined,
              '"todos[0].content" must be a string; "todos[0].status" must be a string; "todos[0].extra" is not a declared property (additionalProperties: false)',
              'missing required property "todos[0].status"; "todos[0].content" must be a string',
            ].map((s) => 'Error: invalid arguments: ' + s)
          );
          assert.deepEqual(todoUpdates(events()), [[a, b], [a, b], [b, a], []]);
          assert.deepEqual(
            todoNotices(events(), 'repeat-tool-reminder').map((m) => m.source.summary),
            ['todo_write × 2', 'todo_write × 2']
          );
        });
      }
    );
  }

  for (const port of projectPorts) {
    test(
      'chapter 10 SDK todo ' +
        port[0] +
        ' separates two reminder clocks over seven model requests and a process restart',
      projectDeadline(port),
      async (t) => {
        await withProject(t, port, todoPatch, async ({ invoke, requests, workspace, shutdown, open }) => {
          const read = (id) => [projectRead(id, 'price.go')];
          await writeFile(join(workspace, 'price.go'), 'X\n');
          await invoke([[todoCall('plan', [task(' check ')])], read('a'), read('b')]);
          await shutdown();
          const next = await open();
          try {
            await next.resume();
            await next.invoke([read('c'), read('d')]);
            await next.shutdown();
          } finally {
            await next.sdk.close();
          }
          const steps = requests.map((r) =>
            r.body.messages
              .at(-1)
              .content.flatMap((b) =>
                b.type === 'tool_result'
                  ? [b.tool_use_id]
                  : b.text === todoGentle
                    ? ['repeat']
                    : b.text === todoRender('1. [pending] "check"')
                      ? ['todo']
                      : []
              )
          );
          assert.deepEqual(steps, [
            [],
            ['plan'],
            ['a'],
            ['b', 'repeat', 'todo'],
            [],
            ['c', 'todo'],
            ['d', 'repeat'],
          ]);
        });
      }
    );
  }
}
