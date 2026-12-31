import { basename } from 'node:path';
import { pwshProfile, pwshClipped, pwshReset, pwshPreamble, pwshPrompt } from './pwsh-schema.js';
import { powerEnvironment, privateHistory, wrapPowerShell } from './pwsh.js';
import { randomUUID } from 'node:crypto';
import { constants } from 'node:os';
import { setTimeout as delay } from 'node:timers/promises';
import headless from '@xterm/headless';
import { spawn, type IPty } from 'node-pty';
import { Failure } from './errors.js';
import { BashProcessTree, sdkChildEnvironment } from './sdk-bash-processes.js';
import { sandboxCommand, SDKSandboxError, type SandboxMode } from './sdk-permissions.js';
import { definition, toolAborted, toolDetails, type Tool, type ToolResult } from './tools.js';

const description = `Run commands in a bash shell
* When invoking this tool, the contents of the "command" parameter does NOT need to be XML-escaped.
* Network access depends on the task environment. Prefer configured mirrors/proxies when they are available.
* State is persistent across command calls and discussions with the user.
* To inspect a particular line range of a file, e.g. lines 10-25, try 'sed -n 10,25p /path/to/the/file'.
* Please avoid commands that may produce a very large amount of output.
* Please run long lived commands in the background, e.g. 'sleep 10 &' or start a server in the background.`;
const resetText = 'The persistent bash shell was reset; the next bash call starts from the workspace with a fresh current directory and environment.';
const clippedText = '<response clipped><NOTE>To save on context only part of this file has been shown to you. You should retry this tool after you have searched inside the file with `grep -n` in order to find the line numbers of what you are looking for.</NOTE>';
const lostPrefix = '<response clipped><NOTE>The beginning of this command output was dropped by the terminal scrollback limit. The following text is the earliest retained output.</NOTE>\n';
const prompt = 'dsh> ';
const promptMarker = '133;D;';
const promptCommand = `printf "\\033]133;D;%s\\007" "$?"; PS1='${prompt}'`;
const readLines = 1_000;
const readRetryDelay = 25;
type BashReadiness = 'stdin_read' | 'inferred_idle' | 'exited' | 'pending';
const acceptsBashInput = (readiness: BashReadiness) => readiness === 'stdin_read' || readiness === 'inferred_idle';
export const bashTerminalDefaults = {
  power: false,
  backendType: 'shell',
  shellPath: '/bin/bash', shellArgs: ['--noprofile', '--norc', '-i'],
  rows: 40, cols: 160, scrollbackLines: 10_000, scrollbackMaxBytes: 4 * 1024 * 1024, maxReadBytes: 256 * 1024,
  idleSilenceMs: 3_000, timeoutMs: 300_000, disposeGraceMs: 3_000,
  pollIntervalMs: 50, handoffGraceMs: 500, promptTailGraceMs: 0,
  unavailable: false,
};
type BashTerminalOptions = typeof bashTerminalDefaults;
export type SDKBashOptions = { power?: boolean; timeoutMs?: number; maxOutputChars?: number; description?: string; backendType?: string; terminal?: BashTerminalOptions };
export const bashPluginDescription = 'Run commands in a persistent bash shell. State, including the current directory and exported environment variables, persists across calls for this agent.';
const quote = (command: string) => command.replaceAll('\\', '\\\\').replaceAll("'", "\\'").replaceAll('\r', '\\r').replaceAll('\n', '\\n');

function deferred<T>() {
  let resolve!: (result: T) => void;
  const promise = new Promise<T>(settle => { resolve = settle; });
  return { promise, resolve };
}

class BashTranscript {
  private state: 'text' | 'escape' | 'csi' | 'osc' | 'oscEscape' = 'text';
  private carriage = false;
  private oscPrefix = 0;
  evidence: { marked: boolean; tail: number } | undefined = { marked: false, tail: 0 };

  push(chunk: string): { text: string; marked: boolean } {
    let text = '';
    let marked = false;
    for (let index = 0; index < chunk.length; index++) {
      const value = chunk[index];
      const evidence = this.evidence;
      switch (this.state) {
        case 'escape':
          if (value === '[') this.state = 'csi';
          else if (value === ']') {
            this.state = 'osc';
            this.oscPrefix = 0;
          }
          else this.state = 'text';
          break;
        case 'csi':
          if (value >= '@' && value <= '~') this.state = 'text';
          break;
        case 'osc':
        case 'oscEscape':
          if (value === '\x07' || (this.state === 'oscEscape' && value === '\\')) {
            this.state = 'text';
            if (this.oscPrefix === promptMarker.length) {
              marked = true;
              if (evidence) {
                evidence.marked = true;
                evidence.tail = 0;
              }
            }
          } else if (value === '\x1b') this.state = 'oscEscape';
          else {
            this.state = 'osc';
            if (this.oscPrefix >= 0 && this.oscPrefix < promptMarker.length) {
              this.oscPrefix = value === promptMarker[this.oscPrefix] ? this.oscPrefix + 1 : -1;
            }
          }
          break;
        case 'text':
          if (value === '\x1b') {
            this.state = 'escape';
            break;
          }
          if (evidence?.marked && evidence.tail >= 0 && value !== '\x07') {
            evidence.tail = value === prompt[evidence.tail] ? evidence.tail + 1 : -1;
          }
          if (this.carriage) {
            text += '\n';
            this.carriage = false;
            if (value === '\n') break;
          }
          if (value === '\r') this.carriage = true;
          else if (value !== '\x07') text += value;
          break;
      }
    }
    return { text, marked };
  }
}

function utf8Tail(text: Buffer, limit: number): Buffer {
  let start = Math.max(0, text.length - limit);
  while (start < text.length && (text[start] & 0xc0) === 0x80) start++;
  return text.subarray(start);
}

class BashOutputBuffer {
  private data = Buffer.alloc(0);
  private start = 0;
  private end = 0;
  private newlines = 0;
  truncated = false;

  constructor(private readonly byteLimit: number, private readonly lineLimit = 0) {}

  bytes(): Buffer { return this.data.subarray(this.start, this.end); }

  append(text: Buffer): void {
    if (!text.length) return;
    if (this.end + text.length > this.data.length) {
      const retained = this.bytes();
      const needed = retained.length + text.length;
      const target = needed <= this.data.length && this.start >= this.data.length / 2
        ? this.data : Buffer.allocUnsafe(Math.max(4096, needed, this.data.length * 2));
      retained.copy(target);
      this.data = target;
      this.start = 0;
      this.end = retained.length;
    }
    text.copy(this.data, this.end);
    this.end += text.length;

    if (this.lineLimit) {
      for (let at = text.indexOf(10); at !== -1; at = text.indexOf(10, at + 1)) this.newlines++;
      while (this.newlines >= this.lineLimit) {
        this.start = this.data.indexOf(10, this.start) + 1;
        this.newlines--;
        this.truncated = true;
      }
    }
    const retained = utf8Tail(this.bytes(), this.byteLimit);
    const start = this.end - retained.length;
    this.truncated ||= start !== this.start;
    if (this.lineLimit) {
      const dropped = this.data.subarray(this.start, start);
      for (let at = dropped.indexOf(10); at !== -1; at = dropped.indexOf(10, at + 1)) this.newlines--;
    }
    this.start = start;
  }
}

function readScrollback(data: Buffer, maxReadBytes: number): { latest: string; text: string } {
  const pages: string[] = [];
  const previousLine = (offset: number) => offset > 0 ? data.lastIndexOf(10, offset - 1) : -1;
  for (let end = data.length; end > 0;) {
    let separator = end;
    for (let line = 0; line < readLines && separator >= 0; line++) separator = previousLine(separator);
    const page = utf8Tail(data.subarray(separator + 1, end), maxReadBytes);
    if (page.length === 0) break;
    pages.push(page.toString());
    // A partial line at the page boundary still counts as a returned line.
    end = previousLine(end - page.length);
  }
  const latest = pages[0] ?? '';
  return { latest, text: pages.reverse().join('\n') };
}

class CommandCapture {
  private pending = '';
  private started = false;
  private send?: BashOutputBuffer;
  private fallback = '';
  private fallbackTruncated = false;
  code?: number;
  readonly nonce = randomUUID();
  private readonly start = `__DSH_PERSISTENT_BASH_START_${this.nonce}__`;
  private readonly end = `__DSH_PERSISTENT_BASH_END_${this.nonce}:`;

  wrapper = '';

  constructor(private readonly outputLimit: number, private readonly power: boolean, command: string) {
    if (power) {
      this.start = '__DSH_PERSISTENT_PWSH_START_' + this.nonce + '__';
      this.end = '__DSH_PERSISTENT_PWSH_END_' + this.nonce + ':';
      this.wrapper = wrapPowerShell(command, this.start, this.end);
    }
  }

  beginSend(maxReadBytes: number): void {
    this.send = new BashOutputBuffer(maxReadBytes);
  }

  settleSend(scrollbackTruncated: boolean): void {
    if (!this.send) return;
    const delta = this.send.bytes().toString();
    // An empty delta replaces the fallback with the send's empty viewport.
    this.fallback = delta ? this.fallback + delta : '';
    this.fallbackTruncated ||= this.send.truncated || scrollbackTruncated;
    this.send = undefined;
  }

  feed(data: string, bytes: Buffer): void {
    this.send?.append(bytes);
    if (this.code !== undefined) return;
    this.pending += data;
    if (!this.started) {
      const start = this.pending.indexOf(this.start);
      if (start < 0) {
        this.pending = this.pending.slice(-this.start.length);
        return;
      }
      this.started = true;
      this.pending = this.pending.slice(start);
    }
    if (this.power) {
      const at = this.pending.lastIndexOf(this.end);
      const status = at >= 0 && /^(\d+) *\r?\n/.exec(this.pending.slice(at + this.end.length));
      if (status) this.code = Number(status[1]);
      this.pending = this.pending.slice(-this.end.length - 32);
      return;
    }
    const end = this.pending.indexOf(this.end);
    if (end !== -1) {
      this.pending = this.pending.slice(end);
      const status = /^(\d+)\n/.exec(this.pending.slice(this.end.length));
      if (status) {
        this.code = Number(status[1]);
        this.pending = '';
      }
      return;
    }
    const keep = Math.max(0, this.pending.length - this.end.length);
    this.pending = this.pending.slice(keep);
  }

  commandOutput(scrollback: string, latest: string, readiness: BashReadiness): string | undefined {
    if (this.code !== undefined && latest.includes(this.end)) {
      if (this.power) return this.render(scrollback, true, this.code ? '[exit code: ' + this.code + ']' : '');
      return this.render(scrollback, true, `[Command finished with exit code ${this.code}]`);
    }
    if (readiness === 'stdin_read') return this.render(scrollback, false, '');
  }

  render(scrollback: string, finished: boolean, status: string): string {
    if (finished) scrollback = scrollback.slice(0, scrollback.lastIndexOf(this.end));
    let start = scrollback.lastIndexOf(this.start);
    let incomplete = start < 0;
    const useFallback = incomplete && !finished;
    if (useFallback) {
      scrollback = this.fallback;
      start = scrollback.lastIndexOf(this.start);
      incomplete = this.fallbackTruncated || start < 0;
    }
    if (start >= 0) scrollback = scrollback.slice(start + this.start.length);
    if (useFallback) {
      const end = scrollback.lastIndexOf(this.end);
      if (end >= 0) scrollback = scrollback.slice(0, end);
    }
    if (this.power && (finished || useFallback)) scrollback = scrollback.replaceAll(this.wrapper, '');
    let text = scrollback.replace(/^\n/, '').replace(this.power ? /\n$/ : /\n+$/, '');
    const prefix = incomplete && text ? lostPrefix : '';
    const clipped = incomplete || text.length > this.outputLimit;
    if (text.length > this.outputLimit) text = text.slice(0, this.outputLimit).replace(/[\uD800-\uDBFF]$/, '');
    text = prefix + text;
    if (clipped) text += this.power ? pwshClipped : clippedText;
    return [text, status].filter(Boolean).join('\n');
  }
}

let ttyAttributes: Promise<(fd: number, data: Buffer) => number> | undefined;
let foregroundGroup: Promise<(fd: number) => number> | undefined;

class BashTerminal {
  private readonly pty: IPty;
  private readonly processTree: BashProcessTree;
  private readonly tracking: ReturnType<typeof setInterval>;
  private cleanup?: Promise<void>;
  closing = false;
  private readonly end = deferred<void>();
  readonly exited = this.end.promise;
  private readonly transcript = new BashTranscript();
  private readonly scrollback: BashOutputBuffer;
  private readonly emulator: InstanceType<typeof headless.Terminal>;
  private protocolInput = '';
  private protocolWriting = false;
  private protocolClosed = false;
  private lastOutput = 0;
  status?: string;
  capture?: CommandCapture;

  constructor(cwd: string, private readonly options: BashTerminalOptions, mode: SandboxMode, roots: readonly string[], owner: string) {
    const env: NodeJS.ProcessEnv = { ...sdkChildEnvironment(), DSH_SESSION_ID: owner, DSH_PTY_SESSION_ID: randomUUID() };
    for (const [key,value] of Object.entries(env)) {
      if (/^(HISTFILE|HISTSIZE|HISTFILESIZE|BASH_ENV|ENV)$/.test(key) || (value?.includes('://') && value.includes('@'))) delete env[key];
    }
    const { shellPath, shellArgs, rows, cols, scrollbackMaxBytes, scrollbackLines } = options;
    const [program, ...args] = sandboxCommand(cwd, mode, roots, shellPath, shellArgs);
    this.scrollback = new BashOutputBuffer(scrollbackMaxBytes, scrollbackLines);
    this.emulator = new headless.Terminal({ rows, cols, scrollback: 0 });
    this.pty = spawn(program, args, { cwd, name: 'dumb', rows, cols,
      ...(process.platform === 'win32' ? { useConptyDll: true } : {}),
      env: options.power ? powerEnvironment({ ...env, TERM:'dumb', DSH_SHELL:'1' }) : { ...env, TERM: 'dumb', PAGER: 'cat', GIT_PAGER: 'cat', DSH_SHELL: '1', BASH_SILENCE_DEPRECATION_WARNING: '1',
        HISTFILE: '/dev/null', HISTSIZE: '0', PS1: prompt, PROMPT_COMMAND: promptCommand } });
    this.processTree = new BashProcessTree(this.pty.pid);
    this.tracking = setInterval(() => {
      if (this.transcript.evidence) void this.processTree.observe();
    }, 100);
    this.tracking.unref();
    this.emulator.onData(data => {
      if (!this.protocolClosed) this.pty.write(data);
    });
    this.pty.onData(data => {
      const { text, marked } = this.transcript.push(data);
      if (text || marked) this.lastOutput = performance.now();
      const bytes = Buffer.from(text);
      this.scrollback.append(bytes);
      this.capture?.feed(text, bytes);
      if (!this.protocolClosed) this.protocolInput += data;
      this.writeProtocol();
    });
    this.pty.onExit(({ exitCode, signal }) => {
      clearInterval(this.tracking);
      this.closeProtocol();
      const name = signal && Object.entries(constants.signals).find(([, value]) => value === signal)?.[0];
      this.status = signal ? `[shell killed by signal: ${name || signal}]` : `[shell exited: code ${exitCode}]`;
      this.end.resolve();
    });
  }

  beginSend(data: string, capture?: CommandCapture): void {
    this.capture = capture;
    capture?.beginSend(this.options.maxReadBytes);
    this.lastOutput = performance.now();
    // Empty polls continue the same command. A prompt may have arrived during the retry delay.
    if (!data) return;
    this.transcript.evidence = { marked: false, tail: 0 };
    this.pty.write(data);
  }

  endSend(): void {
    this.capture = undefined;
    this.transcript.evidence = undefined;
  }

  submit(command: string, capture: CommandCapture): void {
    if (this.options.power) return this.beginSend(capture.wrapper + '\r', capture);
    // Keep emitted delimiters out of the typed line, which the terminal can echo during startup.
    this.beginSend(`printf '%s%s\\n' '__DSH_PERSISTENT_BASH_START_' '${capture.nonce}__'; eval -- $'${quote(command)}'; printf '%s%s%d\\n' '__DSH_PERSISTENT_BASH_END_' '${capture.nonce}:' "$?"\n`, capture);
  }

  commandOutput(capture: CommandCapture, readiness: BashReadiness): string | undefined {
    capture.settleSend(this.scrollback.truncated);
    if (capture.code === undefined && readiness !== 'stdin_read') return;
    const { latest, text } = readScrollback(this.scrollback.bytes(), this.options.maxReadBytes);
    return capture.commandOutput(text, latest, readiness);
  }

  partialOutput(capture: CommandCapture, status: string): string {
    capture.settleSend(this.scrollback.truncated);
    const { text } = readScrollback(this.scrollback.bytes(), this.options.maxReadBytes);
    return capture.render(text, false, status);
  }

  private async inspectForeground(): Promise<number | undefined> {
    try {
      if (process.platform === 'win32') return this.status ? undefined : this.pty.pid;
      foregroundGroup ??= import('koffi').then(({ default: native }) => native.load(null).func('int tcgetpgrp(int fd)'));
      const getGroup = await foregroundGroup;
      const fd: unknown = Reflect.get(this.pty, 'fd');
      if (this.status || typeof fd !== 'number' || !Number.isInteger(fd) || fd < 0) return;
      const group = getGroup(fd);
      if (Number.isSafeInteger(group) && group > 1) return group;
    } catch { /* A closed PTY no longer has a foreground group. */ }
  }

  async interruptForeground(): Promise<boolean> {
    const group = await this.inspectForeground();
    try {
      if (process.platform === 'win32') {
        if (group === undefined) return false;
        this.pty.write('\x03');
        return true;
      }
      return group !== undefined && process.kill(-group, 'SIGINT');
    } catch {
      return false;
    }
  }

  sendDeadline(toolDeadline: number): number {
    return Math.min(toolDeadline, performance.now() + this.options.timeoutMs);
  }

  private async lineEditing(): Promise<boolean> {
    // Darwin uses 64-bit tcflag_t, Linux uses 32-bit tcflag_t. ICRNL is
    // 0x100 on both supported little-endian ABIs. Never write attributes.
    if (!['darwin','linux'].includes(process.platform) || !['x64','arm64'].includes(process.arch)) return true;
    const fd: unknown = Reflect.get(this.pty, 'fd');
    if (typeof fd !== 'number' || !Number.isInteger(fd) || fd < 0) return false;
    ttyAttributes ??= import('koffi').then(({default: native}) =>
      native.load(null).func('int tcgetattr(int fd, void *data)'));
    const read = await ttyAttributes;
    const mode = Buffer.alloc(256);
    return !this.status && read(fd, mode) === 0 && (mode.readUInt32LE(0) & 0x100) === 0;
  }

  // Keep CR out of canonical mode until the native PowerShell prompt is visible.
  async waitForPowerInput(deadline: number, signal: AbortSignal): Promise<BashReadiness> {
    if (process.platform === 'win32' || basename(this.options.shellPath) !== 'pwsh') return 'stdin_read';
    const poll = this.options.pollIntervalMs;
    while (!signal.aborted && performance.now() < deadline) {
      if (this.status) return 'exited';
      if (this.scrollback.bytes().subarray(-2).toString() === '> ' && performance.now() - this.lastOutput >= poll && await this.lineEditing())
        return 'stdin_read';
      await delay(Math.min(poll, Math.max(0, deadline-performance.now())), undefined, {signal}).catch(()=>{});
    }
    return 'pending';
  }

  async waitForPrompt(since: number, deadline: number, signal: AbortSignal, starting = false): Promise<BashReadiness> {
    const { pollIntervalMs, idleSilenceMs, handoffGraceMs, promptTailGraceMs } = this.options;
    try {
      while (!signal.aborted) {
        if (this.status) return 'exited';
        const now = performance.now();
        if (now >= deadline) return 'pending';
        const evidence = this.transcript.evidence!;
        if ((!starting || this.scrollback.bytes().length > 0) && !this.protocolWriting && !this.protocolInput) {
          const quiet = now - Math.max(this.lastOutput, since);
          const group = evidence.tail === prompt.length && quiet >= pollIntervalMs ? await this.inspectForeground() : undefined;
          const quietNow = performance.now() - Math.max(this.lastOutput, since);
          const owned = group === this.pty.pid && evidence.tail === prompt.length && quietNow >= pollIntervalMs;
          const pendingTail = evidence.marked && evidence.tail >= 0 && evidence.tail < prompt.length;
          const fallback = idleSilenceMs + (evidence.marked ? handoffGraceMs : 0) + (pendingTail ? promptTailGraceMs : 0);
          if ((owned || (!(starting && this.options.power) && quietNow >= fallback)) && !this.protocolWriting && !this.protocolInput) {
            if (signal.aborted || performance.now() >= deadline) return 'pending';
            if (this.status) return 'exited';
            return owned ? 'stdin_read' : 'inferred_idle';
          }
        }
        await delay(Math.min(pollIntervalMs, deadline - now), undefined, { signal });
      }
      return 'pending';
    } catch (error) {
      if (!signal.aborted) throw error;
      return 'pending';
    }
  }

  private writeProtocol(): void {
    if (this.protocolWriting || this.protocolClosed || !this.protocolInput) return;
    const data = this.protocolInput;
    this.protocolInput = '';
    this.protocolWriting = true;
    try {
      this.emulator.write(data, () => {
        this.protocolWriting = false;
        this.writeProtocol();
      });
    } catch {
      this.closeProtocol();
      this.pty.kill(process.platform === 'win32' ? undefined : 'SIGKILL');
    }
  }

  private closeProtocol(): void {
    if (this.protocolClosed) return;
    this.protocolClosed = true;
    this.protocolInput = '';
    this.emulator.dispose();
  }

  close(): Promise<void> {
    this.closing = true;
    return this.cleanup ??= this.dispose().catch(error => {
      this.cleanup = undefined;
      throw error;
    });
  }

  private async dispose(): Promise<void> {
    clearInterval(this.tracking);
    this.closeProtocol();
    const grace = this.options.disposeGraceMs;
    const stoppedDescendants = await this.processTree.stopDescendants(grace, !!this.status);
    if (!this.status) {
      this.pty.kill(process.platform === 'win32' ? undefined : 'SIGTERM');
      if (!await this.waitForExit(grace)) {
        this.pty.kill(process.platform === 'win32' ? undefined : 'SIGKILL');
        await this.waitForExit(grace);
      }
    }
    const stoppedRemaining = await this.processTree.stopDescendants(grace, !!this.status);
    if (!this.status || !stoppedDescendants || !stoppedRemaining) throw new Failure('terminal_cleanup_failed');
  }

  private async waitForExit(ms: number): Promise<boolean> {
    const timer = new AbortController();
    try { return await Promise.race([this.exited.then(() => true), delay(ms, false, { signal: timer.signal })]); }
    finally { timer.abort(); }
  }
}

export class SDKPersistentBash {
  private terminal?: BashTerminal;
  private opening = false;

  constructor(private readonly options: SDKBashOptions, private readonly owner: string) {}

  hasActivity(): boolean {
    return this.opening || (this.terminal !== undefined && !this.terminal.status);
  }

  tool(launch: () => Promise<{ cwd: string; mode: SandboxMode }>, roots: readonly string[]): Tool {
    const power = this.options.power;
    const schema = definition(power ? 'pwsh' : 'bash', this.options.description ?? (power ? pwshProfile : description), {
      command: { type: 'string', description: power ? 'The PowerShell command to run. Relative path is preferred in the command.' : 'The bash command to run. Relative path is preferred in the command.' },
    }, ['command']);
    delete schema.function.parameters.additionalProperties;
    return {
      definition: schema,
      run: () => undefined,
      runContext: (args, signal) => {
        const invalid = (detail: string): ToolResult => ({ text: 'Error: invalid arguments: ' + detail,
          code: 'INVALID_ARGS', [toolDetails]: { errorName: 'ToolArgsError', omitErrorReason: true } });
        if (!Object.hasOwn(args, 'command')) return invalid('missing required property "command"');
        const { command } = args;
        if (typeof command !== 'string') return invalid('"command" must be a string');
        if (!command.trim() || command.includes('\x00')) return invalid('command must be a non-empty string');
        return this.run(command, launch, roots, signal).catch(error => {
          if (error instanceof SDKSandboxError) return error.result();
          if (error instanceof Failure && error.message === 'terminal_cleanup_failed') {
            return { text: 'Error: terminal cleanup failed', code: 'CLEANUP_FAILED', [toolDetails]: { errorName: 'TerminalError' } };
          }
          throw error;
        });
      },
    };
  }

  async close(): Promise<void> {
    const current = this.terminal;
    await current?.close();
    if (this.terminal === current) this.terminal = undefined;
  }

  private async run(command: string, launch: () => Promise<{ cwd: string; mode: SandboxMode }>,
    roots: readonly string[], signal: AbortSignal): Promise<ToolResult> {
    if (signal.aborted) return toolAborted;
    const terminalOptions = this.options.terminal ?? bashTerminalDefaults;
    const backendType = this.options.backendType ?? 'shell';
    if (terminalOptions.unavailable || terminalOptions.backendType !== backendType) {
      return { text: `Error: no PTY backend registered for "${backendType}"`, code: 'NO_BACKEND', [toolDetails]: { errorName: 'TerminalError' } };
    }
    const power = !!this.options.power;
    const reset = power ? pwshReset : resetText;
    const timeoutCode = power ? 'PERSISTENT_PWSH_TIMEOUT' : 'PERSISTENT_BASH_TIMEOUT';
    const started = performance.now();
    const timeoutMs = this.options.timeoutMs ?? 300_000;
    const deadline = started + timeoutMs;
    if (this.terminal && (this.terminal.status || this.terminal.closing)) await this.close();
    if (!this.terminal) {
      let terminal: BashTerminal;
      this.opening = true;
      try {
        const { cwd, mode } = await launch();
        if (signal.aborted) return toolAborted;
        terminal = new BashTerminal(cwd, terminalOptions, mode, roots, this.owner);
        this.terminal = terminal;
      } finally {
        this.opening = false;
      }
      let startup: BashReadiness = 'pending';
      let initialized = false;
      try {
        try {
          const boot = terminal.sendDeadline(deadline);
          if (power) {
            startup = await terminal.waitForPowerInput(boot, signal);
            if (startup === 'stdin_read') {
              terminal.beginSend(pwshPreamble + privateHistory + pwshPrompt + '\r');
              startup = await terminal.waitForPrompt(0, boot, signal, true);
              initialized = startup === 'stdin_read' && !signal.aborted && performance.now() < deadline;
              terminal.endSend();
            }
          } else startup = await terminal.waitForPrompt(0, boot, signal, true);
          if (!power && acceptsBashInput(startup) && !signal.aborted && performance.now() < deadline) {
            terminal.beginSend('stty -echo; set +H\n');
            const prepared = await terminal.waitForPrompt(0, terminal.sendDeadline(deadline), signal);
            initialized = acceptsBashInput(prepared) && !signal.aborted && performance.now() < deadline;
            terminal.endSend();
          }
        } finally {
          if (!initialized) await this.close();
        }
      } catch (error) {
        if (error instanceof Failure && error.message === 'terminal_cleanup_failed') {
          return { text: 'Error: PTY backend startup and cleanup both failed', code: 'CLEANUP_FAILED',
            [toolDetails]: { errorName: 'TerminalBackendCleanupError' } };
        }
        throw error;
      }
      if (!initialized) {
        if (signal.aborted) return toolAborted;
        if (performance.now() >= deadline) return { text: `Error: ${timeoutCode} after ${timeoutMs}ms`, [toolDetails]: { isError: true } };
        const [code, reason] = acceptsBashInput(startup)
          ? ['INIT_REJECTED', 'persistent bash shell did not accept initialization']
          : startup === 'exited'
            ? ['STARTUP_EXITED', 'PTY shell exited during startup']
            : ['STARTUP_TIMEOUT', 'PTY shell did not reach readiness before startup timeout'];
        return { text: `Error: ${reason}`, code, [toolDetails]: { errorName: 'TerminalError' } };
      }
    }
    const terminal = this.terminal;
    const capture = new CommandCapture(this.options.maxOutputChars ?? 16_000, power, command);
    try {
      if (signal.aborted) return toolAborted;
      terminal.submit(command, capture);
      while (!signal.aborted && performance.now() < deadline) {
        const readiness = await terminal.waitForPrompt(0, terminal.sendDeadline(deadline), signal);
        if (signal.aborted || performance.now() >= deadline) break;
        const text = terminal.commandOutput(capture, readiness);
        if (text !== undefined) return { text };
        if (readiness === 'exited') {
          const output = terminal.partialOutput(capture, terminal.status ?? '[shell exited]');
          await this.close();
          return { text: `${output}\n${reset}` };
        }
        // Let the next send observe readiness without submitting the command again.
        await delay(Math.min(readRetryDelay, Math.max(0, deadline - performance.now())));
        if (!terminal.status && !signal.aborted && performance.now() < deadline) terminal.beginSend('', capture);
      }
      if (await terminal.interruptForeground()) {
        const interrupted = performance.now();
        const drain = signal.aborted ? new AbortController().signal : signal;
        await terminal.waitForPrompt(interrupted, interrupted + terminalOptions.timeoutMs, drain);
      }
      if (signal.aborted) {
        await this.close();
        return toolAborted;
      }
      const partial = terminal.partialOutput(capture, power ? '' : '[Command timed out or OOM]');
      await this.close();
      if (signal.aborted) return toolAborted;
      return { text: `Your command timed out after ${Math.round(timeoutMs / 1000)} seconds or experienced an OOM error. Below is partial output:\n${partial}\n${reset}` };
    } finally {
      terminal.endSend();
    }
  }
}
