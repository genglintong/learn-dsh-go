import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

const patch = await readFile(new URL('../examples/workflow.patch.yml', import.meta.url), 'utf8');
const tune = (engine = '', tool = '') =>
  patch
    .replace('config: {provider: spawn}', 'config: {provider: spawn' + (engine ? ', ' + engine : '') + '}')
    .replace("dsh-tool-workflow'", "dsh-tool-workflow'" + (tool ? '\n      config: {' + tool + '}' : ''));
const meta = { name: 'order', description: 'Calculate a synthetic order' };
const flow = (script, more = {}) => ({ meta, script, ...more });
const callsOf = (events) => events().filter((e) => e.type.startsWith('tool-workflow/'));
const eventsOf = (events, type) =>
  callsOf(events)
    .filter((e) => e.type === 'tool-workflow/' + type)
    .map((e) => e.data);
const text = (r) => r.message.content[0].text;
const schema = {
  type: 'object',
  properties: { price: { type: 'integer' } },
  required: ['price'],
  additionalProperties: false,
};
const typed = 'return agent("compute unit",{schema:' + JSON.stringify(schema) + '})';
const final = (value, n = 0) =>
  'workflow "order" completed (' +
  n +
  ' agent' +
  (n === 1 ? '' : 's') +
  ').\nReturn value:\n' +
  JSON.stringify(value, null, 2);
const firstId = (rows) => rows.find((e) => e.type === 'tool-workflow/run-start')?.data.runId;
function sequence(events, reason, agents = 0) {
  const rows = callsOf(events);
  const id = firstId(rows);
  assert.ok(id && rows.every((e) => e.data.runId === id));
  assert.deepEqual(rows[0].data, { runId: id, name: 'order' });
  assert.deepEqual(rows.at(-1).data, { runId: id, stopReason: reason });
  assert.equal(rows.length, 2 + agents * 2);
  const active = new Set(),
    seen = new Set();
  for (const { type, data } of rows.slice(1, -1)) {
    if (type === 'tool-workflow/agent-start') {
      assert.ok(!seen.has(data.seq) && data.childId);
      active.add(data.seq);
      seen.add(data.seq);
    } else {
      assert.equal(type, 'tool-workflow/agent-end');
      assert.ok(active.delete(data.seq));
    }
  }
  assert.equal(active.size, 0);
  return id;
}
export function registerWorkflows({ projectPorts, projectCall, projectDeadline, withProject }) {
  for (const port of projectPorts) {
    function check(label, run, profile = patch, workflowAnswer) {
      test('SDK workflow ' + port[0] + ' ' + label, projectDeadline(port), (t) =>
        withProject(
          t,
          port,
          profile,
          async (api) => {
            let serial = 0,
              closed = false;
            const issue = async (a, name = 'workflow', id = 'files') => {
              const [r] = await api.invoke(
                [projectCall('wf' + ++serial, name, typeof a === 'string' ? flow(a) : a)],
                id
              );
              assert.ok(r, 'expected an external workflow tool response');
              return r;
            };
            const ok = async (...args) => {
              const result = await issue(...args);
              assert.equal(result.error?.code, undefined);
              assert.ok(!result.message.isError);
              return text(result);
            };
            await run({
              ...api,
              issue,
              ok,
              shutdown: async () => {
                closed = true;
                await api.shutdown();
              },
            });
            if (!closed) await api.shutdown();
          },
          { workflowAnswer }
        )
      );
    }
    check(
      'executes JavaScript as a fresh function with inputs and a single rendered return',
      async ({ events, requests, ok }) => {
        const input = flow(
          'phase("totals");log("check");globalThis.seen=true;return {unit:args.unit,amount:args.unit*args.qty}',
          { args: { unit: 7, qty: 6 }, meta: { ...meta, phases: [{ title: 'totals', detail: 'calculate' }] } }
        );
        assert.equal(await ok(input), final({ unit: 7, amount: 42 }));
        sequence(events, 'completed');
        const def = requests[0].body.tools.find((t) => t.name === 'workflow');
        assert.deepEqual(def.input_schema.required, ['script', 'meta']);
        assert.deepEqual(def.input_schema.properties.meta.required, ['name', 'description']);
        assert.equal(def.input_schema.properties.run_in_background.type, 'boolean');
        const section = events()
          .find((e) => e.type === 'system/message')
          .data.message.source.sections.find((s) => s.name === 'tool:workflow');
        assert.equal(section.order, 2600);
        assert.equal(
          await ok(
            'return [typeof seen,typeof args,typeof tools,typeof process,typeof require,typeof setTimeout,typeof fetch]'
          ),
          final(Array(7).fill('undefined'))
        );
        assert.equal(await ok('const cost=42'), final(null));
        assert.equal(new Set(eventsOf(events, 'run-start').map((d) => d.runId)).size, 3);
      }
    );
    check('rejects invalid inputs, metadata and syntax before publication', async ({ events, issue }) => {
      for (const [input, code, match] of [
        [{}, 'INVALID_ARGS', /missing required property "script".*missing required property "meta"/u],
        [flow('return 1', { meta: {} }), 'INVALID_ARGS', /meta.name.*meta.description/u],
        [flow('return 1', { args: [7] }), 'INVALID_ARGS', /"args" must be an object/u],
        [
          flow('return 1', { meta: { ...meta, name: '' } }),
          'META_INVALID',
          /meta.name must be a non-empty string/u,
        ],
        [flow('return 1', { meta: { ...meta, other: 1 } }), 'META_INVALID', /meta.other/u],
        [
          flow('return 1', { meta: { ...meta, phases: [{ title: 'A', other: 1 }] } }),
          'META_INVALID',
          /meta.phases\[0\].other/u,
        ],
        ['const n:number=7;return n', 'SCRIPT_PARSE', /does not parse/u],
        ['export const meta={};return 42', 'SCRIPT_PARSE', /meta/u],
      ]) {
        const r = await issue(input);
        assert.equal(r.error?.code, code);
        assert.match(text(r), match);
      }
      assert.equal(callsOf(events).length, 0);
    });
    check('separates item failures from engine faults and pipelines without a stage barrier', async ({ ok }) => {
      assert.equal(await ok('return parallel([async()=>1,()=>{throw {fatal:true}},()=>4])'), final([1, null, 4]));
      assert.equal(
        await ok('return pipeline([1,2,3],v=>{if(v===2)throw Error("item");return v*2},(v,i,n)=>[v,i,n])'),
        final([[2, 1, 0], null, [6, 3, 2]])
      );
      const noBarrier =
        'let release; const ready=new Promise(ok=>release=ok);return pipeline([1,2],v=>v===1?ready:v,(v,i,n)=>{if(i===2)release(7);return v*10+n})';
      assert.equal(await ok(noBarrier), final([70, 21]));
    });
    check(
      'propagates invalid hook calls instead of swallowing them as item failures',
      async ({ events, issue }) => {
        for (const [body, code] of [
          ['phase("")', 'INVALID_ARGUMENT'],
          ['log(1)', 'INVALID_ARGUMENT'],
          ['return parallel([()=>true,2])', 'INVALID_ARGUMENT'],
          ['return pipeline([1])', 'INVALID_ARGUMENT'],
          ['return parallel([async()=>agent("")])', 'INVALID_ARGUMENT'],
          ['return agent("x",{isolation:"own"})', 'UNSUPPORTED_OPTION'],
          ['return agent("x",{schema:{type:"string"}})', 'UNSUPPORTED_SCHEMA'],
        ]) {
          const r = await issue(body);
          assert.deepEqual([r.error?.name, r.error?.code], ['WorkflowError', code]);
        }
        assert.equal(eventsOf(events, 'run-start').length, 7);
        assert.ok(eventsOf(events, 'run-end').every((d) => d.stopReason === 'error'));
        assert.equal(eventsOf(events, 'agent-start').length, 0);
      }
    );
    check('validates JSON in the guest and contains accessor failures', async ({ events, issue, ok }) => {
      for (const body of [
        'return {a:undefined}',
        'return new Date(0)',
        'return NaN',
        'let x={};x.self=x;return x',
        'return {get price(){throw Error("getter executed")}}',
        'return [1,,3]',
      ]) {
        const r = await issue(body);
        assert.equal(r.error?.code, 'RESULT_UNSERIALIZABLE');
        if (body.includes('getter executed')) assert.match(text(r), /getter executed/u);
      }
      const fail = await issue('throw new Error("stopped")');
      assert.equal(fail.error?.code, 'RUN_FAILED');
      assert.match(text(fail), /stopped/u);
      assert.equal(eventsOf(events, 'run-end').length, 7);
      assert.equal(await ok('return {get price(){return 7}}'), final({ price: 7 }));
    });
    check(
      'can disable background launch, cap items and clip the rendered JSON by character',
      async ({ issue, ok, requests, events }) => {
        const denied = await issue(flow('return 42', { run_in_background: true }));
        assert.equal(denied.error?.code, 'INVALID_ARGS');
        assert.equal(
          requests[0].body.tools.find((t) => t.name === 'workflow').input_schema.properties.run_in_background,
          undefined
        );
        assert.equal(callsOf(events).length, 0);
        assert.equal(
          await ok('return "中文abcde"'),
          'workflow "order" completed (0 agents).\nReturn value:\n"中文ab\n… [truncated: 4 more characters]'
        );
        for (const code of ['return parallel([()=>true,()=>2,()=>3])', 'return pipeline([1,2,3],x=>x)'])
          assert.equal((await issue(code)).error?.code, 'ITEM_CAP');
      },
      tune('maxItemsPerCall: 2', 'maxResultChars: 5, enableRunInBackground: false')
    );
    check(
      'runs a real child per item and uses caller delivery without an extra parent turn',
      async ({ ok, events, requests }) => {
        const script =
          'phase("check");const rows=await parallel([()=>agent("price\\nfirst"),()=>agent("count",{label:"quantity",phase:"sum"})]);return Number(rows[0])*Number(rows[1])';
        assert.equal(await ok(script), final(42, 2));
        const id = sequence(events, 'completed', 2);
        const starts = eventsOf(events, 'agent-start').sort((a, b) => a.seq - b.seq);
        assert.deepEqual(
          starts.map((x) => [x.seq, x.label, x.phase]),
          [
            [1, 'price', 'check'],
            [2, 'quantity', 'sum'],
          ]
        );
        const catalog = events()
          .filter((e) => e.type === 'subagent/catalog')
          .map((e) => e.data);
        assert.deepEqual(catalog.map((d) => d.label).sort(), ['order child 1', 'order child 2']);
        assert.ok(starts.every((d) => d.runId === id && catalog.some((e) => d.childId === e.childId)));
        assert.ok(eventsOf(events, 'agent-end').every((d) => d.outcome === 'completed'));
        assert.equal(requests.length, 4);
        assert.ok(!events().some((e) => e.data.message?.source?.kind === 'subagent-settled'));
      },
      patch,
      (_, input) => (input.hasText('price\nfirst') ? '7' : input.hasText('count') ? '6' : undefined)
    );
    check(
      'enforces one concurrent slot separately from a total activation cap',
      async ({ events, issue }) => {
        const r = await issue('const a=await pipeline([1,2],v=>agent("unit "+v));return agent("third")');
        assert.equal(r.error?.code, 'AGENT_CAP');
        sequence(events, 'error', 2);
        assert.deepEqual(
          callsOf(events)
            .slice(1, -1)
            .map((e) => e.data.seq),
          [1, 1, 2, 2]
        );
      },
      tune('maxTotalAgents: 2, maxConcurrentAgents: 1')
    );
    check(
      'returns null for missing structured output even if the child sends JSON text',
      async ({ events, ok, requests }) => {
        assert.equal(await ok(typed), final(null, 1));
        sequence(events, 'completed', 1);
        assert.equal(eventsOf(events, 'agent-end')[0].outcome, 'failed');
        const child = requests.find((r) => r.body.tools.some((t) => t.name === 'structured_output'));
        assert.deepEqual(child.body.tools.find((t) => t.name === 'structured_output').input_schema, schema);
      },
      patch,
      (body) => (body.tools.some((t) => t.name === 'structured_output') ? '{"price":7}' : undefined)
    );
    check(
      'commits a validated structured tool result without another child request',
      async ({ events, ok, requests }) => {
        assert.equal(await ok(typed), final({ price: 7 }, 1));
        sequence(events, 'completed', 1);
        assert.equal(eventsOf(events, 'agent-end')[0].outcome, 'completed');
        assert.equal(requests.length, 3);
      },
      patch,
      (body, input) =>
        body.tools.some((t) => t.name === 'structured_output') && !input.hasResult('report')
          ? [projectCall('report', 'structured_output', { price: 7 })]
          : undefined
    );
    check(
      'allows a child to correct a rejected structured result',
      async ({ events, ok, requests }) => {
        assert.equal(await ok(typed), final({ price: 7 }, 1));
        sequence(events, 'completed', 1);
        const child = requests.filter((r) => r.body.tools.some((t) => t.name === 'structured_output'));
        assert.equal(child.length, 2);
        assert.ok(
          child[1].body.messages
            .at(-1)
            .content.some((b) => b.type === 'tool_result' && b.tool_use_id === 'bad' && b.is_error)
        );
      },
      patch,
      (body, input) => {
        if (!body.tools.some((t) => t.name === 'structured_output') || input.hasResult('report')) return;
        return input.hasResult('bad')
          ? [projectCall('report', 'structured_output', { price: 7 })]
          : [projectCall('bad', 'structured_output', { price: '7' })];
      }
    );

    check(
      'overrides the child model without modifying its parent or leaking a failed provider into the catalog',
      async ({ events, requests, issue, ok }) => {
        assert.equal(await ok('return agent("get item",{model:"deepseek-v4-flash"})'), final('done', 1));
        assert.deepEqual(
          requests.map((r) => r.body.model),
          ['deepseek-v4-pro', 'deepseek-v4-flash', 'deepseek-v4-pro']
        );
        assert.equal((await issue('return agent("get item",{provider:"unknown"})')).error?.code, 'AGENT_START');
        assert.equal(eventsOf(events, 'agent-start').length, 1);
        assert.equal(events().filter((e) => e.type === 'subagent/catalog').length, 1);
        assert.deepEqual(
          eventsOf(events, 'run-end').map((x) => x.stopReason),
          ['completed', 'error']
        );
      }
    );
    check(
      'renames the only workflow entry and keeps the prompt and dispatch in sync',
      async ({ events, requests, ok }) => {
        assert.equal(await ok(flow('return 42'), 'batch_totals'), final(42));
        const names = requests[0].body.tools.map((t) => t.name);
        assert.ok(!names.includes('workflow') && names.includes('batch_totals'));
        const msg = events().find((e) => e.type === 'system/message').data.message;
        const section = msg.source.sections.find((s) => s.name === 'tool:batch_totals');
        assert.equal(section.order, 2600);
        assert.ok(msg.content[section.contentIndex].text.includes('batch_totals'));
      },
      tune('', 'toolName: batch_totals')
    );
    const startJob = async (ok, script) => {
      const response = await ok(flow(script, { run_in_background: true }));
      const id = response.match(/as job (workflow-[a-f0-9]{16})\./u)?.[1];
      assert.ok(id, 'expected a job id');
      assert.match(response, /completion notice.*job_output.*job_kill/u);
      return id;
    };
    const pollOnly = patch.replace('completionDelivery: quiet', 'completionDelivery: quiet, inlineOutputBytes: 0');
    const readJob = (ok, id) => ok({ job_id: id, wait: true, timeout_ms: 5000 }, 'job_output');
    const jobEvents = (events) =>
      events().filter((e) => e.type.startsWith('job/') || e.type.startsWith('tool-workflow/'));
    check(
      'background hands off a live workflow, reads the result once and preserves event order',
      async ({ events, ok }) => {
        const id = await startJob(ok, 'phase("read");log("progress only");return await agent("first")');
        assert.equal(await readJob(ok, id), final('done', 1) + '\n[status: completed, 1 agent]');
        assert.equal(await readJob(ok, id), '(no new output)\n[status: completed, 1 agent]');
        const rows = jobEvents(events);
        assert.deepEqual(
          rows.map((r) => r.type),
          [
            'tool-workflow/run-start',
            'job/registered',
            'tool-workflow/agent-start',
            'tool-workflow/agent-end',
            'tool-workflow/run-end',
            'job/settled',
          ]
        );
        const { jobId, status, kind, detail, cause, toolCall } = rows.at(-1).data;
        assert.deepEqual(
          [jobId, status, kind, detail, cause, toolCall],
          [id, 'completed', 'workflow', '1 agent', 'producer', { callId: 'wf1', rootCallId: 'wf1' }]
        );
        sequence(events, 'completed', 1);
      },
      pollOnly
    );
    check(
      'background shares owner capacity and cancels a pending workflow after reading its progress',
      async ({ events, ok, issue }) => {
        const id = await startJob(ok, 'log("not stdout");phase("reading");await new Promise(()=>{})');
        const extra = await issue(flow('return 7', { run_in_background: true }));
        assert.equal(extra.error?.code, 'JOB_LIMIT_REACHED');
        const list = await ok({}, 'job_list');
        assert.ok(list.includes(id + ' [workflow] running — order'));
        let progress = '';
        for (let i = 0; i < 4 && !progress.includes('reading'); i++)
          progress = await ok({ job_id: id, wait: true, timeout_ms: 300 }, 'job_output');
        assert.equal(progress, '(no new output)\n[status: running, reading]');
        assert.equal(await ok({ job_id: id }, 'job_kill'), 'requested cancellation of job ' + id);
        assert.equal(await readJob(ok, id), '(no new output)\n[status: killed]');
        sequence(events, 'cancelled');
        const done = jobEvents(events).at(-1).data;
        assert.deepEqual([done.status, done.cause, done.detail], ['killed', 'kill', undefined]);
        const next = await startJob(ok, 'return 42');
        assert.equal(await readJob(ok, next), final(42) + '\n[status: completed, 0 agents]');
      },
      '- id: jobs\n  config: {maxConcurrentJobsPerOwner: 1}\n' + pollOnly
    );
    for (const inline of [true, false]) {
      test(
        'SDK workflow ' + port[0] + ' background already delivered before polling inline=' + inline,
        projectDeadline(port),
        async (t) => {
          let observe;
          const notices = () =>
            observe()
              .filter((e) => e.type === 'agent/inbox/spliced')
              .flatMap((e) => e.data.inserted ?? [])
              .filter((m) => m.source?.kind === 'tool-jobs');
          await withProject(
            t,
            port,
            inline ? patch : pollOnly,
            async (api) => {
              observe = api.events;
              const [out] = await api.invoke([
                projectCall('put', 'workflow', flow('return 42', { run_in_background: true })),
              ]);
              const job_id = text(out).match(/as job (workflow-[a-f0-9]{16})\./u)?.[1];
              assert.ok(job_id);
              assert.equal(notices().length, 1);
              assert.equal(notices()[0].content[0].text.includes(final(42)), inline);
              const [r] = await api.invoke([projectCall('get', 'job_output', { job_id })]);
              assert.equal(text(r), (inline ? '(no new output)' : final(42)) + '\n[status: completed, 0 agents]');
              await api.shutdown();
            },
            {
              beforeProjectAnswer: async (input) => {
                if (!input.hasResult('put')) return;
                while (!notices().length) {
                  t.signal.throwIfAborted();
                  await new Promise((done) => setTimeout(done, 15));
                }
              },
            }
          );
        }
      );
    }

    check('background reports a script failure as a failed producer', async ({ events, ok }) => {
      const id = await startJob(ok, 'throw Error("bad item")');
      const out = await readJob(ok, id);
      assert.ok(out.startsWith('(no new output)\n[status: failed, Error: bad item'));
      sequence(events, 'error');
      const done = jobEvents(events).at(-1).data;
      assert.deepEqual([done.status, done.cause], ['failed', 'producer']);
    });
    check(
      'background needs an explicit controller and cannot publish a phantom run',
      async ({ events, issue }) => {
        const result = await issue(flow('return 42', { run_in_background: true }));
        assert.equal(result.error?.code, 'JOB_CONTROLLER_UNAVAILABLE');
        assert.equal(jobEvents(events).length, 0);
      },
      patch.split('    - id: tool-jobs')[0]
    );
    for (const reader of projectPorts)
      check(
        'restores completed V4 workflows with ' + reader[0] + ' without reactivating old members',
        async ({ ok, open, shutdown, requests, events }) => {
          assert.equal(await ok('return agent("count")'), final('done', 1));
          const run = sequence(events, 'completed', 1);
          await shutdown();
          const next = await open(reader);
          try {
            await next.resume();
            const start = requests.length;
            const previous = eventsOf(next.events, 'agent-start').length;
            const [result] = await next.invoke([projectCall('after', 'workflow', flow('return 42'))]);
            assert.equal(text(result), final(42));
            assert.equal(eventsOf(next.events, 'agent-start').length, previous);
            assert.notEqual(eventsOf(next.events, 'run-end').at(-1).runId, run);
            assert.equal(requests.length - start, 2);
            await next.shutdown();
          } finally {
            await next.sdk.close();
          }
        }
      );
    check('bridge distinguishes source strings from a real module header', async ({ ok, issue, events }) => {
      assert.equal(await ok('return "export const meta"'), final('export const meta'));
      const err = await issue('  export  const meta = {}; return 1');
      assert.equal(err.error?.code, 'SCRIPT_PARSE');
      sequence(events, 'completed', 0);
    });
    check('bridge treats native call identifiers as opaque', async ({ invoke, events }) => {
      const [v] = await invoke([projectCall('label:ptc:1', 'workflow', flow('return 42'))]);
      assert.equal(text(v), final(42));
      sequence(events, 'completed', 0);
    });
    const programs =
      pollOnly +
      "    - id: tool-registry-ptc\n      name: '@deepseek-ai/dsh-tool-registry-ptc'\n- id: tool-registry-native\n  disabled: true\n";
    const js = (code) => ({ description: 'Calculate an order', code });
    const program = (script, options = {}) => 'await tools.workflow(' + JSON.stringify(flow(script, options)) + ')';
    check(
      'bridge returns a typed foreground object without writing a second timeline',
      async ({ ok, events }) => {
        const result = await ok(
          js(
            'const v=' +
              program('return 42') +
              ';inspect(v.kind,v.agentsStarted,v.result+1,typeof v.runId);inspect(v)'
          ),
          'run_code'
        );
        assert.equal(result, 'foreground 0 43 string\n' + final(42) + '\n');
        assert.deepEqual(callsOf(events), []);
        assert.equal(events().filter((e) => e.type === 'tool/ptc-dispatch').length, 1);
      },
      programs
    );
    check(
      'bridge preserves root ownership of a nested background job',
      async ({ invoke, events }) => {
        const code =
          'const job=' +
          program('return 42', { run_in_background: true }) +
          ';inspect(job.kind,typeof job.jobId,typeof job.runId);inspect(await tools.job_output({job_id:job.jobId,wait:true,timeout_ms:4000}))';
        const [r] = await invoke([projectCall('group:ptc:1', 'run_code', js(code))]);
        assert.equal(text(r), 'background string string\n' + final(42) + '\n[status: completed, 0 agents]\n');
        const reg = events().find((e) => e.type === 'job/registered');
        assert.equal(reg.data.toolCall.rootCallId, 'group:ptc:1');
        assert.equal(reg.data.toolCall.callId, 'group:ptc:1:ptc:1');
        assert.deepEqual(callsOf(events), []);
      },
      programs
    );
    for (const retry of [false, true])
      check(
        'bridge stages typed output until the outer program ' + (retry ? 'fails and retries' : 'commits'),
        async ({ ok, events, requests }) => {
          const code = 'const a=' + program(typed) + ';inspect(a.kind,a.agentsStarted,a.result?.price)';
          assert.equal(await ok(js(code), 'run_code'), 'foreground 1 ' + (retry ? 9 : 7) + '\n');
          assert.equal(requests.filter((r) => r.body.system?.includes('structured_output')).length, retry ? 2 : 1);
          assert.deepEqual(callsOf(events), []);
        },
        programs,
        (body, input) => {
          if (!body.system?.includes('structured_output')) return;
          if (!input.hasResult('nested'))
            return [
              projectCall(
                'nested',
                'run_code',
                js(
                  'const v=await tools.structured_output({price:7});if(!v.recorded)throw Error("untyped");' +
                    (retry ? 'throw Error("lost")' : '')
                )
              ),
            ];
          if (retry && !input.hasResult('retry'))
            return [projectCall('retry', 'run_code', js('await tools.structured_output({price:9})'))];
        }
      );
    for (const nested of [true, false])
      check(
        'bridge blocks further writes after a valid ' + (nested ? 'nested' : 'native') + ' report',
        async ({ ok, workspace }) => {
          const request = nested
            ? [js('const a=' + program(typed) + ';inspect(a.result.price)'), 'run_code']
            : [typed];
          assert.equal(await ok(...request), nested ? '7\n' : final({ price: 7 }, 1));
          assert.equal(await readFile(workspace + '/early.txt', 'utf8'), 'early');
          await assert.rejects(readFile(workspace + '/late.txt'), { code: 'ENOENT' });
        },
        (nested ? programs : patch) +
          '- id: tool-fs\n  config: {read: true, readImage: false, write: true, edit: false, applyPatch: false}\n',
        (body, input) => {
          if (!body.system?.includes('structured_output') || input.hasResult('capture')) return;
          const early = { file_path: 'early.txt', content: 'early' };
          const file = { file_path: 'late.txt', content: 'should not exist' };
          return nested
            ? [
                projectCall(
                  'capture',
                  'run_code',
                  js(
                    'await tools.write(' +
                      JSON.stringify(early) +
                      ');await tools.structured_output({price:7});try{await tools.write(' +
                      JSON.stringify(file) +
                      ')}catch{}'
                  )
                ),
              ]
            : [
                projectCall('first', 'write', early),
                projectCall('capture', 'structured_output', { price: 7 }),
                projectCall('late', 'write', file),
              ];
        }
      );
    check(
      'admission charges only validated schemas and never reuses a rejected promise',
      async ({ events, ok }) => {
        const invalid = 'agent("bad",{schema:{type:"object",properties:{x:{type:"integer",minimum:1}}}})';
        assert.equal(await ok('try{await ' + invalid + '}catch{}return agent("valid")'), final('done', 1));
        sequence(events, 'completed', 1);
        assert.deepEqual(
          eventsOf(events, 'agent-start').map((x) => [x.seq, x.label]),
          [[1, 'valid']]
        );
      },
      tune('maxTotalAgents: 1')
    );
    check(
      'admission permits an annotation-only child node and rejects a doubly matching union',
      async ({ events, ok, requests }) => {
        const shape = {
          type: 'object',
          required: ['price', 'reason'],
          properties: {
            price: { oneOf: [{ type: 'integer' }, { type: 'number' }] },
            reason: { description: 'Any value' },
          },
        };
        const src = 'return agent("select",{schema:' + JSON.stringify(shape) + '})';
        assert.equal(await ok(src), final({ price: 7.5, reason: ['approximate', true] }, 1));
        assert.equal(requests.filter((r) => r.body.tools.some((t) => t.name === 'structured_output')).length, 2);
        sequence(events, 'completed', 1);
      },
      patch,
      (body, input) => {
        if (!body.tools.some((t) => t.name === 'structured_output') || input.hasResult('fixed')) return;
        const retry = input.hasResult('overlap');
        return [
          projectCall(retry ? 'fixed' : 'overlap', 'structured_output', {
            price: retry ? 7.5 : 7,
            reason: ['approximate', true],
          }),
        ];
      }
    );
    check(
      'admission resumes the first ready pipeline lane while its neighbor waits',
      async ({ events, ok }) => {
        const src =
          'return pipeline(["slow","fast"],v=>agent(v),(v,original)=>original==="fast"?agent("release"):v)';
        assert.equal(await ok(src), final(['last', 'ack'], 3));
        sequence(events, 'completed', 3);
        const order = callsOf(events)
          .slice(1, -1)
          .map((e) => e.type.split('/')[1] + e.data.seq);
        assert.ok(order.indexOf('agent-end2') < order.indexOf('agent-start3'));
        assert.ok(order.indexOf('agent-start3') < order.indexOf('agent-end1'));
      },
      tune('maxConcurrentAgents: 2'),
      (() => {
        let unlock;
        const ready = new Promise((resolve) => {
          unlock = resolve;
        });
        return async (_, input) => {
          if (input.hasText('slow')) {
            await ready;
            return 'last';
          }
          if (input.hasText('fast')) return 'next';
          if (input.hasText('release')) {
            unlock();
            return 'ack';
          }
        };
      })()
    );
  }
}
