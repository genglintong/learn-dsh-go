import { Failure } from './errors.js';
import { readSDKTimelineSnapshot, rowEvents, type SDKEvent } from './sdk-timeline.js';
import { SessionUsageProjection, type SessionTokenUsage } from './session-usage.js';
import { ContextPressureProjection, type ContextPressure } from './sdk-context-pressure.js';
import { ContextBreakdownProjection, type ContextBreakdown } from './sdk-context-breakdown.js';
import { requireSession } from './store.js';
import { deriveTurnTokenUsage, type TurnTokenUsage } from './turn-usage.js';

type ClosedTurnUsage = { turn: number; tokenUsage?: TurnTokenUsage };

function readUsageRows(root: string | undefined, session: string) {
  if (!root) throw new Failure('store_disabled');
  requireSession(session);
  return readSDKTimelineSnapshot(root, session);
}

export async function sdkSessionUsage(root: string | undefined, session: string): Promise<SessionTokenUsage> {
  const projection = new SessionUsageProjection();
  for (const row of await readUsageRows(root, session)) {
    for (const event of rowEvents(row)) projection.apply(event);
  }
  return projection.totals;
}

export async function sdkSessionPressure(root: string | undefined, session: string): Promise<ContextPressure> {
  const projection = new ContextPressureProjection();
  for (const row of await readUsageRows(root, session)) {
    for (const event of rowEvents(row)) projection.apply(event);
  }
  return projection.view();
}

export async function sdkSessionBreakdown(root: string | undefined, session: string): Promise<ContextBreakdown> {
  const projection = new ContextBreakdownProjection();
  for (const row of await readUsageRows(root, session)) {
    for (const event of rowEvents(row)) projection.apply(event);
  }
  return projection.view();
}

export async function sdkTurnUsage(root: string | undefined, session: string): Promise<ClosedTurnUsage[]> {
  const result: ClosedTurnUsage[] = [];
  let turn: number | undefined;
  let events: SDKEvent[] = [];
  for (const row of await readUsageRows(root, session)) {
    for (const event of rowEvents(row)) {
      const number = event.data.turn;
      if (turn === undefined && event.type === 'turn/start' && typeof number === 'number' &&
          Number.isSafeInteger(number) && number > 0) turn = number;
      if (turn === undefined) continue;
      events.push(event);
      if (event.type === 'turn/end') {
        if (number === turn) result.push({ turn, tokenUsage: deriveTurnTokenUsage(events) });
        turn = undefined;
        events = [];
      }
    }
  }
  return result;
}
