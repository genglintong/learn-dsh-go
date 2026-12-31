import { appDefinition } from './app-spec.js';
import { branchRows, childPath, orderedMembers } from './sdk-tree.js';
import type { SDKSessionStorage } from './sdk-native-timeline.js';
import { ChildNames, parseChildTask } from './delegate.js';
import type { UserMessage } from './sdk-recover.js';
import type { Fields, SDKEventRow } from './sdk-timeline.js';
import { definition, toolAborted, toolDetails, type Tool, type ToolResult } from './tools.js';

import { childWording, guidance, type ChildProvider } from './sdk-child-fork.js';
export type ChildEntry = { owner?: string; issue?: string; id: string; createdAt: number; name: string; label: string; mode: string };

export type ChildTask = NonNullable<ReturnType<typeof parseChildTask>>;
export type ChildResult = { reason: string; answer?: string };
export type ChildSource =
  | { kind: 'agent-message'; form: 'relay'; senderSessionId: string }
  | { kind: 'subagent-settled'; form: 'notice'; senderSessionId: string; summary: string; stopReason?: string };

export function validChildSource(source: Fields): source is ChildSource {
  if (typeof source.senderSessionId !== 'string' || !source.senderSessionId) return false;
  const size = Object.keys(source).length;
  if (source.kind === 'agent-message') return source.form === 'relay' && size === 3;
  return source.kind === 'subagent-settled' && source.form === 'notice' && typeof source.summary === 'string' && !!source.summary
    && ((size === 4 && !('stopReason' in source)) || (size === 5 && typeof source.stopReason === 'string' && !!source.stopReason));
}

function message(id: string, source: ChildSource, lines: string[]): UserMessage {
  return { id, role: 'user', source, content: lines.map(text => ({ type: 'text', text })) };
}

export function childInput(id: string, senderSessionId: string, prompt: string, sender = 'lead'): UserMessage {
  return message(id, { kind: 'agent-message', form: 'relay', senderSessionId }, ['Agent ' + sender + ' sent a message: ', prompt, guidance]);
}

export function childRelay(id: string, senderSessionId: string, senderName: string, text: string) {
  return message(id, { kind: 'agent-message', form: 'relay', senderSessionId }, ['Agent ' + senderName + ' sent a message: ', text]);
}

export const agentError = (code: string, reason: string): ToolResult =>
  ({ text: 'Error: ' + reason, code, [toolDetails]: { errorName: 'SubagentError' } });

export function messageTool(send: (agent: string, text: string, signal: AbortSignal) => Promise<ToolResult>): Tool {
  const spec=appDefinition('send_message');
  return {
    definition: spec, run: () => undefined,
    runContext: (args, signal) => typeof args.agent === 'string' && typeof args.message === 'string'
      && Object.keys(args).length === 2 ? send(args.agent, args.message, signal) : undefined,
  };
}

export function childNotice(id: string, senderSessionId: string, name: string, result: ChildResult, omit = false): UserMessage {
  const { reason, answer } = result;
  const summary = 'Background subagent ' + name + (reason === 'completed'
    ? ' finished and will do no further work unless you send it more.'
    : reason === 'max-tokens' ? ' ran out of room before it finished.'
    : reason === 'aborted' ? ' was stopped before it finished.' : ' failed before it finished.');
  return message(id, { kind: 'subagent-settled', form: 'notice', senderSessionId, summary, stopReason: reason },
    omit ? [summary, 'It sent you a message just before finishing, so its closing message is omitted.'] :
    answer ? [summary, 'Its closing message:', answer] : [summary, 'It left no closing message.']);
}

type StartChild = (task: ChildTask, name: string, publish: () => void, signal: AbortSignal) => Promise<ToolResult>;
const failed = (code: string): ToolResult => ({ text: code, code });

// The journal owns delivery. This notifier only unblocks a tool in the
// current step, so it never shifts a message out of the pending prefix.
export class StepArrival {
  private readonly listeners = new Set<() => void>();

  subscribe(cb: () => void) {
    this.listeners.add(cb);
    return () => { this.listeners.delete(cb); };
  }

  notify() {
    for (const wake of this.listeners) wake();
  }

  tool(pending: () => boolean): Tool {
    const spec=appDefinition('wait_agent');
    return {
      definition: spec, run: () => undefined,
      runContext: (args, signal) => {
        if (Object.keys(args).some(k => k !== 'timeout_ms')) return undefined;
        const ms = args.timeout_ms === undefined ? 30000 : args.timeout_ms;
        if (typeof ms !== 'number' || !Number.isSafeInteger(ms) || ms < 10000 || ms > 3600000) {
          return { code: 'WAIT_INVALID_TIMEOUT', [toolDetails]: { errorName: 'AgentWaitError' },
            text: 'Error: timeout_ms must be an integer from 10000 through 3600000' };
        }
        return new Promise<ToolResult>(resolve => {
          const finish = (result: ToolResult) => {
            clearTimeout(timer);
            signal.removeEventListener('abort', abort);
            this.listeners.delete(wake);
            resolve(result);
          };
          const abort = () => finish(toolAborted);
          const wake = () => finish({ text: '{"timedOut":false}' });
          const timer = setTimeout(() => finish({ text: '{"timedOut":true}' }), ms);
          this.listeners.add(wake);
          signal.addEventListener('abort', abort, { once: true });
          if (signal.aborted) abort();
          else if (pending()) wake();
        });
      },
    };
  }
}

export class SDKChildren<T> {
  private readonly names = new ChildNames();
  reserveAutoName() { return this.names.reserve(); }
  readonly catalog: ChildEntry[] = [];
  readonly live = new Map<string, T>();
  readonly running = new Set<Promise<void>>();

  restore(rows: SDKEventRow[]) {
    for (const { event } of rows) {
      if (event.type !== 'subagent/catalog' || typeof event.data.name !== 'string') continue;
      const reservation = this.names.reserve(event.data.name);
      if (typeof reservation !== 'string') {
        reservation.finish(true);
        const { childId, childCreatedAt, name, label, mode } = event.data;
        if (typeof childId === 'string' && typeof childCreatedAt === 'number' && typeof mode === 'string') {
          this.catalog.push({ id: childId, createdAt: childCreatedAt, name, mode, label: typeof label === 'string' ? label : '' });
        }
      }
    }
  }

  async discover(root: string, storage: SDKSessionStorage) {
    const seen = new Set([root]);
    for (const entry of this.catalog) {
      entry.owner ??= root;
      if (seen.has(entry.id)) continue;
      seen.add(entry.id);
      if (entry.mode !== 'continuable') {
        if (entry.mode === 'unknown') entry.issue = 'unsupported';
        continue;
      }
      try {
        const local = new SDKChildren<T>();
        local.restore(await branchRows(entry, storage));
        for (const e of local.catalog) {
          if (!seen.has(e.id)) this.catalog.push({ ...e, owner: entry.id, name: childPath(entry.name, e.name) });
        }
      } catch (err) {
        entry.issue = err instanceof Error && err.message === 'unavailable' ? 'unavailable' : 'corrupt';
      }
    }
  }

  track(work: Promise<void>, failed: () => void) {
    const task = work.catch(failed).finally(() => this.running.delete(task));
    this.running.add(task);
  }

  list(root: string, query: boolean, limit: number, leadRunning: () => boolean, active: (s: T) => boolean): Tool {
    const spec=appDefinition('list_agents');
    return {
      definition: spec, concurrencySafe: true,
      run: args => {
        if (Object.keys(args).length) return undefined;
        if (!query) return { code: 'SUBAGENT_CONTROL_QUERY_UNAVAILABLE', [toolDetails]: { errorName: 'SubagentError' },
          text: 'Error: listing subagents requires the sessionQuery service (load @deepseek-ai/dsh-session-query)' };
        const lines = ['Subagent capacity: running=' + this.live.size + ', limit=' + limit,
          'lead [' + (leadRunning() ? 'running' : 'inactive') + '] — root agent'];
        for (const { id, name, label, mode, issue } of orderedMembers(this.catalog, root)) {
          if (issue) { lines.push(name + ' [' + issue + ']'); continue; }
          if (mode !== 'continuable') continue;
          const child = this.live.get(id);
          lines.push(name + ' [' + (child && active(child) ? 'running' : 'inactive') + ']' + (label ? ' — ' + label : ''));
        }
        return lines.join('\n');
      },
    };
  }

  tool(provider: ChildProvider, start: StartChild): Tool {
    const wording = childWording(provider);
    const schema = definition(wording.tool, wording.description, wording.properties, ['description', 'prompt']);
    delete schema.function.parameters.additionalProperties;
    return {
      definition: schema,
      run: () => undefined,
      runContext: async (args, signal) => {
        const task = parseChildTask(args);
        if (!task) return failed('invalid_arguments');
        const reservation = this.names.reserve(task.name);
        if (typeof reservation === 'string') return failed(reservation);
        const { name, finish } = reservation;
        try {
          if (signal.aborted) return failed('ABORTED');
          return await start(task, name, () => finish(true), signal);
        } catch {
          return failed('subagent_start_failed');
        } finally { finish(false); }
      },
    };
  }
}

export function activation(name: string): ToolResult {
  return { text: 'started subagent ' + name, [toolDetails]: { activation: { kind: 'activation', name } } };
}

export function interruptTool(stop: (agent: string) => ToolResult): Tool {
  const spec = definition('interrupt_agent', 'Ask a child to stop its current work. The request returns before it stops. A local child can be continued with send_message.', {
    agent: { type: 'string', description: 'A child of the caller.' },
  }, ['agent']);
  delete spec.function.parameters.additionalProperties;
  return { definition: spec, run: args => Object.keys(args).length === 1 && typeof args.agent === 'string' ? stop(args.agent) : undefined };
}
