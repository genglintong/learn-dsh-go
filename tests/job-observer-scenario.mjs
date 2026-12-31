import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
const fixture = JSON.parse(await readFile(new URL('./fixtures/job-view.json', import.meta.url), 'utf8'));
function eventName(event) {
  if (event.type === 'output') return 'output ' + event.total;
  const { status, progress } = event.job;
  if (event.type === 'settled') return [event.type, status, event.cause, event.awaited].join(' ');
  return [event.type, status, progress].filter(Boolean).join(' ');
}
export async function observeScenario(api, mode) {
  const log = [],
    other = [],
    seen = [],
    disposed = [],
    reads = [];
  const watch = (f, fn) => api.subscribe(f, fn);
  const off = watch({ owner: 'A' }, (e) => {
    log.push(eventName(e));
    // A listener can immediately read the state it was told about.
    if (e.type === 'registered') reads.push(api.readAt(e.job.id, 0, 'A'));
  });
  const foreign = watch({ owner: 'B' }, (e) => other.push(e.type));
  const all = watch({ owners: 'all' }, (e) => seen.push(eventName(e)));
  const stop = watch({ owner: 'A' }, (e) => disposed.push(e.type));
  try {
    const { id, handle, finish } = await api.open('A');
    stop();
    const peek = (from = 0) => api.readAt(id, from, 'A');
    assert.deepEqual(reads, [fixture.initial]);
    assert.deepEqual(peek(), fixture.initial);
    assert.deepEqual(peek(99), { chunks: [], next: 1, lossy: false });
    assert.throws(() => peek(-1));
    assert.throws(() => peek(0.5));
    assert.throws(() => api.readAt(id, 0, 'B'), { code: 'JOB_FOREIGN_SESSION' });
    assert.throws(() => api.remove(id, 'A'));
    if (mode === 'shutdown') await api.shutdown();
    else if (mode === 'cancel') {
      const wait = api.wait(id, 'A');
      await api.kill(id, 'A');
      assert.equal((await wait).status, 'killed');
    } else {
      handle.updateProgress('quote');
      handle.append('价7', { channel: 'stdout' });
      handle.append('Q', { channel: 'stderr' });
      const middle = peek(2);
      assert.deepEqual(middle, fixture.middle);
      middle.chunks[0].text = 'edited';
      assert.deepEqual(peek(2), fixture.middle);
      handle.append('A🍐BCDE', { channel: 'log' });
      assert.deepEqual(peek(), fixture.loss);
      const wait = api.wait(id, 'A');
      finish({ status: 'completed', result: '42' });
      const terminal = await wait;
      assert.equal(terminal.status, 'completed');
      assert.equal(terminal.progress, undefined);
      assert.deepEqual(peek(), fixture.loss);
      const read = api.consume(id, 'A');
      assert.deepEqual([read.chunks, read.lossy, read.result], [fixture.loss.chunks, true, '42']);
      assert.deepEqual(peek(), fixture.after);
      assert.equal(api.consume(id, 'A').result, undefined);
      assert.deepEqual(peek(), fixture.after);
    }
    if (mode !== 'shutdown') api.remove(id, 'A');
    assert.throws(() => peek(), { code: 'JOB_NOT_FOUND' });
    assert.deepEqual(log, fixture[mode]);
    assert.deepEqual(seen, log);
    assert.deepEqual(other, []);
    assert.deepEqual(disposed, ['registered']);
  } finally {
    off();
    foreign();
    all();
    stop();
  }
}
