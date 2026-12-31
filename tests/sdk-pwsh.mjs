import assert from 'node:assert/strict';
import test from 'node:test';
import { readFile, mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

const persistent = await readFile(new URL('../examples/pwsh.patch.yml', import.meta.url), 'utf8');
const fresh = await readFile(new URL('../examples/pwsh-jobs.patch.yml', import.meta.url), 'utf8');
const hasRuntime = process.env.DSH_TEST_PWSH === '1';
export function registerPowerShell({
  projectPorts,
  withProject,
  projectCall: tool,
  projectText: text,
  projectDeadline,
}) {
  test('SDK PowerShell paths prefer installed 7, quoted PATH entries, then 5.1', async () => {
    const { candidatePowerShellPaths } = await import('../dist/ts/pwsh.js');
    const env = { ProgramFiles: 'D:\\Apps', SystemRoot: 'D:\\Windows', PATH: '"C:\\custom tools";; . ;E:\\bin' };
    assert.deepEqual(candidatePowerShellPaths(env), [
      'D:\\Apps\\PowerShell\\7\\pwsh.exe',
      'C:\\custom tools\\pwsh.exe',
      'E:\\bin\\pwsh.exe',
      'D:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe',
    ]);
  });

  for (const port of projectPorts) {
    const run = (label, patch, body, real = false) =>
      test(
        'SDK PowerShell ' + port[0] + ' ' + label,
        { ...projectDeadline(port), skip: real && !hasRuntime ? 'set DSH_TEST_PWSH=1 with pwsh on PATH' : false },
        (t) => withProject(t, port, patch, (x) => body(x, t))
      );
    const ps = (id, command, extra = {}) => tool(id, 'pwsh', { command, ...extra });
    const freshPS = (id, command, extra = {}) => ps(id, command, { description: 'check price', ...extra });
    run(
      'registers the persistent dialect and validates before opening a terminal',
      persistent,
      async ({ requests, invoke, shutdown }) => {
        const [first] = await invoke([ps('bad', '  ')]);
        const list = requests[0].body.tools;
        assert.deepEqual(
          list.map((t) => t.name),
          ['pwsh', 'read_image']
        );
        assert.equal(
          list[0].description,
          "Run commands in a PowerShell shell\n* When invoking this tool, the contents of the \"command\" parameter does NOT need to be XML-escaped.\n* You don't have access to the internet via this tool.\n* State is persistent across command calls and discussions with the user.\n* Use native Windows paths (C:\\...) and $env:NAME variables; this is PowerShell, not bash.\n* Please avoid commands that may produce a very large amount of output.\n* Please run long lived commands in the background, e.g. 'Start-Job' or start a server with Start-Process."
        );
        assert.deepEqual(list[0].input_schema, {
          type: 'object',
          properties: {
            command: {
              type: 'string',
              description: 'The PowerShell command to run. Relative path is preferred in the command.',
            },
          },
          required: ['command'],
        });
        assert.equal(first.error.code, 'INVALID_ARGS');
        assert.equal(text(first), 'Error: invalid arguments: command must be a non-empty string');
        await shutdown();
      }
    );
    run(
      'binds a configured persistent backend and reports unavailable terminals',
      persistent + '- id: persistent-pwsh\n  config: {backendType: noSuchType, description: PowerShell-example}\n',
      async ({ requests, invoke, shutdown }) => {
        const [r] = await invoke([ps('missing', 'Write-Output 3')]);
        assert.equal(requests[0].body.tools[0].description, 'PowerShell-example');
        assert.equal(r.error.code, 'NO_BACKEND');
        assert.equal(text(r), 'Error: no PTY backend registered for "noSuchType"');
        await shutdown();
      }
    );
    run(
      'offers independent commands and three job tools with the PowerShell contract',
      fresh,
      async ({ requests, invoke, shutdown }) => {
        const [r] = await invoke([freshPS('bad', '   ')]);
        const tools = requests[0].body.tools;
        assert.deepEqual(
          tools.map((t) => t.name),
          ['job_kill', 'job_list', 'job_output', 'pwsh', 'read_image']
        );
        const def = tools.find((t) => t.name === 'pwsh');
        assert.deepEqual(def.input_schema.required, ['description', 'command']);
        assert.equal(def.input_schema.properties.command.description, 'The PowerShell command to execute.');
        assert.ok(def.description.includes('PowerShell'));
        assert.ok(requests[0].body.system.includes('Non-zero exits are reported'));
        assert.equal(r.error.code, 'INVALID_ARGS');
        await shutdown();
      }
    );
    run(
      'retains variables, quotes a multi-line body and reports nonzero status',
      persistent,
      async ({ invoke, shutdown }) => {
        const rows = await invoke([
          ps('a', "$global:price=7; Write-Output '报价 🍎'"),
          ps('b', '$fee=2\r\nWrite-Output $($price+$fee)'),
          ps('c', "throw 'controlled'"),
          ps('d', '$null=1'),
        ]);
        assert.deepEqual(rows.map(text), ['报价 🍎', '9', '[exit code: 1]', '']);
        assert.ok(rows.every((x) => !x.message.isError));
        const [literal] = await invoke([ps('e', 'Write-Output \'$cash "ok" ' + String.fromCharCode(96) + "'")]);
        assert.equal(text(literal), '$cash "ok" ' + String.fromCharCode(96));
        await shutdown();
      },
      true
    );
    run(
      'starts a fresh terminal after exit without losing the preceding text',
      persistent,
      async ({ invoke, shutdown }) => {
        const [out] = await invoke([ps('a', "$global:price=7;Write-Output 'stop';exit 7")]);
        assert.equal(
          text(out),
          'stop\n[shell exited: code 7]\nThe persistent pwsh shell was reset; the next pwsh call starts from the workspace with a fresh current directory and environment.'
        );
        const [next] = await invoke([ps('b', "if($null -eq $price){Write-Output 'reset'}")]);
        assert.equal(text(next), 'reset');
        await shutdown();
      },
      true
    );
    run(
      'isolates independent state and preserves process streams and codes',
      fresh,
      async ({ invoke, shutdown }) => {
        const rows = await invoke([
          freshPS('a', "$global:price=7; Write-Output 'green'"),
          freshPS('b', "if($null -eq $price){Write-Output 'new'}"),
          freshPS('c', "Write-Output '账单'; [Console]::Error.Write('fee');exit 5"),
        ]);
        assert.deepEqual(
          rows.map(text).map((v) => v.replaceAll('\r\n', '\n')),
          ['green\n', 'new\n', '账单\n[stderr]\nfee\n[exit code: 5]']
        );
        await shutdown();
      },
      true
    );
    if (port[0] !== 'Original') {
      run(
        'keeps the line editor from saving tool inputs to interactive history',
        persistent,
        async ({ invoke, shutdown }) => {
          const [r] = await invoke([
            ps(
              'history',
              "if (!(Get-Module PSReadLine) -or (Get-PSReadLineOption).HistorySaveStyle -eq 'SaveNothing') { 'private' } else { 'recording' }"
            ),
          ]);
          assert.equal(text(r), 'private');
          await shutdown();
        },
        true
      );
    }

    run(
      'projects owner and terminal scope without forwarding host prompt variables',
      persistent,
      async ({ invoke, shutdown }) => {
        const cmd =
          "if ($env:DSH_SESSION_ID -and $env:DSH_PTY_SESSION_ID -and $env:DSH_SHELL -eq '1' -and $env:NO_COLOR -eq '1' -and !$env:PS1 -and !$env:PROMPT_COMMAND) { 'scoped' } else { 'incomplete' }";
        const [row] = await invoke([ps('scope', cmd)]);
        assert.equal(text(row), 'scoped');
        await shutdown();
      },
      true
    );

    run(
      'names the requested tool separately from a missing executable',
      fresh.replace('timeoutMs: 60000', 'timeoutMs: 60000, pwshPath: missing-lesson-pwsh'),
      async ({ invoke, shutdown }) => {
        const [r] = await invoke([freshPS('missing', '1')]);
        assert.equal(r.error.code, 'SUBPROCESS_SPAWN_NOT_FOUND');
        assert.equal(
          text(r),
          'Error: cannot start "pwsh": the program or the working directory does not exist (spawn missing-lesson-pwsh ENOENT)'
        );
        await shutdown();
      }
    );
    run(
      'clips UTF-16 safely, keeps deliberate blank lines and resolves the latest native exit',
      persistent + '- id: persistent-pwsh\n  config: {maxOutputChars: 4}\n',
      async ({ invoke, shutdown }) => {
        const rows = await invoke([
          ps('a', "Write-Output 'aaa🍎xy'"),
          ps('b', "Write-Output 'AB';Write-Output ''"),
          ps('c', '$global:LASTEXITCODE=4'),
          ps('d', "'back'"),
        ]);
        assert.equal(
          text(rows[0]),
          'aaa<response clipped><NOTE>To save on context only part of this file has been shown to you. You should retry this tool after you have searched inside the file with Select-String in order to find the line numbers of what you are looking for.</NOTE>'
        );
        assert.deepEqual(rows.slice(1).map(text), ['AB\n', '[exit code: 4]', 'back']);
        await shutdown();
      },
      true
    );
    run(
      'polls a silent command without submitting the script again',
      persistent,
      async ({ invoke, shutdown }) => {
        const [r, next] = await invoke([
          ps('once', '$global:n=[int]$n+1;Start-Sleep -Milliseconds 500;Write-Output $n'),
          ps('after', 'Write-Output $n'),
        ]);
        assert.deepEqual([text(r), text(next)], ['1', '1']);
        await shutdown();
      },
      true
    );

    run(
      'starts the next command in the project after a timed-out send',
      // Keep this send active until expiry. The silent send above covers
      // empty retries separately. Otherwise the deadline can land in the
      // gap between retries and the original rejects a pre-aborted send.
      persistent + '- id: persistent-pwsh\n  config: {timeoutMs: 2200}\n',
      async ({ invoke, workspace, shutdown }) => {
        await mkdir(join(workspace, 'inner'));
        const [first, second] = await invoke([
          ps('a', 'Set-Location inner; $global:price=7'),
          ps('b', "Write-Output $price;for($i=0;$i -lt 300;$i++){Write-Output '.'; Start-Sleep -Milliseconds 25}"),
        ]);
        assert.equal(text(first), '');
        // The original interrupt races the prompt redraw. Accept exactly
        // the optional tail after at least one complete progress line.
        assert.equal(
          text(second).replace(/\n7\n(?:\.\n)+(?:dsh> \n)?The persistent/, '\n7\nThe persistent'),
          'Your command timed out after 2 seconds or experienced an OOM error. Below is partial output:\n7\nThe persistent pwsh shell was reset; the next pwsh call starts from the workspace with a fresh current directory and environment.'
        );
        const [after] = await invoke([ps('c', "if ($null -eq $price -and (Test-Path inner)) {'reset'}")]);
        assert.equal(text(after), 'reset');
        await shutdown();
      },
      true
    );
    run(
      'applies a workdir to just one independent process',
      fresh,
      async ({ invoke, workspace, shutdown }) => {
        await mkdir(join(workspace, 'inner'));
        const rows = await invoke([
          freshPS('a', '(Get-Location | Split-Path -Leaf)', { workdir: 'inner' }),
          freshPS('b', '(Get-Location | Split-Path -Leaf)'),
        ]);
        assert.deepEqual(
          rows.map(text).map((v) => v.trim()),
          ['inner', 'project']
        );
        await shutdown();
      },
      true
    );

    run(
      'tracks non-interactive PowerShell until a single background collection',
      fresh,
      async ({ events, invoke, workspace, shutdown }) => {
        const cmd = "while (!(Test-Path release)) {Start-Sleep -Milliseconds 25};Write-Output 'ready'";
        const [start] = await invoke([freshPS('a', cmd, { run_in_background: true })]);
        const id = text(start).match(/^started background job (pwsh-[a-zA-Z0-9-]+)$/)?.[1];
        assert.ok(id);
        const [list] = await invoke([tool('ls', 'job_list', {})]);
        assert.ok(text(list).includes(id + ' [pwsh] running'));
        await writeFile(join(workspace, 'release'), '');
        const [out] = await invoke([tool('o', 'job_output', { job_id: id, wait: true, timeout_ms: 4000 })]);
        assert.equal(text(out).replaceAll('\r\n', '\n'), 'ready\n[status: completed, exit code: 0]');
        assert.deepEqual(
          events()
            .filter((e) => e.type === 'job/registered')
            .map((e) => e.data.kind),
          ['pwsh']
        );
        assert.equal(events().filter((e) => e.type === 'job/settled').length, 1);
        await shutdown();
      },
      true
    );
  }
}
