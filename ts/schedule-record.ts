import { isDeepStrictEqual } from 'node:util';
import { Temporal } from '@js-temporal/polyfill';
import { Cron, day, midnight, maxTime, minTime } from './schedule-cron.js';
import { Rule, ScheduleProblem, instant, wall } from './schedule-rule.js';
import { describe, fail, parseTiming, timingOf, type RecordData, type Timing } from './schedule-input.js';
import type { Fields } from './sdk-timeline.js';

const iso = (at: number) => new Date(at).toISOString();
type Local = Extract<Timing, { kind: 'daily' | 'weekly' }>;
function candidate(spec: Local) {
  const clock = Temporal.PlainTime.from(spec.time);
  const offset = ((clock.hour * 60 + clock.minute) * 60 + clock.second) * 1000 + clock.millisecond;
  return (d: number) => {
    if (spec.kind === 'weekly' && !spec.weekdays.includes(new Date(d).getUTCDay() || 7)) return;
    return instant(new Date(d + offset), spec.timeZone);
  };
}
function localNext(spec: Local, now: number, latest?: number) {
  const on = candidate(spec);
  let start = midnight(wall(now, spec.timeZone));
  if (latest !== undefined) start = Math.max(start, midnight(wall(latest, spec.timeZone)) + day);
  for (let d = start; d <= midnight(maxTime) + day; d += day) {
    const value = on(d);
    if (value !== undefined && value > now) return value <= maxTime ? value : undefined;
  }
}
function localLatest(spec: Local, floor: number, now: number) {
  const on = candidate(spec);
  for (let d = midnight(now) + day; d >= midnight(floor) - day; d -= day) {
    const value = on(d);
    if (value !== undefined && value <= now) return Math.max(floor, value);
  }
  return floor;
}
export function resolveRecord(row: RecordData, decision: number) {
  const floor = Date.parse(row.scheduledAt);
  if (decision < floor || !Number.isSafeInteger(decision) || decision > maxTime || decision < minTime)
    throw Error('invalid schedule decision');
  let latest = floor,
    next: number | undefined;
  switch (row.kind) {
    case 'every': {
      const step = row.everySeconds * 1000;
      latest = decision - ((decision - floor) % step);
      next = latest + step;
      break;
    }
    case 'daily':
    case 'weekly':
      latest = localLatest(row, floor, decision);
      next = localNext(row, decision, latest);
      break;
    case 'cron':
      ({ latest, next } = new Cron(row.expression, row.timeZone).window(floor, decision));
      break;
    case 'rrule': {
      const found = new Rule(row.rrule, false).window(floor, decision);
      latest = found.latest ?? floor;
      next = found.next;
      break;
    }
  }
  return {
    occurrenceAt: iso(latest),
    ...(next !== undefined && next <= maxTime ? { nextScheduledAt: iso(next) } : {}),
  };
}
function arm(timing: Timing, now: number, strict: boolean) {
  let at: number | undefined;
  switch (timing.kind) {
    case 'at':
      at = Date.parse(timing.scheduledAt);
      break;
    case 'after':
      at = now + timing.afterSeconds * 1000;
      break;
    case 'every':
      at = now + timing.everySeconds * 1000;
      break;
    case 'daily':
    case 'weekly':
      at = localNext(timing, now);
      break;
    case 'cron':
      at = new Cron(timing.expression, timing.timeZone).next(now);
      break;
    case 'rrule':
      at = new Rule(timing.rrule, strict).next(now);
      break;
  }
  if (at === undefined)
    fail(
      'time_out_of_range',
      'No future ' + timing.kind + ' occurrence is representable as a four-digit-year UTC instant.'
    );
  if (!Number.isSafeInteger(at) || at < minTime || at > maxTime)
    fail('time_out_of_range', 'The scheduled time must be representable as a four-digit-year RFC 3339 UTC instant.');
  if (at <= now) fail('not_future', 'The scheduled time must be strictly in the future.');
  return iso(at);
}
export function createRecord(id: string, title: string, prompt: string, input: unknown, now: number): RecordData {
  const timing = parseTiming(input);
  return { id, ...describe(title, prompt), ...timing, scheduledAt: arm(timing, now, true) };
}
export function editRecord(current: RecordData, patch: Fields, now: number, resume: boolean): RecordData {
  const labels = describe(
    patch.title === undefined ? current.title : patch.title,
    patch.prompt === undefined ? current.prompt : patch.prompt
  );
  const old = parseTiming(timingOf(current));
  const timing = patch.timing === undefined ? old : parseTiming(patch.timing);
  const changed = !isDeepStrictEqual(old, timing);
  if (!changed && !resume) return { ...current, ...labels };
  try {
    return { id: current.id, ...labels, ...timing, scheduledAt: arm(timing, now, changed) };
  } catch (error) {
    if (!changed && resume && error instanceof ScheduleProblem && error.code === 'not_future')
      fail('not_future', 'This task has no future occurrence. Set a future schedule before resuming it.');
    throw error;
  }
}
export function displayAt(row: RecordData, ms = Date.parse(row.scheduledAt)) {
  const zone = row.kind === 'rrule' ? new Rule(row.rrule, false).zone : 'timeZone' in row ? row.timeZone : 'UTC';
  return Temporal.Instant.fromEpochMilliseconds(ms)
    .toZonedDateTimeISO(zone)
    .toString({ timeZoneName: 'never', calendarName: 'never', smallestUnit: 'second' });
}
