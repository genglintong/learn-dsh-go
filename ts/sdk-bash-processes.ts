import { privateName } from './credentials.js';
import { execFile } from 'node:child_process';
import { readdir, readFile } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import { promisify } from 'node:util';

type ProcessRow = { pid: number; parent: number; session?: number; started: string; stopped: boolean };
const exec = promisify(execFile);

export function sdkChildEnvironment(): NodeJS.ProcessEnv {
  return Object.fromEntries(Object.entries(process.env).filter(([key]) => !privateName(key) && !/KEY|PASSWORD|SECRET|TOKEN|^DSH_/i.test(key)));
}

async function psRows(pid?: number): Promise<ProcessRow[]> {
  const selector = pid === undefined ? ['-ax'] : ['-p', String(pid)];
  try {
    const { stdout } = await exec('/bin/ps', [...selector, '-o', 'pid=,ppid=,stat=,lstart='], {
      env: { LC_ALL: 'C' }, timeout: 1000, maxBuffer: 4 * 1024 * 1024,
    });
    return stdout.split('\n').flatMap(line => {
      const match = /^\s*(\d+)\s+(\d+)\s+(\S+)\s+(.+?)\s*$/.exec(line);
      if (!match) return [];
      return [{ pid: Number(match[1]), parent: Number(match[2]), started: match[4], stopped: match[3].startsWith('Z') }];
    });
  } catch (error) {
    if (pid !== undefined && (error as { code?: number | string }).code === 1) return [];
    throw error;
  }
}

async function linuxRow(pid: number): Promise<ProcessRow | undefined> {
  try {
    const entry = await readFile(`/proc/${pid}/stat`, 'utf8');
    const end = entry.lastIndexOf(')');
    if (end < 0) return;
    const fields = entry.slice(end + 1).trim().split(/\s+/);
    if (fields.length >= 20) return { pid, parent: Number(fields[1]), session: Number(fields[3]),
      started: fields[19], stopped: /^[ZXx]$/.test(fields[0]) };
  } catch { /* Processes may disappear during inspection. */ }
}

async function processRow(pid: number): Promise<ProcessRow | undefined> {
  return process.platform === 'linux' ? linuxRow(pid) : (await psRows(pid))[0];
}

async function snapshot(): Promise<Map<number, ProcessRow>> {
  const pids = process.platform === 'linux' ? (await readdir('/proc')).filter(name => /^[1-9]\d*$/.test(name)) : undefined;
  const processes = pids ? await Promise.all(pids.map(pid => linuxRow(Number(pid)))) : await psRows();
  const rows = new Map<number, ProcessRow>();
  for (const row of processes) if (row) rows.set(row.pid, row);
  return rows;
}

const sameLiveProcess = (identity: ProcessRow, row?: ProcessRow) => row?.pid === identity.pid
  && row.started === identity.started && !row.stopped;

export class BashProcessTree {
  private readonly root: Promise<ProcessRow | undefined>;
  private readonly children = new Map<number, ProcessRow>();
  private observation?: Promise<boolean>;

  constructor(pid: number) {
    this.root = process.platform === 'win32' ? Promise.resolve(undefined) : processRow(pid).catch(() => undefined);
  }

  observe(): Promise<boolean> {
    if (process.platform === 'win32') return Promise.resolve(true); // ConPTY owns the process tree.
    return this.observation ??= this.collect().finally(() => { this.observation = undefined; });
  }

  private async collect(): Promise<boolean> {
    try {
      const root = await this.root;
      const rows = await snapshot();
      for (const [pid, child] of this.children) {
        if (!sameLiveProcess(child, rows.get(pid))) this.children.delete(pid);
      }
      if (!root || !sameLiveProcess(root, rows.get(root.pid))) return true;

      const parentage = new Map<number, ProcessRow[]>();
      for (const row of rows.values()) {
        if (row.pid === root.pid || row.stopped) continue;
        const siblings = parentage.get(row.parent) ?? [];
        siblings.push(row);
        parentage.set(row.parent, siblings);
        if (row.session === root.pid) this.children.set(row.pid, row);
      }
      const parents = [root.pid];
      for (const parent of parents) {
        for (const child of parentage.get(parent) ?? []) {
          this.children.set(child.pid, child);
          parents.push(child.pid);
        }
      }
      return true;
    } catch {
      return false;
    }
  }

  async stopDescendants(graceMs: number, rootExited: boolean): Promise<boolean> {
    // Finish any snapshot started while the verified owner was live. Once
    // reaped, it cannot establish ownership of any new process. Children
    // observed earlier may still be alive and must go through normal cleanup.
    if (rootExited) {
      await this.observation;
      if (this.children.size === 0) return true;
    }
    await this.observe();
    await this.signal('SIGTERM');
    if (await this.waitForDescendants(graceMs)) return true;
    await this.signal('SIGKILL');
    return this.waitForDescendants(graceMs);
  }

  private async signal(signal: 'SIGTERM' | 'SIGKILL'): Promise<void> {
    await Promise.all([...this.children.values()].map(async child => {
      try {
        if (child.pid > 1 && sameLiveProcess(child, await processRow(child.pid))) process.kill(child.pid, signal);
      } catch { /* An identity miss must never direct a signal to a reused PID. */ }
    }));
  }

  private async waitForDescendants(graceMs: number): Promise<boolean> {
    const deadline = performance.now() + graceMs;
    for (;;) {
      if (await this.observe() && this.children.size === 0) return true;
      const remaining = deadline - performance.now();
      if (remaining <= 0) return false;
      await delay(Math.min(remaining, 25));
    }
  }
}
