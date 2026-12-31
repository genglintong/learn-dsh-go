// Run the pinned utility and its own spec before comparing the portable
// input/result table used by the two independent runtime test suites.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFile, writeFile } from 'node:fs/promises';
import { createContext, runInContext } from 'node:vm';
import ts from 'typescript';
import { Temporal } from '@js-temporal/polyfill';
import rrule from 'rrule';
import { z } from 'zod';
import { createHash } from 'node:crypto';
import { isDeepStrictEqual } from 'node:util';

const [root, option] = process.argv.slice(2);
if (!root || (option && option !== '--write')) throw Error('provide the original Git checkout and optional --write');
const revision = '841f76d3c51966375ebed9b25512ebce4ac02079';
const modules = new Map([
  ['@js-temporal/polyfill', { Temporal }],
  ['rrule', { default: rrule }],
]);
// Run all original modules in one realm. Inputs that the caller supplies
// to a deep equality check need an ordinary object prototype in that realm.
const sandbox = createContext({ Date, Error, RangeError, TypeError });
const localJSON = runInContext('JSON.parse', sandbox);
const intoContext = (x) => localJSON(JSON.stringify(x));
function load(file, base = 'util/time') {
  const source = execFileSync(
    'git',
    ['--no-replace-objects', '-C', root, 'show', revision + ':packages/' + base + '/' + file],
    { encoding: 'utf8' }
  );
  const out = ts.transpileModule(source, {
    compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.CommonJS },
  });
  const exports = {};
  sandbox.exports = exports;
  sandbox.require = (id) => {
    assert.ok(modules.has(id), 'unexpected dependency ' + id);
    return modules.get(id);
  };
  runInContext('(function(exports,require){\n' + out.outputText + '\n})(exports,require)', sandbox, {
    filename: file,
    timeout: 30000,
  });
  return exports;
}
modules.set('./instant.ts', load('src/instant.ts'));
modules.set('./recurrence.ts', load('src/recurrence.ts'));
const { RRule } = load('src/rrule.ts');
const plain = (x) => JSON.parse(JSON.stringify(x));
let count = 0;
function it(_label, f) {
  f();
  count++;
}
it.each = (rows) => (label, f) => {
  for (const row of rows) it(label, () => (Array.isArray(row) ? f(...row) : f(row)));
};
modules.set('vitest', {
  it,
  describe: (_label, f) => f(),
  expect: (value) => ({
    toBe: (x) => assert.equal(value, x),
    toBeGreaterThan: (x) => assert.ok(value > x),
    toBeLessThan: (x) => assert.ok(value < x),
    toBeLessThanOrEqual: (x) => assert.ok(value <= x),
    toHaveLength: (x) => assert.equal(value.length, x),
    toHaveProperty: (k, r) => assert.ok(r.test(value[k])),
    toBeUndefined: () => assert.equal(value, undefined),
    toEqual: (x) => assert.deepEqual(plain(value), plain(x)),
    toMatchObject: (x) => {
      for (const k of Object.keys(x)) assert.equal(value[k], x[k]);
    },
    not: { toThrow: () => assert.doesNotThrow(value), toBe: (x) => assert.notEqual(value, x) },
  }),
});
const spec = modules.get('vitest');
spec.expect.stringMatching = (r) => r;
spec.vi = {
  spyOn(object, key) {
    const original = object[key],
      calls = [];
    object[key] = function (...args) {
      calls.push(args);
      return original.apply(this, args);
    };
    return {
      mock: { calls },
      mockRestore: () => {
        object[key] = original;
      },
    };
  },
};
const table = new Map();
const iso = (ms) => new Date(ms).toISOString();
const codes = { density: 'frequency_too_high', syntax: 'invalid_rule', time_zone: 'invalid_time_zone' };
const { Cron, CRON_SEARCH_HORIZON_YEARS } = load('src/cron.ts');
function parse(value, strict = false, zoneName) {
  const input = { value, ...(strict && { strict }), ...(zoneName !== undefined && { zoneName }) };
  const result =
    zoneName === undefined
      ? RRule.parse(value, { rejectIneffectiveSetPositions: strict })
      : Cron.parse(value, zoneName);
  if (result.kind === 'rejected') {
    table.set(JSON.stringify(input), { ...input, error: codes[result.reason], message: result.detail });
    return result;
  }
  const original = result.rule;
  table.set(JSON.stringify(input), { ...input, expression: original.expression, zone: original.timeZone });
  return {
    kind: 'accepted',
    rule: {
      expression: original.expression,
      timeZone: original.timeZone,
      fields: original.fields,
      next(now) {
        const row = { ...input, after: iso(now) };
        const next = original.next(now);
        table.set(JSON.stringify(row), { ...row, next: next ?? null });
        return next;
      },
      resolve(floor, now) {
        const row = { ...input, after: iso(now), floor };
        const { occurrenceAt: latest, nextScheduledAt: next } = original.resolve(floor, now);
        table.set(JSON.stringify(row), { ...row, latest, next: next ?? null });
        return next ? { occurrenceAt: latest, nextScheduledAt: next } : { occurrenceAt: latest };
      },
    },
  };
}
modules.set('../src/index.ts', { RRule: { parse } });
load('tests/rrule.spec.ts');

// Our own recovery scenarios include a shutdown lasting longer than UNTIL,
// a sparse leap recurrence, a half-hour DST gap, and old authoring rules.
for (const [value, from, at] of [
  ['DTSTART:20240101T080000Z\nRRULE:FREQ=DAILY;UNTIL=20240304T080000Z', '2024-01-01T08:00Z', '2026-05-26T10:01Z'],
  ['DTSTART:19960229T094500Z\nRRULE:FREQ=YEARLY', '1996-02-29T09:45Z', '2031-11-30T10:00Z'],
  ['DTSTART:20000101T000000Z\nRRULE:FREQ=DAILY;BYMONTH=2;BYDAY=SU', '2000-02-06T00:00Z', '2026-12-30T02:23Z'],
  [
    'DTSTART;TZID=Australia/Lord_Howe:20261003T021000\nRRULE:FREQ=DAILY;COUNT=4',
    '2026-10-02T15:40Z',
    '2026-10-03T19:00Z',
  ],
  [
    'DTSTART;TZID=america/new_york:20260101T090000\nRRULE:FREQ=WEEKLY;BYDAY=MO,TU;WKST=SU;INTERVAL=3',
    '2026-01-19T14:00Z',
    '2026-08-24T22:00Z',
  ],
  ['DTSTART:20260101T090000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYSETPOS=1', '2026-02-01T09:00Z', '2027-02-01T09:00Z'],
]) {
  const { rule } = parse(value);
  rule.resolve(iso(Date.parse(from)), Date.parse(at));
  rule.next(Date.parse(at));
}
for (const fields of [
  'FREQ=YEARLY;BYMONTH=2;BYSETPOS=1',
  'FREQ=DAILY;BYHOUR=2;BYSETPOS=2',
  'FREQ=MONTHLY;BYDAY=0SA;BYMONTHDAY=0',
  'FREQ=DAILY;COUNT=1;UNTIL=20260101T000000Z;WKST=X',
]) {
  parse('DTSTART:20260101T090000Z\nRRULE:' + fields, true);
}
const file = new URL('../go/internal/schedule/testdata/original.json', import.meta.url);
const rows = [...table.values()];
const text = '[\n' + rows.map((row) => '  ' + JSON.stringify(row)).join(',\n') + '\n]\n';
if (option === '--write') await writeFile(file, text);
else assert.ok((await readFile(file, 'utf8')) === text, 'calendar evidence differs from the pinned reference');
console.log(
  'Original RRULE spec passed',
  count,
  'tests. Vectors',
  rows.length,
  'parse',
  rows.filter((r) => !r.after).length,
  'next',
  rows.filter((r) => r.after && !r.floor).length,
  'resolve',
  rows.filter((r) => !!r.floor).length
);

async function compare(name, data) {
  const file = new URL('../go/internal/schedule/testdata/' + name + '.json', import.meta.url);
  const text = '[\n' + data.map((item) => '  ' + JSON.stringify(item)).join(',\n') + '\n]\n';
  if (option === '--write') await writeFile(file, text);
  else assert.ok((await readFile(file, 'utf8')) === text, name + ' differs from the pinned reference');
  console.log(name, 'vectors', data.length);
}
table.clear();
count = 0;
modules.set('../src/index.ts', {
  Cron: { parse: (text, zone = 'UTC') => parse(text, false, zone) },
  CRON_SEARCH_HORIZON_YEARS,
});
load('tests/cron.spec.ts');
console.log('Original Cron spec passed', count, 'tests');
parse('0 9 * * *', false, 'Moon/Port');
await compare('cron', [...table.values()]);

// Only pure schedule functions and row validators run here. Storage and
// delivery are also exercised through real CLI processes in applications.mjs.
modules.set('@deepseek-ai/dsh-brand', { brandString: (s) => s });
modules.set('node:crypto', { createHash });
modules.set('node:util', { isDeepStrictEqual });
modules.set('zod', { z });
modules.set('@deepseek-ai/dsh-storage-domain', { defineDomain: (x) => x, domainTable: (x) => x });
modules.set('@deepseek-ai/dsh-util-time', { ...modules.get('./instant.ts'), Cron, RRule });
const source = 'schedule/schedule';
const domain = load('src/domain.ts', source);
modules.set('./domain.ts', domain);
const records = load('src/update.ts', source);
const { scheduleTaskSchema } = load('src/storage.ts', source);

const epoch = Date.parse('2026-03-07T05:00:00.567Z');
const zone = 'America/New_York';
const start = iso(epoch);
const clock = { time: '02:30:00.05', time_zone: zone };
const at = '2026-03-07T12:00:00.7+02:30';
const local = { date: '2026-11-01', time: '01:30:00', time_zone: zone };
const timing = (kind, value) => ({ kind, [['after', 'every'].includes(kind) ? kind + '_seconds' : kind]: value });
const examples = [
  timing('after', 17),
  timing('at', at),
  timing('at', local),
  timing('every', 61),
  timing('daily', clock),
  timing('weekly', { ...clock, weekdays: [7, 3, 1] }),
  timing('cron', { expression: '*/15 9-18 * * 1-5', time_zone: 'US/Eastern' }),
  timing('rrule', 'DTSTART:20260307T100000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29'),
];
const attempts = [
  ...examples,
  timing('after', 0),
  timing('after', Number.MAX_SAFE_INTEGER),
  timing('every', 1.1),
  timing('every', 59),
  timing('every', 2 ** 46),
  ...[
    epoch,
    start,
    '2026-02-29T09:30:00Z',
    '2026-05-01T24:00:00Z',
    '2026-05-01T23:00:60Z',
    '2026-05-01T09:30:00',
    '2026-05-01T09:30:00+24:00',
    '2026-05-01T09:30:00-00:00',
    '2026-05-01T09:30:00.1234Z',
    { ...local, date: '2026-03-08', time: '02:17:53' },
    { ...local, extra: 0 },
    { ...local, date: '2026-02-29' },
    { ...local, time: '7:01' },
    { ...local, date: '0000-01-01' },
    { ...local, time_zone: 'PST' },
  ].map((x) => timing('at', x)),
  ...[
    {},
    { ...clock, time: '12:60:00' },
    { ...clock, time_zone: false },
    { ...clock, time_zone: 'GMT' },
    { ...clock, time_zone: 'Etc/UTC' },
    { ...clock, time: '12:00:00' },
  ].map((x) => timing('daily', x)),
  ...[undefined, [], [7, 7], [0, 4], [1, 2, 3, 4, 5, 6, 7]].map((weekdays) =>
    timing('weekly', plain({ ...clock, weekdays }))
  ),
  timing('cron', { time_zone: 'UTC', expression: '0 0 30 2 *' }),
  timing('cron', { time_zone: 'UTC', expression: '60 0 * * *' }),
  timing('rrule', 'invalid'),
  { kind: 'any' },
  { ...examples[0], extra: true },
];
const inputs = ['counter', ' Stock ', ' Check the price '];
function result(f) {
  try {
    return { output: plain(f()) };
  } catch (e) {
    if (!e.code) throw e;
    return { error: e.code, message: e.message };
  }
}
const calls = [];
for (const timing of attempts)
  calls.push({ timing, now: start, ...result(() => records.createScheduleRecord(...inputs, timing, epoch)) });
const tasks = examples.map((t) => records.createScheduleRecord(...inputs, t, epoch));
for (const [i, record] of tasks.entries()) {
  const now = Date.parse('2032-03-08T13:15:28.567Z');
  const decision = iso(now);
  if (domain.isRecurringScheduleRecord(record)) {
    for (const ms of [Date.parse(record.scheduledAt), now, Date.parse('9999-12-31T23:59:59.999Z')]) {
      const out = domain.resolveRecurringOccurrence(record, ms);
      calls.push({ record, decision: iso(ms), output: plain(out) });
    }
  }
  for (const [patch, resume] of [
    [{ title: ' Count ', prompt: ' Adjust ' }, false],
    [{ timing: examples[i] }, false],
    [{}, true],
    [{ timing: examples[(i + 1) % tasks.length] }, false],
  ]) {
    calls.push({
      record,
      now: decision,
      patch,
      resume,
      ...result(() => records.updateScheduleRecord(record, intoContext(patch), now, resume)),
    });
  }
}
await compare('timing', calls);
const record = tasks[3],
  saved = record.scheduledAt;
const receipt = { scheduledAt: saved, deliveredAt: saved, messageId: 'received' };
const addressed = { ...receipt, targetSessionId: 'desk' };
const history = { records: [{ ...addressed, prompt: 'Check the price' }], earlierRecordsUnavailable: false };
const sessionId = 'desk';
const once = { kind: 'new_once' };
const fresh = { kind: 'new', create: { agentPreset: 'worker' } };
const legacy = { record, sessionId, lastDelivery: receipt };
const raw = [
  ...tasks.map((record) => ({ record })),
  legacy,
  { ...legacy, status: 'inactive' },
  { ...legacy, deliveryHistory: { ...history, records: [receipt] } },
  { record, sessionId: 5, target: { kind: 'session', sessionId } },
  { record, target: once },
  { record, target: { ...once, sessionId }, lastDelivery: receipt },
  {
    record,
    target: fresh,
    lastDelivery: addressed,
    deliveryHistory: history,
    pendingDelivery: { targetSessionId: 'next' },
  },
  { record, sessionId, lastDelivery: receipt, deliveryHistory: { ...history, earlierRecordsPruned: true } },
  { record, sessionId: '' },
  { record, sessionId: 5 },
  { record, target: fresh, lastDelivery: receipt },
  { record, target: once, lastDelivery: receipt },
  { record, deliveryHistory: history },
  { record, lastDelivery: addressed, deliveryHistory: { ...history, records: [] } },
  { ...legacy, deliveryHistory: { ...history, records: [addressed, addressed] } },
  { ...legacy, deliveryHistory: { ...history, records: [{ ...addressed, messageId: 'mismatch' }] } },
  { ...legacy, lastDelivery: { ...receipt, messageId: ' padded ' } },
  { ...legacy, lastDelivery: { ...receipt, prompt: 'extra' } },
  { record, extra: true },
  { record, target: { kind: 'session', sessionId, create: {} } },
  { record, target: { kind: 'new', sessionId } },
  { record, target: { kind: 'new_once', create: { cwd: '' } } },
  { record, target: { kind: 'new_once', create: { id: 'extra' } } },
  { record, updatedAt: saved.replace(/\.\d+Z/, 'Z') },
  { record, createdAt: '0000-01-01T00:00:00.000Z' },
  { record, pendingDelivery: { targetSessionId: '' } },
  { record, involvedSessionIds: [45] },
  { record, status: 'pending' },
  ...[
    { id: '' },
    { prompt: ' price ' },
    { title: '' },
    { title: '😀'.repeat(61) },
    { extra: true },
    { kind: 'mystery' },
    { everySeconds: 59 },
    { scheduledAt: '2026-02-29T00:00:00.000Z' },
  ].map((p) => ({ record: { ...record, ...p } })),
  { record: { ...tasks[5], weekdays: [4, 1] } },
  { record: { ...tasks[4], time: '12:00:00' } },
  { record: { ...tasks[6], expression: '0,15 8 * * *' } },
  { record: { ...tasks[7], rrule: '  ' + tasks[7].rrule } },
];
await compare(
  'tasks',
  raw.map((value) => {
    const parsed = scheduleTaskSchema.safeParse(value);
    return parsed.success ? { value, output: plain(parsed.data) } : { value, error: 'invalid' };
  })
);
