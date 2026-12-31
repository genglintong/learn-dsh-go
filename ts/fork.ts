import { Failure } from './errors.js';
import { object, type Fields } from './sdk-timeline.js';

type Pending = { started?: number };
const natural = (n: unknown): n is number => typeof n === 'number' && Number.isSafeInteger(n) && n >= 0;
function bad(): never { throw new Failure('session_corrupt'); }

// From DeepSeek Harness 841f76d, packages/core/session/src/repair.ts.
// These exact diagnostics go back to the model. See THIRD_PARTY.md.
const notStarted = 'The history inherited by this branch has no record of this tool call starting. The parent session may have executed it after the fork point. Decide whether to retry from the tool semantics: retry only if the operation is read-only or idempotent; if it may have side effects, first verify external state or ask the user. Do not retry blindly.';
const unknown = 'The history inherited by this branch records this tool call starting but does not include its result. The parent session may have completed it after the fork point. Decide whether to retry from the tool semantics: retry only if the operation is read-only or idempotent; if it may have side effects, first verify external state or ask the user. Do not retry blindly.';

export function buildForkSeed(input: unknown) {
  if (!object(input) || !Array.isArray(input.events)) bad();
  const cut = input.boundary === undefined ? input.events.length - 1 : input.boundary;
  if (input.boundary !== undefined && (!natural(cut) || cut >= input.events.length)) throw new Failure('INVALID_BOUNDARY');
  const events: Fields[] = [];
  let turn = 0, step = 0, time = 0;
  const pending = new Map<string, Pending>();
  for (let seq = 0; seq <= Number(cut); seq++) {
    const e: unknown = input.events[seq];
    if (!object(e) || e.seq !== seq || !natural(e.time) || !object(e.data) || typeof e.type !== 'string' || !e.type) bad();
    events.push(structuredClone(e));
    time = e.time;
    const data = e.data;
    switch (e.type) {
      case 'turn/start':
        if (turn || !natural(data.turn) || !data.turn) bad();
        turn = data.turn;
        break;
      case 'step/start':
        if (!turn || data.turn !== turn || step || !natural(data.step) || !data.step) bad();
        step = data.step;
        break;
      case 'assistant/message':
        if (!step || data.turn !== turn || data.step !== step || !object(data.message) || !Array.isArray(data.message.content)) bad();
        for (const block of data.message.content) {
          if (!object(block) || block.type !== 'tool-call') continue;
          if (typeof block.id !== 'string' || !block.id || pending.has(block.id)) bad();
          pending.set(block.id, {});
        }
        break;
      case 'tool/call': {
        const call = typeof data.callId === 'string' && pending.get(data.callId);
        if (call) call.started = seq;
        break;
      }
      case 'tool/result': {
        if (e.surfaceOp !== 'append' || data.turn !== turn || data.step !== step) break;
        const id = object(data.message) && object(data.message.source) && data.message.source.callId;
        if (typeof id === 'string') pending.delete(id);
        break;
      }
      case 'step/end':
        if (!step || data.turn !== turn || data.step !== step) bad();
        step = 0;
        pending.clear();
        break;
      case 'turn/end':
        if (!turn || data.turn !== turn) bad();
        turn = step = 0;
        pending.clear();
        break;
    }
  }
  const inheritedEventCount = events.length;
  function append(type: string, data: Fields, extras: Fields = {}) {
    events.push({ type, data, seq: events.length, time, ...extras });
  }
  if (inheritedEventCount) append('session/end-seed', { inherited: true });
  for (const [callId, { started }] of pending) {
    const error = started === undefined ? { name: 'ToolNotStartedError', code: 'TOOL_NOT_STARTED' } :
      { name: 'ToolOutcomeUnknownError', code: 'TOOL_OUTCOME_UNKNOWN' };
    append('tool/result', { turn, step, error, message: {
      id: `forked-tool-result-${callId}-${events.length}`, role: 'tool', toolCallId: callId, isError: true,
      source: { kind: 'tool', callId }, content: [{ type: 'text', text: started === undefined ? notStarted : unknown }],
    } }, { surfaceOp: 'append', ...(started === undefined ? {} : { sourceEventSeqs: [started] }) });
  }
  if (step) append('step/end', { turn, step });
  if (turn) append('turn/end', { turn, reason: { kind: 'forked' } });
  return { events, inheritedEventCount };
}

export async function readForkSeed() {
  const parts: Buffer[] = [];
  let size = 0;
  for await (const part of process.stdin) {
    size += part.length;
    if (size > 1 << 20) bad();
    parts.push(part);
  }
  try {
    return buildForkSeed(JSON.parse(new TextDecoder('utf8', { fatal: true, ignoreBOM: true }).decode(Buffer.concat(parts))));
  } catch (e) {
    if (e instanceof Failure) throw e;
    bad();
  }
}
