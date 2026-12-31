import { run, type Model } from './runtime.js';
import { definition, Registry, type Tool } from './tools.js';
import { Failure } from './errors.js';

const maxChildren = 4;

export type Activation = { kind: 'activation'; name: string };
type Settlement = {
  source: { kind: 'subagent-settled'; form: 'notice'; senderSessionId: string; stopReason: 'completed' | 'error'; summary: string };
  content: { type: 'text'; text: string }[];
};
type Delegation = { text: string; activations: Activation[]; notices: Settlement[] };

// The map belongs to a single live parent. Reserve before starting async work.
export class ChildNames {
  private readonly used = new Map<string, 'pending' | 'published'>();

  reserve(requested?: string) {
    let name: string;
    if (requested === undefined) {
      let i = 1;
      while (this.used.has('agent-' + i)) i++;
      name = 'agent-' + i;
    } else {
      name = requested;
      if (!/^[a-z][a-z0-9-]{0,31}$/u.test(name) || name === 'lead') return 'INVALID_AGENT_NAME';
      if (this.used.has(name)) return 'DUPLICATE_AGENT_NAME';
    }
    this.used.set(name, 'pending');
    let finished = false;
    return { name, finish: (publish: boolean) => {
      if (finished) return;
      finished = true;
      if (publish) this.used.set(name, 'published');
      else this.used.delete(name);
    } };
  }
}

function settlement(name: string, answer?: string): Settlement {
  const ok = answer !== undefined;
  const summary = 'Background subagent ' + name + (ok
    ? ' finished. It cannot receive follow-up messages.' : ' failed before it finished.');
  const lines = answer ? [summary, 'Its closing message:', answer] : [summary, 'It left no closing message.'];
  return {
    source: { kind: 'subagent-settled', form: 'notice', senderSessionId: 'child-' + name, stopReason: ok ? 'completed' : 'error', summary },
    content: lines.map(text => ({ type: 'text', text })),
  };
}

export function parseChildTask(args: Record<string, unknown>) {
  const { description, prompt, name } = args;
  if (typeof description !== 'string' || !description.trim() || Buffer.byteLength(description) > 256 ||
      typeof prompt !== 'string' || !prompt.trim() || Buffer.byteLength(prompt) > 4096 ||
      (name !== undefined && typeof name !== 'string') || Object.keys(args).length !== (name === undefined ? 2 : 3)) return;
  return { name, prompt, description };
}

export async function delegate(lead: Model, worker: Model, prompt: string, limit: number): Promise<Delegation> {
  const controller = new AbortController();
  const { signal } = controller;
  const children = new Registry();
  const names = new ChildNames();
  const activations: Activation[] = [];
  const running: Promise<void>[] = [];
  // Record completion order, including arrivals before the first lead turn
  // ends. There is a single consumer, never more than one pending wake-up.
  const notices: Settlement[] = [];
  let wake: (() => void) | undefined;
  const deliver = (notice: Settlement) => {
    notices.push(notice);
    wake?.();
    wake = undefined;
  };
  const launch: Tool = {
    definition: definition('subagent', "Start a fresh child to query the catalog. Supply a self-contained prompt. The tool returns a receipt. End this turn to receive the child's closing message.", {
      description: { type: 'string', description: 'Short display label' },
      prompt: { type: 'string', description: 'Task visible to the child' },
      name: { type: 'string', description: 'Optional unique lower-case name other than lead' },
    }, ['description', 'prompt']),
    run(args) {
      const child = parseChildTask(args);
      if (!child) return;
      if (activations.length >= maxChildren) return { text: 'subagent_limit', code: 'subagent_limit' };
      const reservation = names.reserve(child.name);
      if (typeof reservation === 'string') return { text: reservation, code: reservation };
      const { name, finish } = reservation;
      if (signal.aborted) {
        finish(false);
        return { text: 'ABORTED', code: 'ABORTED' };
      }
      activations.push({ kind: 'activation', name });
      finish(true);
      running.push(run(worker, children, [], child.prompt, limit, undefined, signal).then(
        draft => deliver(settlement(name, draft.text)),
        () => deliver(settlement(name)),
      ));
      return 'started subagent ' + name;
    },
  };

  try {
    const first = await run(lead, new Registry('', [launch], false), [], prompt, limit, undefined, signal);
    let text = first.text;
    const history = [...first.messages];
    const readonly = new Registry('', [], false);
    for (let i = 0; i < activations.length; i++) {
      if (notices.length <= i) await new Promise<void>(resolve => { wake = resolve; });
      const message = notices[i].content.map(block => block.text).join('\n');
      const turn = await run(lead, readonly, history, message, limit, undefined, signal);
      history.push(...turn.messages);
      text = turn.text;
    }
    return { text, activations, notices };
  } finally {
    controller.abort();
    await Promise.allSettled(running);
  }
}

export const scriptedLead: Model = {
  async complete(messages) {
    const last = messages.at(-1);
    if (!last) throw new Failure('invalid_prompt');
    if (messages.length === 1) {
      const args = { name: 'price', description: 'Check the price', prompt: last.content };
      return { role: 'assistant', content: '', tool_calls: [
        { id: 'delegate-1', type: 'function', function: { name: 'subagent', arguments: JSON.stringify(args) } },
      ] };
    }
    if (last.role === 'tool') return { role: 'assistant', content: last.content };
    const [summary, label, ...answer] = last.content.split('\n');
    return { role: 'assistant', content: label === 'Its closing message:' ? answer.join('\n') : summary };
  },
};
