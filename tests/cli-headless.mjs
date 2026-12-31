import assert from 'node:assert/strict';
import test from 'node:test';
import { execFile } from 'node:child_process';
import { mkdir, mkdtemp, realpath, rm, writeFile, readFile, readdir, symlink } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { isAbsolute, join, resolve } from 'node:path';
import { usageSSE } from './messages-usage-fixture.mjs';
import { registerComponent } from './register-component.mjs';
import { withModel } from './cli-fixture.mjs';
import { registerBundleBoot } from './cli-bundle-boot.mjs';
import { messagesAnswer, currentInput, messagesToolCalls } from './sdk-messages-fixture.mjs';

const offline = `- id: session-log-deepseek
  disabled: true
- id: plugin-package-inventory-deepseek
  disabled: true
- id: session-title-llm
  disabled: true
- id: session-telemetry-otel
  disabled: true
- id: otel
  disabled: true
`;
const tools =
  'apply_patch bash create_goal edit get_goal glob grep job_kill job_list job_output list_agents read read_image send_message skill subagent subagent_fork todo_write update_goal wait_agent web_fetch web_search workflow write'.split(
    ' '
  );
async function fixture(t, port, check, handler = (b, r) => messagesAnswer(r, 'ready', 7)) {
  // /tmp is independently writable in DSH. Negative grant controls must
  // run outside that implicit root, with a private TMPDIR for the child.
  const base = t.name.includes('grant ') ? resolve('dist') : tmpdir();
  const root = await realpath(await mkdtemp(join(base,'dsh-headless-')));
  const cwd = join(root, 'project'),
    patch = join(root, 'options.yml'),
    home = join(root, 'home');
  try {
    await mkdir(cwd);
    await writeFile(patch, offline);
    let observe;
    await withModel(
      (b, r) => handler(b, r, observe),
      async (env, requests) => {
        const run = (args, options = {}) =>
          new Promise((done, reject) => {
            const [name, bin, base] = options.port ?? port;
            const initial = requests.length;
            const cmd = bin.includes('/') || bin.includes('\\') ? resolve(bin) : bin;
            const extra = options.bare
              ? []
              : options.long
                ? ['--profile', 'headless', '--patch', patch]
                : ['headless', '--patch', patch];
            let diagnostic = '',
              wake,
              earlyDiagnostic = false;
            observe = (needle) =>
              new Promise((resolve) => {
                const timer = setTimeout(() => {
                  wake = undefined;
                  resolve();
                }, 1500);
                wake = () => {
                  if (diagnostic.includes(needle)) {
                    clearTimeout(timer);
                    earlyDiagnostic = true;
                    resolve();
                  }
                };
                wake();
              });
            const child = execFile(
              cmd,
              [...base.map((file) => resolve(file)), ...extra, ...args],
              {
                cwd: options.cwd ?? cwd,
                encoding: 'utf8',
                maxBuffer: 4 << 20,
                signal: t.signal,
                timeout: name === 'Original' ? 18000 : 8500,
                env: {
                  HOME: root,
                  TMPDIR: root,
                  TMP: root,
                  TEMP: root,
                  PATH: process.env.PATH,
                  DSH_HOME: home,
                  DSH_AGENTS_HOME: join(root, 'agents'),
                  DSH_TELEMETRY_DISABLED: '1',
                  DEEPSEEK_API_KEY: options.noKey ? '' : env.DEEPSEEK_API_KEY,
                  DEEPSEEK_BASE_URL: env.DSH_BASE_URL,
                  ...options.env,
                },
              },
              (error, stdout, stderr) => {
                if (error && ![1, 2].includes(error.code))
                  return reject(new Error('command failed to exit normally'));
                done({
                  code: error?.code ?? 0,
                  stdout,
                  earlyDiagnostic,
                  stderr,
                  requests: requests.slice(initial).map((r) => r.body),
                  lines() {
                    try {
                      return stdout.trimEnd().split('\n').map(JSON.parse);
                    } catch {
                      throw new Error('expected complete JSON lines');
                    }
                  },
                });
              }
            );
            child.stderr.on('data', (data) => {
              diagnostic += data;
              wake?.();
            });
            child.stdin.on('error', () => {});
            child.stdin.end(options.input ?? '');
          });
        const archive = async (id) => {
          const dir = join(home, 'sessions');
          const files = await readdir(dir, { recursive: true });
          const path = files.find((f) => f.endsWith('session.v4.jsonl.zstd') && f.split(/[\\/]/).at(-2) === id);
          assert.ok(path, 'missing V4 session');
          return readFile(join(dir, path));
        };
        await check({ run, archive, home, cwd, root, patch });
      }
    );
  } finally {
    await rm(root, { recursive: true, force: true });
  }
}

function successful(r) {
  assert.equal(r.code, 0);
  const rows = r.lines(),
    first = rows[0],
    last = rows.at(-1);
  assert.equal(first.type, 'session');
  assert.ok(/^session-[a-f0-9-]{36}$/.test(first.sessionId));
  assert.ok(isAbsolute(first.cwd));
  assert.equal(last.type, 'final');
  assert.ok(first.sessionId === last.sessionId);
  assert.deepEqual(last.reason, { kind: 'completed' });
  return rows;
}
const phases = (rows) => rows.map((row) => row.phase ?? row.type);
const happy = ['session', 'turn_start', 'step_start', 'text', 'step_end', 'turn_end', 'final'];
export function registerHeadlessProjection(){
  registerComponent({pkg:'headless',title:'headless projection',prefix:'Headless',
    methods:['RetryUsage','IncompleteUsage','CallAndResult','StringAndDepth','ByteBudget']});
}

export function registerHeadless({ projectPorts, projectDeadline, zstdSessionRows }) {
  for (const port of projectPorts) {
    const title = 'CLI headless ' + port[0] + ' ';
    const runCase = (name, fn, handler) =>
      test(title + name, projectDeadline(port), (t) => fixture(t, port, fn, handler));
    registerBundleBoot(port, runCase, successful, fixture);
    runCase('includes policies once and refreshes them on resume', async ({ run, archive, cwd }) => {
      const first = successful(await run(['--json', '--add-dir', cwd, '--add-dir', cwd, 'stock']));
      const id = first[0].sessionId;
      const second = successful(
        await run([
          '--json',
          '--session-id',
          id,
          '--permission-mode',
          'read-only',
          '--approval-policy',
          'never',
          'count',
        ])
      );
      assert.equal(second[1].turn, 2);
      const rows = zstdSessionRows(await archive(id));
      const system = rows.find((row) => row.type === 'system/message').data.message;
      assert.deepEqual(
        system.source.sections.slice(0, 2).map((s) => [s.name, s.order]),
        [
          ['harness:identity', -1000],
          ['deployment:persona-prefix', 0],
        ]
      );
      const snapshots = rows
        .filter((r) => r.type === 'user/message' && r.data.source.kind === 'runtime-context')
        .map((r) => r.data.source.sections);
      assert.equal(snapshots.length, 2);
      for (const snapshot of snapshots)
        assert.deepEqual(
          snapshot.map((s) => s.name),
          ['working-directory:current', 'sandbox:policy', 'approval:policy', 'subagent:identity']
        );
      assert.ok(snapshots[0][1].text.includes(JSON.stringify([cwd])));
      assert.ok(snapshots[0][2].text.includes('enabled'));
      assert.ok(snapshots[1][1].text.includes('read-only'));
      assert.ok(!snapshots[1][1].text.includes(cwd));
      assert.ok(snapshots[1][2].text.includes('disabled'));
    });
    runCase('launcher selects profile then home then CLI without swallowing task flags', async ({ run, home, patch, root }) => {
      const profile = join(home, 'profiles', 'headless');
      await mkdir(profile, { recursive: true });
      const pick = name => JSON.stringify([{ id: 'tool-fs', config: {
        read: false, readImage: false, edit: false, write: false, applyPatch: false, [name]: true,
      } }]);
      await writeFile(join(profile, 'cordis.patch.yml'), pick('read'));
      await writeFile(join(home, 'cordis.patch.yml'), pick('readImage'));
      const last = join(root, 'final.yml');
      await writeFile(last, pick('edit'));
      for (const [extra, expected] of [[[], 'read_image'], [['--patch=' + last], 'edit']]) {
        const result = await run(['--patch', patch, '--profile=headless', ...extra, '--json', '--', '--dump-config'], { bare: true });
        successful(result);
        assert.equal(result.requests.length, 1);
        assert.ok(currentInput(result.requests[0]).hasText('--dump-config'));
        const names = result.requests[0].tools.map(tool => tool.name);
        assert.deepEqual(names.filter(name => ['read', 'read_image', 'edit', 'write', 'apply_patch'].includes(name)), [expected]);
      }
    });
    runCase('shows app help without credentials or a model', async ({ run }) => {
      const r = await run(['--help'], { noKey: true });
      assert.equal(r.code, 0);
      for (const word of [
        'headless',
        '--json',
        '--session-id',
        '--add-dir',
        '--permission-mode',
        '--approval-policy',
      ])
        assert.ok(r.stdout.includes(word), word);
      assert.equal(r.requests.length, 0);
    });

    for (const json of [false, true])
      runCase(
        json ? 'emits thinking once in JSON' : 'streams the diagnostic before the answer arrives',
        async ({ run }) => {
          const r = await run([...(json ? ['--json'] : []), 'measure']);
          assert.equal(r.code, 0);
          if (json) {
            const rows = successful(r);
            assert.deepEqual(phases(rows), [
              'session',
              'turn_start',
              'step_start',
              'thinking',
              'text',
              'step_end',
              'turn_end',
              'final',
            ]);
            assert.ok(rows[3].text === 'first thought' && rows.at(-1).text === 'counted');
            assert.equal(r.stderr, '');
          } else {
            assert.equal(r.earlyDiagnostic, true, 'the CLI must observe a delta while the server holds the answer');
            assert.equal(r.stdout, 'counted\n');
            assert.ok(r.stderr === 'dsh: reasoning:\nfirst thought\n');
          }
        },
        async (b, r, wait) => {
          const stream = usageSSE('end_turn', { text: 'counted', reasoning: true, tools: false });
          const split = stream.indexOf('event: content_block_stop');
          r.writeHead(200, { 'Content-Type': 'text/event-stream' });
          r.write(stream.slice(0, split));
          if (!json) await wait('first thought');
          r.end(stream.slice(split));
        }
      );
    for (const readonly of [true, false])
      runCase(
        'applies ' + (readonly ? 'a read-only denial' : 'an extra writable grant') + ' inside the tool',
        async ({ run, root }) => {
          const sibling = join(root, 'receipts');
          await mkdir(sibling);
          const target = join(sibling, 'receipt.txt');
          const r = await run([
            '--json',
            '--add-dir',
            sibling,
            '--permission-mode',
            readonly ? 'read-only' : 'workspace-write',
            '--approval-policy',
            'never',
            'order',
          ]);
          const rows = successful(r);
          const result = rows.find((x) => x.type === 'tool_result');
          assert.equal(result?.status, readonly ? 'error' : 'completed');
          assert.equal(r.requests.length, 2);
          if (readonly) await assert.rejects(readFile(target), { code: 'ENOENT' });
          else assert.equal(await readFile(target, 'utf8'), 'seven');
        },
        (b, r) =>
          currentInput(b).hasText('order')
            ? messagesToolCalls(r, [
                {
                  type: 'tool_use',
                  name: 'write',
                  id: 'store',
                  input: { file_path: '../receipts/receipt.txt', content: 'seven' },
                },
              ])
            : messagesAnswer(r, 'done')
      );

    for (const variant of ['none', 'absent', 'link', 'escape', 'multi', 'observe']) {
      let step = 0;
      runCase(
        'checks grant ' + variant,
        async ({ run, root, cwd }) => {
          const sibling = join(root, 'receipts'),
            outside = join(root, 'outside'),
            tmp = join(root, 'scratch');
          await Promise.all([mkdir(outside), mkdir(tmp)]);
          if (variant === 'link') await symlink(outside, sibling, 'dir');
          else if (variant !== 'absent') await mkdir(sibling);
          if (variant === 'escape') await symlink(outside, join(sibling, 'escape'), 'dir');
          if (variant === 'observe') await writeFile(join(sibling, 'old.txt'), 'before');
          const extra = variant === 'none' ? [] : ['--add-dir', sibling];
          const r = await run(
            ['--json', ...extra, '--permission-mode', 'workspace-write', '--approval-policy', 'never', 'order'],
            { env: { TMPDIR: tmp, TMP: tmp, TEMP: tmp } }
          );
          const results = successful(r)
            .filter((x) => x.type === 'tool_result')
            .map((x) => x.status);
          if (variant === 'multi') {
            assert.deepEqual(results, ['completed']);
            for (const base of [sibling, cwd])
              assert.equal((await readFile(join(base, 'new.txt'), 'utf8')).trim(), 'seven');
          } else if (variant === 'observe') {
            assert.deepEqual(results, ['completed', 'completed']);
            assert.equal(await readFile(join(sibling, 'old.txt'), 'utf8'), 'after');
          } else {
            assert.deepEqual(results, ['error']);
            await assert.rejects(readFile(join(outside, 'new.txt')), { code: 'ENOENT' });
            await assert.rejects(readFile(join(sibling, 'new.txt')), { code: 'ENOENT' });
          }
        },
        (b, r) => {
          step++;
          let call;
          if (variant === 'observe') {
            const file_path = '../receipts/old.txt';
            if (step === 1) call = { name: 'read', input: { file_path } };
            if (step === 2)
              call = { name: 'edit', input: { file_path, old_string: 'before', new_string: 'after' } };
          } else if (step === 1)
            call =
              variant === 'multi'
                ? {
                    name: 'apply_patch',
                    input: {
                      input:
                        '*** Begin Patch\n*** Add File: new.txt\n+seven\n*** Add File: ../receipts/new.txt\n+seven\n*** End Patch',
                    },
                  }
                : {
                    name: 'write',
                    input: {
                      file_path: variant === 'escape' ? '../receipts/escape/new.txt' : '../receipts/new.txt',
                      content: 'unexpected',
                    },
                  };
          if (call) return messagesToolCalls(r, [{ type: 'tool_use', id: 'op' + step, ...call }]);
          return messagesAnswer(r, 'done');
        }
      );
    }

    runCase('joins task words and prints one plain answer', async ({ run }) => {
      const r = await run(['check', 'stock'], { input: 'ignored' });
      assert.equal(r.code, 0);
      assert.equal(r.stdout, 'ready\n');
      assert.equal(r.stderr, '');
      assert.equal(r.requests.length, 1);
      assert.ok(currentInput(r.requests[0]).hasText('check stock'));
    });
    runCase('targets the default model and publishes the configured inventory', async ({ run, cwd, archive }) => {
      const r = await run(['--json', '--permission-mode', 'read-only', '--approval-policy', 'never', 'quote'], {
        long: true,
      });
      const rows = successful(r);
      assert.deepEqual(phases(rows), happy);
      assert.ok(rows[0].cwd === cwd);
      assert.equal(rows[1].turn, 1);
      assert.equal(rows[2].step, 1);
      assert.equal(rows.at(-1).text, 'ready');
      assert.deepEqual(rows[4].usage, { inputTokens: 7, outputTokens: 1, totalTokens: 8 });
      assert.equal(r.requests[0].model, 'deepseek-flash');
      assert.deepEqual(r.requests[0].tools.map((t) => t.name).sort(), tools);
      const records = zstdSessionRows(await archive(rows[0].sessionId));
      assert.ok(records.some((e) => e.type === 'sandbox/mode' && e.data.mode === 'read-only'));
      assert.ok(records.some((e) => e.type === 'approval/policy' && e.data.policy === 'never'));
    });
    for (const [label, args, input, expected] of [
      ['implicit pipe', ['--json'], '  basket\n\n', '  basket\n\n'],
      ['single dash', ['--json', '-'], '读库存\n', '读库存\n'],
      ['option separator', ['--json', '--', '--json'], '', '--json'],
      ['plain slash prompt', ['--json', '/stock'], '', '/stock'],
    ])
      runCase('reads ' + label, async ({ run }) => {
        const r = await run(args, { input });
        assert.deepEqual(phases(successful(r)), happy);
        assert.ok(currentInput(r.requests[0]).hasText(expected));
      });
    for (const [label, args, fragment] of [
      ['mixed dash', ['--json', '-', 'two'], 'only task argument'],
      ['blank id', ['--json', '--session-id', '  ', 'one'], 'non-empty session id'],
      ['blank preset', ['--json', '--permission-mode', ' ', 'one'], 'non-empty preset'],
      ['relative grant', ['--json', '--add-dir', '../checkout', 'one'], 'absolute directory'],
      ['unknown approval', ['--json', '--approval-policy', 'always', 'one'], 'ask, never'],
      ['unknown flag', ['--json', '--unknown'], 'unknown option'],
      ['missing session', ['--json', '--session-id', 'missing', 'one'], 'does not exist'],
      ['invalid permission', ['--json', '--permission-mode', 'unknown', 'one'], 'unknown preset'],
      ['blank pipe', ['--json', '-'], 'task is required'],
    ])
      runCase('rejects ' + label + ' before model I/O', async ({ run }) => {
        const r = await run(args);
        assert.equal(r.code, 1);
        assert.equal(r.requests.length, 0);
        const rows = r.lines();
        assert.deepEqual(phases(rows), ['error']);
        assert.ok(rows[0].message.includes(fragment), fragment);
        if (['invalid permission', 'missing session', 'blank pipe'].includes(label))
          assert.ok(r.stderr.startsWith('dsh: '));
        else assert.equal(r.stderr, '');
      });
    runCase(
      'bounds incremental UTF-8 but never cuts the final answer',
      async ({ run }) => {
        const r = await run(['--json', 'wide']);
        const rows = successful(r);
        assert.equal(rows[3].truncated, true);
        assert.equal(rows[3].text, '货'.repeat(2730));
        assert.equal(rows.at(-1).text, '货'.repeat(12000));
        for (const line of r.stdout.trimEnd().split('\n').slice(0, -1))
          assert.ok(Buffer.byteLength(line) + 1 <= 32768);
      },
      (b, r) => messagesAnswer(r, '货'.repeat(12000))
    );
    runCase(
      'keeps partial text and fails on a token limit',
      async ({ run }) => {
        const r = await run(['--json', 'short']);
        assert.equal(r.code, 1);
        const rows = r.lines();
        assert.deepEqual(phases(rows), happy);
        assert.equal(rows.at(-1).text, 'partial');
        assert.equal(rows.at(-1).reason.kind, 'max-tokens');
      },
      (b, r) => messagesAnswer(r, 'partial', 9, 'max_tokens')
    );
    runCase('reports a missing credential as a failed turn', async ({ run }) => {
      const r = await run(['--json', 'stock'], { noKey: true });
      assert.equal(r.code, 1);
      assert.equal(r.requests.length, 0);
      const rows = r.lines();
      assert.deepEqual(
        phases(rows),
        happy.filter((x) => x !== 'text')
      );
      assert.equal(rows.at(-1).reason.error.code, 'MISSING_CREDENTIAL');
      assert.ok(r.stderr.includes('MISSING_CREDENTIAL'));
    });
    for (const missing of [false, true])
      runCase(
        'projects one ' + (missing ? 'failed' : 'successful') + ' read before the next step',
        async ({ run, cwd }) => {
          if (!missing) await writeFile(join(cwd, 'stock.txt'), 'stock seven');
          const r = await run(['--json', 'inventory']);
          const rows = successful(r);
          assert.deepEqual(phases(rows), [
            'session',
            'turn_start',
            'step_start',
            'tool_call',
            'tool_result',
            'step_end',
            'step_start',
            'text',
            'step_end',
            'turn_end',
            'final',
          ]);
          assert.equal(rows[3].tool, 'read');
          assert.deepEqual(rows[3].input, { file_path: 'stock.txt' });
          assert.equal(rows[3].callId, 'inspect');
          assert.equal(rows[4].callId, 'inspect');
          assert.equal(rows[4].status, missing ? 'error' : 'completed');
          if (missing) assert.ok(rows[4].error);
          else assert.ok(rows[4].result.includes('stock seven'));
          assert.equal(rows[5].usage.inputTokens, 5);
          assert.equal(rows[8].usage.inputTokens, 11);
          assert.equal(rows[6].step, 2);
          assert.equal(r.requests.length, 2);
          assert.ok(currentInput(r.requests[1]).hasResult('inspect'));
        },
        (b, r) =>
          currentInput(b).hasText('inventory')
            ? messagesToolCalls(
                r,
                [{ type: 'tool_use', name: 'read', id: 'inspect', input: { file_path: 'stock.txt' } }],
                5
              )
            : messagesAnswer(r, 'done', 11)
      );
  }
  for (const a of projectPorts)
    for (const b of projectPorts) {
      test(
        'CLI headless ' + a[0] + ' to ' + b[0] + ' adopts only this run and preserves a foreign cwd',
        { timeout: a[0] === 'Original' || b[0] === 'Original' ? 42000 : 18000 },
        (t) =>
          fixture(t, a, async ({ run, archive, root }) => {
            const first = successful(await run(['--json', 'first']));
            const id = first[0].sessionId;
            const second = successful(await run(['--json', '--session-id', id, 'second'], { port: b }));
            assert.deepEqual(phases(second), happy);
            assert.equal(second[1].turn, 2);
            assert.ok(second[0].sessionId === id);
            const before = await archive(id);
            const unrelated = join(root, 'other');
            await mkdir(unrelated);
            const third = await run(['--json', '--session-id', id, 'third'], { port: b, cwd: unrelated });
            assert.equal(third.code, 1);
            assert.equal(third.requests.length, 0);
            assert.deepEqual(phases(third.lines()), ['error']);
            assert.ok(before.equals(await archive(id)), 'rejected adoption must leave the log unchanged');
          })
      );
    }
}
