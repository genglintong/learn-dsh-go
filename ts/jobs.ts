import { privateName } from './credentials.js';
import {
  Observers,
  ObservationRing,
  type Seed,
  type JobHandle,
  type Projection,
  type JobEvent,
  type Filter,
} from './jobs-observer.js';
import { basename } from 'node:path';
import { powerCommand, powerEnvironment } from './pwsh.js';
import { TimerScope } from './timer.js';
import { spawn, type ChildProcess } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { homedir } from 'node:os';
import { join, resolve } from 'node:path';
import { configuredDshHome } from './deepseek-upload-index.js';
import { CommandConfig } from './jobs-config.js';
import { StreamTail, OutputDelta, channels, line } from './jobs-output.js';
import { sandboxCommand, SDKSandboxError, type SandboxMode } from './sdk-permissions.js';
import type { Fields } from './sdk-timeline.js';
import { checkedTool, invalidArgs } from './tool-input.js';
import { toolDetails, type ToolResult } from './tools.js';

export type JobHost = {
  scopes?: readonly string[];
  id: string;
  directory: () => Promise<{ cwd: string; mode: SandboxMode; roots: readonly string[] }>;
  record: (type: string, data: Fields) => Promise<unknown>;
  deliver: (text: string, summary: string) => Promise<string | undefined>;
  withdraw: (id: string) => Promise<boolean>;
  onInput: (cb: () => void) => () => void;
  approve: (callId: string, reason: string, signal: AbortSignal) => Promise<ToolResult | undefined>;
};

const aborted = { text: 'Error: tool call aborted', code: 'ABORTED' };
const failure = (code: string, message: string, errorName = 'JobError'): ToolResult => ({
  text: 'Error: ' + message,
  code,
  [toolDetails]: { errorName, omitErrorReason: true },
});
const envFor = (id: string) => {
  const env: NodeJS.ProcessEnv = {};
  for (const [name, value] of Object.entries(process.env)) {
    if (
      value === undefined ||
      privateName(name) ||
      !/^(SYSTEMROOT|USERPROFILE|WINDIR|PROGRAMFILES|PATHEXT|COMSPEC|LOCALAPPDATA|APPDATA|PATH|HOME|TMPDIR|TMP|TEMP|LANG|LC_ALL|LC_CTYPE|LC_MESSAGES|TZ|TERM|SHELL|USER|LOGNAME|NO_COLOR|COLORTERM)$/i.test(
        name
      ) ||
      (value.includes('://') && value.includes('@'))
    )
      continue;
    env[name] = value;
  }
  return {
    ...env,
    DSH_HOME: configuredDshHome() ?? join(homedir(), '.dsh'),
    DSH_SESSION_ID: id,
    DSH_SHELL: '1',
    DSH_PROFILE: 'sdk-minimal',
    DSH_NODE_EXECUTABLE: process.execPath,
  };
};

type Wake = 'settled' | 'aborted' | 'timeout' | 'input';
export type TaskFinish = { status: 'completed' | 'failed' | 'killed'; detail?: string; result?: string };
export type Producer = {
  seed?: Seed;
  kind: string;
  label: string;
  callId: string;
  rootCallId?: string;
  open: () => Promise<void>;
  run: (signal: AbortSignal, log: (text: string, phase: boolean) => void, handle: JobHandle) => Promise<TaskFinish>;
};
class Job {
  controller?: AbortController;
  result = '';
  progress?: string;
  finishedAt?: number;
  visible = false;
  readonly ring = new ObservationRing();
  readonly startedAt = Date.now();
  readonly delta = new OutputDelta();
  readonly out = new StreamTail();
  readonly err = new StreamTail();
  readonly waiters = new Set<() => void>();
  private resolveDone!: () => void;
  readonly done = new Promise<void>((r) => (this.resolveDone = r));
  proc?: ChildProcess;
  failed = false;
  muted = false;
  cause: 'producer' | 'kill' | 'teardown' = 'producer';
  status: 'running' | 'stopping' | 'completed' | 'killed' | 'failed' = 'running';
  detail?: string;
  reason?: string;
  signal?: string;
  exit = 0;
  held = '';
  inline = false;
  noticeID?: string;
  private readonly timers = new TimerScope();
  watch() {
    if (this.tracked) this.timers.interval(() => this.pump(false), this.config.pumpPollMs);
  }
  private pump(final: boolean) {
    if (!this.tracked) return;
    for (const err of [false, true]) {
      const chunk = (err ? this.err : this.out).pull(this.delta, err, this.config.retainBytes, final);
      if (chunk && this.ring.append(chunk, this.config.retainBytes)) this.output();
    }
  }

  constructor(
    readonly id: string,
    readonly host: JobHost,
    readonly kind: string,
    readonly label: string,
    readonly callId: string,
    public background: boolean,
    readonly tracked: boolean,
    readonly config: CommandConfig,
    readonly observers: Observers,
    readonly rootId = callId
  ) {}
  get active() {
    return this.status === 'running' || this.status === 'stopping';
  }
  get marker() {
    const detail = this.active && this.progress ? this.progress : this.detail;
    return '[status: ' + this.status + (detail ? ', ' + detail : '') + ']';
  }
  async record() {
    if (!this.tracked) return;
    const data = {
      jobId: this.id,
      kind: this.kind,
      label: this.label,
      startedAt: this.startedAt,
      owner: this.host.id,
      toolCall: { callId: this.callId, rootCallId: this.rootId },
    };
    if (this.active) await this.host.record('job/registered', data);
    else
      await this.host.record('job/settled', {
        ...data,
        status: this.status,
        finishedAt: this.finishedAt,
        cause: this.cause,
        detail: this.detail,
        producerReported: true,
      });
  }
  view(): Projection {
    return {
      id: this.id,
      kind: this.kind,
      label: this.label,
      ...(this.host.id ? { owner: this.host.id } : {}),
      status: this.status,
      startedAt: this.startedAt,
      ...(this.finishedAt == null ? {} : { finishedAt: this.finishedAt }),
      ...(this.progress === undefined ? {} : { progress: this.progress }),
      ...(this.detail === undefined ? {} : { detail: this.detail }),
      output: { total: this.ring.total, earliest: this.ring.earliest },
    };
  }
  private emit(event: JobEvent) {
    if (this.visible) this.observers.emit(event, this.host.scopes);
  }
  private output() {
    this.emit({ type: 'output', id: this.id, owner: this.host.id || undefined, total: this.ring.total });
  }
  register(seed?: Seed) {
    if (!this.tracked) return;
    this.progress = seed?.progress;
    for (const chunk of seed?.chunks ?? []) this.handle.append(chunk.text, chunk);
    this.visible = true;
    this.emit({ type: 'registered', job: this.view() });
  }
  remove() {
    this.emit({ type: 'removed', job: this.view() });
    this.visible = false;
  }
  readonly handle: JobHandle = {
    updateProgress: (text) => {
      if (!this.active) return;
      this.progress = text;
      this.emit({ type: 'progress', job: this.view() });
    },
    append: (text, props = {}) => {
      if (!this.active || !text) return;
      if (props.channel !== 'log')
        this.delta.append(Buffer.from(text), props.channel === 'stderr', this.config.retainBytes);
      if (
        this.ring.append(
          {
            text,
            ...(props.channel ? { channel: props.channel } : {}),
            ...(props.gapBefore ? { gapBefore: true } : {}),
          },
          this.config.retainBytes
        )
      )
        this.output();
    },
  };
  read() {
    this.ring.advance(this.active, this.config.settledRetainBytes);
    if (this.controller) {
      const value = this.result;
      this.result = '';
      const delta = this.delta.take([]);
      return value && delta ? line(delta, value) : value + delta;
    }
    return this.delta.take([this.out.path, this.err.path]);
  }
  private signalGroup(sig: NodeJS.Signals) {
    const pid = this.proc?.pid;
    if (!pid || pid <= 1) return;
    try {
      if (process.platform === 'win32') this.proc?.kill(sig);
      else process.kill(-pid, sig);
    } catch {}
  }
  cancel(cause: 'kill' | 'teardown', reason?: string) {
    if (this.status !== 'running') return;
    this.status = 'stopping';
    this.cause = cause;
    this.reason = reason;
    this.emit({ type: 'stopping', job: this.view() });
    if (this.controller) {
      this.controller.abort();
      return;
    }
    this.signalGroup('SIGTERM');
    this.timers.timeout(() => {
      if (this.status === 'stopping') this.signalGroup('SIGKILL');
    }, this.config.graceMs);
  }
  private async announce() {
    const bounded = (text: string) => ([...text].length <= 512 ? text : [...text].slice(0, 511).join('') + '…');
    const label = this.label.trimStart();
    const title = bounded(label.includes('\n') ? label.slice(0, label.indexOf('\n')) + '…' : label);
    const head = 'background job ' + this.id + ' (' + this.kind + ': ' + title + ') finished ' + this.marker;
    let text = head + '. Read its output with job_output.';
    const cap = this.config.inlineOutputBytes;
    if (cap > 0 && this.delta.total + Buffer.byteLength(this.result) <= cap) {
      this.held = this.read();
      const inline = this.held ? head + '. Output:\n' + this.held.replace(/\n$/, '') : head + '. No new output.';
      if (Buffer.byteLength(inline) <= cap) {
        this.inline = true;
        text = inline;
      }
    }
    this.noticeID = await this.host.deliver(text, bounded(this.kind + ' ' + this.label + ' ' + this.marker));
    if (!this.noticeID) this.inline = false;
  }
  async settle(exit: number | null, signal: NodeJS.Signals | null) {
    if (!this.active) return;
    this.timers.dispose();
    if (this.status === 'stopping') this.signalGroup('SIGKILL');
    this.pump(true);
    this.out.close();
    this.err.close();
    this.proc = undefined;
    this.exit = exit ?? 0;
    this.signal = signal ?? undefined;
    this.status = this.failed || signal ? 'killed' : 'completed';
    this.detail = this.failed ? 'killed before exit' : signal ? 'signal: ' + signal : 'exit code: ' + this.exit;
    if (this.status === 'killed' && this.reason) this.detail += '; ' + this.reason;
    await this.finish();
  }
  async execute(task: Producer, shutdown: AbortSignal) {
    const signal = AbortSignal.any([shutdown, this.controller!.signal]);
    let outcome: TaskFinish;
    try {
      outcome = await task.run(
        signal,
        (text, phase) => {
          if (!this.active) return;
          if (phase) this.handle.updateProgress(text);
          this.handle.append((phase ? '▸ ' : '') + text + '\n', { channel: 'log' });
        },
        this.handle
      );
    } catch {
      outcome = { status: 'failed', detail: 'job producer failed' };
    }
    if (signal.aborted) outcome = { status: 'killed' };
    this.status = outcome.status;
    this.detail = outcome.detail;
    this.result = outcome.result ?? '';
    await this.finish();
  }
  async finishFailedRegistration() {
    this.status = 'failed';
    this.resolveDone();
    for (const wake of this.waiters) wake();
    this.waiters.clear();
  }
  private async finish() {
    this.finishedAt = Date.now();
    this.progress = undefined;
    this.ring.settle(this.config.settledRetainBytes);
    try {
      await this.record();
      if (this.background && !this.muted && this.cause !== 'teardown' && !this.waiters.size) await this.announce();
    } finally {
      if (this.background) {
        this.err.release();
        this.out.release();
      }
      const awaited = this.waiters.size > 0;
      this.resolveDone();
      for (const resolveWait of this.waiters) resolveWait();
      this.waiters.clear();
      this.emit({ type: 'settled', job: this.view(), cause: this.cause, awaited });
      this.output();
    }
  }
  wait(ms: number, signal: AbortSignal, userInput = false): Promise<Wake> {
    if (!this.active) return this.done.then(() => 'settled');
    return new Promise((resolve) => {
      let off: (() => void) | undefined;
      let finished = false;
      const finish = (why: Wake) => {
        if (finished) return;
        finished = true;
        this.waiters.delete(settle);
        clearTimeout(deadline);
        signal.removeEventListener('abort', abort);
        off?.();
        resolve(why);
      };
      const abort = () => finish('aborted'),
        settle = () => finish('settled');
      const deadline = setTimeout(() => finish('timeout'), ms);
      this.waiters.add(settle);
      signal.addEventListener('abort', abort, { once: true });
      if (signal.aborted) return abort();
      if (userInput) {
        off = this.host.onInput(() => finish('input'));
        if (finished) off();
      }
    });
  }
}

export class Jobs {
  private readonly jobs = new Map<string, Job>();
  private closed = false;
  constructor(readonly config: CommandConfig) {}
  private readonly observers = new Observers();
  subscribe(filter: Filter, listen: (event: JobEvent) => void) {
    if (this.closed) return () => {};
    return this.observers.subscribe(filter, listen);
  }
  private accessible(id: string, caller?: string) {
    const job = this.jobs.get(id);
    if (!job?.visible) throw Object.assign(Error('unknown job'), { code: 'JOB_NOT_FOUND' });
    if (job.host.id && job.host.id !== caller)
      throw Object.assign(Error('foreign job'), { code: 'JOB_FOREIGN_SESSION' });
    return job;
  }
  get(id: string, caller?: string) {
    return this.accessible(id, caller).view();
  }
  list(caller?: string) {
    return [...this.jobs.values()]
      .filter((j) => j.visible && (!j.host.id || j.host.id === caller))
      .map((j) => j.view());
  }
  readAt(id: string, offset: number, caller?: string) {
    return this.accessible(id, caller).ring.readAt(offset);
  }
  consume(id: string, caller?: string) {
    const j = this.accessible(id, caller);
    const { chunks, lossy } = j.ring.readAt(j.ring.cursor);
    const result = j.result;
    j.read();
    return { chunks, lossy, ...(result ? { result } : {}), job: j.view() };
  }
  async wait(id: string, timeout: number, caller?: string, signal = new AbortController().signal) {
    const j = this.accessible(id, caller);
    if (!Number.isFinite(timeout) || timeout < 0) throw Error('invalid wait duration');
    if (timeout > 0 && j.active) {
      signal.throwIfAborted();
      if ((await j.wait(timeout, signal)) === 'aborted') signal.throwIfAborted();
    }
    return j.view();
  }
  kill(id: string, caller?: string, reason?: string) {
    const j = this.accessible(id, caller);
    if (!j.active) return 'already-finished';
    j.cancel('kill', reason);
    return 'requested';
  }
  remove(id: string, caller?: string) {
    const j = this.accessible(id, caller);
    if (j.active) throw Error('cannot remove a running job');
    this.jobs.delete(id);
    j.remove();
  }
  tools(host: JobHost) {
    return this.config
      .definitions()
      .map((spec) =>
        checkedTool(spec, (args, signal, callId) =>
          spec.name === 'bash' || spec.name === 'pwsh'
            ? this.launch(host, args, callId, signal)
            : this.control(host.id, spec.name, args, signal)
        )
      );
  }
  private async control(owner: string, name: string, args: Fields, signal: AbortSignal): Promise<ToolResult> {
    if (name === 'job_list') {
      const rows = [...this.jobs.values()].filter((j) => j.background && (!j.host.id || j.host.id === owner));
      return {
        text:
          rows.map((j) => j.id + ' [' + j.kind + '] ' + j.status + ' — ' + j.label).join('\n') ||
          '(no background jobs)',
      };
    }
    const id = args.job_id as string;
    if (!id.trim()) return invalidArgs('invalid job_id: expected a non-empty string, got ' + JSON.stringify(id));
    if (name === 'job_output' && typeof args.timeout_ms === 'number' && args.timeout_ms <= 0)
      return invalidArgs(
        'invalid timeout_ms: expected a positive number of milliseconds, got ' + JSON.stringify(args.timeout_ms)
      );
    const j = this.jobs.get(id);
    if (!j?.background) return failure('JOB_NOT_FOUND', 'unknown job ' + id);
    if (j.host.id && j.host.id !== owner)
      return failure('JOB_FOREIGN_SESSION', 'job ' + id + ' belongs to another session');
    if (name === 'job_kill') {
      if (!j.active) return { text: 'job ' + id + ' had already finished ' + j.marker };
      j.muted = true;
      j.cancel('kill', args.reason as string | undefined);
      return { text: 'requested cancellation of job ' + id };
    }
    let released = false;
    if (args.wait && j.active) {
      const time = Math.min((args.timeout_ms as number) ?? this.config.waitTimeoutMs, this.config.maxWaitTimeoutMs);
      const why = await j.wait(time, signal, true);
      if (why === 'aborted') return aborted;
      released = why === 'input';
    }
    if (!j.active) await j.done;
    let body = j.read();
    if (j.noticeID || j.held) {
      const removed = !j.noticeID || (await j.host.withdraw(j.noticeID));
      if (removed || !j.inline) body = j.held + body;
      j.noticeID = undefined;
      j.held = '';
    }
    const marker = released && j.active ? '[status: ' + j.status + ', user steered]' : j.marker;
    return { text: line(body || '(no new output)', marker) };
  }
  private admit(host: JobHost, bg: boolean): boolean | ToolResult {
    const limit = this.config.maxConcurrentJobsPerOwner;
    if (bg && !this.config.controls)
      return failure(
        'JOB_CONTROLLER_UNAVAILABLE',
        'background jobs unavailable: no job controller serves this agent (load @deepseek-ai/dsh-tool-jobs in its composition)'
      );
    const full =
      [...this.jobs.values()].filter((j) => j.tracked && j.host.id === host.id && j.active).length >= limit;
    if (full && bg) {
      return failure(
        'JOB_LIMIT_REACHED',
        'background job limit reached for this owner (limit: ' +
          limit +
          '); use job_kill to stop an unneeded job, wait for it to finish, then retry'
      );
    }
    return full;
  }
  async start(host: JobHost, shutdown: AbortSignal, task: Producer): Promise<string | ToolResult> {
    if (this.closed || shutdown.aborted) return aborted;
    if (!task.kind || !task.label) return failure('JOB_START_FAILED', 'invalid job producer');
    const admission = this.admit(host, true);
    if (typeof admission !== 'boolean') return admission;
    let id: string;
    do {
      id = task.kind + '-' + randomUUID().replaceAll('-', '').slice(0, 16);
    } while (this.jobs.has(id));
    const job = new Job(
      id,
      host,
      task.kind,
      task.label,
      task.callId,
      true,
      true,
      this.config,
      this.observers,
      task.rootCallId
    );
    job.controller = new AbortController();
    this.jobs.set(id, job);
    try {
      await task.open();
      await job.record();
      job.register(task.seed);
    } catch {
      this.jobs.delete(id);
      job.cancel('teardown');
      await job.finishFailedRegistration();
      return failure('JOB_START_FAILED', 'job registration failed');
    }
    void job.execute(task, shutdown).catch(() => {
      job.muted = true;
    });
    return id;
  }
  private async launch(host: JobHost, args: Fields, callId: string, signal: AbortSignal): Promise<ToolResult> {
    const command = args.command as string,
      description = args.description as string;
    if (!command.trim() || command.includes('\0'))
      return invalidArgs('invalid command: expected a non-empty string');
    if (!description.trim()) return invalidArgs('invalid description: expected a non-empty string');
    const requested = (args.timeoutMs as number) ?? this.config.timeoutMs;
    if (requested <= 0)
      return invalidArgs('invalid timeoutMs: expected a positive number, got ' + JSON.stringify(requested));
    const ms = Math.max(1, Math.floor(Math.min(requested, this.config.maxTimeoutMs)));
    const bg = args.run_in_background === true;
    if (bg && !this.config.background)
      return invalidArgs('run_in_background is disabled for this deployment (enableRunInBackground: false)');
    const dir = await host.directory();
    let mode = dir.mode;
    const desired = args.sandbox_permissions as SandboxMode | undefined;
    const why = args.justification as string | undefined;
    const invalid = (msg: string) =>
      failure('SANDBOX_ESCALATION_INVALID_ARGUMENT', 'invalid escalation: ' + msg, 'SandboxEscalationError');
    if (!desired && why !== undefined)
      return invalid('justification is only valid together with sandbox_permissions');
    if (desired && desired !== mode) {
      if (!why?.trim()) return invalid('sandbox_permissions requires a justification');
      if (mode !== 'danger-full-access') {
        const decision = await host.approve(callId, why, signal);
        if (decision) return decision;
        mode = desired;
      }
    }
    const cwd = resolve(dir.cwd, (args.workdir as string) ?? '');
    if (cwd.includes('\0')) return invalidArgs('invalid workdir');
    const kind = this.config.power ? 'pwsh' : 'bash';
    const [shell, argv] = this.config.power
      ? powerCommand(command, this.config.pwshPath)
      : (['bash', ['-c', command]] as [string, string[]]);
    let program: string, params: string[];
    try {
      [program, ...params] = sandboxCommand(dir.cwd, mode, dir.roots, shell, argv);
    } catch (e) {
      if (e instanceof SDKSandboxError) return e.result();
      throw e;
    }
    if (this.closed || signal.aborted) return aborted;
    const admission = this.admit(host, bg);
    if (typeof admission !== 'boolean') return admission;
    const full = admission;
    let id: string;
    do {
      id = kind + '-' + randomUUID().replaceAll('-', '').slice(0, 16);
    } while (this.jobs.has(id));
    const j = new Job(
      id,
      host,
      kind,
      command,
      callId,
      bg,
      bg || (this.config.controls && this.config.promotes && !full),
      this.config,
      this.observers
    );
    this.jobs.set(id, j);
    try {
      await j.record();
      j.register();
    } catch {
      this.jobs.delete(id);
      return failure('JOB_START_FAILED', 'job registration failed');
    }
    if (this.closed || signal.aborted) {
      j.failed = true;
      await j.settle(null, null);
      this.jobs.delete(id);
      j.remove();
      return aborted;
    }
    const ready = (text: string): ToolResult => ({ text, [toolDetails]: { meta: { cwd } } });
    try {
      const proc = spawn(program, params, {
        cwd,
        env: this.config.power ? powerEnvironment(envFor(host.id)) : envFor(host.id),
        detached: process.platform !== 'win32',
        stdio: ['ignore', 'pipe', 'pipe'],
      });
      j.proc = proc;
      j.watch();
      const pipe = (stderr: boolean) => (data: Buffer) => {
        (stderr ? j.err : j.out).append(data, this.config);
      };
      proc.stdout.on('data', pipe(false));
      proc.stderr.on('data', pipe(true));
      proc.once('error', () => {
        j.failed = true;
      });
      proc.once('close', (code, sig) => {
        void j.settle(code, sig).catch(() => {});
      });
    } catch {
      j.failed = true;
      await j.settle(null, null);
    }
    if (bg) return ready('started background job ' + id);
    const reason = await j.wait(ms, signal);
    if (reason === 'timeout' && j.active && j.tracked && this.config.promotes) {
      j.background = true;
      return ready(line(j.read(), '[still running after ' + ms + 'ms; moved to background job ' + id + ']'));
    }
    const timed = reason === 'timeout' && j.active;
    if (timed || reason === 'aborted') j.cancel(timed ? 'kill' : 'teardown');
    await j.done;
    this.jobs.delete(id);
    j.remove();
    if (reason === 'aborted') return aborted;
    if (j.failed)
      return failure(
        'SUBPROCESS_SPAWN_NOT_FOUND',
        'cannot start "' +
          kind +
          '": the program or the working directory does not exist (spawn ' +
          basename(shell) +
          ' ENOENT)',
        'SubprocessError'
      );
    let body = channels(j.out.text(), j.err.text()) || '(no output)';
    if (timed) body = line(body, '[timed out after ' + ms + 'ms]');
    if (j.signal) body = line(body, '[killed by signal: ' + j.signal + ']');
    else if (j.exit !== 0) body = line(body, '[exit code: ' + j.exit + ']');
    return ready(body);
  }
  async close() {
    this.closed = true;
    const current = [...this.jobs.values()];
    for (const job of current) job.cancel('teardown');
    await Promise.all(current.map((j) => j.done));
    for (const job of current) {
      if (this.jobs.delete(job.id)) job.remove();
    }
    this.observers.dispose();
  }
}
