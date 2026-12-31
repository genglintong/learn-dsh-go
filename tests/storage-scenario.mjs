import assert from 'node:assert/strict';
import { join } from 'node:path';
import { readFile, writeFile, readdir, stat, mkdir, rm } from 'node:fs/promises';

export const storageCases = [
  'ownership',
  'reclose',
  'commit',
  'upgrade',
  'split',
  'repair',
  'rollback',
  'close',
  'route',
  'uncertain',
];
const unit = JSON.parse(await readFile(new URL('./fixtures/basket.json', import.meta.url), 'utf8'));
const integer = {
  parse(n) {
    if (!Number.isInteger(n)) throw new Error('expected integer');
    return n;
  },
  safeParse(n) {
    return { success: Number.isInteger(n) };
  },
};
const spec = {
  name: 'basket',
  version: 2,
  compatibleVersions: [1],
  tables: { prices: { valueSchema: integer } },
  global: { schema: integer, initial: 1 },
};
const issue = (code) => (error) => error.code === code;

export async function exerciseStorage(
  { storage, defineDomain, open, subscribe, root, StorageError, openRaw },
  mode
) {
  const path = join(root, 'basket.json'),
    dir = join(root, 'basket', 'prices');
  const write = (name, doc) => writeFile(name, JSON.stringify(doc), { mode: 0o600 });
  const read = async (name) => JSON.parse(await readFile(name, 'utf8'));
  const json = (key) => join(dir, key + '.json');
  const get = (patch = {}) => open(defineDomain({ ...spec, ...patch }));
  const load = () => get({ layout: 'per-record', invalidRecords: 'backup-and-skip' });
  const events = [];
  subscribe((e) => {
    events.push([
      e.domain,
      e.table,
      e.key,
      e.operation,
      e.value,
      storage.domain.get(e.domain).table('prices').size,
    ]);
  });
  if (mode.startsWith('exchange/')) {
    const [, stage, layout, prior] = mode.split('/');
    const domain = await get({ layout, ...(stage === 'seed' ? { version: 1, compatibleVersions: [] } : {}) });
    const table = domain.table('prices');
    if (stage === 'seed') {
      await table.put('A', 7);
      await table.put('B', 8);
      await domain.global.set(3);
    } else {
      assert.equal(stage, 'resume');
      assert.equal(domain.global.get(), prior === layout ? 3 : 1);
      assert.equal(table.get('A'), 7);
      assert.equal(table.get('B'), 8);
      await table.update('A', (v) => v * 2);
      assert.equal(await table.deleteMany(['B', 'B']), 1);
      await domain.global.set(4);
    }
    return;
  }
  switch (mode) {
    case 'reclose': {
      const first = await openRaw(spec);
      await first.close();
      const live = await openRaw(spec);
      try {
        await first.close();
        await assert.rejects(openRaw(spec));
      } finally {
        await live.close();
      }
      break;
    }
    case 'ownership': {
      for (const patch of [
        { version: -1 },
        { compatibleVersions: [2] },
        { name: '../other' },
        { tables: { 'a.b': spec.tables.prices } },
        { layout: 'flat' },
      ])
        assert.throws(() => defineDomain({ ...spec, ...patch }));
      const first = get();
      await assert.rejects(get(), issue('already-open'));
      const domain = await first;
      assert.equal(domain.global.get(), 1);
      assert.equal(domain, storage.domain.get('basket'));
      assert.throws(() => domain.table('gone'));
      await domain.close();
      await domain.close();
      assert.throws(() => domain.global.get(), issue('closed'));
      const second = await get();
      assert.notEqual(domain, second);
      break;
    }
    case 'commit': {
      const domain = await get(),
        t = domain.table('prices');
      await assert.rejects(
        t.update('A', (n) => n + 1),
        issue('missing-key')
      );
      assert.equal(await t.delete('A'), false);
      await t.put('A', 7);
      const snapshot = t.entries();
      const writes = [
        t.update('A', (n) => n + 1),
        t.update('A', (n) => n * 2),
        t.put('B', 7),
        domain.global.set(3),
      ];
      assert.equal(t.get('A'), 7);
      assert.deepEqual(await Promise.all(writes), [8, 16, undefined, undefined]);
      assert.deepEqual([...snapshot], [['A', 7]]);
      assert.deepEqual([...t.keys()], ['A', 'B']);
      assert.deepEqual(await read(path), {
        unit: { name: 'basket', version: 2 },
        global: 3,
        tables: { prices: { A: 16, B: 7 } },
      });
      if (process.platform !== 'win32') assert.equal((await stat(path)).mode & 0o777, 0o600);
      assert.equal(await t.deleteMany(['A', 'A', 'X', 'B']), 2);
      assert.deepEqual(events, [
        ['basket', 'prices', 'A', 'put', 7, 1],
        ['basket', 'prices', 'A', 'put', 8, 1],
        ['basket', 'prices', 'A', 'put', 16, 1],
        ['basket', 'prices', 'B', 'put', 7, 2],
        ['basket', '', '', 'put', 3, 2],
        ['basket', 'prices', 'A', 'deleted', undefined, 0],
        ['basket', 'prices', 'B', 'deleted', undefined, 0],
      ]);
      await domain.close();
      const next = await get();
      assert.equal(next.global.get(), 3);
      assert.equal(next.table('prices').size, 0);
      break;
    }
    case 'upgrade': {
      await write(path, unit);
      await assert.rejects(get({ compatibleVersions: [] }), issue('version-mismatch'));
      const d = await get();
      assert.equal(d.global.get(), 3);
      assert.equal(d.table('prices').get('A'), 7);
      assert.deepEqual(await read(path), unit);
      await d.table('prices').put('B', 9);
      assert.deepEqual(await read(path), {
        unit: { name: 'basket', version: 2 },
        global: 3,
        tables: { prices: { A: 7, B: 9 } },
      });
      await d.close();
      await write(path, { ...unit, global: 'bad' });
      await assert.rejects(get(), issue('invalid-record'));
      await write(path, { ...unit, tables: { prices: { A: 'bad' } } });
      await assert.rejects(get({ invalidRecords: 'backup-and-skip' }), issue('invalid-record'));
      await writeFile(path, '{');
      await assert.rejects(get(), issue('malformed-medium'));
      await write(path, { ...unit, unit: { name: 'another', version: 1 } });
      await assert.rejects(get(), issue('malformed-medium'));
      break;
    }
    case 'split': {
      await write(path, unit);
      const d = await load(),
        t = d.table('prices');
      assert.equal(d.global.get(), 1);
      assert.equal(t.get('A'), 7);
      assert.equal(t.get('B'), 8);
      assert.deepEqual(await read(json('A')), { version: 2, record: 7 });
      assert.deepEqual(await read(path), unit);
      await assert.rejects(t.put('../jump', 9));
      assert.deepEqual(events, []);
      await d.global.set(4);
      await t.deleteMany(['A', 'B']);
      await d.close();
      const next = await load();
      assert.equal(next.table('prices').size, 0);
      assert.equal(next.global.get(), 4);
      assert.deepEqual(await read(path), unit);
      break;
    }
    case 'repair': {
      await mkdir(dir, { recursive: true });
      await write(json('A'), { version: 1, record: 7 });
      await write(json('B'), { version: 2, record: 'bad' });
      await write(json('C'), { version: 3, record: 8 });
      await writeFile(json('D'), '{');
      await write(json('E.q'), { version: 2, record: 9 });
      await assert.rejects(get({ layout: 'per-record' }), issue('invalid-record'));
      const d = await load();
      assert.deepEqual([...d.table('prices').entries()], [['A', 7]]);
      const files = await readdir(dir);
      const backup = files.find((x) => /^B\.json\.bak\.\d{12}$/.test(x));
      assert.ok(backup);
      assert.deepEqual(await read(join(dir, backup)), { version: 2, record: 'bad' });
      assert.equal(files.includes('B.json'), false);
      assert.equal(files.includes('D.json'), true);
      assert.deepEqual(events, []);
      break;
    }
    case 'rollback': {
      const d = await load(),
        t = d.table('prices');
      await t.put('A', 7);
      await t.put('B', 8);
      await mkdir(json('B') + '.deleting');
      await assert.rejects(t.deleteMany(['A', 'B']));
      assert.equal(t.size, 2);
      assert.equal(events.length, 2);
      assert.deepEqual(await read(json('A')), { version: 2, record: 7 });
      await rm(json('B') + '.deleting', { recursive: true });
      assert.equal(await t.deleteMany(['A', 'B', 'A']), 2);
      await d.close();
      const one = await get(),
        u = one.table('prices');
      await mkdir(path);
      await assert.rejects(u.put('C', 9));
      assert.equal(u.size, 0);
      assert.equal(events.length, 4);
      await rm(path, { recursive: true });
      await u.put('C', 10);
      assert.equal(u.get('C'), 10);
      assert.deepEqual(
        (await readdir(root)).filter((x) => x.endsWith('.tmp')),
        []
      );
      break;
    }
    case 'close': {
      const d = await get(),
        t = d.table('prices');
      const pending = [t.put('A', 7), t.update('A', (n) => n + 1), d.close()];
      await assert.rejects(t.put('B', 1), issue('closed'));
      await Promise.all(pending);
      assert.throws(() => t.get('A'), issue('closed'));
      const next = await get();
      assert.deepEqual([...next.table('prices').entries()], [['A', 8]]);
      break;
    }
    case 'uncertain': {
      let writes = 0;
      const fail = async () => {
        writes++;
        throw new StorageError('unknown-state', 'synthetic restore failure');
      };
      const unit = {
        loadAll: async () => ({ global: null, tables: { prices: { A: 7 } } }),
        load: async () => ({ global: null, tables: new Map([['prices', new Map([['A', 7]])]]) }),
        putRecord: fail,
        apply: fail,
        close: async () => {},
      };
      storage.backend.register('empty', { kv: { open: async () => unit }, close: async () => {} });
      const d = await get({ name: 'routed' }),
        table = d.table('prices');
      const results = await Promise.allSettled([table.put('A', 8), table.put('B', 9)]);
      assert.deepEqual(
        results.map((r) => r.reason?.code),
        ['unknown-state', 'unknown-state']
      );
      assert.equal(writes, 1);
      assert.throws(() => table.get('A'), issue('unknown-state'));
      assert.throws(() => d.global.get(), issue('unknown-state'));
      assert.deepEqual(events, []);
      await d.close();
      assert.equal((await get({ name: 'routed' })).table('prices').get('A'), 7);
      break;
    }
    case 'route': {
      assert.throws(() => storage.backend.get('other'), issue('backend-not-found'));
      const unsupported = { close: async () => {} };
      const off = storage.backend.register('empty', unsupported);
      assert.throws(() => storage.backend.register('empty', unsupported), issue('duplicate-backend'));
      await assert.rejects(get({ name: 'routed' }), issue('facet-unsupported'));
      off();
      await assert.rejects(get({ name: 'routed' }), issue('backend-not-found'));
      const fresh = storage.backend.get('json');
      storage.backend.register('empty', fresh);
      off();
      const d = await get({ name: 'routed' });
      assert.equal(d.name, 'routed');
      assert.throws(() => storage.mount('domain', {}), issue('duplicate-mount'));
      assert.throws(() => storage.form('absent'), issue('form-not-mounted'));
      break;
    }
    default:
      assert.fail();
  }
}
