import { png, imageID } from './image-fixtures.mjs';

import { readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import test from 'node:test';
import assert from 'node:assert/strict';

const patch = await readFile(new URL('../examples/ptc.patch.yml', import.meta.url), 'utf8');
const runtime = "      name: '@deepseek-ai/dsh-ptc-runtime-node'";
const configure = (options) => patch.replace(runtime, runtime + '\n      config: {' + options + '}');
const subevents = (events) => events().filter((e) => e.type.startsWith('tool/ptc-dispatch'));
const msg = (r) =>
  r.message.content
    .filter((b) => b.type === 'text')
    .map((b) => b.text)
    .join('');
const describe = (code) => ({ code, description: 'Check the synthetic price calculation' });
export function registerPTC({ projectPorts, projectCall, withProject, projectDeadline, projectApproval }) {
  for (const port of projectPorts) {
    if (port[0] !== 'Original' || process.env.DSH_TEST_APPROVAL_HOOK) {
      test('SDK PTC ' + port[0] + ' refuses program-only bindings before policy but checks ordinary unknown names',
        projectDeadline(port), async (t) => {
          const setup = async (root) => (await projectApproval(root, port, true, {
            matcher: '^(read|not_registered)$', decision: 'deny',
          })) + patch;
          await withProject(t, port, setup, async ({ batch, events, shutdown }) => {
            const [hidden, absent] = await batch([
              projectCall('binding', 'read', { file_path: 'price.txt' }),
              projectCall('missing', 'not_registered', {}),
            ]);
            assert.equal(msg(hidden), 'Error: unknown tool "read"; tools you can call directly: run_code');
            assert.equal(hidden.error.code, 'UNKNOWN_TOOL');
            assert.equal(absent.error.code, 'HOOK_DENIED');
            assert.deepEqual(events().filter(e => e.type === 'hook/result').map(e => e.data.decision), ['deny']);
            assert.deepEqual(subevents(events), []);
            await shutdown();
          });
        });
    }
    const check = (name, fn, p = patch) =>
      test('SDK PTC ' + port[0] + ' ' + name, projectDeadline(port), (t) =>
        withProject(t, port, p, async (api) => {
          let serial = 0;
          const run = async (input, id = 'files') => {
            const [r] = await api.invoke(
              [projectCall('p' + ++serial, 'run_code', typeof input === 'string' ? describe(input) : input)],
              id
            );
            assert.ok(r, 'expected the outer result');
            return r;
          };
          const output = async (...args) => {
            const r = await run(...args);
            assert.equal(Boolean(r.message.isError), false, r.error?.code);
            return msg(r);
          };
          let closed = false;
          await fn({
            ...api,
            run,
            output,
            official: port[0] === 'Original',
            shutdown: async () => {
              closed = true;
              await api.shutdown();
            },
          });
          if (!closed) await api.shutdown();
        })
      );
    check(
      'declares only run_code with tool bindings and rejects direct calls',
      async ({ batch, requests, events, workspace, run }) => {
        const [direct] = await batch([projectCall('raw', 'read', { file_path: 'price.txt' })]);
        assert.equal(direct.error.code, 'UNKNOWN_TOOL');
        assert.equal(msg(direct), 'Error: unknown tool "read"; tools you can call directly: run_code');
        const defs = requests[0].body.tools;
        assert.deepEqual(
          defs.map((t) => t.name),
          ['run_code']
        );
        assert.deepEqual(defs[0].input_schema.required, ['code', 'description']);
        const system = events().find((e) => e.type === 'system/message').data.message;
        const sec = system.source.sections.filter((x) => x.name.startsWith('tools:'));
        assert.deepEqual(
          sec.map((x) => [x.name, x.order]),
          [
            ['tools:ptc-only', 800],
            ['tools:sdk', 5000],
          ]
        );
        const guide = system.content[sec[1].contentIndex].text;
        for (const term of [
          'inspect',
          'ToolArgsMap',
          'read:',
          'file_path',
          'ToolOutputMap',
          'ToolCallError',
          'read_image: Image',
        ])
          assert.ok(guide.includes(term), term);
        assert.ok(!guide.includes(workspace));
        const bad = await run({ code: 'inspect(7)' });
        assert.equal(bad.error.code, 'INVALID_ARGS');
        assert.match(msg(bad), /missing required property "description"/u);
        assert.equal((await run({ code: '', description: '  ' })).error.code, 'INVALID_ARGS');
        assert.equal((await run({ ...describe(''), timeoutMs: 0 })).error.code, 'INVALID_ARGS');
        for (const opt of [{ sandbox_permissions: 'workspace-write' }, { justification: 'check' }]) {
          assert.equal((await run({ ...describe(''), ...opt })).error.code, 'SANDBOX_ESCALATION_INVALID_ARGUMENT');
        }
        assert.equal(subevents(events).length, 0);
      }
    );
    check(
      'keeps copies, closures, shared objects and lexical shadowing across scoped programs',
      async ({ output, run }) => {
        assert.equal(
          await output(
            'type Line={qty:number}; const row:Line={qty:6}; let n=1;const inc=()=>++n; inspect(n, inc())'
          ),
          '1 2\n'
        );
        assert.equal(await output('n++;row.qty++;inspect(n,inc(),n,row.qty)'), '3 3 3 7\n');
        assert.equal(await output('inspect(n,inc(),n,row.qty)'), '3 4 3 7\n');
        assert.equal(
          await output('const rate=await Promise.resolve(7);rate * row.qty'),
          '(run_code completed with no output)'
        );
        assert.equal((await run('const rate=rate+1')).error.code, 'CODE_RUN_FAILED');
        assert.equal(await output('inspect(rate);inspect({units:[rate,6]})'), '7\n{ units: [ 7, 6 ] }\n');
        assert.equal(await output('inspect(typeof row,typeof n)', 'other'), 'undefined undefined\n');
      }
    );
    check(
      'retains completed bindings and captured output without replaying a failed body',
      async ({ run, output }) => {
        const failure = await run('const qty=6;inspect(qty*7);throw new Error("late")');
        assert.deepEqual([failure.error.name, failure.error.code], ['CodeRunFailedError', 'CODE_RUN_FAILED']);
        assert.match(msg(failure), /Error: late/u);
        assert.match(msg(failure), /Captured output:\n42\n/u);
        assert.equal(await output('inspect(qty)'), '6\n');
        for (const bad of ['return 42', 'enum Price { unit };inspect(Price.unit)'])
          assert.equal((await run(bad)).error.code, 'CODE_RUN_FAILED');
        assert.equal(
          await output('inspect("price",true,null,undefined,[1,2],{qty:6})'),
          'price true null undefined [ 1, 2 ] { qty: 6 }\n'
        );
      }
    );
    check(
      'records paired subcalls in program order and returns only inspected text',
      async ({ workspace, output, events, requests }) => {
        for (const [path, data] of [
          ['price.txt', '7'],
          ['qty.txt', '6'],
        ])
          await writeFile(join(workspace, path), data + '\n');
        const out = await output(
          'const [p,q]=await Promise.all(["price.txt","qty.txt"].map(f=>tools.read({file_path:f})));const amount=(v:{lines:{text:string}[]})=>Number(v.lines[0].text);inspect(amount(p)*amount(q))'
        );
        assert.equal(out, '42\n');
        const rows = subevents(events);
        const pair = (type) => rows.filter((e) => e.type === type).map((e) => e.data);
        for (const kind of ['tool/ptc-dispatch-start', 'tool/ptc-dispatch']) {
          const list = pair(kind);
          assert.equal(list.length, 2);
          for (const [i, e] of list.entries()) {
            assert.equal(e.rootCallId, 'p1');
            assert.equal(e.parentCallId, 'p1');
            assert.equal(e.name, 'read');
            assert.equal(e.subCallId, 'p1:ptc:' + (i + 1));
            assert.deepEqual(e.arguments, { file_path: i ? 'qty.txt' : 'price.txt' });
            if (kind === 'tool/ptc-dispatch') {
              assert.equal(e.isError, false);
              assert.equal(e.meta.path, join(workspace, e.arguments.file_path));
              assert.ok(e.content[0].text.includes(i ? '1: 6' : '1: 7'));
            }
          }
        }
        const visible = requests
          .at(-1)
          .body.messages.at(-1)
          .content.filter((b) => b.type === 'tool_result');
        assert.equal(visible.length, 1);
        assert.equal(visible[0].content[0].text, '42\n');
      }
    );
    check(
      'snapshots arguments, rejects lossy values and exposes catchable tool failures',
      async ({ output, events, workspace }) => {
        await writeFile(join(workspace, 'price.txt'), '7\n');
        assert.equal(
          await output(
            'const arg={file_path:"price.txt"};const active=tools.read(arg);arg.file_path="later";inspect((await active).lines[0].text==="7")'
          ),
          'true\n'
        );
        assert.equal(
          await output(
            'for(const arg of [{},{file_path:"no.txt"}])try{await tools.read(arg)}catch(e){inspect(e.name,e.toolName)}'
          ),
          'ToolCallError read\nToolCallError read\n'
        );
        const results = subevents(events)
          .filter((e) => e.type === 'tool/ptc-dispatch')
          .map((e) => e.data);
        assert.equal(results[0].arguments.file_path, 'price.txt');
        assert.deepEqual(
          results.slice(1).map((e) => e.error.code),
          ['INVALID_ARGS', 'FS_NOT_FOUND']
        );
        assert.equal(
          await output('try{await tools.read({file_path:undefined})}catch(e){inspect(e.message)}'),
          'binding arguments must be lossless JSON\n'
        );
        assert.equal(subevents(events).length, 6);
      }
    );
    check(
      'refuses the next attempt at the timeout-derived budget without dispatching it',
      async ({ run, output, workspace, events }) => {
        await writeFile(join(workspace, 'price.txt'), '7\n');
        const r = await run(
          'const priceBeforeLimit=7;for(let i=0;i<3;i++)await tools.read({file_path:"price.txt"});inspect("past")'
        );
        assert.equal(r.error.code, 'CODE_RUN_FAILED');
        assert.match(msg(r), /exceeded its limit of 2 tool calls/u);
        assert.equal(subevents(events).length, 4);
        assert.equal(await output('inspect("next",priceBeforeLimit)'), 'next 7\n');
      },
      patch + '      config: {maxSubCallsPerMinute: 1, maxParallelSubCalls: 1}\n'
    );
    check(
      'distinguishes a persistent script from a scoped REPL',
      async ({ run, output }) => {
        assert.equal(await output('const quantity:number=6;inspect(quantity)'), '6\n');
        assert.equal((await run('const quantity=7;')).error.code, 'CODE_RUN_FAILED');
        assert.equal(await output('inspect(quantity); inspect(await Promise.resolve(9))'), '6\n9\n');
        assert.equal((await run('return 7')).error.code, 'CODE_RUN_FAILED');
      },
      configure('executionMode: vm-script, scriptPersistence: true')
    );

    check(
      'charges the JSON string budget in bytes without cutting a rune',
      async ({ run }) => {
        for (const [code, expected] of [
          ['"abcdef".repeat(100)', 'abcdef'.repeat(7) + 'ab'],
          ['"中文".repeat(36)', '中文'.repeat(7)],
        ]) {
          const r = await run('inspect(' + code + ')');
          assert.equal(r.message.content[0].text, expected);
          assert.match(r.message.content[1].text, /Output was truncated/u);
        }
      },
      configure('maxOutputBytes: 48')
    );
    check(
      'routes a real attachment across the program boundary without exposing the host path',
      async ({ run, events, workspace }) => {
        await writeFile(join(workspace, 'unit.png'), Buffer.from(png, 'base64'));
        const r = await run(
          'const picture=await tools.read_image({file_path:"unit.png"});inspect(picture.width,picture.height);inspect("start",picture,"end")'
        );
        assert.deepEqual(
          r.message.content.map((b) => b.text ?? b.attachment?.attachmentId),
          ['1 1\nstart\n', imageID(png), 'end\n']
        );
        const [start, done] = subevents(events);
        assert.equal(start.data.name, 'read_image');
        assert.equal(done.data.content[1].attachment.attachmentId, imageID(png));
      },
      '- id: llm-deepseek\n  config:\n    models:\n      - id: "deepseek-v4-pro"\n        inputModalities: ["text","image"]\n' +
        patch
    );
    check('interrupts an active loop and accepts the next program', async ({ run, output }) => {
      assert.equal(await output('inspect("warm")'), 'warm\n');
      const r = await run({ ...describe('while(true){}'), timeoutMs: 150 });
      assert.equal(r.error.code, 'CODE_RUN_FAILED');
      assert.match(msg(r), /timeout|timed out/iu);
      assert.equal(await output('inspect("after")'), 'after\n');
    });

    check(
      'starts fresh in per-call mode and accepts a function return',
      async ({ output }) => {
        assert.equal(await output('const price=7; inspect(price); return 42;'), '7\n');
        assert.equal(await output('inspect(typeof price)'), 'undefined\n');
      },
      configure('executionMode: per-call')
    );

    check(
      'clamps the advertised default when only the deployment cap is lowered',
      async ({ output, requests }) => {
        assert.equal(await output('inspect(6*7)'), '42\n');
        const arg = requests[0].body.tools[0].input_schema.properties.timeoutMs;
        assert.match(arg.description, /Default 60000; capped at 60000/u);
      },
      configure('maxTimeoutMs: 60000')
    );
    if (port[0] !== 'Original')
      check('isolates the course program from host capabilities', async ({ output, run, events }) => {
        assert.equal(
          await output(
            'inspect([typeof std,typeof os,typeof process,typeof module,typeof require,typeof eval,typeof Function,typeof fetch,typeof setTimeout,typeof clearTimeout].every(t=>t==="undefined"))'
          ),
          'true\n'
        );
        const denied = await run({
          ...describe('inspect(42)'),
          sandbox_permissions: 'workspace-write',
          justification: 'synthetic test',
        });
        assert.equal(denied.error.code, 'SANDBOX_ESCALATION_INVALID_ARGUMENT');
        assert.ok(!msg(denied).includes('42'));
        assert.equal(subevents(events).length, 0);
      });

    check('keeps old closures across failures before and after initialization', async ({ run, output }) => {
      await output('const price=6;const quote=()=>price');
      for (const [code, expected] of [
        ['throw new Error("early");const price=8', '6 6\n'],
        ['const price=8;throw new Error("late")', '8 6\n'],
      ]) {
        assert.equal((await run(code)).error.code, 'CODE_RUN_FAILED');
        assert.equal(await output('inspect(price,quote())'), expected);
      }
    });

    for (const reader of projectPorts) {
      check(
        'hands a truncated V4 subcall to ' + reader[0] + ' without replaying or restoring variables',
        async ({ run, shutdown, open, workspace }) => {
          await writeFile(join(workspace, 'unit.txt'), '7\n');
          const result = await run(
            'const unit=await tools.read({file_path:"unit.txt"});inspect(unit.lines[0].text.repeat(80))'
          );
          assert.equal(result.message.content[0].text, '7'.repeat(44));
          assert.match(result.message.content[1].text, /Output was truncated/u);
          await shutdown();
          const next = await open(reader);
          try {
            await next.resume();
            const calls = () => subevents(next.events).length;
            const previous = calls();
            const [r] = await next.invoke([projectCall('again', 'run_code', describe('inspect(typeof unit)'))]);
            assert.equal(msg(r), 'undefined\n');
            assert.equal(calls(), previous);
            await next.shutdown();
          } finally {
            await next.sdk.close();
          }
        },
        configure('maxOutputBytes: 48')
      );
    }
  }
}
