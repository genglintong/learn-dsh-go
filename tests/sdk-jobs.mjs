import assert from 'node:assert/strict';
import test from 'node:test';
import { existsSync } from 'node:fs';
import { readFile, mkdir, realpath, writeFile, stat } from 'node:fs/promises';
import { join, dirname } from 'node:path';

const jobPatch = await readFile(new URL('../examples/jobs.patch.yml', import.meta.url), 'utf8');
export function registerJobContracts({
  projectPorts,
  projectDeadline,
  withProject,
  projectCall,
  projectText,
  commandQuery,
}) {
  // Independent commands and owner-scoped background jobs.
  if (process.platform === 'win32') return;
  const shellCall = (id, command, options = {}) =>
    projectCall(id, 'bash', { description: 'check price', command, ...options });
  for (const port of projectPorts) {
    test(
      'chapter 10 SDK jobs ' +
        port[0] +
        ' launches a separate shell for each foreground call and exposes only its own jobs',
      projectDeadline(port),
      (t) =>
        withProject(t, port, jobPatch, async ({ requests, batch, shutdown }) => {
          const [a, b, c, d, e] = await batch([
            shellCall('a', 'export DSH_COURSE_TEST=price; printf first'),
            shellCall('b', 'printf "%s" "${DSH_COURSE_TEST-unset}"'),
            shellCall('c', 'printf price; printf fee >&2; exit 4'),
            projectCall('d', 'job_list', {}),
            projectCall('e', 'job_output', { job_id: 'missing' }),
          ]);
          assert.deepEqual(
            requests[0].body.tools.map((t) => t.name),
            ['bash', 'job_kill', 'job_list', 'job_output', 'read_image']
          );
          assert.deepEqual([a, b, c, d, e].map(projectText), [
            'first',
            'unset',
            'price\n[stderr]\nfee\n[exit code: 4]',
            '(no background jobs)',
            'Error: unknown job missing',
          ]);
          assert.equal(e.error.code, 'JOB_NOT_FOUND');
          await shutdown();
        })
    );
  }

  const jobAction = (id, name, job_id, fields = {}) => projectCall(id, 'job_' + name, { job_id, ...fields });
  const jobShellID = (o) => {
    const id = projectText(o).match(/bash-[a-f0-9]{16}/)?.[0];
    assert.ok(id, 'expected background id');
    return id;
  };
  const jobChanges = (events) =>
    events()
      .filter((e) => e.type === 'job/registered' || e.type === 'job/settled')
      .map((e) => ({ type: e.type, ...e.data }));
  const jobNotes = (events) =>
    events()
      .filter((e) => e.type === 'agent/inbox/spliced')
      .flatMap((e) => e.data.inserted ?? [])
      .filter((m) => m.source?.kind === 'tool-jobs');
  async function awaitJob(t, test) {
    while (!test()) {
      t.signal.throwIfAborted();
      await new Promise((r) => setTimeout(r, 15));
    }
  }
  const releaseLoop = 'while [ ! -f release ]; do sleep 0.03; done';
  for (const port of projectPorts) {
    const run = (title, check, patch = jobPatch) =>
      test('chapter 10 SDK jobs ' + port[0] + ' ' + title, projectDeadline(port), (t) =>
        withProject(t, port, patch, (x) => check(x, t))
      );
    run(
      'records foreground lifecycle but keeps settled attached work off the public list',
      async ({ workspace, batch, events, requests, shutdown }) => {
        await mkdir(join(workspace, 'lib'));
        const [x, y, z, l] = await batch([
          shellCall('x', 'pwd', { workdir: 'lib' }),
          shellCall('y', 'false'),
          shellCall('z', 'printf "price\\n"; printf "err\\n" >&2'),
          projectCall('l', 'job_list', {}),
        ]);
        assert.equal(await realpath(projectText(x).trim()), await realpath(join(workspace, 'lib')));
        assert.equal(await realpath(x.meta.cwd), await realpath(join(workspace, 'lib')));
        assert.equal(projectText(y), '(no output)\n[exit code: 1]');
        assert.equal(y.message.isError, false);
        assert.equal(projectText(z), 'price\n[stderr]\nerr\n');
        assert.equal(projectText(l), '(no background jobs)');
        const rows = jobChanges(events);
        assert.deepEqual(
          rows.map((e) => [e.type, e.owner, e.toolCall?.callId, e.toolCall?.rootCallId, e.status]),
          ['x', 'y', 'z'].flatMap((id) => [
            ['job/registered', 'files', id, id, undefined],
            ['job/settled', 'files', id, id, 'completed'],
          ])
        );
        for (let i = 0; i < rows.length; i += 2) {
          assert.match(rows[i].jobId, /^bash-[0-9a-f]{16}$/);
          assert.equal(rows[i + 1].jobId, rows[i].jobId);
          assert.ok(rows[i].startedAt > 0 && rows[i + 1].finishedAt >= rows[i].startedAt);
          assert.equal(rows[i + 1].producerReported, true);
          assert.equal(rows[i + 1].cause, 'producer');
        }
        assert.deepEqual(
          rows.filter((x) => x.detail).map((x) => x.detail),
          ['exit code: 0', 'exit code: 1', 'exit code: 0']
        );
        assert.equal(jobNotes(events).length, 0);
        const sys = events().find((e) => e.type === 'system/message').data.message;
        assert.deepEqual(
          sys.source.sections
            .filter((s) => s.name === 'tool:jobs' || s.name === 'tool:bash')
            .map((s) => [s.name, s.order]),
          [
            ['tool:bash', 1000],
            ['tool:jobs', 1600],
          ]
        );
        assert.match(requests[0].body.system, /Track every background job id/);
        await shutdown();
      }
    );
    run(
      'retains one incremental cursor and refuses to leak or kill a foreign process',
      async ({ workspace, invoke, events, shutdown }, t) => {
        const cmd = 'printf price; : > ready; ' + releaseLoop + '; printf end; printf fee >&2; exit 3';
        const [s] = await invoke([shellCall('s', cmd, { run_in_background: true })]);
        const id = jobShellID(s);
        assert.equal(projectText(s), 'started background job ' + id);
        const [l, b, c] = await invoke(
          [projectCall('l', 'job_list', {}), jobAction('b', 'output', id), jobAction('c', 'kill', id)],
          'other'
        );
        assert.equal(projectText(l), '(no background jobs)');
        for (const r of [b, c]) {
          assert.equal(r.error?.code, 'JOB_FOREIGN_SESSION');
          assert.equal(projectText(r), 'Error: job ' + id + ' belongs to another session');
        }
        await awaitJob(t, () => existsSync(join(workspace, 'ready')));
        const [early, again, list] = await invoke([
          jobAction('r', 'output', id, { wait: true, timeout_ms: 75 }),
          jobAction('rr', 'output', id),
          projectCall('list', 'job_list', {}),
        ]);
        assert.equal(projectText(early), 'price\n[status: running]');
        assert.equal(projectText(again), '(no new output)\n[status: running]');
        assert.equal(projectText(list), id + ' [bash] running — ' + cmd);
        const wait = invoke([jobAction('final', 'output', id, { wait: true, timeout_ms: 5000 })]);
        await awaitJob(t, () => events().some((e) => e.type === 'tool/call' && e.data.callId === 'final'));
        await writeFile(join(workspace, 'release'), '');
        const [final] = await wait;
        assert.equal(projectText(final), 'end\n[stderr]\nfee\n[status: completed, exit code: 3]');
        const [tail, k] = await invoke([jobAction('tail', 'output', id), jobAction('kill', 'kill', id)]);
        assert.equal(projectText(tail), '(no new output)\n[status: completed, exit code: 3]');
        assert.equal(projectText(k), 'job ' + id + ' had already finished [status: completed, exit code: 3]');
        assert.equal(jobChanges(events).length, 2);
        // tool/call can be published before the job waiter subscribes. A completion
        // won by that race must be removed by the direct read before the next step.
        assert.equal(
          events().filter((e) => e.type === 'user/message' && e.data.source?.kind === 'tool-jobs').length,
          0
        );
        const canceled = events().filter(
          (e) => e.type === 'agent/inbox/spliced' && e.data.target === 'next-step' && e.data.outcome === 'canceled'
        );
        assert.equal(canceled.length, jobNotes(events).length);
        assert.ok(canceled.length <= 1);
        await shutdown();
      },
      '- id: jobs\n  config: {pumpPollMs: 20}\n' + jobPatch
    );
    if (process.platform === 'darwin') for (const cooperative of [true, false]) run(
      'checks the process group after its leader exits ' + (cooperative ? 'cleanup' : 'deadline'),
      async ({ workspace, invoke, events, shutdown }, t) => {
        const file = name => join(workspace, name);
        // The worker closes both output pipes. EOF tells us the direct shell
        // has returned but says nothing about its worker's cleanup handler.
        const worker = [
          cooperative ? "trap 'printf started > signal; sleep 0.15; printf done > cleanup; exit 0' TERM" : "trap '' TERM",
          'printf ready > ready',
          'for i in {1..180}; do [ ! -e release ] || exit 0; sleep 0.05; done',
          'printf timeout > expired',
        ].join('; ');
        const command = '( ' + worker + ' ) </dev/null >/dev/null 2>&1 & child=$!; echo "$child" > worker; wait "$child"';
        try {
          const [started] = await invoke([shellCall('start', command, { run_in_background: true })]);
          const id = jobShellID(started);
          await awaitJob(t, () => existsSync(file('ready')) && existsSync(file('worker')));
          const pid = Number(await readFile(file('worker'), 'utf8'));
          assert.ok(Number.isSafeInteger(pid) && pid > 1);
          const alive = () => {
            try { process.kill(pid, 0); return true; }
            catch (e) { if (e.code === 'ESRCH') return false; throw e; }
          };
          assert.equal(alive(), true);
          const [k, end] = await invoke([
            jobAction('stop', 'kill', id, { reason: 'end-of-shift' }),
            jobAction('summary', 'output', id, { wait: true, timeout_ms: 4000 }),
          ]);
          assert.equal(projectText(k), 'requested cancellation of job ' + id);
          assert.match(projectText(end), /\[status: killed, signal: SIG(?:TERM|KILL); end-of-shift\]$/);
          await awaitJob(t, () => !alive());
          assert.equal(existsSync(file('expired')), false, 'worker escaped the group deadline');
          assert.equal(existsSync(file('cleanup')), cooperative, 'worker must get its own cleanup interval');
          assert.deepEqual(jobChanges(events).map(e => [e.type, e.cause]), [
            ['job/registered', undefined], ['job/settled', 'kill'],
          ]);
          await shutdown();
          assert.equal(alive(), false);
        } finally {
          await writeFile(file('release'), '');
        }
      },
      jobPatch.replace('timeoutMs: 60000', 'timeoutMs: 60000, graceMs: 650'),
    );
    run(
      'promotes an existing command once and cancels its child process group',
      async ({ workspace, invoke, events, shutdown }, t) => {
        const [s] = await invoke([
          shellCall('live', 'printf head; : > ready; ' + releaseLoop + '; : > escaped', { timeoutMs: 110 }),
        ]);
        const id = jobShellID(s);
        assert.ok(projectText(s).endsWith('[still running after 110ms; moved to background job ' + id + ']'));
        await awaitJob(t, () => existsSync(join(workspace, 'ready')));
        const [k, tail] = await invoke([
          jobAction('k', 'kill', id, { reason: 'done' }),
          jobAction('tail', 'output', id, { wait: true, timeout_ms: 3000 }),
        ]);
        assert.equal(projectText(k), 'requested cancellation of job ' + id);
        assert.match(projectText(tail), /\[status: killed, signal: SIG(?:TERM|KILL); done\]$/);
        assert.equal([s, tail].map(projectText).join('').match(/head/g)?.length, 1);
        const rows = jobChanges(events);
        assert.deepEqual(
          rows.map((x) => x.jobId),
          [id, id]
        );
        assert.equal(rows[1].cause, 'kill');
        assert.equal(jobNotes(events).length, 0);
        await writeFile(join(workspace, 'release'), '');
        await shutdown();
        assert.equal(existsSync(join(workspace, 'escaped')), false);
      }
    );
    test(
      'chapter 10 SDK jobs ' + port[0] + ' quiet completion during a reply adds a step to the same turn',
      projectDeadline(port),
      (t) => {
        let complete;
        return withProject(
          t,
          port,
          jobPatch,
          async ({ workspace, invoke, events, requests, shutdown }) => {
            complete = async () => {
              // Withhold the second reply until the completion is visibly queued.
              await writeFile(join(workspace, 'release'), '');
              await awaitJob(t, () => jobNotes(events).length === 1);
            };
            const [s] = await invoke([shellCall('s', releaseLoop + '; printf price', { run_in_background: true })]);
            assert.ok(jobShellID(s));
            assert.equal(requests.length, 3);
            const count = (type) => events().filter((e) => e.type === type).length;
            assert.equal(count('turn/start'), 1);
            assert.equal(count('turn/end'), 1);
            assert.equal(count('step/start'), 3);
            assert.equal(
              events().filter((e) => e.type === 'user/message' && e.data.source?.kind === 'tool-jobs').length,
              1
            );
            assert.equal(jobNotes(events).length, 1);
            await shutdown();
          },
          {
            beforeProjectAnswer: async (input) => {
              if (input.hasResult('s') && complete) {
                const finish = complete;
                complete = undefined;
                await finish();
              }
            },
          }
        );
      }
    );

    for (const inline of [true, false]) {
      run(
        'quiet completion ' + (inline ? 'delivers a short delta once' : 'leaves larger text for a later read'),
        async ({ workspace, events, requests, invoke, shutdown }, t) => {
          const [s] = await invoke([shellCall('s', releaseLoop + '; printf price', { run_in_background: true })]);
          // session/wait has acknowledged idle. Completion must not start a turn.
          assert.equal(events().filter((e) => e.type === 'turn/end').length, 1);
          await writeFile(join(workspace, 'release'), '');
          const id = jobShellID(s);
          await awaitJob(t, () => jobNotes(events).length === 1);
          const note = jobNotes(events)[0];
          assert.equal(note.source.form, 'notice');
          assert.match(note.content[0].text, /finished \[status: completed, exit code: 0\]/);
          assert.ok(
            note.content[0].text.endsWith(inline ? '. Output:\nprice' : '. Read its output with job_output.')
          );
          assert.equal(requests.length, 2);
          assert.equal(
            events().filter((e) => e.type === 'user/message' && e.data.source?.kind === 'tool-jobs').length,
            0
          );
          const [read] = await invoke([jobAction('r', 'output', id)]);
          assert.equal(
            projectText(read),
            (inline ? '(no new output)' : 'price') + '\n[status: completed, exit code: 0]'
          );
          assert.equal(
            events().filter((e) => e.type === 'user/message' && e.data.source?.kind === 'tool-jobs').length,
            1
          );
          await shutdown();
        },
        jobPatch.replace(
          'completionDelivery: quiet',
          'completionDelivery: quiet, inlineOutputBytes: ' + (inline ? 2048 : 2)
        )
      );
    }
    run(
      'disabling background keeps the deadline destructive and hides the flag',
      async ({ events, requests, invoke, shutdown }) => {
        const [x, y, z] = await invoke([
          shellCall('x', 'true', { run_in_background: true }),
          shellCall('y', 'sleep 3', { timeoutMs: 95 }),
          projectCall('z', 'job_list', {}),
        ]);
        assert.equal(x.error.code, 'INVALID_ARGS');
        assert.ok(
          !('run_in_background' in requests[0].body.tools.find((t) => t.name === 'bash').input_schema.properties)
        );
        assert.ok(projectText(y).includes('[timed out after 95ms]'));
        assert.equal(projectText(z), '(no background jobs)');
        assert.equal(jobNotes(events).length, 0);
        await shutdown();
      },
      jobPatch.replace('    - id: tool-jobs', '      config: {enableRunInBackground: false}\n    - id: tool-jobs')
    );
    run('validates controls before reserving a slot', async ({ invoke, events, shutdown }) => {
      const calls = [
        shellCall('n', ' '),
        shellCall('d', 'true', { description: ' ' }),
        shellCall('ms', 'true', { timeoutMs: 0 }),
        jobAction('j', 'output', ''),
        jobAction('q', 'output', 'x', { timeout_ms: 0 }),
        projectCall('p', 'bash', {}),
        shellCall('r', 'true', { justification: 'needs review' }),
      ];
      const out = await invoke(calls);
      assert.deepEqual(
        out.map((x) => x.error?.code),
        [...Array(6).fill('INVALID_ARGS'), 'SANDBOX_ESCALATION_INVALID_ARGUMENT']
      );
      assert.equal(jobChanges(events).length, 0);
      await shutdown();
    });
  }

  for (const port of projectPorts) {
    const run = (title, check, patch = jobPatch) =>
      test('chapter 10 SDK jobs ' + port[0] + ' ' + title, projectDeadline(port), (t) =>
        withProject(t, port, patch, (x) => check(x, t))
      );
    run(
      'keeps owner admission local and falls back to a deadline for foreground commands',
      async ({ invoke, events, shutdown }) => {
        const [one] = await invoke([shellCall('first', 'sleep 10', { run_in_background: true })]);
        const id = jobShellID(one);
        const [bad, ok, timeout] = await invoke([
          shellCall('extra', 'true', { run_in_background: true }),
          shellCall('plain', 'printf fallback'),
          shellCall('late', 'sleep 4', { timeoutMs: 125 }),
        ]);
        assert.equal(bad.error?.code, 'JOB_LIMIT_REACHED');
        assert.equal(projectText(ok), 'fallback');
        assert.match(projectText(timeout), /\[timed out after 125ms\]/);
        assert.equal(jobChanges(events).length, 1);
        const [second] = await invoke([shellCall('second', 'printf independent')], 'second');
        assert.equal(projectText(second), 'independent');
        assert.equal(jobChanges(() => events('second')).length, 2);
        await invoke([
          jobAction('stop', 'kill', id),
          jobAction('collect', 'output', id, { wait: true }),
          shellCall('retry', 'printf free'),
        ]);
        assert.deepEqual(
          jobChanges(events).map((r) => r.toolCall.callId),
          ['first', 'first', 'retry', 'retry']
        );
        await shutdown();
      },
      '- id: jobs\n  config: {maxConcurrentJobsPerOwner: 1}\n' + jobPatch
    );
    run(
      'consumes a short UTF-8 tail and reports loss without a broken character',
      async ({ invoke, events, shutdown }, t) => {
        const [s] = await invoke([shellCall('run', 'printf "123456789甲乙丙"', { run_in_background: true })]);
        const id = jobShellID(s);
        await awaitJob(t, () => jobNotes(events).length === 1);
        const [a, b] = await invoke([jobAction('r', 'output', id), jobAction('rr', 'output', id)]);
        assert.equal(
          projectText(a),
          '乙丙\n[some output was dropped from memory; full output: (unavailable)]\n[status: completed, exit code: 0]'
        );
        assert.equal(projectText(b), '(no new output)\n[status: completed, exit code: 0]');
        await shutdown();
      },
      '- id: jobs\n  config: {retainBytes: 8, settledRetainBytes: 2}\n' +
        jobPatch.replace('completionDelivery: quiet', 'completionDelivery: quiet, inlineOutputBytes: 0')
    );
    run(
      'wakes an idle session once and then spends the remaining notices quietly',
      async ({ workspace, events, requests, invoke, shutdown }, t) => {
        const first = releaseLoop + '; printf first';
        const next = releaseLoop.replace('release', 'second') + '; printf second';
        await invoke([
          shellCall('a', first, { run_in_background: true }),
          shellCall('b', next, { run_in_background: true }),
        ]);
        await writeFile(join(workspace, 'release'), '');
        await awaitJob(t, () => events().filter((e) => e.type === 'turn/end').length === 2);
        await writeFile(join(workspace, 'second'), '');
        await awaitJob(t, () => jobNotes(events).length === 2);
        const placements = events()
          .filter(
            (e) => e.type === 'agent/inbox/spliced' && e.data.inserted?.some((m) => m.source?.kind === 'tool-jobs')
          )
          .map((e) => e.data.target);
        assert.deepEqual(placements, ['next-turn', 'next-step']);
        assert.equal(requests.length, 3);
        await invoke([projectCall('ls', 'job_list', {})]);
        assert.equal(
          events().filter((e) => e.type === 'user/message' && e.data.source?.kind === 'tool-jobs').length,
          2
        );
        await shutdown();
      },
      jobPatch.replace('completionDelivery: quiet', 'completionDelivery: wakeup, maxConsecutiveWakes: 1')
    );
    run(
      'splits the deadline policy from explicit background support',
      async ({ events, requests, invoke, shutdown }) => {
        const [x, s] = await invoke([
          shellCall('early', 'sleep 3', { timeoutMs: 120 }),
          shellCall('s', 'sleep 8', { run_in_background: true }),
        ]);
        assert.match(projectText(x), /\[timed out after 120ms\]/);
        const schema = requests[0].body.tools.find((t) => t.name === 'bash').input_schema;
        assert.ok(schema.properties.run_in_background);
        assert.match(schema.properties.timeoutMs.description, /kills the command/);
        assert.deepEqual(
          jobChanges(events).map((e) => e.toolCall.callId),
          ['s']
        );
        const id = jobShellID(s);
        await invoke([jobAction('k', 'kill', id), jobAction('w', 'output', id, { wait: true })]);
        await shutdown();
      },
      jobPatch.replace('    - id: tool-jobs', '      config: {promoteOnTimeout: false}\n    - id: tool-jobs')
    );
    run(
      'scopes managed variables to a fresh command and rejects provider access',
      async ({ workspace, invoke, shutdown }) => {
        // Only boolean predicates pass the boundary, never the contents of variables.
        const [a, b, c] = await invoke([
          shellCall(
            'a',
            'test "$DSH_SHELL" = 1 && test -n "$DSH_HOME" && test -n "$DSH_SESSION_ID" && printf managed'
          ),
          shellCall('b', 'test -z "$DEEPSEEK_API_KEY" && printf isolated'),
          shellCall('c', 'true', { workdir: 'absent' }),
        ]);
        assert.equal(projectText(a), 'managed');
        if (port[0] !== 'Original') assert.equal(projectText(b), 'isolated');
        assert.equal(c.error?.code, 'SUBPROCESS_SPAWN_NOT_FOUND');
        assert.equal(c.message.isError, true);
        assert.ok(!projectText(c).includes(workspace));
        await shutdown();
      }
    );
    run(
      'omits the three control tools without the controller plugin',
      async ({ events, invoke, requests, shutdown }) => {
        const [a, b, c] = await invoke([
          shellCall('x', 'printf foreground'),
          shellCall('y', 'sleep 2', { run_in_background: true }),
          shellCall('z', 'sleep 2', { timeoutMs: 90 }),
        ]);
        assert.equal(projectText(a), 'foreground');
        const tools = requests[0].body.tools;
        assert.deepEqual(
          tools.map((t) => t.name),
          ['bash', 'read_image']
        );
        // sdk-minimal already loads the jobs registry. Registration explicitly
        // requires a controller even though the registry advertised the flag.
        assert.ok('run_in_background' in tools[0].input_schema.properties);
        assert.equal(b.error?.code, 'JOB_CONTROLLER_UNAVAILABLE');
        assert.ok(projectText(c).includes('[timed out after 90ms]'));
        assert.equal(jobChanges(events).length, 0);
        await shutdown();
      },
      jobPatch.slice(0, jobPatch.indexOf('    - id: tool-jobs'))
    );
  }
  for (const writer of projectPorts)
    for (const reader of projectPorts) {
      test(
        'chapter 10 SDK jobs ' +
          writer[0] +
          ' → ' +
          reader[0] +
          ' recovers delivered output but never reuses a stale process handle',
        projectDeadline(writer[0] === 'Original' ? writer : reader),
        (t) =>
          withProject(t, writer, jobPatch, async ({ invoke, events, requests, shutdown, open }) => {
            const [s] = await invoke([shellCall('run', 'printf settled', { run_in_background: true })]);
            const id = jobShellID(s);
            await awaitJob(t, () => jobNotes(events).length === 1);
            await invoke([projectCall('ls', 'job_list', {})]);
            await shutdown();
            const mark = requests.length;
            const next = await open(reader);
            try {
              await next.resume();
              const [list, dead] = await next.invoke([
                projectCall('list', 'job_list', {}),
                jobAction('stale', 'output', id),
              ]);
              assert.equal(projectText(list), '(no background jobs)');
              assert.equal(dead.error?.code, 'JOB_NOT_FOUND');
              const content = requests[mark].body.messages
                .flatMap((m) => m.content)
                .filter((x) => x.type === 'text' && x.text?.includes('Output:\nsettled'));
              assert.equal(content.length, 1);
              assert.equal(jobChanges(next.events).length, 0);
              await next.shutdown();
            } finally {
              await next.sdk.close();
            }
          })
      );
    }

  for (const port of projectPorts) {
    const run = (label, patch, fn) =>
      test('chapter 10 SDK jobs ' + port[0] + ' ' + label, projectDeadline(port), (t) =>
        withProject(t, port, patch, (ctx) => fn(ctx, t))
      );
    run(
      'drops complete older output chunks before clipping a single tail',
      '- id: jobs\n  config: {retainBytes: 8, settledRetainBytes: 2, pumpPollMs: 20}\n' +
        jobPatch.replace('completionDelivery: quiet', 'completionDelivery: quiet, inlineOutputBytes: 0'),
      async ({ events, invoke, shutdown, workspace }, t) => {
        const [start] = await invoke([
          shellCall('begin', 'printf 0123456789; : > ready; ' + releaseLoop + '; printf ABCDEF', {
            run_in_background: true,
          }),
        ]);
        const id = jobShellID(start);
        await awaitJob(t, () => existsSync(join(workspace, 'ready')));
        // Leave several pull intervals between writes so the producer can publish two chunks.
        await new Promise((resolve) => setTimeout(resolve, 220));
        await writeFile(join(workspace, 'release'), '');
        await awaitJob(t, () => jobNotes(events).length === 1);
        const [response] = await invoke([jobAction('r', 'output', id)]);
        assert.equal(
          projectText(response),
          'ABCDEF\n[some output was dropped from memory; full output: (unavailable)]\n[status: completed, exit code: 0]'
        );
        await shutdown();
      }
    );
    run(
      'holds output if the bytes fit but the entire notice does not',
      jobPatch.replace('completionDelivery: quiet', 'completionDelivery: quiet, inlineOutputBytes: 16'),
      async ({ events, invoke, shutdown }, t) => {
        const [start] = await invoke([shellCall('run', 'sleep .25; printf held', { run_in_background: true })]);
        const id = jobShellID(start);
        await awaitJob(t, () => jobNotes(events).length === 1);
        const [one, two] = await invoke([jobAction('r', 'output', id), jobAction('rr', 'output', id)]);
        assert.ok(jobNotes(events)[0].content[0].text.endsWith('Read its output with job_output.'));
        assert.equal(projectText(one), 'held\n[status: completed, exit code: 0]');
        assert.equal(projectText(two), '(no new output)\n[status: completed, exit code: 0]');
        await shutdown();
      }
    );
    run(
      'isolates the working directory and reaps a running group on shutdown',
      jobPatch,
      async ({ workspace, invoke, shutdown, events }, t) => {
        await mkdir(join(workspace, 'sub'));
        const [a, b] = await invoke([
          shellCall('one', 'cd sub; printf ok'),
          shellCall('two', 'printf alive > started; ' + releaseLoop + '; : > survived', {
            run_in_background: true,
          }),
        ]);
        assert.equal(projectText(a), 'ok');
        jobShellID(b);
        await awaitJob(t, () => existsSync(join(workspace, 'started')));
        await shutdown();
        await writeFile(join(workspace, 'release'), '');
        await new Promise((resolve) => setTimeout(resolve, 160));
        assert.ok(!existsSync(join(workspace, 'survived')));
        assert.equal(jobNotes(events).length, 0);
      }
    );
  }

  for (const port of projectPorts) {
    const run = (title, patch, check) =>
      test('chapter 10 SDK jobs ' + port[0] + ' ' + title, projectDeadline(port), (t) =>
        withProject(t, port, patch, (x) => check(x, t))
      );
    run(
      'releases a waiting read on user steering and leaves the job live',
      jobPatch +
        '    - id: commands\n      name: "@deepseek-ai/dsh-commands"\n    - id: user-questions\n      name: "@deepseek-ai/dsh-user-questions"\n    - id: plan-mode\n      name: "@deepseek-ai/dsh-plan-mode"\n      config: {section: "Use plan mode."}\n',
      async ({ invoke, sdk, events, workspace, shutdown }, t) => {
        const [s] = await invoke([shellCall('bg', releaseLoop + '; printf ready', { run_in_background: true })]);
        const id = jobShellID(s);
        const wait = invoke([jobAction('check', 'output', id, { wait: true, timeout_ms: 3000 })]);
        await awaitJob(t, () => events().some((e) => e.type === 'tool/call' && e.data.callId === 'check'));
        const answer = await commandQuery(sdk, 'files', '/plan Review current price');
        assert.equal(answer.kind, 'command');
        const [out] = await wait;
        assert.equal(projectText(out), '(no new output)\n[status: running, user steered]');
        assert.equal(jobChanges(events).length, 1);
        await writeFile(join(workspace, 'release'), '');
        await awaitJob(t, () => jobNotes(events).length === 1);
        assert.ok(jobNotes(events)[0].content[0].text.endsWith('Output:\nready'));
        await shutdown();
      }
    );
    run(
      'spills a complete stream privately and withdraws the path after spill overflow',
      jobPatch.replace('timeoutMs: 60000', 'maxOutputBytes: 7, maxSpillBytes: 22, graceMs: 100'),
      async ({ invoke, root, shutdown }) => {
        const [a, b] = await invoke([
          shellCall('one', 'printf 0123456789'),
          shellCall('two', 'printf 0123456789abcdef0123456789'),
        ]);
        const path = projectText(a).match(/^3456789\n\[output truncated; full output: (.+)\]$/)?.[1];
        assert.ok(path?.startsWith(root + '/'));
        assert.equal(await readFile(path, 'utf8'), '0123456789');
        assert.equal((await stat(path)).mode & 0o077, 0);
        assert.equal((await stat(dirname(path))).mode & 0o077, 0);
        assert.ok(dirname(path) !== root);
        assert.equal(projectText(b), '3456789\n[output truncated; full output: (unavailable)]');
        await shutdown();
      }
    );
    run(
      'keeps a surviving tail and spill location on a lossy job read',
      jobPatch
        .replace('timeoutMs: 60000', 'maxOutputBytes: 7, maxSpillBytes: 22')
        .replace('completionDelivery: quiet', 'completionDelivery: quiet, inlineOutputBytes: 0'),
      async ({ invoke, events, root, shutdown }, t) => {
        const [s] = await invoke([shellCall('one', 'printf 0123456789', { run_in_background: true })]);
        const id = jobShellID(s);
        await awaitJob(t, () => jobNotes(events).length);
        const [a, b] = await invoke([jobAction('read', 'output', id), jobAction('new', 'output', id)]);
        const path = projectText(a).match(
          /^3456789\n\[some output was dropped from memory; full output: (.+)\]\n\[status: completed, exit code: 0\]$/
        )?.[1];
        assert.ok(path?.startsWith(root + '/'));
        assert.equal(await readFile(path, 'utf8'), '0123456789');
        assert.equal(projectText(b), '(no new output)\n[status: completed, exit code: 0]');
        await shutdown();
      }
    );
  }
}
