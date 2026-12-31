import { Worker } from 'node:worker_threads';
import {
  Registry,
  toolDetails,
  toolAborted,
  type ToolCall,
  type ToolResult,
  type SDKToolGate,
  type SDKToolReviewer,
} from './tools.js';
import type { ImageRef } from './attachments.js';
import { checkedTool, invalidArgs } from './tool-input.js';
import { runSDKToolBatch } from './sdk-tool-scheduler.js';
import { ProgramOutput, failedProgram, type Piece } from './ptc-output.js';
import type { ProgramConfig } from './ptc-config.js';

type Fields = Record<string, unknown>;
type Execution = { pending?: Fields };
export function untilCapture(prior: SDKToolGate | undefined, closed: () => boolean): SDKToolGate {
  return async (call, args, signal) => {
    if (closed())
      return {
        text:
          'Error: structured output already recorded: the run is complete, so `' +
          call.function.name +
          '` is not executed',
        [toolDetails]: { isError: true },
      };
    return prior?.(call, args, signal);
  };
}
type Hooks = {
  beforeTool?: SDKToolGate;
  afterTool?: SDKToolReviewer;
  toolContext?: (lines: string[]) => Promise<void>;
  event: (type: string, row: Fields) => Promise<unknown>;
};
type Call = { id: number; name: string; args: unknown };
type Frame = {
  broken?: boolean;
  finished: boolean;
  cut?: boolean;
  failure?: string;
  requests: Call[];
  out: Piece[];
};
type Reply = { id: number; value?: unknown; display?: string; error?: string; image?: string };
const invalidEscalation = (reason: string): ToolResult => ({
  text: 'Error: invalid escalation: ' + reason,
  code: 'SANDBOX_ESCALATION_INVALID_ARGUMENT',
  [toolDetails]: { errorName: 'SandboxEscalationError', omitErrorReason: true },
});

// Only the parent has real tools. A worker keeps the interpreter and the guest's
// lexical bindings, but cannot submit an SDK event or a host command directly.
export class ProgramOwner {
  private worker?: Worker;
  private images = new Map<string, ImageRef>();
  async close() {
    const active = this.worker;
    this.worker = undefined;
    this.images.clear();
    if (active) await active.terminate();
  }
  registry(bound: Registry, config: ProgramConfig, h: Hooks): Registry {
    const names = bound.definitions(true).map((def) => def.function.name);
    const tool = checkedTool(config.spec(), async (args, signal, id) => {
      const { code, description, sandbox_permissions, justification } = args;
      if (!String(description).trim()) return invalidArgs('invalid description: expected a non-empty string');
      if (sandbox_permissions !== undefined && !String(justification ?? '').trim())
        return invalidEscalation('sandbox_permissions requires a justification');
      if (sandbox_permissions === undefined && justification !== undefined)
        return invalidEscalation('justification is only valid together with sandbox_permissions');
      if (sandbox_permissions !== undefined)
        return invalidEscalation('the lesson runtime cannot grant wider access');
      const budget = Math.min(Number(args.timeoutMs ?? config.timeoutMs), config.maxTimeoutMs);
      if (!Number.isFinite(budget) || budget <= 0)
        return invalidArgs('invalid timeoutMs: expected a positive finite number');
      const timer = new AbortController();
      const handle = setTimeout(() => timer.abort(), Math.ceil(budget));
      const combined = AbortSignal.any([signal, timer.signal]);
      const execution: Execution = {};
      let keep = false;
      try {
        const worker = (this.worker ??= new Worker(new URL('./ptc-worker.js', import.meta.url), {
          workerData: config,
          env: {},
          execArgv: [],
          stdout: true,
          stderr: true,
          resourceLimits: { maxOldGenerationSizeMb: 192 },
        }));
        const output = new ProgramOutput(config.maxOutputBytes);
        const limit = Math.floor((budget / 60000) * config.maxSubCallsPerMinute);
        let next: unknown = { kind: 'execute', code, tools: names },
          count = 0;
        for (;;) {
          const frame = await advance(worker, next, combined);
          if (frame.broken) throw Error();
          for (const part of frame.out) output.add(part, this.images);
          if (frame.cut) output.cut = true;
          if (frame.finished) {
            keep = config.retains;
            const value = output.result(frame.failure);
            if (!combined.aborted && execution.pending && !value.code && !value[toolDetails]?.isError) {
              value[toolDetails] = { ...value[toolDetails], structured: execution.pending, concludeTurn: true };
            }
            return value;
          }
          if (
            frame.requests.length > config.maxPendingCalls ||
            frame.requests.some((q, i) => q.id !== count + i + 1 || !names.includes(q.name))
          )
            throw Error();
          if (!frame.requests.length) {
            combined.throwIfAborted();
            await new Promise<void>((resolve) =>
              combined.addEventListener('abort', () => resolve(), { once: true })
            );
            throw Error();
          }
          const take = frame.requests.slice(0, limit - count);
          const values = take.length
            ? await this.dispatch(bound, id, take, config.maxParallelSubCalls, combined, h, execution)
            : [];
          if (take.length !== frame.requests.length) {
            if (config.retains) {
              const saved = await advance(worker, { kind: 'stop' }, combined);
              keep = !saved.broken && saved.finished;
            }
            return failedProgram(
              'abort',
              'run_code exceeded its limit of ' +
                limit +
                ' tool calls (' +
                config.maxSubCallsPerMinute +
                ' per minute of its timeout); call ' +
                (limit + 1) +
                ' was not dispatched. The run_code program may contain an infinite loop. Check loop termination or split the work into smaller run_code calls.'
            );
          }
          if (Buffer.byteLength(JSON.stringify(values)) > config.maxMessageBytes) throw Error();
          count += values.length;
          next = { kind: 'replies', values };
        }
      } catch {
        if (signal.aborted) return toolAborted;
        if (timer.signal.aborted)
          return failedProgram('timeout', 'execution timed out; retained variables were cleared');
        return failedProgram('exception', 'program environment unavailable');
      } finally {
        clearTimeout(handle);
        if (!keep) await this.close();
      }
    });
    return new Registry('', [tool], false, false, bound);
  }

  private async dispatch(
    registry: Registry,
    root: string,
    input: Call[],
    limit: number,
    signal: AbortSignal,
    hooks: Hooks,
    execution: Execution
  ) {
    const index = new Map<string, Call>();
    const calls = input.map((q): ToolCall => {
      const id = root + ':ptc:' + q.id;
      index.set(id, q);
      return { id, type: 'function', function: { name: q.name, arguments: JSON.stringify(q.args) } };
    });
    const row = (c: ToolCall) => ({
      rootCallId: root,
      parentCallId: root,
      subCallId: c.id,
      name: c.function.name,
      arguments: index.get(c.id)!.args,
    });
    const answers: Reply[] = [];
    await runSDKToolBatch(
      registry,
      calls,
      limit,
      signal,
      async (call) => {
        await hooks.event('tool/ptc-dispatch-start', row(call));
      },
      async (call, value) => {
        const review = signal.aborted ? undefined : await hooks.afterTool?.(call, value.text, signal);
        if (review?.replacement) value = review.replacement;
        if (review?.context?.length) await hooks.toolContext?.(review.context);
        const extra = value[toolDetails],
          name = call.function.name;
        const content = extra?.blocks?.length ? extra.blocks : [{ type: 'text' as const, text: value.text }];
        const failed = Boolean(value.code || extra?.isError);
        const meta = extra?.meta ?? (extra?.path ? { path: extra.path } : undefined);
        const answer: Reply = { id: index.get(call.id)!.id };
        if (failed) answer.error = value.text.replace(/^Error: /u, '') || 'tool execution failed';
        else if (name === 'read_image') {
          const block = content.find((b) => b.type === 'image');
          if (block?.type === 'image') {
            const { attachmentId, width, height } = block.attachment;
            answer.image = attachmentId;
            answer.value = { attachmentId, width, height };
            this.images.set(attachmentId, block.attachment);
          } else answer.error = 'Image-producing tools must return exactly one image';
        } else if (extra?.programValue) {
          answer.value = extra.programValue;
          answer.display = value.text;
        } else if (extra?.meta && !['bash', 'pwsh'].includes(name)) {
          const { path, offset, lines, totalLines } = extra.meta;
          answer.value = name === 'read' ? { path, offset, lines, totalLines } : extra.meta;
          answer.display = value.text;
        } else answer.value = value.text;
        await hooks.event('tool/ptc-dispatch', {
          ...row(call),
          content,
          isError: failed,
          ...(meta ? { meta } : {}),
          ...(value.code ? { error: { name: extra?.errorName ?? 'ToolExecutionError', code: value.code } } : {}),
        });
        if (!failed && extra?.concludeTurn && extra.structured) execution.pending ??= extra.structured;
        answers.push(answer);
      },
      untilCapture(hooks.beforeTool, () => execution.pending !== undefined)
    );
    signal.throwIfAborted();
    return answers;
  }
}

function advance(worker: Worker, data: unknown, signal: AbortSignal): Promise<Frame> {
  signal.throwIfAborted();
  return new Promise((resolve, reject) => {
    function remove() {
      signal.removeEventListener('abort', stop);
      worker.off('message', next);
      worker.off('error', stop);
      worker.off('exit', stop);
    }
    function stop() {
      remove();
      reject(Error('program stopped'));
    }
    function next(frame: Frame) {
      remove();
      resolve(frame);
    }
    worker.once('message', next);
    worker.once('error', stop);
    worker.once('exit', stop);
    signal.addEventListener('abort', stop, { once: true });
    try {
      worker.postMessage(data);
    } catch {
      stop();
    }
  });
}
