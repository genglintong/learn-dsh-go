import { field, text, number, list, fail, type Raw, type Fields } from './query-projection.js';
import { interruptedTool, interruptedToolID, type PendingCall } from './sdk-tools.js';

// Only a persisted prefix may synthesize a crash suffix. Validate the same
// turn, step and tool coordinates for live observations while leaving them open.
export function recover(rows: Raw[], disk: boolean) {
  let turn = 0,
    step = 0,
    open = false,
    active = false;
  const pending = new Map<string, PendingCall>();
  const check = (ok: unknown) => {
    if (!ok) fail('CORRUPT_SESSION');
  };
  for (const [seq, e] of rows.entries()) {
    const d = field(e.data),
      sameStep = active && d.turn === turn && d.step === step;
    check(e.seq === seq && text(e.type) && number(e.time) >= 0 && d === e.data);
    if (e.sourceEventSeqs !== undefined) check(list(e.sourceEventSeqs).length);
    switch (e.type) {
      case 'turn/start':
        check(!open && d.turn === turn + 1);
        turn++;
        open = true;
        step = 0;
        break;
      case 'step/start':
        check(open && !active && turn === d.turn && d.step === step + 1);
        step++;
        active = true;
        break;
      case 'assistant/attempt':
      case 'system/message':
      case 'developer/message':
        check(sameStep);
        break;
      case 'user/message':
        check(
          e.surfaceOp && text(d.id) && d.role === 'user' && text(field(d.source).kind) && Array.isArray(d.content)
        );
        break;
      case 'assistant/message': {
        const m = field(d.message);
        check(
          sameStep &&
            e.surfaceOp &&
            m.role === 'assistant' &&
            text(m.id) &&
            text(field(m.source).kind) &&
            Array.isArray(m.content)
        );
        for (const b of list(m.content).map(field)) {
          if (b.type !== 'tool-call') continue;
          const id = text(b.id);
          check(id && !pending.has(id));
          pending.set(id, {
            call: { id, type: 'function', function: { name: text(b.name), arguments: text(b.arguments) } },
          });
        }
        break;
      }
      case 'tool/call': {
        const req = pending.get(text(d.callId)) ?? fail('CORRUPT_SESSION');
        check(
          sameStep &&
            req.started === undefined &&
            req.call.function.name === d.name &&
            req.call.function.arguments === d.arguments
        );
        req.started = seq;
        break;
      }
      case 'tool/result': {
        check(open);
        if (e.surfaceOp !== 'append') break;
        const m = field(d.message),
          id = text(m.toolCallId),
          p = pending.get(id) ?? fail('CORRUPT_SESSION');
        check(sameStep);
        if (p.started === undefined)
          check(
            field(d.error).code === 'TOOL_NOT_STARTED' &&
              m.isError === true &&
              field(list(m.content)[0]).text === interruptedTool(p).message.content
          );
        pending.delete(id);
        break;
      }
      case 'step/end':
        check(sameStep && pending.size === 0);
        active = false;
        break;
      case 'turn/end':
        check(open && !active && turn === d.turn && text(field(d.reason).kind));
        open = false;
        break;
      case 'session/title':
        check(text(d.title) && text(field(d.source).kind) && Array.isArray(d.messageSeqs));
        break;
    }
  }
  if (!disk || !open) return;
  const time = rows.at(-1)!.time,
    add = (type: string, data: Fields, extra: Fields = {}) =>
      rows.push({ seq: rows.length, time, type, data, ...extra });
  for (const [callId, tool] of pending) {
    const { message, error } = interruptedTool(tool);
    add(
      'tool/result',
      {
        turn,
        step,
        message: {
          id: interruptedToolID(callId, rows.length),
          role: 'tool',
          toolCallId: callId,
          isError: true,
          source: { kind: 'tool', callId },
          content: [{ type: 'text', text: message.content }],
        },
        error,
      },
      { surfaceOp: 'append', ...(tool.started === undefined ? {} : { sourceEventSeqs: [tool.started] }) }
    );
  }
  if (active) add('step/end', { turn, step });
  add('turn/end', { turn, reason: { kind: 'interrupted' } });
}
