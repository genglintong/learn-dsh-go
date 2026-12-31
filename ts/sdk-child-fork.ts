import { Failure } from './errors.js';
import { decodeNativeZstd } from './sdk-native-zstd.js';
import type { SDKEvent, SDKEventRow } from './sdk-timeline.js';

export type ChildProvider = 'spawn' | 'fork';
export type ChildSeed = { first: SDKEvent; lines: string };

// Online delegation stops at the last completed turn. Preserve all physical
// event coordinates. A first-turn fork does not get an artificial seed.
export function completedTurnPrefix(physical: Buffer, compressed: boolean, label: string): ChildSeed | undefined {
  const { plaintext, committed } = compressed
    ? decodeNativeZstd(physical)
    : { plaintext: physical, committed: physical.length };
  if (committed !== physical.length || plaintext.at(-1) !== 10) throw new Failure('session_corrupt');
  const [, ...rows] = new TextDecoder('utf-8', { fatal: true }).decode(plaintext).slice(0, -1).split('\n');
  let count = 0;
  for (const [index, line] of rows.entries()) {
    const event = JSON.parse(line);
    if (event.seq !== index || !event.type) throw new Failure('session_corrupt');
    if (event.type === 'turn/end') count = index + 1;
  }
  if (!count) return;
  const marker = { seq: count, time: Date.now(), type: 'session/end-seed', data: { inherited: true } };
  const first = {
    seq: count + 2,
    time: Date.now(),
    type: 'subagent/descriptor',
    data: { version: 3, mode: 'continuable', provider: 'fork', label },
  };
  return {
    first,
    lines: [...rows.slice(0, count), JSON.stringify(marker), JSON.stringify({ ...first, seq: count + 1 }), ''].join(
      '\n'
    ),
  };
}

// A fork may include older descriptors. Only a completed turn and an
// inherited marker can start another segment. A resume marker cannot.
export function descriptorPosition(rows: SDKEventRow[]) {
  let owner = -1;
  for (const [i, row] of rows.entries()) {
    if (row.event.type !== 'subagent/descriptor') continue;
    if (i > 0) {
      const marker = rows[i - 1].event;
      if (
        rows[i - 2]?.event.type !== 'turn/end' ||
        marker.type !== 'session/end-seed' ||
        marker.data.inherited !== true
      )
        return -1;
    }
    owner = i;
  }
  return owner;
}

export function checkDescriptor(rows: SDKEventRow[], label: string, providers: ChildProvider[]) {
  const index = descriptorPosition(rows),
    event = rows[index]?.event;
  const data = event?.data;
  if (
    !data ||
    data.version !== 3 ||
    data.mode !== 'continuable' ||
    data.label !== label ||
    (data.provider !== 'fork' && (data.provider !== 'spawn' || index !== 0)) ||
    !providers.includes(data.provider)
  )
    throw new Failure('session_corrupt');
  return { provider: data.provider, seq: event.seq } as const;
}

export function delegationGuidance(providers: ChildProvider[], limit: number) {
  const names = providers.map((p) => (p === 'fork' ? '`subagent_fork`' : '`subagent`')).join(' or ');
  return (
    'Start independent delegations with ' +
    names +
    ' together in one assistant message and continue useful work while they run. The concurrency limit of all the subagents is ' +
    limit +
    '. When only waiting for their results remains, end your turn instead of sleeping or polling; the next result starts a new turn. Collect the subagent results required to complete the task before giving the user a final answer.\n\nBash, formatters, code generators, and scripts can overwrite concurrent edits without conflict detection; coordinate their changes explicitly. The agent integrating the work must review the final diff and run relevant tests.'
  );
}

export function controlIdentity(name?: string, team = false) {
  const who = name
    ? 'You are a subagent delegated by agent ' +
      JSON.stringify(name.includes('/') ? name.slice(0, name.lastIndexOf('/')) : 'lead') +
      '.\nYour name is ' +
      JSON.stringify(name) +
      '.\nThe root agent of your collaboration tree is "lead".'
    : 'You are the root agent. Your name is "lead".';
  return (
    who +
    '\n\nTo message other agents, use send_message({ agent: "<agent-name>", message: "..." }).' +
    (name && !team
      ? '\nWhen you finish, use send_message to send a self-contained result to the agent that delegated you. Message any agent as soon as a finding changes what it should do next; sending a message does not end your turn.'
      : '') +
    '\nUse list_agents({}) to find your collaborator agents and their names.'
  );
}

export const guidance =
  'Your final answer is delivered automatically if your parent is still online. Include the result and relevant evidence in that answer; the parent does not receive your full transcript, tool output, or reasoning. If your last action is a message to your parent, the completion notice omits your final answer; include the result and relevant evidence in that message.';
export function childWording(provider: ChildProvider) {
  const fork = provider === 'fork';
  return {
    tool: fork ? 'subagent_fork' : 'subagent',
    description:
      (fork
        ? "Delegate a task to a subagent that inherits this conversation: a child agent seeded with all completed turns so far (it does not see the current in-flight turn). Use this when the subtask builds on this conversation's context — a follow-up analysis, a review, a continuation — without consuming this conversation's context for the work itself. You receive its result, not its intermediate steps."
        : "Delegate a self-contained task to a subagent (a separate agent that works in its own context) to offload focused, independent work — research, a scoped implementation, an analysis — so it does not consume this conversation's context. The subagent returns its result, not its intermediate steps.") +
      ' This tool starts an independently managed subagent and immediately returns its name. If you are still online when it finishes, the runtime automatically delivers its completion notice. The notice includes the final answer unless the child sent you a message just before finishing. Use `send_message` to steer it while running or continue its conversation after it finishes.',
    properties: {
      description: {
        type: 'string',
        description:
          "A short (3-5 word) description of the delegated task, for display. Use the language of the user's current request.",
      },
      name: {
        type: 'string',
        description:
          'Optional short name for the subagent, unique among the subagents you create: lower-case letters, digits, and hyphens, starting with a letter, at most 32 characters; lead is reserved for the root agent. Omitted names default to agent-1, agent-2, and so on.',
      },
      prompt: {
        type: 'string',
        description: fork
          ? "The task for the subagent. It already sees this conversation's completed turns, so build on them freely and state only what is new."
          : "The complete, self-contained task for the subagent. It does not share this conversation's context, so include everything it needs.",
      },
    },
  };
}
