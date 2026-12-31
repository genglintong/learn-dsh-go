import { readFile } from 'node:fs/promises';
import assert from 'node:assert/strict';
import { setImmediate as turn } from 'node:timers/promises';
import { randomBytes } from 'node:crypto';
export async function checkDirectory(lib) {
  const fixtures = JSON.parse(await readFile(new URL('./fixtures/directory.json', import.meta.url), 'utf8'));
  const supported = lib.resolveAdapterOptions({}).models;
  assert.equal(lib.modelListingURL('https://shop.invalid/anthropic/v1'), 'https://shop.invalid/models');
  for (const { body, overrides = {}, expect: e, name } of fixtures) {
    const run = () => (body === undefined ? undefined : lib.parseModelListing(body));
    if (e.failure) {
      assert.throws(run, (err) => err.code === e.failure, name);
      continue;
    }
    const parsed = run();
    const result = lib.resolveListedCatalog({
      listing: parsed?.entries,
      supported,
      overrides,
      routeMaxTokens: 2048,
      clientVersion: '0.2.3-alpha.3',
    });
    const ids = (items) => items.map((m) => m.id);
    assert.equal(parsed?.skipped ?? 0, e.skipped ?? 0, name);
    assert.deepEqual(ids(result.offered), e.offered, name);
    if (e.resolution) assert.deepEqual(ids(result.resolution), e.resolution, name);
    assert.equal(result.overrideErrors.length, e.overrideErrors ?? 0, name);
    assert.deepEqual(Object.fromEntries(result.badges), e.badges ?? {}, name);
    const errors = {};
    for (const [id, reason] of result.refusals) {
      try {
        lib.refuseListedModel(id, reason);
      } catch (error) {
        errors[id] = error.code;
      }
    }
    assert.deepEqual(errors, e.refusals ?? {}, name);
    lib.refuseListedModel('passthrough', result.refusals.get('passthrough'));
    for (const [id, fields] of Object.entries(e.models ?? {})) {
      const model = result.resolution.find((m) => m.id === id);
      assert.ok(model, name);
      for (const [k, v] of Object.entries(fields)) assert.deepEqual(model[k] ?? null, v, name + ' ' + id + ' ' + k);
    }
  }
}

export async function checkRefresh(lib) {
  let now = 0,
    warnings = 0,
    events = 0;
  const active = () => ({ 'x-dsh-auth-token': randomBytes(12).toString('hex') });
  const settings = { url: 'https://shop.invalid/models', timeoutMs: 2500, maxAgeMs: 60000 };
  let access = active();
  const calls = [];
  const cache = new lib.ModelListingCache({
    settings: () => settings,
    credential: async () => access,
    now: () => now,
    info: () => {},
    warn: () => warnings++,
    changed: () => events++,
    load: async (_url, _headers, signal) =>
      new Promise((resolve, reject) => {
        calls.push({
          signal,
          resolve: (id) => resolve({ entries: [{ id }], skipped: 0 }),
          reject: () => reject(new Error('offline')),
        });
      }),
  });
  const id = (view) => view.listing?.entries[0].id;
  const begin = () => cache.view(settings);
  try {
    const abort = new AbortController();
    const first = cache.view(settings, abort.signal);
    const joined = begin();
    await turn();
    assert.equal(calls.length, 1);
    abort.abort();
    await assert.rejects(first);
    assert.equal(calls[0].signal.aborted, false);
    calls[0].resolve('first');
    assert.equal(id(await joined), 'first');
    assert.equal(id(await begin()), 'first');
    assert.equal(events, 1);
    now += settings.maxAgeMs;
    assert.equal(id(await begin()), 'first');
    assert.equal(calls.length, 2);
    assert.equal(id(await begin()), 'first');
    assert.equal(calls.length, 2);
    calls[1].reject();
    await turn();
    assert.equal(warnings, 1);
    now += settings.maxAgeMs;
    assert.equal(id(await begin()), 'first');
    calls[2].reject();
    await turn();
    assert.equal(warnings, 1);
    now += settings.maxAgeMs;
    await begin();
    calls[3].resolve('first');
    await turn();
    assert.equal(events, 1);
    now += settings.maxAgeMs;
    await begin();
    access = active();
    const second = begin();
    await turn();
    assert.equal(calls[4].signal.aborted, true);
    assert.equal(cache.current().listing, undefined);
    calls[5].resolve('second');
    assert.equal(id(await second), 'second');
    calls[4].resolve('late');
    await turn();
    assert.equal(id(cache.current()), 'second');
    assert.equal(events, 2);
    access = undefined;
    assert.equal((await begin()).authenticated, false);
    assert.equal(cache.current().listing, undefined);
    access = active();
    const cold = begin();
    await turn();
    calls[6].reject();
    assert.equal((await cold).listing, undefined);
    assert.equal((await begin()).authenticated, true);
    assert.equal(calls.length, 7);
    assert.equal(warnings, 2);
    cache.invalidate();
    const next = begin();
    await turn();
    calls[7].resolve('retry');
    assert.equal(id(await next), 'retry');
    const live = await cache.view({ ...settings, maxAgeMs: 0 });
    assert.equal(id(live), 'retry');
    const done = cache.dispose();
    assert.equal(calls[8].signal.aborted, true);
    calls[8].resolve('late');
    await done;
    assert.equal(id(cache.current()), 'retry');
  } finally {
    for (const call of calls) call.reject();
    await cache.dispose();
  }
}
