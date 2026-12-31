import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

const { header, record, events } = JSON.parse(
  await readFile(new URL('./fixtures/checkpoint.json', import.meta.url), 'utf8')
);
const kind = (type) => ({
  parse(v) {
    if (typeof v !== type) throw new Error('shape');
    return v;
  },
});
const value = (type) => ({ viewSchema: kind(type), view: (x) => x });
export const definitions = [
  {
    key: 'title',
    stateVersion: 1,
    stateSchema: kind('string'),
    init: () => '',
    apply: (v, e) => (e.type === 'label' ? e.data.title : v),
    wire: value('string'),
  },
  {
    key: 'price',
    stateVersion: 2,
    stateSchema: kind('number'),
    init: () => 0,
    apply: (v, e) => (e.type === 'add' ? v + e.data.amount : v),
    wire: value('number'),
  },
  { key: 'hidden', stateVersion: 1, stateSchema: kind('number'), init: () => 0, apply: (v) => v + 1 },
];

export async function checkpointScenario({ put, view, predecessor, restore, floor, hydrate, cold }) {
  const expected = { asOfSeq: 3, values: { title: 'checkout', price: 8 } };
  await put(header.id, record);
  assert.deepEqual(view(header), { asOfSeq: 0, values: { title: 'basket', price: 7 } });
  assert.deepEqual(view(header, ['price']), { asOfSeq: 1, values: { price: 7 } });
  assert.equal(view(header, ['hidden']), undefined);
  for (const patch of [{ cwd: '/elsewhere' }, { isSeeded: true }, { version: 5 }, { createdAt: 24 }])
    assert.equal(view({ ...header, ...patch }), undefined);
  assert.equal(predecessor(header), undefined);
  assert.deepEqual(predecessor({ ...header, version: 5 }), { asOfSeq: 0, values: { title: 'basket' } });
  assert.equal(predecessor({ ...header, version: 3 }), undefined);
  const older = structuredClone(record);
  delete older.identity.formatVersion;
  delete older.identity.isSeeded;
  await put('demo', older);
  assert.equal(view(header), undefined);
  assert.deepEqual(predecessor(header), { asOfSeq: 0, values: { title: 'basket' } });
  await put('demo', record);
  assert.equal(floor(record.rows), 0);
  const partial = structuredClone(record.rows);
  partial.hidden = { ver: 1, seq: 0, val: 1 };
  assert.equal(floor(partial), 0);
  partial.title.seq = 1;
  partial.hidden = { ver: 1, seq: 1, val: 2 };
  assert.equal(floor(partial), 1);
  const restored = restore(partial, events.slice(1), 1, header, 0);
  assert.deepEqual(restored.snapshot, expected);
  assert.deepEqual(restored.checkpoint.hidden, { ver: 1, seq: 3, val: 4 });
  assert.equal(restored.checkpoint.foreign, undefined);
  const wrong = { ...partial, price: { ...partial.price, ver: 1, val: 100 } };
  assert.equal(floor(wrong), 0);
  assert.throws(() => restore(wrong, events.slice(1), 1, header, 0));
  assert.deepEqual(restore(wrong, events, 0, header, 0).snapshot, expected);
  const future = { ...partial, price: { ...partial.price, seq: 7, val: 100 } };
  assert.deepEqual(restore(future, events, 0, header, 0).snapshot, expected);
  assert.throws(() =>
    restore(
      {},
      events.filter((e) => e.seq !== 1),
      0,
      header,
      0
    )
  );
  const corrupt = structuredClone(record);
  corrupt.rows.price.val = false;
  await put('demo', corrupt);
  assert.deepEqual(view(header), { asOfSeq: 0, values: { title: 'basket' } });
  assert.deepEqual(hydrate(header, 0, events), expected);
  const cut = structuredClone(record);
  cut.identity.isSeeded = true;
  cut.identity.inheritedEventCount = 1;
  cut.rows.price.val = 99;
  const seeded = { ...header, isSeeded: true };
  await put('demo', cut);
  assert.deepEqual(view(seeded, ['price']), { asOfSeq: 1, values: { price: 99 } });
  assert.deepEqual(hydrate(seeded, 2, events), expected);
  assert.deepEqual(hydrate(seeded, 1, events), { asOfSeq: 3, values: { title: 'checkout', price: 100 } });
  assert.deepEqual(await cold(seeded, 2, events), expected);
}
