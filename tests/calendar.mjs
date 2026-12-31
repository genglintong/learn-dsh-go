import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

export const calendarCases = async (name) =>
  JSON.parse(await readFile(new URL('../go/internal/schedule/testdata/' + name + '.json', import.meta.url), 'utf8'));
const iso = (n) => (n === undefined ? null : new Date(n).toISOString());

export function registerCalendar() {
  test('DSH calendar TypeScript runs the original five-field Cron operations', async () => {
    const { Cron } = await import('../dist/ts/schedule-cron.js');
    const rows = await calendarCases('cron');
    assert.ok(rows.length >= 197);
    for (const [i, v] of rows.entries()) {
      const line = 'cron.json line ' + (i + 2);
      const create = () => new Cron(v.value, v.zoneName);
      if (v.error) assert.throws(create, (e) => e.code === v.error && e.message === v.message, line);
      else if (!v.after) {
        assert.equal(create().expression, v.expression, line);
        assert.equal(create().zone, v.zone, line);
      } else if (v.floor) {
        const { latest, next } = create().window(Date.parse(v.floor), Date.parse(v.after));
        assert.deepEqual([iso(latest), iso(next)], [v.latest, v.next], line);
      } else assert.equal(iso(create().next(Date.parse(v.after))), v.next, line);
    }
  });
  test('DSH calendar TypeScript creates, resumes, edits and resolves all seven timing kinds', async () => {
    const { createRecord, editRecord, resolveRecord } = await import('../dist/ts/schedule-record.js');
    const rows = await calendarCases('timing');
    assert.ok(rows.length >= 91);
    for (const [i, v] of rows.entries()) {
      const line = 'timing.json line ' + (i + 2);
      const run = () =>
        v.timing
          ? createRecord('counter', ' Stock ', ' Check the price ', v.timing, Date.parse(v.now))
          : v.decision
            ? resolveRecord(v.record, Date.parse(v.decision))
            : editRecord(v.record, v.patch, Date.parse(v.now), v.resume);
      if (v.error) assert.throws(run, (e) => e.code === v.error && e.message === v.message, line);
      else assert.deepEqual(run(), v.output, line);
    }
  });
  test('DSH calendar TypeScript decodes the original V1 and V2 rows without mutating the input', async () => {
    const { readTask } = await import('../dist/ts/schedule.js');
    const rows = await calendarCases('tasks');
    assert.ok(rows.length >= 48);
    for (const [i, v] of rows.entries()) {
      const line = 'tasks.json line ' + (i + 2);
      const before = structuredClone(v.value);
      if (v.error) assert.throws(() => readTask(v.value), line);
      else assert.deepEqual(readTask(v.value), v.output, line);
      assert.deepEqual(v.value, before, line);
    }
  });
  test('DSH calendar TypeScript orders single deliveries, batches recurrence, and waits for idle', async () => {
    const { ScheduleStore } = await import('../dist/ts/schedule.js');
    const inputs = await calendarCases('tasks');
    const root = await mkdtemp(join(tmpdir(), 'calendar-'));
    const signal = new AbortController().signal;
    try {
      const tasks = {};
      for (const i of [0, 1, 3, 4, 5, 6, 7]) {
        const { record } = inputs[i].value;
        tasks[record.kind] = { record: { ...record, id: record.kind }, sessionId: 'desk' };
      }
      tasks.inactive = { record: { ...tasks.at.record, id: 'inactive' }, status: 'inactive', sessionId: 'desk' };
      tasks.other = { record: { ...tasks.at.record, id: 'other' }, sessionId: 'shelf' };
      const path = join(root, 'schedule.json');
      const bytes = JSON.stringify({ unit: { name: 'schedule', version: 1 }, tables: { tasks } });
      await writeFile(path, bytes);
      let now = Date.parse('2032-03-08T13:15:28.567Z');
      const store = new ScheduleStore(root, false, () => now);
      const view = (id) => store.invoke('desk', '', 'schedule_view', { id }, signal);
      assert.equal((await view('daily')).scheduledAtLocal, '2026-03-07T02:30:00-05:00');
      assert.equal(await readFile(path, 'utf8'), bytes);
      const visits = [],
        held = new Set();
      const { promise: idle, resolve } = Promise.withResolvers();
      let wakes = 0;
      const drive = async (fail = false) =>
        store.dispatch(
          signal,
          new Map([
            [
              'desk',
              {
                async send(text) {
                  if (fail) throw Error('closed');
                  visits.push(text);
                  return { messageId: 'accepted-' + visits.length, idle };
                },
              },
            ],
          ]),
          held,
          () => wakes++
        );
      await drive(true);
      assert.equal(await readFile(path, 'utf8'), bytes);
      await Promise.all([drive(), drive()]);
      assert.equal(visits.length, 3);
      for (const [i, kind] of ['after', 'at'].entries()) {
        assert.equal(
          visits[i],
          '[SCHEDULE REMINDER]\nThis is a scheduled message from the user\nschedule_id_json: ' +
            JSON.stringify(kind) +
            '\noccurrence_at: ' +
            tasks[kind].record.scheduledAt +
            '\nreminder_prompt_json: "Check the price"'
        );
        assert.equal((await view(kind)).status, 'ended');
      }
      const group = JSON.parse(visits[2].split('reminders_json: ')[1]);
      const expected = (await calendarCases('timing')).filter((v) => v.decision === iso(now));
      assert.equal(group.length, 5);
      for (const { record, output } of expected) {
        const row = group.find((it) => it.schedule_id === record.kind);
        assert.equal(row.occurrence_at, output.occurrenceAt);
        assert.equal((await view(record.kind)).scheduledAt, output.nextScheduledAt);
      }
      const snapshot = JSON.parse(await readFile(path, 'utf8'));
      assert.equal(snapshot.unit.version, 2);
      assert.deepEqual(snapshot.tables.tasks.other, tasks.other);
      now += 24 * 60 * 60 * 1000;
      await drive();
      assert.equal(visits.length, 3);
      resolve();
      await idle;
      assert.ok(wakes > 0);
      await drive();
      assert.equal(visits.length, 4);
    } finally {
      await rm(root, { recursive: true, force: true });
    }
  });
}
