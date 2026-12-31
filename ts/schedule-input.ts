import { Temporal } from '@js-temporal/polyfill';
import { canonicalTimeZone } from './civiltime.js';
import { Cron } from './schedule-cron.js';
import { Rule, ScheduleProblem } from './schedule-rule.js';
import { object, type Fields } from './sdk-timeline.js';

export type Timing =
  | { kind: 'at'; scheduledAt: string }
  | { kind: 'after'; afterSeconds: number }
  | { kind: 'every'; everySeconds: number }
  | { kind: 'daily'; time: string; timeZone: string }
  | { kind: 'weekly'; time: string; timeZone: string; weekdays: number[] }
  | { kind: 'cron'; expression: string; timeZone: string }
  | { kind: 'rrule'; rrule: string };
export type RecordData = Timing & { id: string; title: string; prompt: string; scheduledAt: string };
export function fail(code: string, message: string): never {
  throw new ScheduleProblem(code, message);
}
function invalid(message: string): never {
  return fail('invalid_rule', message);
}
export function string(v: unknown) {
  return typeof v === 'string' ? v : '';
}
export function exact(f: Fields, ...names: string[]) {
  return Object.keys(f).length === names.length && names.every((k) => Object.hasOwn(f, k));
}
export function describe(rawTitle: unknown, rawPrompt: unknown) {
  const title = string(rawTitle).trim(),
    prompt = string(rawPrompt).trim();
  if (!title) fail('invalid_prompt', 'title is required and must be non-empty after trimming.');
  if (title.length > 120) fail('invalid_prompt', 'title must be at most 120 characters.');
  if (!prompt) fail('invalid_prompt', 'prompt must be non-empty after trimming.');
  return { title, prompt };
}
function zone(value: string) {
  return (
    canonicalTimeZone(value) ?? fail('invalid_time_zone', 'time_zone must be UTC or a valid IANA Area/Location name.')
  );
}
function requireZone(value: unknown): asserts value is string {
  if (typeof value !== 'string') fail('invalid_time_zone', 'time_zone must be a string.');
}
const badDate = 'The at value must be a real ISO calendar date and time.';
const clock = /^(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d{1,3})?$/;
function readAt(value: unknown) {
  if (typeof value === 'string') {
    const m = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2}:\d{2}(?:\.\d{1,3})?)(Z|[+-]\d{2}:\d{2})$/.exec(value);
    if (!m)
      invalid(
        'at must use YYYY-MM-DDTHH:mm:ss with optional 1-3 digit fractional seconds and an explicit Z or numeric offset.'
      );
    if (m[1].startsWith('0000-') || !clock.test(m[2])) invalid(badDate);
    try {
      Temporal.PlainDate.from(m[1]);
    } catch {
      invalid(badDate);
    }
    if (m[3] !== 'Z' && (m[3] === '-00:00' || +m[3].slice(1, 3) > 23 || +m[3].slice(-2) > 59))
      invalid('The at numeric offset is invalid.');
    return Temporal.Instant.from(value).epochMilliseconds;
  }
  if (!object(value)) invalid('at must be an explicit-offset string or local calendar object.');
  if (!exact(value, 'date', 'time', 'time_zone')) invalid('Local at must contain exactly date, time, and time_zone.');
  const { date, time, time_zone } = value;
  if (typeof date !== 'string' || typeof time !== 'string') invalid('Local at date and time must be strings.');
  requireZone(time_zone);
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || !/^\d{2}:\d{2}:\d{2}(?:\.\d{1,3})?$/.test(time))
    invalid('Local at requires date YYYY-MM-DD and time HH:mm:ss with optional one-to-three digit milliseconds.');
  if (date.startsWith('0000-') || !clock.test(time))
    invalid('The local at value must be a real ISO calendar date and time.');
  let local: Temporal.PlainDateTime;
  try {
    local = Temporal.PlainDateTime.from(date + 'T' + time);
  } catch {
    invalid(badDate);
  }
  const actual = local.toZonedDateTime(zone(time_zone), { disambiguation: 'earlier' });
  if (!actual.toPlainDateTime().equals(local)) invalid('The local at time does not exist in the selected time zone.');
  return actual.epochMilliseconds;
}
function readDays(v: unknown) {
  if (!Array.isArray(v) || !v.length) invalid('weekly.weekdays must be a non-empty array of ISO weekday numbers.');
  const out = new Set<number>();
  for (const n of v) {
    if (!Number.isInteger(n) || n < 1 || n > 7)
      invalid('Each weekly.weekdays entry must be an integer from 1 (Monday) through 7 (Sunday).');
    if (out.has(n)) invalid('weekly.weekdays must not repeat weekday ' + n + '.');
    out.add(n);
  }
  return [...out].sort((a, b) => a - b);
}
const keys = new Map([
  ['after', 'after_seconds'],
  ['every', 'every_seconds'],
  ...['daily', 'weekly', 'at', 'cron', 'rrule'].map((k) => [k, k] as const),
]);
export function parseTiming(timing: unknown): Timing {
  const shape = 'timing must contain exactly kind and its matching selector.';
  if (!object(timing)) invalid(shape);
  const kind = string(timing.kind);
  const key = keys.get(kind);
  if (!key || !exact(timing, 'kind', key)) invalid(shape);
  const v = timing[key];
  switch (kind) {
    case 'at':
      return { kind, scheduledAt: new Date(readAt(v)).toISOString() };
    case 'after':
      if (typeof v !== 'number' || !Number.isSafeInteger(v) || v < 1)
        invalid('after_seconds must be a positive safe integer.');
      return { kind, afterSeconds: v };
    case 'every':
      if (typeof v !== 'number' || !Number.isSafeInteger(v)) invalid('every_seconds must be a safe integer.');
      if (v < 60) fail('frequency_too_high', 'every_seconds must be at least 60.');
      return { kind, everySeconds: v };
    case 'daily':
    case 'weekly': {
      const weekly = kind === 'weekly';
      if (!object(v) || !exact(v, 'time', 'time_zone', ...(weekly ? ['weekdays'] : [])) || typeof v.time !== 'string')
        invalid(
          (weekly
            ? 'weekly must contain exactly time, time_zone, and weekdays'
            : 'daily must contain exactly time and time_zone') +
            ', with time HH:mm:ss and optional 1-3 fractional digits.'
        );
      requireZone(v.time_zone);
      if (!clock.test(v.time))
        invalid(kind + '.time must use HH:mm:ss with optional 1-3 fractional digits, without leap seconds or 24:00.');
      const time = Temporal.PlainTime.from(v.time).toString({ fractionalSecondDigits: 3 });
      const timeZone = zone(v.time_zone);
      return weekly ? { kind, time, timeZone, weekdays: readDays(v.weekdays) } : { kind, time, timeZone };
    }
    case 'cron': {
      if (!object(v) || !exact(v, 'expression', 'time_zone') || typeof v.expression !== 'string')
        invalid('cron must contain exactly expression and time_zone, with a five-field cron expression.');
      requireZone(v.time_zone);
      return { kind, expression: new Cron(v.expression, 'UTC').expression, timeZone: zone(v.time_zone) };
    }
    case 'rrule':
      return { kind, rrule: new Rule(string(v), false).expression };
    default:
      invalid(shape);
  }
}
export function timingOf(row: RecordData) {
  const kind = row.kind;
  switch (kind) {
    case 'after':
    case 'at':
      return { kind: 'at', at: row.scheduledAt };
    case 'every':
      return { kind, every_seconds: row.everySeconds };
    case 'daily':
      return { kind, daily: { time: row.time, time_zone: row.timeZone } };
    case 'weekly':
      return { kind, weekly: { time: row.time, time_zone: row.timeZone, weekdays: row.weekdays } };
    case 'cron':
      return { kind, cron: { expression: row.expression, time_zone: row.timeZone } };
    case 'rrule':
      return { kind, rrule: row.rrule };
  }
}
