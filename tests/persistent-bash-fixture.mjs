import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { readFile, stat, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';

export const nativeToolNames = ['bash', 'read_image'];
export const nativeToolTokens = 306;
export const patchedToolTokens = 194;
export const bashReset = 'The persistent bash shell was reset; the next bash call starts from the workspace with a fresh current directory and environment.';
const clipped = '<response clipped><NOTE>To save on context only part of this file has been shown to you. You should retry this tool after you have searched inside the file with `grep -n` in order to find the line numbers of what you are looking for.</NOTE>';
const lostPrefix = '<response clipped><NOTE>The beginning of this command output was dropped by the terminal scrollback limit. The following text is the earliest retained output.</NOTE>\n';
const shellState = 'printf "%s|%s" "${PWD##*/}" "${DSH_FIXTURE_STATE:-empty}"';

export const bashCases = [
  { prompt: 'shell seed', command: 'cd sub && export DSH_FIXTURE_STATE=trial && printf seeded', output: 'seeded', code: 0 },
  { prompt: 'shell state', command: shellState, output: 'sub|trial', code: 0 },
  { prompt: 'shell scope', sessionId: 'separate', command: shellState, output: 'workspace|empty', code: 0 },
  { prompt: 'shell status', command: 'printf status; (exit 7)', output: 'status', code: 7 },
  { prompt: 'shell terminal', command: '[ -t 0 ] && [ -t 1 ] && printf "%s|%s" "${PWD##*/}" "$DSH_FIXTURE_STATE"', output: 'sub|trial', code: 0 },
  { prompt: 'shell newline', command: 'printf \'\\360\\237\\247\\252 %s\\n\' "!"\nprintf "%s" "quote: \u0027"', output: "🧪 !\nquote: '", code: 0 },
  { prompt: 'shell exit', command: 'printf bye; exit 6', result: `byeexit\n[shell exited: code 6]\n${bashReset}` },
  { prompt: 'shell fresh', command: shellState, output: 'workspace|empty', code: 0 },
];

export const bashLimitsPatch = '- id: persistent-bash\n  config:\n    timeoutMs: 1500\n    maxOutputChars: 8\n';
export const bashLimitCases = [
  { prompt: 'shell clip', command: "export DSH_FIXTURE_STATE=trial; printf '1234567\\360\\237\\247\\252more'", output: '1234567' + clipped, code: 0 },
  { prompt: 'shell timeout', command: "printf 'partial-output'; sleep 4", result:
    `Your command timed out after 2 seconds or experienced an OOM error. Below is partial output:\npartial-${clipped}\n[Command timed out or OOM]\n${bashReset}` },
  { prompt: 'shell after timeout', command: 'printf "%s" "${DSH_FIXTURE_STATE:-empty}"', output: 'empty', code: 0 },
];
export const bashOutputCases = [
  { prompt: 'shell carriage return', command: "printf 'OLD\\rNEW\\n'", output: 'OLD\nNEW', code: 0 },
  { prompt: 'shell split newline', command: "stty -onlcr; printf 'FIRST\\r'; sleep 0.1; printf '\\nSECOND'; stty onlcr", output: 'FIRST\nSECOND', code: 0 },
  { prompt: 'shell split colors', command: "printf 'before\\033[3'; sleep 0.1; printf '1mRED\\033[0m after'", output: 'beforeRED after', code: 0 },
  { prompt: 'shell terminal controls', command: "printf 'a\\033]0;part\\033x-title\\033'; sleep 0.1; printf '\\\\b\\0337c\\007|ABX\\bC'", output: 'abc|ABX\bC', code: 0 },
  { prompt: 'shell long title', command: "printf 'start\\033]0;'; printf '%080000d' 0; printf '\\007finish'", output: 'startfinish', code: 0 },
];
const rows = (first, last) => Array.from({ length: last - first + 1 }, (_, index) => first + index).join('\n');
const clip = text => text.slice(0, 16000) + clipped;
const rowCommand = count => `stty -onlcr; printf 'EARLY\\n'; seq 1 ${count}; printf 'LATE\\n'; stty onlcr`;
const longRow = "printf '%050000d' 0 | tr 0 A; printf '%0250000d' 0 | tr 0 B; printf 'TAIL'";
const pagedRow = leading => clip('A'.repeat(leading) + 'B'.repeat(16000));

export const bashScrollbackCases = [
  { prompt: 'shell before line cap', command: rowCommand(9990), output: clip(`EARLY\n${rows(1, 9990)}\nLATE`), code: 0 },
  { prompt: 'shell beyond line cap', command: rowCommand(10020), output: lostPrefix + clip(`${rows(24, 10020)}\nLATE`), code: 0 },
  { prompt: 'shell capped page', command: longRow, output: pagedRow(12070), code: 0 },
  { prompt: 'shell utf8 page edge', command: "printf 'ASCII\\360\\237\\247\\252'; printf '%0262072d' 0 | tr 0 B", output: clip('B'.repeat(16000)), code: 0 },
  { prompt: 'shell beyond byte cap', command: "head -c 4194304 /dev/zero | tr '\\000' A; printf LAST", output: lostPrefix + clip('A'.repeat(16000)), code: 0 },
  { prompt: 'shell after eviction', command: 'printf fresh', output: 'fresh', code: 0 },
  { prompt: 'shell default size', command: 'stty size', output: '40 160', code: 0 },
  { prompt: 'shell long row exits', command: `${longRow}; exit 7`, result: `${pagedRow(12135)}\n[shell exited: code 7]\n${bashReset}` },
  { prompt: 'shell line cap exits', command: `${rowCommand(10020)}; exit 7`,
    result: `${lostPrefix}${clip(`EARLY\n${rows(1, 10020)}\nLATE`)}\n[shell exited: code 7]\n${bashReset}` },
];
const shellLaunch = `if shopt -oq posix; then mode=on; else mode=off; fi; printf '%s|%s|%s|%s|%s|%s' "${'${0##*/}'}" "$mode" "$TERM" "$PAGER" "$GIT_PAGER" "$DSH_SHELL"`;
const terminalPatch = fields => `- id: terminal-bash\n  config:\n${fields.map(row => '    ' + row + '\n').join('')}`;
const sizedTerminal = executable => terminalPatch(['rows: 17', 'cols: 59', 'scrollbackLines: 12',
  'scrollbackMaxBytes: 1024', 'maxReadBytes: 256', 'shellDialect: bash',
  `shellPath: ${JSON.stringify(executable)}`, 'shellArgs: [--noprofile, --norc, --posix, -i]']);
const namedTerminal = terminalPatch(['backendType: fixture-shell', 'rows: 19', 'cols: 72']);

export const bashTerminalScenarios = {
  'persistent-bash-terminal': {
    patches: executable => [sizedTerminal(executable)],
    cases: [
      { prompt: 'configured terminal launch', command: shellLaunch, output: 'fixture-bash|on|dumb|cat|cat|1', code: 0 },
      { prompt: 'configured terminal size', command: 'stty size', output: '17 59', code: 0 },
      { prompt: 'configured terminal rows', command: rowCommand(18), output: lostPrefix + `${rows(10, 18)}\nLATE` + clipped, code: 0 },
      { prompt: 'configured terminal page', command: "printf '%050d' 0 | tr 0 A; printf '%0500d' 0 | tr 0 B", output: 'B'.repeat(186), code: 0 },
      { prompt: 'configured terminal bytes', command: "printf '%01200d' 0 | tr 0 C", output: lostPrefix + 'C'.repeat(186) + clipped, code: 0 },
      { prompt: 'configured terminal fresh', command: 'printf fresh', output: 'fresh', code: 0 },
    ],
  },
  'persistent-bash-terminal-order': {
    patches: executable => [sizedTerminal(executable), terminalPatch(['cols: 71'])],
    cases: [
      { prompt: 'replacement terminal size', command: 'stty size', output: '40 71', code: 0 },
      { prompt: 'replacement terminal launch', command: shellLaunch, output: 'bash|off|dumb|cat|cat|1', code: 0 },
    ],
  },
  'persistent-bash-terminal-one-line': {
    patches: () => [terminalPatch(['scrollbackLines: 1'])],
    cases: [
      { prompt: 'one line capture', command: 'export DSH_FIXTURE_STATE=AGAIN; printf HELLO', result: lostPrefix + 'HELLO' + clipped },
      { prompt: 'one line followup', command: 'printf "%s" "$DSH_FIXTURE_STATE"', result: lostPrefix + 'AGAIN' + clipped },
    ],
  },
  'persistent-bash-terminal-small-page': {
    patches: () => [terminalPatch(['maxReadBytes: 64'])],
    cases: [{ prompt: 'small read capture', command: 'printf HELLO', frameNonce: true,
      result: lostPrefix + 'PERSISTENT_BASH_END_<nonce>:0\ndsh> ' + clipped }],
  },
  'persistent-bash-terminal-invalid': {
    patches: () => [terminalPatch(['scrollbackMaxBytes: 128', 'maxReadBytes: 129'])],
    cases: [{ prompt: 'invalid terminal tool', command: 'printf SHOULD_NOT_RUN',
      result: 'Error: no PTY backend registered for "shell"', isError: true }],
  },
  'persistent-bash-terminal-named': {
    patches: () => [namedTerminal, '- id: persistent-bash\n  config:\n    backendType: fixture-shell\n'],
    toolTokens: patchedToolTokens,
    cases: [{ prompt: 'named terminal size', command: 'stty size', output: '19 72', code: 0 }],
  },
  'persistent-bash-terminal-missing': {
    patches: () => [namedTerminal],
    cases: [{ prompt: 'missing default terminal', command: 'stty size',
      result: 'Error: no PTY backend registered for "shell"', isError: true }],
  },
};
const terminalReader = [
  'const [query,expected]=process.argv.slice(1),input=process.stdin,output=process.stdout;',
  'let reply="",settle;function finish(){input.setRawMode(false);input.pause();',
  'output.write("PROBE_"+(reply===expected?"MATCH":reply?"DIFFERENT":"MISSING")+"\\n");}',
  'const deadline=setTimeout(finish,650);input.setRawMode(true);input.resume();',
  'input.on("data",data=>{reply+=data.toString("hex");if(reply.length>=expected.length&&!settle){',
  'clearTimeout(deadline);settle=setTimeout(finish,20);}});',
  'const bytes=Buffer.from(query,"hex");output.write(bytes.subarray(0,-1));',
  'setTimeout(()=>output.write(bytes.subarray(-1)),60);',
].join('');

function terminalQuery(prompt, query, reply, prefix = '', sessionId) {
  return { prompt, command: "node -e '" + terminalReader + "' " + query + ' ' + reply,
    output: prefix + 'PROBE_MATCH', code: 0, sessionId };
}

export const bashProtocolCases = [
  terminalQuery('terminal cursor', '1b5b333b35481b5b366e', '1b5b333b3552'),
  terminalQuery('terminal private cursor', '1b5b333b35481b5b3f366e', '1b5b3f333b3552'),
  terminalQuery('terminal device status', '1b5b356e', '1b5b306e'),
  terminalQuery('terminal primary attributes', '1b5b63', '1b5b3f313b3263'),
  terminalQuery('terminal secondary attributes', '1b5b3e63', '1b5b3e303b3237363b3063'),
  terminalQuery('terminal wrapped cursor', '1b5b333b3136304878791b5b366e', '1b5b343b3252', 'xy'),
  terminalQuery('terminal wide character', '1b5b343b313048e7958c1b5b366e', '1b5b343b313252', '界'),
  terminalQuery('terminal backspace', '1b5b313b37487878081b5b366e', '1b5b313b3852', 'xx\b'),
  terminalQuery('terminal origin default', '1b5b3f362470', '1b5b3f363b322479'),
  { prompt: 'terminal enable origin mode', command: "printf '\\033[?6h'", result: '[Command finished with exit code 0]' },
  terminalQuery('terminal origin retained', '1b5b3f362470', '1b5b3f363b312479'),
  terminalQuery('terminal origin isolated', '1b5b3f362470', '1b5b3f363b322479', '', 'separate'),
];

export const bashInterruptPatch = '- id: terminal-bash\n  config:\n    idleSilenceMs: 1600\n'
  + '- id: persistent-bash\n  config:\n    timeoutMs: 1200\n';

function bashTimeout(text) {
  return `Your command timed out after 1 seconds or experienced an OOM error. Below is partial output:\n${text}\n[Command timed out or OOM]\n${bashReset}`;
}

function interruptedProgram(prompt, start, tail, code, raw = false) {
  const rawMode = raw ? 'process.stdin.setRawMode(true);' : '';
  const restoreMode = raw ? 'process.stdin.setRawMode(false);' : '';
  const exit = code === undefined ? '' : `process.exit(${code});`;
  const program = `${rawMode}process.on("SIGINT",()=>{${restoreMode}process.stdout.write(${JSON.stringify(tail + '\n')});${exit}});`
    + `process.stdout.write(${JSON.stringify(start + '\n')});setTimeout(()=>{},5000)`;
  const footer = code === undefined ? '' : `\n__DSH_PERSISTENT_BASH_END_<nonce>:${code}\ndsh> `;
  return { prompt, command: `export DSH_FIXTURE_STATE=old; node -e '${program}'`, frameNonce: code !== undefined,
    result: bashTimeout(`${start}\n${tail}${footer}`) };
}

export const bashInterruptCases = [
  interruptedProgram('foreground handles timeout', 'STARTED', 'INTERRUPTED', 23),
  { prompt: 'shell reset after interrupt', command: 'printf "%s" "${DSH_FIXTURE_STATE:-empty}"', output: 'empty', code: 0 },
  interruptedProgram('raw foreground handles timeout', 'RAW_STARTED', 'RAW_INTERRUPTED', 24, true),
  // A new foreground process emits the marker and then keeps the same PID
  // through exec. The default SIGINT case should not depend on Node startup.
  { prompt: 'foreground terminates on timeout', command: 'bash --noprofile --norc -c \'printf "DEFAULT_STARTED\\n"; exec sleep 5\'', frameNonce: true,
    result: bashTimeout('DEFAULT_STARTED\n\n__DSH_PERSISTENT_BASH_END_<nonce>:130\ndsh> ') },
  interruptedProgram('foreground stays after interrupt', 'WAIT_STARTED', 'WAIT_INTERRUPTED'),
  { prompt: 'shell reset after foreground silence', command: 'printf "%s" "${DSH_FIXTURE_STATE:-empty}"', output: 'empty', code: 0 },
  { prompt: 'bash builtin interrupted on timeout', command: "printf BUILTIN_STARTED; read -r user_line",
    result: bashTimeout('BUILTIN_STARTED\ndsh> ') },
];

export const bashBackpressureCases = [
  { prompt: 'protocol busy timeout', frameNonce: true,
    command: `node -e 'process.stdin.setRawMode(true);process.stdout.write("PROTOCOL_BEFORE"+"\\x1b[5n".repeat(4000));setTimeout(()=>{},2600)'`,
    result: bashTimeout('PROTOCOL_BEFORE\n__DSH_PERSISTENT_BASH_END_<nonce>:130\ndsh> ') },
  { prompt: 'protocol busy recovery', command: 'printf FRESH', output: 'FRESH', code: 0 },
];

export const bashShutdownCase = { prompt: 'cancel a running raw foreground program',
  command: `node -e 'const fs=require("node:fs");process.stdin.setRawMode(true);process.on("SIGINT",()=>{fs.writeFileSync("synthetic-signal","seen");process.exit(23)});fs.writeFileSync("synthetic-ready","ready");setTimeout(()=>{},5000)'` };

const startupTimeout = { isError: true, code: 'STARTUP_TIMEOUT', result: 'Error: PTY shell did not reach readiness before startup timeout' };
const startupScenarios = {
  'persistent-bash-startup-exit': { start: 'exit 7', expectation: { isError: true, code: 'STARTUP_EXITED', result: 'Error: PTY shell exited during startup' } },
  'persistent-bash-startup-silent': { start: 'exec /bin/sleep 3', expectation: startupTimeout },
  'persistent-bash-startup-prompt': { start: "printf 'dsh> '; exec /bin/sleep 3", expectation: startupTimeout },
  'persistent-bash-startup-deadline': { start: 'exec /bin/sleep 5', terminalMs: 2800, toolMs: 1600,
    expectation: { isError: true, result: 'Error: PERSISTENT_BASH_TIMEOUT after 1600ms' } },
  'persistent-bash-startup-output': { start: 'printf BOOT; /bin/sleep 2.8', terminalMs: 2000, idleSilenceMs: 250, toolMs: 6000,
    expectation: { output: 'SYNTHETIC_EXECUTED', code: 0 } },
};

export const bashStartupScenarios = Object.fromEntries(Object.entries(startupScenarios).map(([mode, options]) => [mode, { ...options, cases: [
  { prompt: `${mode} first command`, command: 'printf SYNTHETIC_EXECUTED', ...options.expectation },
  { prompt: `${mode} next command`, command: 'printf SYNTHETIC_FRESH', output: 'SYNTHETIC_FRESH', code: 0 },
] }]));

export async function bashStartupPatch(root, scenario) {
  const shell = join(root, 'fixture-startup');
  const { start, terminalMs = 1000, toolMs = 2000, idleSilenceMs = 3000, disposeGraceMs = 200, readiness = '' } = scenario;
  // Starting a newly created executable can dominate a short readiness
  // interval. Run the same interpreter with the source file. Keep $0.seen, the
  // second interactive shell and both deadlines unchanged.
  await writeFile(shell, `#!/bin/sh\nif [ ! -e "$0.seen" ]; then\n  : > "$0.seen"\n  ${start}\nfi\nexec /bin/bash --noprofile --norc -i\n`, { mode: 0o600 });
  return `- id: terminal-bash\n  config:\n    shellPath: /bin/sh\n    shellArgs: ${JSON.stringify([shell])}\n    timeoutMs: ${terminalMs}\n    idleSilenceMs: ${idleSilenceMs}\n    disposeGraceMs: ${disposeGraceMs}\n${readiness}`
    + `- id: persistent-bash\n  config:\n    timeoutMs: ${toolMs}\n`;
}

export function assertBashStartup(event, item) {
  assert.equal(event.data.message.isError, item.isError ?? false, item.prompt);
  const code = item.isError ? item.code : undefined;
  assert.equal(event.data.error?.code, code, item.prompt);
  assert.equal(event.data.error?.name, code ? 'TerminalError' : undefined, item.prompt);
}

const initRejected = { isError: true, code: 'INIT_REJECTED', result: 'Error: persistent bash shell did not accept initialization' };
const missingBackend = { isError: true, code: 'NO_BACKEND', result: 'Error: no PTY backend registered for "shell"' };
const commandAccepted = { output: 'SYNTHETIC_EXECUTED', code: 0 };
const commandWithDelayedPrompt = String.raw`PROMPT_COMMAND='printf "\033]133;D;0\007ds"; /bin/sleep 0.8; printf complete > synthetic-tail-complete; PS1="h> "'; printf SYNTHETIC_EXECUTED`;

const readinessScenarios = {
  'persistent-bash-readiness-zero': { expected: initRejected, earlyInput: 'setup' },
  'persistent-bash-readiness-extended': { tailGrace: 1000, expected: commandAccepted },
  'persistent-bash-readiness-invalidated': { tailGrace: 1000, invalidated: true, expected: initRejected, earlyInput: 'setup' },
  'persistent-bash-readiness-init-hold': { tailGrace: 1000, initFirst: true, expected: commandAccepted, setupAccepted: true },
  'persistent-bash-readiness-init-timeout': { initFirst: true, initStalled: true, expected: initRejected, setupAccepted: true },
  'persistent-bash-readiness-invalid-handoff': { poll: 100, disabled: true, expected: missingBackend },
  'persistent-bash-readiness-invalid-tail': { tailGrace: 10, disabled: true, expected: missingBackend },
  'persistent-bash-readiness-active-zero': { active: true, expected: commandAccepted },
  'persistent-bash-readiness-active-extended': { active: true, tailGrace: 1000, expected: commandAccepted, tailComplete: true },
};

export const bashReadinessScenarios = Object.fromEntries(Object.entries(readinessScenarios).map(([mode, scenario]) => {
  const cases = [{ prompt: `${mode} first command`, command: scenario.active ? commandWithDelayedPrompt : 'printf SYNTHETIC_EXECUTED', ...scenario.expected }];
  if (!scenario.active && !scenario.disabled) {
    cases.push({ prompt: `${mode} next command`, command: 'printf SYNTHETIC_FRESH', output: 'SYNTHETIC_FRESH', code: 0 });
  }
  return [mode, { ...scenario, cases, macOSOnly: !scenario.active && !scenario.disabled && !scenario.initStalled }];
}));

export async function bashReadinessPatch(root, workspace, scenario) {
  const readiness = `    pollIntervalMs: ${scenario.poll ?? 25}\n    handoffGraceMs: 50\n    promptTailGraceMs: ${scenario.tailGrace ?? 0}\n`;
  if (scenario.active) return `- id: terminal-bash\n  config:\n    idleSilenceMs: 100\n    disposeGraceMs: 200\n${readiness}`;
  const acceptSetup = String.raw`printf '\033]133;D;0\007dsh> '
IFS= read -r -t 3 initial || exit 11
if [ "$initial" != 'stty -echo; set +H' ]; then exit 12; fi
printf yes > synthetic-setup-accepted
`;
  const delayedPrompt = String.raw`printf '\033]133;'
/bin/sleep 0.04
printf 'D;0\007ds${scenario.invalidated ? 'X' : ''}'
if IFS= read -r -t 1 early; then
  if [ "$early" = 'stty -echo; set +H' ]; then
    printf setup > synthetic-early-input
  else
    printf command > synthetic-early-input
  fi
  exit 7
fi
exec /bin/bash --noprofile --norc -i
`;
  const script = join(workspace, 'fixture-readiness.sh');
  await writeFile(script, (scenario.initFirst ? acceptSetup : '') + (scenario.initStalled ? 'exec /bin/sleep 3\n' : delayedPrompt));
  return bashStartupPatch(root, { start: 'exec /bin/bash ./fixture-readiness.sh', readiness,
    idleSilenceMs: scenario.initStalled ? 3000 : 100, terminalMs: scenario.initStalled ? 1000 : 2500, toolMs: 5000 });
}

export async function observeBashReadiness(root, workspace) {
  const exists = path => stat(path).then(() => true, error => {
    if (error.code !== 'ENOENT') throw error;
    return false;
  });
  const [started, setupAccepted, tailComplete, earlyInput] = await Promise.all([
    exists(join(root, 'fixture-startup.seen')),
    exists(join(workspace, 'synthetic-setup-accepted')),
    exists(join(workspace, 'synthetic-tail-complete')),
    readFile(join(workspace, 'synthetic-early-input'), 'utf8').catch(error => {
      if (error.code !== 'ENOENT') throw error;
    }),
  ]);
  return { started, setupAccepted, tailComplete, earlyInput };
}

export function assertBashReadiness(observation, scenario) {
  assert.deepEqual(observation, { started: !scenario.active && !scenario.disabled, setupAccepted: !!scenario.setupAccepted,
    tailComplete: !!scenario.tailComplete, earlyInput: scenario.earlyInput });
}

const partialOutputPatch = ({ terminalTimeoutMs = 2500, scrollback = '' } = {}) =>
  `- id: terminal-bash\n  config:\n    timeoutMs: ${terminalTimeoutMs}\n    disposeGraceMs: 200\n    idleSilenceMs: 100\n    pollIntervalMs: 25\n    handoffGraceMs: 50\n${scrollback}`
  + '- id: persistent-bash\n  config:\n    timeoutMs: 2200\n';

export const bashPartialScenarios = {
  'persistent-bash-partial-exec': { patch: partialOutputPatch(), cases: [
    { prompt: 'replace shell without a footer', command: String.raw`export LESSON_REEXEC=continued; printf 'BEFORE_EXEC\n'; exec /bin/bash --noprofile --norc -i`,
      result: 'BEFORE_EXEC\ndsh> ' },
    { prompt: 'read variable from replacement shell', command: 'printf "%s" "${LESSON_REEXEC:-missing}"', output: 'continued', code: 0 },
  ] },
  'persistent-bash-partial-interrupt': { patch: partialOutputPatch(), cases: [
    { prompt: 'interrupt shell before its footer', command: String.raw`export LESSON_SELF_INT=alive; printf 'BEFORE_SELF_INT\n'; kill -s INT "$$"`,
      result: 'BEFORE_SELF_INT\n\ndsh> ' },
    { prompt: 'read variable from interrupted shell', command: 'printf "%s" "${LESSON_SELF_INT:-missing}"', output: 'alive', code: 0 },
  ] },
  'persistent-bash-partial-repoll': { patch: partialOutputPatch({ terminalTimeoutMs: 350 }), cases: [
    { prompt: 'wait for real prompt through several idle rounds',
      command: String.raw`printf 'BEFORE_WAIT\ndsh> '; /bin/sleep 0.65; printf '\nLATE\n'; exec /bin/bash --noprofile --norc -i`,
      result: 'BEFORE_WAIT\ndsh> \nLATE\ndsh> ' },
  ] },
  'persistent-bash-partial-foreground': { patch: partialOutputPatch(), cases: [
    { prompt: 'do not settle on a foreground child prompt',
      command: String.raw`node -e 'process.stdout.write("FOREGROUND\n\x1b]133;D;0\x07dsh> ");setTimeout(()=>{process.stdout.write("CONTINUED");setTimeout(()=>{},250)},600)'`,
      output: 'FOREGROUND\ndsh> CONTINUED', code: 0 },
  ] },
  'persistent-bash-partial-scrollback': { patch: partialOutputPatch({ scrollback: '    scrollbackLines: 12\n    maxReadBytes: 4096\n' }), cases: [
    { prompt: 'recover partial output after dropping the command start',
      command: String.raw`printf 'EARLIEST\n'; for ((i=0;i<60;i++)); do printf 'L%02d\n' "$i"; done; exec /bin/bash --noprofile --norc -i`,
      result: lostPrefix + ['EARLIEST', ...Array.from({ length: 60 }, (_, index) => `L${String(index).padStart(2, '0')}`), 'dsh> '].join('\n') + clipped },
  ] },
};

const sendBufferPatch = (idleSilenceMs, maxOutputChars = 16000) =>
  '- id: terminal-bash\n  config:\n    timeoutMs: 2500\n    disposeGraceMs: 200\n'
  + '    scrollbackLines: 4\n    maxReadBytes: 256\n    pollIntervalMs: 25\n    handoffGraceMs: 50\n'
  + `    idleSilenceMs: ${idleSilenceMs}\n    promptTailGraceMs: 0\n- id: persistent-bash\n  config:\n    timeoutMs: 5000\n    maxOutputChars: ${maxOutputChars}\n`;
const exitWithoutFooter = "/bin/sleep 0.06; exec /bin/sh -c 'exit 7'";
const spacedOutput = gap => String.raw`printf 'EARLIEST\n%0100d\n' 0; /bin/sleep ${gap}; printf 'MIDDLE\n%0100d\n' 1; /bin/sleep ${gap}; printf 'LATEST\n%0100d\n' 2; ${exitWithoutFooter}`;
const finalBlock = ['LATEST', '2'.padStart(100, '0')];
const bufferedOutput = lines =>
  `${lostPrefix}${lines.join('\n')}${clipped}\n[shell exited: code 7]\n${bashReset}`;

export const bashSendBufferScenarios = {
  'persistent-bash-send-buffer-productive': { patch: sendBufferPatch(360), cases: [
    { prompt: 'retain every productive send', command: spacedOutput(0.57),
      result: bufferedOutput(['EARLIEST', '0'.repeat(100), 'MIDDLE', '1'.padStart(100, '0'), ...finalBlock]) },
  ] },
  'persistent-bash-send-buffer-empty': { patch: sendBufferPatch(400), cases: [
    { prompt: 'replace the fallback on an empty send',
      command: String.raw`printf 'EARLIEST\n%0100d\n' 0; /bin/sleep 1.1; printf 'LATEST\n%0100d\n' 2; ${exitWithoutFooter}`,
      result: bufferedOutput(finalBlock) },
  ] },
  'persistent-bash-send-buffer-truncated': { patch: sendBufferPatch(360), cases: [
    { prompt: 'apply the byte cap to each send independently',
      command: String.raw`printf 'EARLIEST\n%0300d\n' 0; /bin/sleep 0.57; printf 'LATEST\n%0100d\n' 2; ${exitWithoutFooter}`,
      result: bufferedOutput(['0'.repeat(255), ...finalBlock]) },
  ] },
  'persistent-bash-send-buffer-output-limit': { patch: sendBufferPatch(360, 12), cases: [
    { prompt: 'clip the assembled fallback from its beginning', command: spacedOutput(0.57),
      result: bufferedOutput(['EARLIEST', '000']) },
  ] },
};

export const bashDisposalScenarios = {
  'persistent-bash-dispose-grace': { disposeGraceMs: 650, graceful: true, startup: true, cases: [
    { prompt: 'dispose unready shell gracefully', command: 'printf SYNTHETIC_EXECUTED', ...startupTimeout },
    { prompt: 'reuse session after graceful cleanup', command: 'printf SYNTHETIC_FRESH', output: 'SYNTHETIC_FRESH', code: 0 },
  ] },
  'persistent-bash-dispose-kill': { disposeGraceMs: 90, graceful: false, startup: true, cases: [
    { prompt: 'dispose unready shell with short grace', command: 'printf SYNTHETIC_EXECUTED', ...startupTimeout },
    { prompt: 'reuse session after forced cleanup', command: 'printf SYNTHETIC_FRESH', output: 'SYNTHETIC_FRESH', code: 0 },
  ] },
  'persistent-bash-dispose-shutdown': { disposeGraceMs: 650, graceful: true, startup: false, cases: [
    { prompt: 'keep a terminal-owned background job running until shutdown',
      command: '{ node ./fixture-dispose-root.cjs </dev/null >/dev/null 2>&1 & } 2>/dev/null; printf SYNTHETIC_BACKGROUND', output: 'SYNTHETIC_BACKGROUND', code: 0 },
  ] },
  'persistent-bash-dispose-orphan': { disposeGraceMs: 650, graceful: true, startup: true, rootExits: true, cases: [
    { prompt: 'clean the tracked child after its shell exits', command: 'printf SYNTHETIC_EXECUTED',
      isError: true, code: 'STARTUP_EXITED', result: 'Error: PTY shell exited during startup' },
    { prompt: 'reuse session after the previous shell exits', command: 'printf SYNTHETIC_FRESH', output: 'SYNTHETIC_FRESH', code: 0 },
  ] },
};

export async function bashDisposalPatch(root, workspace, scenario) {
  const program = label => `const fs = require('node:fs');
const path = require('node:path');
const put = (kind, data) => fs.writeFileSync(path.join(__dirname, 'synthetic-${label}-' + kind), data);
process.on('SIGTERM', () => {
  put('signal', 'SIGTERM');
  setTimeout(() => { put('complete', 'yes'); process.exit(0); }, 260);
});
process.on('SIGHUP', () => { put('signal', 'SIGHUP'); process.exit(0); });
put('ready', String(process.pid));
setTimeout(() => {}, 5000);
`;
  await writeFile(join(workspace, 'fixture-dispose-child.cjs'), program('child'));
  await writeFile(join(workspace, 'fixture-dispose-root.cjs'), program('root') + `
require('node:child_process').spawn(process.execPath, [path.join(__dirname, 'fixture-dispose-child.cjs')], {
  detached: true, stdio: 'ignore',
}).unref();
${scenario.rootExits ? 'setTimeout(() => process.exit(7), 800);' : ''}
`);
  if (scenario.startup) {
    // The orphan case must observe the shell exiting 800 ms after Node starts.
    // Only the grace and kill cases intentionally race a silent shell against startup.
    return bashStartupPatch(root, {
      ...scenario, start: 'exec node ./fixture-dispose-root.cjs',
      terminalMs: scenario.rootExits ? 4000 : 1600, toolMs: 5000,
    });
  }
  return `- id: terminal-bash\n  config:\n    disposeGraceMs: ${scenario.disposeGraceMs}\n`;
}

function disposalFile(workspace, label, field) {
  return readFile(join(workspace, `synthetic-${label}-${field}`), 'utf8').catch(error => {
    if (error.code !== 'ENOENT') throw error;
  });
}

export async function waitForBashDisposalPrograms(workspace) {
  const deadline = Date.now() + 4000;
  while (!(await disposalFile(workspace, 'root', 'ready') && await disposalFile(workspace, 'child', 'ready'))) {
    assert.ok(Date.now() < deadline, 'the two teardown programs did not start');
    await delay(20);
  }
}

export async function observeBashDisposal(workspace) {
  return Promise.all(['root', 'child'].map(async label => {
    const pid = await disposalFile(workspace, label, 'ready');
    const ready = /^[1-9]\d*$/.test(pid ?? '');
    const state = ready ? spawnSync('/bin/ps', ['-p', pid, '-o', 'stat='], { encoding: 'utf8', timeout: 1000 }) : undefined;
    if (state) assert.ifError(state.error);
    return { label, ready, signal: await disposalFile(workspace, label, 'signal'),
      complete: (await disposalFile(workspace, label, 'complete')) === 'yes',
      stopped: ready && (state.status === 1 || (state.status === 0 && /^Z/.test(state.stdout.trim()))) };
  }));
}

export function assertBashDisposal(observation, scenario) {
  assert.deepEqual(observation, ['root', 'child'].map(label => {
    const exitedNaturally = scenario.rootExits && label === 'root';
    return { label, ready: true, signal: exitedNaturally ? undefined : 'SIGTERM',
      complete: !exitedNaturally && scenario.graceful, stopped: true };
  }));
}

export async function waitForBashForeground(cwd) {
  const ready = join(cwd, 'synthetic-ready');
  const deadline = Date.now() + 4000;
  const size = () => stat(ready).then(info => info.size, error => {
    if (error.code !== 'ENOENT') throw error;
    return 0;
  });
  while (!await size()) {
    assert.ok(Date.now() < deadline, 'foreground program did not start');
    await delay(20);
  }
}

export async function assertBashShutdown(cwd, log, requests) {
  const signal = await readFile(join(cwd, 'synthetic-signal'), 'utf8').catch(error => {
    if (error.code !== 'ENOENT') throw error;
  });
  assert.equal(signal, 'seen', 'foreground program must handle SIGINT before shutdown settles');
  const events = (await readFile(log, 'utf8')).trimEnd().split('\n').map(line => {
    const row = JSON.parse(line);
    return row.event ?? row;
  });
  const calls = events.filter(event => event.type === 'tool/call');
  const results = events.filter(event => event.type === 'tool/result');
  const ends = events.filter(event => event.type === 'turn/end');
  assert.equal(calls.length, 1);
  assert.equal(results.length, 1);
  assert.equal(ends.length, 1);
  assert.equal(results[0].data.error.code, 'ABORTED');
  assert.equal(results[0].data.error.name, 'AbortError');
  assert.equal(results[0].data.message.toolCallId, calls[0].data.callId);
  assert.deepEqual(results[0].sourceEventSeqs, [calls[0].seq]);
  assert.equal((ends[0].data.status ?? ends[0].data.reason).kind, 'aborted');
  assert.equal(requests.length, 1);
}

const cases = [...bashCases, ...bashLimitCases, ...bashOutputCases, ...bashScrollbackCases, ...bashProtocolCases, ...bashInterruptCases,
  ...bashBackpressureCases, bashShutdownCase,
  ...Object.values(bashStartupScenarios).flatMap(scenario => scenario.cases),
  ...Object.values(bashReadinessScenarios).flatMap(scenario => scenario.cases),
  ...Object.values(bashPartialScenarios).flatMap(scenario => scenario.cases),
  ...Object.values(bashSendBufferScenarios).flatMap(scenario => scenario.cases),
  ...Object.values(bashDisposalScenarios).flatMap(scenario => scenario.cases),
  ...Object.values(bashTerminalScenarios).flatMap(scenario => scenario.cases)];

export function bashFixtureOutput(item, text) {
  return item.frameNonce
    ? text.replace(/(?<=PERSISTENT_BASH_END_)[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}(?=:\d+\n)/, '<nonce>')
    : text;
}

export const bashResult = ({ output, code, result }) => result ?? `${output}\n[Command finished with exit code ${code}]`;

export function bashRequest(messages) {
  const last = messages.at(-1)?.content ?? [];
  const result = last.find(block => block.type === 'tool_result');
  const prompt = messages.filter(message => message.role === 'user').flatMap(message => message.content)
    .findLast(block => block.type === 'text' && cases.some(item => item.prompt === block.text))?.text;
  return { item: cases.find(item => item.prompt === prompt), result };
}
