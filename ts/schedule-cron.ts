import { canonicalTimeZone } from './civiltime.js';
import { instant, wall, ScheduleProblem } from './schedule-rule.js';

export const day = 86_400_000,
  minTime = Date.parse('0001-01-01T00:00:00Z'),
  maxTime = Date.parse('9999-12-31T23:59:59.999Z');
export const midnight = (ms: number) => Math.floor(ms / day) * day;
const specs = [
  ['minute', 0, 59],
  ['hour', 0, 23],
  ['day-of-month', 1, 31],
  ['month', 1, 12],
  ['day-of-week', 0, 7],
] as const;
type Spec = (typeof specs)[number];
type Field = { sorted: number[]; star: boolean; canonical: string };
function bad(message: string): never {
  throw new ScheduleProblem('invalid_rule', 'cron.expression ' + message);
}
function range(lo: number, hi: number, step: number, sunday: boolean) {
  const out = new Set<number>();
  for (let v = lo; v <= hi; v += step) out.add(sunday && v === 7 ? 0 : v);
  return [...out].sort((a, b) => a - b);
}
function compact(ns: number[]) {
  if (ns.length === 1) return String(ns[0]);
  const stride = ns[1] - ns[0];
  if (stride > 1 && ns.every((v, i) => v === ns[0] + i * stride)) return ns[0] + '-' + ns.at(-1) + '/' + stride;
  const pieces: string[] = [];
  for (let i = 0; i < ns.length; i++) {
    const start = ns[i];
    while (ns[i + 1] === ns[i] + 1) i++;
    pieces.push(start === ns[i] ? String(start) : start + '-' + ns[i]);
  }
  return pieces.join(',');
}
function field(spec: Spec, text: string): Field {
  const [name, low, high] = spec;
  const sunday = name === 'day-of-week';
  const prefix = name + ' field ';
  const read = (s: string) => {
    const n = Number(s);
    if (n < low || n > high) bad(prefix + 'value ' + s + ' is outside ' + low + '-' + high + '.');
    return n;
  };
  const values = new Set<number>();
  for (const piece of text.split(',')) {
    if (!piece) bad(prefix + 'must not contain an empty list element.');
    const reject = () =>
      bad(
        prefix +
          'element ' +
          JSON.stringify(piece) +
          ' must be *, a value, a-b, */n, a-b/n, or a comma-separated list of those.'
      );
    const [, first, last, stride] = /^(\*|\d+)(?:-(\d+))?(?:\/(\d+))?$/.exec(piece) ?? reject();
    const start = first === '*' ? low : read(first);
    if ((first === '*' && last) || (first !== '*' && !last && stride)) reject();
    const end = first === '*' ? high : last ? read(last) : start;
    if (end < start) bad(prefix + 'range ' + start + '-' + end + ' is inverted.');
    const step = stride ? Number(stride) : 1;
    if (!Number.isSafeInteger(step) || step < 1) bad(prefix + 'step must be a positive integer.');
    for (const v of range(start, end, step, sunday)) values.add(v);
  }
  const star = text.startsWith('*'),
    sorted = [...values].sort((a, b) => a - b);
  if (!star) return { sorted, star, canonical: compact(sorted) };
  // Retain the leading star even for an explicit step and additional values.
  let best: number[] = [],
    step = 1;
  for (let i = 1; i <= high - low + 1; i++) {
    const run = range(low, high, i, sunday);
    if (run.length > best.length && run.every((v) => values.has(v))) {
      best = run;
      step = i;
    }
  }
  const rest = sorted.filter((v) => !best.includes(v));
  const canonical = step === 1 ? '*' : '*/' + step + (rest.length ? ',' + compact(rest) : '');
  return { sorted, star, canonical };
}
export class Cron {
  readonly expression: string;
  readonly zone: string;
  private readonly times: number[];
  private readonly months: Set<number>;
  private readonly dates: Set<number>;
  private readonly weekdays: Set<number>;
  private readonly either: boolean;
  constructor(expression: string, zone: string) {
    if (!expression || expression.trim() !== expression) bad('must be a non-empty trimmed string.');
    const text = expression.split(/\s+/);
    if (text.length !== 5)
      bad('must contain exactly five whitespace-separated fields: minute hour day-of-month month day-of-week.');
    const all = text.map((s, i) => field(specs[i], s));
    const [minute, hour, date, month, weekday] = all;
    this.expression = all.map((f) => f.canonical).join(' ');
    this.times = hour.sorted.flatMap((h) => minute.sorted.map((m) => (h * 60 + m) * 60_000));
    this.months = new Set(month.sorted);
    this.dates = new Set(date.sorted);
    this.weekdays = new Set(weekday.sorted);
    this.either = !date.star && !weekday.star;
    const canonical = canonicalTimeZone(zone);
    if (!canonical)
      throw new ScheduleProblem('invalid_time_zone', 'Cron requires a valid UTC or IANA Area/Location zone.');
    this.zone = canonical;
  }
  private matches(date: Date) {
    const byDay = this.weekdays.has(date.getUTCDay());
    const byDate = this.dates.has(date.getUTCDate());
    return this.either ? byDay || byDate : byDay && byDate;
  }
  next(after: number) {
    const local = wall(after, this.zone);
    const from = midnight(local);
    const end = Math.min(from + 146097 * day, midnight(maxTime) + day);
    for (let date = from; date <= end;) {
      const d = new Date(date);
      if (!this.months.has(d.getUTCMonth() + 1)) {
        date = d.setUTCMonth(d.getUTCMonth() + 1, 1);
        continue;
      }
      if (this.matches(d))
        for (const offset of this.times) {
          if (date + offset < local) continue;
          const at = instant(new Date(date + offset), this.zone);
          if (at === undefined) continue;
          if (at > maxTime) return;
          if (at >= minTime && at > after) return at;
        }
      date += day;
    }
  }
  private latest(floor: number, decision: number) {
    const from = midnight(decision) + day;
    const end = Math.max(from - 146097 * day, midnight(wall(floor, this.zone)) - day);
    for (let date = from; date >= end;) {
      const d = new Date(date);
      if (!this.months.has(d.getUTCMonth() + 1)) {
        date = d.setUTCDate(0);
        continue;
      }
      if (this.matches(d)) {
        const at = (ms: number) => instant(new Date(date + ms), this.zone);
        const earliest = at(this.times[0]);
        if (earliest === undefined || earliest <= decision)
          for (let i = this.times.length - 1; i >= 0; i--) {
            const candidate = at(this.times[i]);
            if (candidate !== undefined && candidate <= decision) return Math.max(candidate, floor);
          }
      }
      date -= day;
    }
    return floor;
  }
  window(floor: number, decision: number) {
    return { latest: this.latest(floor, decision), next: this.next(decision) };
  }
}
