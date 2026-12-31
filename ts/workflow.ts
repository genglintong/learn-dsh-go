import type { JobHost, Jobs } from './jobs.js';
import { Worker } from 'node:worker_threads';
import { randomUUID } from 'node:crypto';
import { type Tool, type ToolResult, toolDetails, toolAborted } from './tools.js';
import { WorkflowConfig, type WorkflowInput, countText, decode, render, failure } from './workflow-config.js';
import { supported, type ObjectValue } from './workflow-structured.js';

type Outcome = { completed: boolean; value?: unknown };
export type AgentRequest = {
  seq: number;
  label: string;
  prompt: string;
  schema?: ObjectValue;
  model?: string;
  phase?: string;
  provider?: string;
};
type Start = (
  name: string,
  req: AgentRequest,
  signal: AbortSignal
) => Promise<{ id: string; result: Promise<Outcome> }>;
type Hooks = {
  nested: boolean;
  jobs: Jobs;
  host: JobHost;
  shutdown: AbortSignal;
  start: Start;
  event: (name: string, data: ObjectValue) => Promise<unknown>;
};
type Packet = { seq: number; value?: unknown; code?: string; error?: string; failed?: boolean };
type End = {
  reason: 'completed' | 'cancelled' | 'error';
  count: number;
  detail?: string;
  code?: string;
  rendered?: string;
};
type Frame = {
  requests: AgentRequest[];
  progress: { text: string; phase?: boolean }[];
  count: number;
  result?: { code?: string; error?: string; rendered?: string };
};

// The worker only computes synchronous slices, separated by explicit RPC.
// Never start its CPU timer while it is waiting on a child model.
function exchange(worker: Worker, signal: AbortSignal, input?: object, ms?: number): Promise<Frame> {
  return new Promise((resolve, reject) => {
    const fail = () => finish(undefined, 'workflow environment unavailable');
    const receive = (value: Frame & { error?: string }) => finish(value, value.error);
    const timer =
      ms === undefined ? undefined : setTimeout(() => finish(undefined, 'workflow script execution timed out'), ms);
    function finish(value?: Frame, err?: string) {
      clearTimeout(timer);
      worker.off('message', receive);
      worker.off('exit', fail);
      worker.off('error', fail);
      signal.removeEventListener('abort', fail);
      if (err || !value) reject(new Error(err));
      else resolve(value);
    }
    if (signal.aborted) return fail();
    worker.once('error', fail);
    worker.once('exit', fail);
    worker.once('message', receive);
    signal.addEventListener('abort', fail, { once: true });
    if (input !== undefined) worker.postMessage(input);
  });
}

class ActiveRun {
  readonly id = randomUUID();
  private record = true;
  constructor(
    private cfg: WorkflowConfig,
    readonly input: WorkflowInput,
    private hooks: Hooks,
    nested: boolean
  ) {
    this.record = !nested;
  }
  private mirror?: (text: string, phase: boolean) => void;
  private async event(kind: string, fields: ObjectValue) {
    if (kind === 'agent-start') this.mirror?.('agent #' + fields.seq + ' ' + fields.label + ' started', false);
    if (kind === 'agent-end') this.mirror?.('agent #' + fields.seq + ' ' + fields.outcome, false);
    if (this.record)
      try {
        await this.hooks.event('tool-workflow/' + kind, { runId: this.id, ...fields });
      } catch {
        this.record = false;
      }
  }
  open() {
    return this.event('run-start', { name: this.input.name });
  }
  async run(signal: AbortSignal, log?: (text: string, phase: boolean) => void): Promise<End> {
    this.mirror = log;
    const cfg = this.cfg;
    const ctl = new AbortController();
    const group = AbortSignal.any([ctl.signal, signal]);
    let worker: Worker | undefined,
      count = 0,
      ticket = 0;
    const active = new Map<number, Promise<Packet>>();
    const pending: (AgentRequest & { ticket: number })[] = [];
    const denied: Packet[] = [];
    const tickets = new Map<number, number>();
    const failed = (code: string, detail: string): End => ({ reason: 'error', count, code, detail });
    const cancel: End = { reason: 'cancelled', count: 0 };
    let stopped: End = cancel;
    let onAbort: () => void;
    const aborted = new Promise<undefined>((resolve) => {
      onAbort = () => resolve(undefined);
      if (group.aborted) onAbort();
      else group.addEventListener('abort', onAbort, { once: true });
    });
    try {
      worker = new Worker(new URL('./workflow-worker.js', import.meta.url), { env: {}, execArgv: [] });
      worker.on('error', () => {});
      await exchange(worker, group);
      let payload: object = {
        start: true,
        args: this.input.args,
        source: this.input.source,
        maxItemsPerCall: cfg.maxItemsPerCall,
      };
      while (!group.aborted) {
        const frame = await exchange(worker, group, payload, cfg.syncTimeoutMs);
        for (const p of frame.progress) log?.(p.text, !!p.phase);
        for (const req of frame.requests) {
          if (req.seq !== ++ticket || !req.prompt || typeof req.prompt !== 'string')
            return (stopped = failed('INVALID_ARGUMENT', 'invalid child request'));
          if (req.schema !== undefined && !supported(req.schema)) {
            denied.push({
              seq: ticket,
              code: 'UNSUPPORTED_SCHEMA',
              error: 'agent() schema is outside the supported subset',
            });
          } else if (count >= cfg.maxTotalAgents) {
            denied.push({
              seq: ticket,
              code: 'AGENT_CAP',
              error: 'this run reached its total agent cap (' + cfg.maxTotalAgents + ')',
            });
          } else {
            pending.push({ ...req, seq: ++count, ticket });
          }
        }
        if (frame.result) {
          const { code, error, rendered } = frame.result;
          if (code) return (stopped = failed(code, error ?? 'unknown error'));
          if (frame.count !== ticket || typeof rendered !== 'string')
            return (stopped = failed('RESULT_UNSERIALIZABLE', 'workflow result is not JSON'));
          JSON.parse(rendered);
          return (stopped = { reason: 'completed', count, rendered });
        }
        let rejected: Packet | undefined;
        while (!group.aborted && pending.length && active.size < cfg.slots) {
          const req = pending.shift()!,
            { seq, label, phase } = req;
          try {
            const child = await this.hooks.start(this.input.name, req, group);
            tickets.set(seq, req.ticket);
            active.set(
              seq,
              child.result.then(
                (r) => ({ seq, value: r.completed ? r.value : null, failed: !r.completed }),
                () => ({ seq, value: null, failed: true })
              )
            );
            await this.event('agent-start', {
              seq,
              label,
              ...(phase !== undefined ? { phase } : {}),
              childId: child.id,
            });
          } catch {
            rejected = { seq: req.ticket, code: 'AGENT_START', error: 'agent() could not start a child' };
            break;
          }
        }
        rejected ??= denied.shift();
        if (rejected) {
          payload = rejected;
          continue;
        }
        const done = await Promise.race([aborted, ...active.values()]);
        if (!done || group.aborted) break;
        active.delete(done.seq);
        await this.event('agent-end', { seq: done.seq, outcome: done.failed ? 'failed' : 'completed' });
        payload = { ...done, seq: tickets.get(done.seq) };
        tickets.delete(done.seq);
      }
      return (stopped = cancel);
    } catch (e) {
      return (stopped = signal.aborted
        ? cancel
        : failed(
            'RUN_FAILED',
            e instanceof Error && e.message.includes('timed out') ? e.message : 'workflow environment unavailable'
          ));
    } finally {
      ctl.abort();
      group.removeEventListener('abort', onAbort!);
      await worker?.terminate();
      await Promise.allSettled(active.values());
      for (const seq of active.keys()) await this.event('agent-end', { seq, outcome: 'cancelled' });
      await this.event('run-end', { stopReason: stopped.reason });
    }
  }
}

export function workflowTool(cfg: WorkflowConfig, hooks: Hooks): Tool {
  return {
    definition: cfg.spec(),
    run: () => undefined,
    runContext: async (args, signal, id): Promise<ToolResult> => {
      const input = decode(cfg, args);
      if ('text' in input) return input;
      const run = new ActiveRun(cfg, input, hooks, hooks.nested);
      if (input.background) {
        const job = await hooks.jobs.start(hooks.host, hooks.shutdown, {
          kind: 'workflow',
          label: input.name,
          callId: id,
          rootCallId: hooks.nested ? id.slice(0, id.lastIndexOf(':ptc:')) : id,
          open: () => run.open(),
          run: async (signal, log) => {
            const out = await run.run(signal, log);
            if (out.reason === 'cancelled') return { status: 'killed' };
            if (out.reason === 'error') return { status: 'failed', detail: out.detail };
            return {
              status: 'completed',
              detail: countText(out.count),
              result: render(input.name, out.count, out.rendered!, cfg.maxResultChars),
            };
          },
        });
        if (typeof job !== 'string') return job;
        return {
          [toolDetails]: { programValue: { kind: 'background', jobId: job, runId: run.id } },
          text:
            'workflow "' +
            input.name +
            '" started in the background as job ' +
            job +
            '. Its return value arrives with the completion notice; check on it with job_output, stop it with job_kill.',
        };
      }
      await run.open();
      const out = await run.run(signal);
      if (out.reason === 'cancelled') return toolAborted;
      if (out.reason === 'error') return failure(out.code ?? 'RUN_FAILED', 'workflow run failed: ' + out.detail);
      return {
        text: render(input.name, out.count, out.rendered!, cfg.maxResultChars),
        ...(hooks.nested
          ? {
              [toolDetails]: {
                programValue: {
                  kind: 'foreground',
                  runId: run.id,
                  agentsStarted: out.count,
                  result: JSON.parse(out.rendered!),
                },
              },
            }
          : {}),
      };
    },
  };
}
