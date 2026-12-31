import { spawn } from 'node:child_process';
import { dirname, join, isAbsolute, delimiter } from 'node:path';
import { lstatSync, mkdirSync, unlinkSync } from 'node:fs';
import { publish } from './atomic-write.js';
import { classifyInstallFailure, normalizeRegistry, type Registry, type Spec } from './plugin-spec.js';
import { invalid, optionalFile } from './plugin-inventory.js';

export type Progress = {
  requestId: string;
  step?: string;
  phase?: string;
  attempt?: { registry: Registry; index: number; total: number };
};
export type PackageOptions = {
  packageManager?: { command: string; args?: string[] };
  progress?: (event: Progress) => void;
  fallbackRegistries?: string[];
  registry?: Registry;
  versionListLimit?: number;
  versionLookupConcurrency?: number;
  outputBytes?: number;
  inspectTimeoutMs?: number;
  idleTimeoutMs?: number;
  localRoot?: string;
  checkOrigin?: (spec: Spec, signal: AbortSignal) => Promise<void>;
};
export type PackageResult = { exitCode: number; timedOut?: boolean; truncated: boolean; kind?: string };
export type Receipt = {
  bundle?: string;
  version?: string;
  packageResult?: PackageResult;
  registries?: Registry[];
  failedAt?: string;
  pendingBuilds?: string[];
  approvedBuilds?: string[];
  repair?: 'failed' | 'restored';
};
export const registryArgs = (v: Registry) => (v === null ? [] : ['--registry=' + v]);

class Tail {
  data = Buffer.alloc(0);
  cut = false;
  constructor(private limit: number) {}
  add(part: Buffer) {
    const next = Buffer.concat([this.data, part]);
    this.cut ||= next.length > this.limit;
    this.data = next.subarray(Math.max(0, next.length - this.limit));
  }
}
function checkPrevious(path: string) {
  const previous = optionalFile(path);
  if (previous === undefined) return;
  const record = JSON.parse(previous);
  if (
    !Number.isSafeInteger(record?.pid) ||
    record.pid <= 0 ||
    record.pid > 2147483647 ||
    typeof record.grouped !== 'boolean'
  )
    throw invalid();
  try {
    process.kill(
      record.grouped && record.pid > 1 && process.platform !== 'win32' ? -record.pid : record.pid,
      0
    );
  } catch (e) {
    if ((e as NodeJS.ErrnoException).code === 'ESRCH') {
      unlinkSync(path);
      return;
    }
  }
  throw invalid();
}
// The executable is a host dependency. Model or SDK data never selects it.
export class PackageRunner {
  readonly lifetime = new AbortController();
  readonly config;
  readonly executable;
  constructor(
    readonly dir: string,
    readonly options: PackageOptions
  ) {
    const p = options.packageManager;
    if ((p && !isAbsolute(p.command)) || (options.localRoot && !isAbsolute(options.localRoot)))
      throw invalid();
    this.executable = p && { command: p.command, args: [...(p.args ?? [])] };
    this.config = {
      registry: options.registry ? normalizeRegistry(options.registry) : null,
      fallbackRegistries: (options.fallbackRegistries ?? ['https://registry.npmmirror.com/']).map(
        normalizeRegistry
      ),
      limit: options.versionListLimit ?? 20,
      concurrency: options.versionLookupConcurrency ?? 4,
      bytes: options.outputBytes ?? 16384,
      lookup: options.inspectTimeoutMs ?? 20000,
      idle: options.idleTimeoutMs ?? 600000,
    };
    const c = this.config;
    if (
      [c.limit, c.concurrency, c.bytes, c.lookup, c.idle].some((v) => !Number.isSafeInteger(v) || v < 1) ||
      c.limit > 1000 ||
      c.concurrency > 64 ||
      c.bytes > 4 << 20
    )
      throw invalid();
  }
  emit(event: Progress) {
    if (!event.requestId) return;
    try {
      this.options.progress?.(structuredClone(event));
    } catch {}
  }
  runFile() {
    const home = join(this.dir, '.plugin-manager');
    const prev = lstatSync(home, { throwIfNoEntry: false });
    if (!prev) mkdirSync(home, { mode: 0o700 });
    else if (!prev.isDirectory()) throw invalid();
    return join(home, 'run.json');
  }
  checkPrevious() {
    checkPrevious(this.runFile());
  }
  async run(
    args: string[],
    mutate: boolean,
    signal?: AbortSignal,
    onOutput?: (part: Buffer, stream: 'stdout' | 'stderr') => void
  ) {
    if (!this.executable) throw invalid();
    const life = this.lifetime.signal;
    const stop = signal ? AbortSignal.any([signal, life]) : life;
    stop.throwIfAborted();
    const file = this.runFile(),
      home = dirname(file);
    if (mutate) checkPrevious(file);
    const limit = mutate ? this.config.bytes : 4 << 20;
    const out = new Tail(limit),
      err = new Tail(limit),
      all = new Tail(limit);
    const grouped = process.platform !== 'win32';
    const { command, args: prefix } = this.executable;
    const child = spawn(command, [...prefix, ...args], {
      detached: grouped,
      shell: false,
      windowsHide: true,
      cwd: this.dir,
      stdio: ['ignore', 'pipe', 'pipe'],
      env: {
        HOME: home,
        USERPROFILE: home,
        LANG: 'C',
        CI: 'true',
        NO_UPDATE_NOTIFIER: '1',
        COREPACK_ENABLE_DOWNLOAD_PROMPT: '0',
        npm_config_ignore_scripts: 'true',
        PATH: [dirname(command), '/usr/bin', '/bin'].join(delimiter),
        ...(process.env.SystemRoot ? { SystemRoot: process.env.SystemRoot } : {}),
      },
    });
    let timedOut = false,
      exited = false,
      recorded = false,
      cut = false;
    let cause: unknown;
    let idle: NodeJS.Timeout, drain: NodeJS.Timeout | undefined;
    const terminate = () => {
      if (exited || !child.pid) return;
      try {
        if (grouped && child.pid > 1) process.kill(-child.pid, 'SIGKILL');
        else child.kill('SIGKILL');
      } catch {}
    };
    const arm = () => {
      if (exited) return;
      clearTimeout(idle);
      idle = setTimeout(
        () => {
          timedOut = true;
          terminate();
        },
        mutate ? this.config.idle : this.config.lookup
      );
    };
    const collect = (target: Tail) => (part: Buffer) => {
      target.add(part);
      all.add(part);
      onOutput?.(part, target === out ? 'stdout' : 'stderr');
      if (mutate) arm();
    };
    child.stdout.on('data', collect(out));
    child.stderr.on('data', collect(err));
    child.on('error', (e) => {
      cause = e;
    });
    child.on('exit', () => {
      exited = true;
      clearTimeout(idle);
      drain = setTimeout(() => {
        cut = true;
        child.stdout.destroy();
        child.stderr.destroy();
      }, 2000);
    });
    const done = new Promise<number>((resolve) =>
      child.once('close', (code) =>
        resolve(code ?? ((cause as NodeJS.ErrnoException)?.code === 'ENOENT' ? 127 : 1))
      )
    );
    stop.addEventListener('abort', terminate, { once: true });
    arm();
    try {
      if (mutate && child.pid) {
        await publish(file, JSON.stringify({ pid: child.pid, grouped }));
        recorded = true;
      }
      const exitCode = await done;
      stop.throwIfAborted();
      const log = all.data.toString('utf8');
      const result: PackageResult = {
        exitCode,
        truncated: all.cut || cut,
        ...(timedOut ? { timedOut } : {}),
      };
      if (exitCode !== 0 || timedOut) result.kind = classifyInstallFailure({ log, cause, timedOut });
      return { result, log, stdout: out.data.toString('utf8'), stderr: err.data.toString('utf8') };
    } finally {
      terminate();
      await done;
      clearTimeout(idle!);
      clearTimeout(drain);
      stop.removeEventListener('abort', terminate);
      if (recorded) unlinkSync(file);
    }
  }
  async registries(signal?: AbortSignal) {
    const { result, stdout } = await this.run(['config', 'get', 'registry'], false, signal);
    const line = stdout.trim().split('\n').at(-1)?.trim();
    let resolved: Registry = null;
    if (!result.kind && !result.truncated && line && !/\s/.test(line))
      try {
        resolved = normalizeRegistry(line);
      } catch {}
    return {
      registry: this.config.registry,
      fallbackRegistries: [...this.config.fallbackRegistries],
      resolved,
    };
  }
}
