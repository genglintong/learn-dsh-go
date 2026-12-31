import { Temporal } from '@js-temporal/polyfill';
import recurrence from 'rrule';
import { canonicalTimeZone } from './civiltime.js';

export class ScheduleProblem extends Error {
  constructor(
    readonly code: string,
    message: string
  ) {
    super(message);
  }
  json() {
    return { code: this.code, message: this.message };
  }
}
function invalid(message: string): never {
  throw new ScheduleProblem('invalid_rule', message);
}
function dense(message: string): never {
  throw new ScheduleProblem('frequency_too_high', message);
}
function badZone(): never {
  throw new ScheduleProblem('invalid_time_zone', 'TZID must be UTC or a valid IANA Area/Location name.');
}
const { RRule } = recurrence;
const names =
  'FREQ, INTERVAL, COUNT, UNTIL, WKST, BYSECOND, BYMINUTE, BYHOUR, BYDAY, BYMONTHDAY, BYYEARDAY, BYWEEKNO, BYMONTH, BYSETPOS'.split(
    ', '
  );
const days = ['MO', 'TU', 'WE', 'TH', 'FR', 'SA', 'SU'];
const spans: Record<string, [number, number]> = {
  BYSECOND: [0, 59],
  BYMINUTE: [0, 59],
  BYHOUR: [0, 23],
  BYMONTHDAY: [-31, 31],
  BYYEARDAY: [-366, 366],
  BYWEEKNO: [-53, 53],
  BYMONTH: [1, 12],
  BYSETPOS: [-366, 366],
};
const day = 86_400_000;
const lastWall = Date.UTC(9999, 11, 31, 23, 59, 59);
const calendar: Record<string, number> = {
  YEARLY: 400,
  MONTHLY: 4800,
  WEEKLY: 20871,
  DAILY: 146097,
  HOURLY: 3506328,
  MINUTELY: 210379680,
};
function gcd(a: number, b: number): number {
  return b ? gcd(b, a % b) : a;
}
const unit: Record<string, number> = { MINUTELY: 60000, HOURLY: 3600000, DAILY: 86400000, WEEKLY: 604800000 };
const basic = (field: string, text: string) => {
  const match = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})$/.exec(text);
  const message = field + ' must be a real calendar date and time in years 0100 through 9999.';
  if (!match || Number(match[1]) < 100) invalid(message);
  const [year, month, day, hour, minute, second] = match.slice(1).map(Number);
  try {
    Temporal.PlainDateTime.from({ year, month, day, hour, minute, second }, { overflow: 'reject' });
  } catch {
    invalid(message);
  }
  return new Date(Date.UTC(year, month - 1, day, hour, minute, second));
};
export function wall(ms: number, zone: string) {
  if (zone === 'UTC') return ms;
  const d = Temporal.Instant.fromEpochMilliseconds(ms).toZonedDateTimeISO(zone);
  return ms + d.offsetNanoseconds / 1e6;
}
// A Date passed to rrule carries local calendar fields in its UTC slots.
// Apply the time zone once, after enumeration. Reject shifted gap values.
export function instant(date: Date, zone: string) {
  if (zone === 'UTC') return date.getTime();
  const plain = Temporal.Instant.fromEpochMilliseconds(+date).toZonedDateTimeISO('UTC').toPlainDateTime();
  const value = plain.toZonedDateTime(zone, { disambiguation: 'earlier' });
  if (value.toPlainDateTime().equals(plain)) return value.epochMilliseconds;
}

function calendarFields(options: Map<string, string>, freq: string, start: Date, strict: boolean) {
  const counts = new Map<string, number>();
  let normal = 0,
    ordinal = 0;
  const positions: number[] = [];
  for (const key of [...Object.keys(spans), 'BYDAY']) {
    const text = options.get(key);
    if (!text) continue;
    const list = text.split(',');
    counts.set(key, list.length);
    if (key === 'BYDAY') {
      const ids = list.map((v) => {
        if (!/^(?:[+-]?(?:[1-9]|[1-4]\d|5[0-3]))?(?:MO|TU|WE|TH|FR|SA|SU)$/.test(v))
          invalid('BYDAY contains an invalid weekday selector.');
        if (v.length === 2) normal++;
        else ordinal++;
        return v.replace(/^\+/, '');
      });
      if (new Set(ids).size !== ids.length) invalid('BYDAY values must be unique.');
      continue;
    }
    const [min, max] = spans[key];
    const numbers = list.map((v) => {
      const value = Number(v);
      if (!(min < 0 ? /^[+-]?\d+$/ : /^\d+$/).test(v) || value < min || value > max || (min < 0 && value === 0))
        invalid(key + ' values must be integers from ' + min + ' to ' + max + (min < 0 ? ', excluding 0' : '') + '.');
      return value;
    });
    if (new Set(numbers).size !== numbers.length) invalid(key + ' values must be unique.');
    if (key === 'BYSETPOS') positions.push(...numbers);
    if (['BYSECOND', 'BYHOUR', 'BYMINUTE'].includes(key)) options.set(key, numbers.sort((a, b) => a - b).join(','));
  }
  if (options.has('COUNT') && options.has('UNTIL')) invalid('RRULE must not contain both COUNT and UNTIL.');
  if ((counts.get('BYSECOND') ?? 1) > 1)
    dense('BYSECOND must contain one value; occurrences must be at least 60 seconds apart.');
  if (freq === 'MINUTELY' || freq === 'HOURLY') {
    if (counts.size)
      invalid(
        'FREQ=' + freq + ' does not support BY rule parts; use FREQ=DAILY or FREQ=WEEKLY with BYHOUR and BYMINUTE.'
      );
    return;
  }
  for (const key of ['BYWEEKNO', 'BYYEARDAY'])
    if (counts.has(key) && freq !== 'YEARLY') invalid(key + ' requires FREQ=YEARLY.');
  if (freq !== 'MONTHLY' && freq !== 'YEARLY') {
    if (counts.has('BYMONTHDAY')) invalid('BYMONTHDAY requires FREQ=MONTHLY or FREQ=YEARLY.');
    if (ordinal) invalid('BYDAY ordinals require FREQ=MONTHLY or FREQ=YEARLY.');
  }
  if (ordinal && counts.has('BYWEEKNO')) invalid('BYDAY ordinals cannot be combined with BYWEEKNO.');
  if (positions.length && counts.size === 1) invalid('BYSETPOS requires another BY rule part.');
  for (const [key, n] of Object.entries({
    BYHOUR: start.getUTCHours(),
    BYMINUTE: start.getUTCMinutes(),
    BYSECOND: start.getUTCSeconds(),
  }))
    if (!options.has(key)) options.set(key, String(n));
  if (!['BYDAY', 'BYMONTHDAY', 'BYWEEKNO', 'BYYEARDAY'].some((key) => counts.has(key))) {
    if (freq === 'WEEKLY') {
      options.set('BYDAY', days[(start.getUTCDay() + 6) % 7]);
      normal = 1;
    }
    if (freq === 'MONTHLY' || freq === 'YEARLY') {
      options.set('BYMONTHDAY', String(start.getUTCDate()));
      counts.set('BYMONTHDAY', 1);
    }
    if (freq === 'YEARLY' && !counts.has('BYMONTH')) {
      options.set('BYMONTH', String(start.getUTCMonth() + 1));
      counts.set('BYMONTH', 1);
    }
  }
  const size = (key: string) => counts.get(key) ?? Infinity;
  const byDay = (n: number) => (normal || ordinal ? normal * n + ordinal : Infinity);
  let n = 1;
  if (freq === 'WEEKLY') n = Math.min(7, byDay(1));
  if (freq === 'MONTHLY') n = Math.min(31, size('BYMONTHDAY'), byDay(5));
  if (freq === 'YEARLY') {
    const m = counts.get('BYMONTH');
    n = m
      ? Math.min(31 * m, size('BYYEARDAY'), m * size('BYMONTHDAY'), 9 * size('BYWEEKNO'), m * byDay(5))
      : Math.min(366, size('BYYEARDAY'), 12 * size('BYMONTHDAY'), 9 * size('BYWEEKNO'), byDay(53));
  }
  n *= (counts.get('BYHOUR') ?? 1) * (counts.get('BYMINUTE') ?? 1);
  if (n > 10080) dense('One FREQ period of this RRULE can contain up to ' + n + ' occurrences; the limit is 10080.');
  if (strict && positions.length && n === 1)
    invalid(
      'BYSETPOS has no effect because one FREQ=' +
        freq +
        ' period of this RRULE contains at most 1 occurrence. BYSETPOS selects among the occurrences of one period; for example, FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1 selects the last weekday of each month.'
    );
  if (positions.length > 31) invalid('BYSETPOS must contain at most 31 values.');
  if (positions.some((v) => Math.abs(v) > n))
    invalid(
      'BYSETPOS values must be from 1 to ' +
        n +
        ' or from -' +
        n +
        ' to -1; one FREQ period of this RRULE contains at most ' +
        n +
        ' occurrences.'
    );
}

export class Rule {
  readonly expression: string;
  readonly zone: string;
  private readonly start: Date;
  private readonly interval: number;
  private readonly weekStart: number;
  private readonly freq: string;
  private readonly count: number;
  private readonly until: number;
  private readonly rule: string;
  constructor(expression: string, strict = true) {
    const lines = expression
      .split('\n')
      .map((s) => s.trim())
      .filter(Boolean);
    if (lines.length !== 2 || !lines[0].startsWith('DTSTART') || !lines[1].startsWith('RRULE:'))
      invalid('rrule must contain one DTSTART line followed by one RRULE line.');
    this.expression = lines.join('\n');
    const match = /^DTSTART(?:;TZID=([^:;]+))?:(\d{8}T\d{6})(Z?)$/.exec(lines[0]);
    if (!match || !!match[1] === !!match[3])
      invalid('DTSTART must use UTC with Z or a local date-time with an explicit TZID.');
    this.zone = canonicalTimeZone(match[1] ?? 'UTC') ?? badZone();
    this.start = basic('DTSTART', match[2]);
    let initial: number | undefined;
    try {
      initial = instant(this.start, this.zone);
    } catch {
      badZone();
    }
    if (initial === undefined) invalid('DTSTART must be a real local date and time in its time zone.');
    const parts = new Map<string, string>();
    for (const field of lines[1].slice(6).split(';')) {
      const idx = field.indexOf('='),
        key = field.slice(0, idx),
        value = field.slice(idx + 1);
      if (idx <= 0 || !value || parts.has(key)) invalid('RRULE fields must be non-empty and unique.');
      if (!names.includes(key)) invalid('RRULE supports only ' + names.join(', ') + '.');
      parts.set(key, value);
    }
    this.freq = parts.get('FREQ') ?? invalid('RRULE must contain FREQ.');
    if (this.freq === 'SECONDLY')
      dense('FREQ=SECONDLY is not supported; occurrences must be at least 60 seconds apart.');
    if (!['MINUTELY', 'HOURLY', 'DAILY', 'WEEKLY', 'MONTHLY', 'YEARLY'].includes(this.freq))
      invalid('FREQ must be MINUTELY, HOURLY, DAILY, WEEKLY, MONTHLY, or YEARLY.');
    const interval = parts.get('INTERVAL') ?? '1';
    this.interval = Number(interval);
    if (!/^\d+$/.test(interval) || !Number.isSafeInteger(this.interval) || this.interval < 1)
      invalid('INTERVAL must be a positive safe integer.');
    const count = parts.get('COUNT');
    this.count = count ? Number(count) : 0;
    if (count !== undefined && (!/^\d+$/.test(count) || this.count < 1 || this.count > 1000))
      invalid('COUNT must be an integer from 1 to 1000; use UNTIL for a longer finite recurrence.');
    const until = parts.get('UNTIL');
    if (until !== undefined && !/^\d{8}T\d{6}Z$/.test(until))
      invalid('UNTIL must be an absolute UTC date-time ending in Z.');
    this.until = until ? +basic('UNTIL', until.slice(0, -1)) : lastWall + 999;
    this.weekStart = days.indexOf(parts.get('WKST') ?? 'MO');
    if (this.weekStart < 0) invalid('WKST must be MO, TU, WE, TH, FR, SA, or SU.');
    calendarFields(parts, this.freq, this.start, strict);
    parts.delete('UNTIL');
    parts.delete('COUNT');
    this.rule = [...parts].map(([k, v]) => k + '=' + v).join(';');
  }
  private anchor(from: number) {
    const origin = this.start;
    if (this.count || from <= +origin) return origin;
    const align = (n: number) => Math.floor(n / this.interval) * this.interval;
    const at = new Date(from);
    let start: number;
    switch (this.freq) {
      case 'YEARLY':
        start = Date.UTC(origin.getUTCFullYear() + align(at.getUTCFullYear() - origin.getUTCFullYear()), 0, 1);
        break;
      case 'MONTHLY': {
        const delta = (at.getUTCFullYear() - origin.getUTCFullYear()) * 12 + at.getUTCMonth() - origin.getUTCMonth();
        start = Date.UTC(origin.getUTCFullYear(), origin.getUTCMonth() + align(delta), 1);
        break;
      }
      case 'WEEKLY':
      case 'DAILY': {
        const period = (d: Date) =>
          Math.floor(+d / day) - (this.freq === 'WEEKLY' ? (d.getUTCDay() + 13 - this.weekStart) % 7 : 0);
        const width = this.freq === 'WEEKLY' ? 7 : 1;
        start = (period(origin) + align((period(at) - period(origin)) / width) * width) * day;
        break;
      }
      default:
        start = +origin + align((from - +origin) / unit[this.freq]) * unit[this.freq];
    }
    return new Date(Math.max(start, +origin));
  }
  private series(start: Date) {
    return new RRule({ ...RRule.parseString(this.rule), dtstart: start }, true);
  }
  // Check a calendar-equivalent suffix before enumerating an impossible
  // monthly or daily filter across thousands of years.
  private possible() {
    if (this.freq === 'MINUTELY' || this.freq === 'HOURLY') return true;
    const step = this.interval / gcd(this.interval, calendar[this.freq]);
    const year = this.start.getUTCFullYear();
    const cycles = Math.max(0, Math.floor((9998 - year - 400 * step) / 400));
    if (!cycles) return true;
    const boundary = new Date(+this.start + cycles * 146097 * day);
    // The first period might be truncated by DTSTART. Preserve the whole
    // equivalent period for future years, including earlier weekdays.
    if (this.freq === 'YEARLY') boundary.setUTCMonth(0, 1);
    if (this.freq === 'MONTHLY') boundary.setUTCDate(1);
    if (this.freq === 'WEEKLY')
      boundary.setUTCDate(boundary.getUTCDate() - ((boundary.getUTCDay() + 13 - this.weekStart) % 7));
    boundary.setUTCHours(0, 0, 0, 0);
    return this.series(boundary).after(boundary, true) !== null;
  }
  private scan(from: number, decision: number) {
    let latest: number | undefined,
      next: number | undefined,
      count = 0;
    if (from > lastWall) return { latest, next };
    const bound = wall(Math.min(this.until, decision), this.zone);
    const cycle = 146097 * day * (this.interval / gcd(this.interval, calendar[this.freq]));
    let previous = this.count ? +this.start : bound;
    const earlier: Date[] = [];
    this.series(this.anchor(from)).all((date) => {
      if (+date < from) return true;
      if (+date > lastWall || +date >= this.until + day) return false;
      if (!this.count && +date <= bound) {
        earlier.push(date);
        return true;
      }
      const time = instant(date, this.zone);
      if (time === undefined) return +date - previous <= cycle;
      if (latest !== undefined && time <= latest) return true;
      previous = +date;
      if (time > this.until) return false;
      if (time > decision) {
        next = time;
        return false;
      }
      latest = time;
      return !this.count || ++count < this.count;
    });
    while (latest === undefined && earlier.length) {
      const time = instant(earlier.pop()!, this.zone);
      if (time !== undefined && time <= decision && time <= this.until) latest = time;
    }
    return { latest, next };
  }
  window(floor: number | undefined, decision: number) {
    if (
      !Number.isInteger(decision) ||
      decision < -62135596800000 ||
      decision > lastWall + 999 ||
      (floor !== undefined && (!Number.isInteger(floor) || floor < -62135596800000 || decision < floor))
    )
      invalid('Recurrence decision must be representable and at or after its committed target');
    if (floor === undefined) {
      if (decision >= this.until || !this.possible()) return { latest: undefined, next: undefined };
      return this.scan(this.count ? +this.start : wall(decision, this.zone), decision);
    }
    const saved = wall(floor, this.zone);
    const bound = wall(Math.min(this.until, decision), this.zone);
    for (let width = 2 * day; ; width *= 2) {
      const from = this.count ? +this.start : Math.max(saved, bound - width);
      const { latest, next } = this.scan(from, decision);
      if (this.count || latest !== undefined || from === saved)
        return { latest: Math.max(floor, latest ?? floor), next };
    }
  }
  next(after: number) {
    const { next } = this.window(undefined, after);
    if (next === undefined)
      throw new ScheduleProblem('not_future', 'rrule must contain an occurrence strictly in the future.');
    return next;
  }
  local(ms: number) {
    return Temporal.Instant.fromEpochMilliseconds(ms)
      .toZonedDateTimeISO(this.zone)
      .toString({ timeZoneName: 'never', calendarName: 'never', smallestUnit: 'second' });
  }
}
