import type { ChildProcess } from 'node:child_process';
import { setTimeout as delay } from 'node:timers/promises';

// Direct shell settlement owns the output streams. A canceled process group
// owns a different deadline: a worker may still be running with no pipes.
export class ProcessGroups {
  private readonly active = new Set<Promise<void>>();

  terminate(child: ChildProcess, graceMs: number) {
    const pid = child.pid;
    if (!pid || pid <= 1) return;
    const send = (signal: NodeJS.Signals | 0) => {
      try {
        return process.platform === 'win32' ? child.kill(signal) : process.kill(-pid, signal);
      } catch {
        return false; // Never target this numeric group after observing absence.
      }
    };
    const deadline = performance.now() + graceMs;
    if (!send('SIGTERM')) return;
    const cleanup = finishGroup(deadline, send);
    this.active.add(cleanup);
    void cleanup.then(() => this.active.delete(cleanup));
  }

  async drain() {
    await Promise.all(this.active);
  }
}

async function finishGroup(deadline: number, send: (signal: NodeJS.Signals | 0) => boolean) {
  while (send(0)) {
    const remaining = deadline - performance.now();
    if (remaining > 0) {
      await delay(Math.min(15, remaining));
      continue;
    }
    // Signal delivery can precede actual exit. A zombie held by an external
    // parent must not keep the SDK open indefinitely.
    if (send('SIGKILL')) {
      const until = performance.now() + 1000;
      while (send(0) && performance.now() < until) await delay(15);
    }
    return;
  }
}
