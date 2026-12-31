import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
const cases = JSON.parse(await readFile(new URL('./fixtures/routes.json', import.meta.url), 'utf8'));
const api = 'https://catalog.example.invalid/anthropic',
  member = 'https://members.example.invalid/root';
const source = 'DSH_MODEL_SHOP_API_KEY',
  kind = 'api-key';
const raw = 'price' + (3 + 4);
export async function checkRoutes({ router, credentials, account, valid, parse }) {
  for (const [s, ok] of cases.refs) assert.equal(valid(s), ok);
  for (const [s, ok] of cases.keys) {
    if (ok) assert.equal(parse(s), s);
    else assert.throws(() => parse(s));
  }
  let options,
    read = 0,
    seen = 0,
    revoked,
    rejections = 0;
  const setting = () =>
    ({ absent: undefined, empty: '  ', internal: 'a b', unicode: '商品', normal: ' ' + raw + ' ' })[
      options.key ?? 'normal'
    ];
  credentials.resolve = async (ref) => {
    assert.equal(ref, source);
    read++;
    const value = setting();
    return value === undefined ? undefined : { value, source: 'env' };
  };
  credentials.describe = async (ref) => {
    assert.equal(ref, source);
    return { configured: !!setting(), source: 'env', writable: false };
  };
  account.resolveRequestCredential = async (_) => {
    seen++;
    if (options.account === false) return;
    return {
      headers: { 'x-test-source': 'account' },
      revoked: revoked.signal,
      reject: async () => {
        rejections++;
        revoked.abort();
      },
    };
  };
  const connect = (k, route, base) =>
    router.connect(k, route, () => {
      if (options.broken === k) throw Error('offline');
      return { baseURL: base, ...(k === kind ? { reference: source } : {}) };
    });
  const stop = connect(kind, 'official', api),
    stop2 = connect('account', 'shop', member);
  assert.equal(router.routeKind('shop'), 'account');
  assert.equal(router.routeKind('other'), undefined);
  assert.throws(
    () => connect(kind, 'other', api),
    (e) => e.code === 'DUPLICATE_CONNECTION'
  );
  for (const row of cases.routes) {
    options = row;
    seen = read = rejections = 0;
    revoked = new AbortController();
    const request = {
      consumer: 'basket',
      accepts: row.accepts ?? [kind, 'account'],
      route: row.route,
      billing: row.billing,
      destination: row.url ? { url: row.url } : { path: '/pick' },
      apiKeyHeaders: row.headers,
      ...(row.override ? { connections: { [kind]: { baseURL: api, reference: source } } } : {}),
    };
    const candidates = router.candidates(request);
    assert.deepEqual(
      candidates.map((c) => ('unresolved' in c ? '!' : '') + c.kind),
      row.candidates,
      row.name
    );
    assert.equal(read + seen, 0, 'listing does not read values');
    let result, err;
    try {
      result = await router.authorize(request, row.cancel ? AbortSignal.abort() : undefined);
    } catch (e) {
      err = e.name === 'AbortError' ? 'cancelled' : (e.code ?? 'error');
    }
    assert.equal(err ?? result?.kind ?? 'none', row.result, row.name);
    if (result) {
      const endpoint = row.url ?? new URL(result.kind === kind ? api : member).origin + '/pick';
      assert.equal(result.endpoint, endpoint, row.name);
      if (result.kind === kind) {
        const headers = row.headers ?? ['authorization'];
        assert.deepEqual(Object.keys(result.headers).sort(), headers.toSorted());
        assert.ok(
          headers.every((h) => result.headers[h] === (h === 'authorization' ? 'Bearer ' : '') + raw),
          row.name
        );
        assert.equal(result.reference, source);
      } else {
        assert.equal(result.revoked?.aborted, false);
        await result.reject();
        assert.ok(result.revoked.aborted);
        assert.equal(rejections, 1);
      }
    }
    if (row.cancel || !row.candidates.length) assert.equal(read + seen, 0);
    if (row.result === 'INVALID_CREDENTIAL') assert.equal(seen, 0);
    if (row.result === kind && row.account !== false) assert.equal(seen, 0);
  }
  stop2();
  stop();
  assert.equal(router.routeKind('official'), undefined);
}

export async function checkFlows({ service, store, subscribe, decline }) {
  const key = 'shop/price',
    second = 'shop/tax',
    methods = [
      { id: 'manual', label: 'Pick' },
      { id: 'host', label: 'Host' },
    ];
  const events = [];
  const feed = subscribe((k, state) => {
    events.push([k, state]);
    assert.equal(service.describe(k)?.inFlight ?? false, false);
  });
  const req = (overrides = {}) => ({
    key,
    interaction: {
      notify() {},
      async prompt() {
        return 'approved';
      },
    },
    ...overrides,
  });
  const grant = (n) => ({ kind: 'grant', payload: { revision: n } });
  const flow = (run) => ({ key, label: 'Basket', methods, run });
  const expectError = (call, code) => assert.rejects(call, (e) => e.code === code, code);
  const mount = (run) => service.registerFlow(flow(run));
  const begin = (options) => service.begin(req(options));
  await expectError(() => begin(), 'NO_FLOW');
  let chosen = '';
  let dispose = mount(async (s) => {
    chosen = s.method;
    await s.commit(grant(1));
  });
  assert.throws(
    () => mount(async () => {}),
    (e) => e.code === 'DUPLICATE_FLOW'
  );
  assert.deepEqual(
    service.list().map((x) => [x.key, x.inFlight]),
    [[key, false]]
  );
  assert.deepEqual(service.describe(key).methods, methods);
  await expectError(() => begin({ method: 'other' }), 'UNKNOWN_METHOD');
  assert.deepEqual(await begin({ signal: AbortSignal.abort() }), { status: 'cancelled' });
  assert.equal(events.length, 0);
  assert.deepEqual(await begin(), { status: 'authorized' });
  assert.equal(chosen, 'manual');
  await begin({ method: 'host' });
  assert.equal(chosen, 'host');
  assert.equal((await store.readRecord(key)).payload.revision, 1);
  dispose();
  for (const run of [
    async () => {},
    async () => {
      await store.modifyRecord(second, async () => grant(2));
    },
    async (s) => {
      await s.commit(grant(3));
      await store.deleteRecord(key);
    },
  ]) {
    dispose = mount(run);
    await expectError(() => begin(), 'NOT_COMMITTED');
    dispose();
  }
  dispose = mount(async (s) => {
    s.notify({ message: 'start' });
    await s.prompt({ kind: 'select', message: 'Pick', options: methods });
  });
  assert.deepEqual(
    await begin({
      interaction: {
        notify() {},
        async prompt() {
          throw decline();
        },
      },
    }),
    { status: 'cancelled' }
  );
  dispose();
  const signalGate = () => {
    let resolve;
    const promise = new Promise((r) => {
      resolve = r;
    });
    return { resolve, promise };
  };
  for (const how of ['cancel', 'outer', 'dispose']) {
    const entered = signalGate(),
      wait = signalGate(),
      late = signalGate(),
      caller = new AbortController();
    dispose = mount(async (s) => {
      entered.resolve();
      await wait.promise;
      try {
        await s.commit(grant(4));
        late.resolve(false);
      } catch {
        late.resolve(true);
      }
    });
    const running = begin({ signal: caller.signal });
    await entered.promise;
    assert.equal(service.describe(key).inFlight, true);
    await expectError(() => begin(), 'ALREADY_IN_FLIGHT');
    if (how === 'cancel') service.cancel(key);
    else if (how === 'outer') caller.abort();
    else dispose();
    assert.deepEqual(await running, { status: 'cancelled' });
    wait.resolve();
    assert.equal(await late.promise, true);
    if (how !== 'dispose') dispose();
  }
  const entered = signalGate(),
    queued = signalGate();
  store.block = async () => {
    entered.resolve();
    await queued.promise;
  };
  dispose = mount(async (s) => {
    await s.commit(grant(5));
  });
  const committing = begin();
  await entered.promise;
  service.cancel(key);
  assert.equal(service.describe(key).inFlight, true);
  queued.resolve();
  assert.deepEqual(await committing, { status: 'authorized' });
  store.block = undefined;
  assert.equal((await store.readRecord(key)).payload.revision, 5);
  dispose();
  assert.deepEqual(service.list(), []);
  assert.deepEqual(
    events.map(([, s]) => s),
    [
      'authorized',
      'authorized',
      'failed',
      'failed',
      'failed',
      'cancelled',
      'cancelled',
      'cancelled',
      'cancelled',
      'authorized',
    ]
  );
  feed?.();
}
